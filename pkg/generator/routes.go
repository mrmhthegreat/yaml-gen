package generator

import (
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/config"
	"github.com/mrmhthegreat/yaml-gen/pkg/modules"
)

// ──────────────────────────────────────────────────────────────────────
// route map types
// ──────────────────────────────────────────────────────────────────────

type RouteType string

const (
	RouteAPI       RouteType = "api"
	RouteWeb       RouteType = "web"
	RouteWebSocket RouteType = "websocket"
)

type Route struct {
	Name            string
	Method          string
	Path            string
	RouteType       RouteType
	Handler         string
	HandlerInstance string
	HandlerVar      string // set by groupCategory — the variable name (e.g. "authHandler")
	MethodName      string // set by groupCategory — the method to call (e.g. "RegisterUser")
	Middleware      []string
	Permissions     []string
	PermissionType  string // "only" | "any" | "all" | "none"
	Category        string
	Description     string
}

type HandlerVar struct {
	Var  string
	Call string
	Pkg  string // Go package qualifier of the constructor (handlers | webauth | dashboard)
}

type CategoryGroup struct {
	Handlers         []HandlerVar
	CommonMiddleware []string
	Routes           []Route
}

type RouteMap struct {
	API        map[string][]Route
	Web        map[string][]Route
	WebSocket  []Route
	APIGrouped map[string]CategoryGroup
	WebGrouped map[string]CategoryGroup
}

type RoutesContext struct {
	Config  *config.Config
	Project *modules.Project
	Paths   PathsInfo
	Routes  *RouteMap

	SessionEnabled        bool
	RBACEnabled           bool
	TemplateEngineEnabled bool
	WebSocketEnabled      bool
	WebSocketHandlerType  string
	ChatEnabled           bool
	ChatSupport           bool
	ChatWebSocket         bool

	// Payment flags — auto-wire the payment REST endpoints + webhook routes
	// when payment.controller.enabled = true.
	PaymentEnabled        bool
	PaymentControllerPath string
	// ObservabilityEnabled: routes call SetupObservabilityLate (idempotency, cache,
	// circuit breakers) right after the global middleware and before any route.
	ObservabilityEnabled bool
	// PaymentMiddleware: the payment controller's middleware, resolved to names a
	// generated function exists for (see resolveMiddlewareNames).
	PaymentMiddleware []string

	// UserIDType — the user model's PK type info (gin websocket route reads
	// user_id from the gin context with the right generic type).
	UserIDType UserIDTypeInfo
}

// globally-applied middleware (stripped from per-route lists)
var globallyAppliedMW = map[string]bool{
	"maintenance": true, "database": true, "cors": true, "compression": true,
	"logging": true, "csrf": true, "session": true,
	// "api_auth" / "web_auth" are deliberately NOT here: no template applies them
	// globally (that would also lock /api/auth/login), so they must stay on the
	// routes that list them.
}

func stripGlobalMW(mw []string) []string {
	out := []string{}
	for _, m := range mw {
		if !globallyAppliedMW[strings.ToLower(m)] {
			out = append(out, m)
		}
	}
	return out
}

func pascalToCamel(name string) string {
	if name == "" {
		return ""
	}
	i := 0
	for i < len(name) && name[i] >= 'A' && name[i] <= 'Z' {
		i++
	}
	if i == 0 {
		return name
	}
	if i == 1 {
		return strings.ToLower(name[:1]) + name[1:]
	}
	return strings.ToLower(name[:i-1]) + name[i-1:]
}

func varNameForConstructor(call string) string {
	base := strings.SplitN(call, "(", 2)[0]
	base = strings.TrimPrefix(base, "New")
	return pascalToCamel(base)
}

func splitHandlerInstance(s string) (string, string) {
	idx := strings.LastIndex(s, ".")
	if idx < 0 {
		return s, ""
	}
	return s[:idx], s[idx+1:]
}

func groupCategory(routes []Route) CategoryGroup {
	if len(routes) == 0 {
		return CategoryGroup{}
	}
	routes, dupWarnings := sortRoutesStaticFirst(routes)
	for _, w := range dupWarnings {
		fmt.Printf("  ⚠️  %s\n", w)
	}
	// common middleware = intersection of all routes' middleware
	common := append([]string{}, routes[0].Middleware...)
	for _, r := range routes[1:] {
		kept := []string{}
		for _, m := range common {
			for _, rm := range r.Middleware {
				if m == rm {
					kept = append(kept, m)
					break
				}
			}
		}
		common = kept
	}

	// handlers — dedup by constructor call
	handlers := []HandlerVar{}
	seen := map[string]string{}
	grouped := []Route{}
	for _, r := range routes {
		call, method := splitHandlerInstance(r.HandlerInstance)
		if call == "" {
			call = r.HandlerInstance
		}
		call = injectStoreArg(call)
		if _, ok := seen[call]; !ok {
			v := varNameForConstructor(call)
			seen[call] = v
			handlers = append(handlers, HandlerVar{Var: v, Call: call, Pkg: handlerPackage(call)})
		}
		// every route carries its FULL middleware chain: a group-level Use() would
		// leak onto routes registered later (Fiber) and loses protection for any
		// route whose list differs from the group's common part.
		nr := r
		nr.HandlerVar = seen[call]
		if method == "" {
			method = r.Handler
		}
		nr.MethodName = method
		grouped = append(grouped, nr)
	}
	return CategoryGroup{
		Handlers:         handlers,
		CommonMiddleware: common,
		Routes:           grouped,
	}
}

// ──────────────────────────────────────────────────────────────────────
// route extractors (one per feature module)
// ──────────────────────────────────────────────────────────────────────

func extractAuthRoutes(cfg *config.Config) []Route {
	var routes []Route
	auth := cfg.Authentication
	if auth == nil || !auth.Enabled {
		return routes
	}

	// Email/Password API
	ep := auth.EmailPassword
	if ep.Enabled {
		routes = append(routes,
			Route{Name: "RegisterUser", Method: "POST", Path: "/api/auth/register", RouteType: RouteAPI, Handler: "RegisterUser", HandlerInstance: "NewAuthController()", Middleware: stripGlobalMW(auth.RegisterMiddleware), Category: "auth"},
			Route{Name: "LoginUser", Method: "POST", Path: "/api/auth/login", RouteType: RouteAPI, Handler: "LoginUser", HandlerInstance: "NewAuthController()", Middleware: []string{}, Category: "auth"},
		)
		if auth.EmailVerification.Enabled {
			routes = append(routes,
				Route{Name: "VerifyEmail", Method: "POST", Path: "/api/user/verify-email", RouteType: RouteAPI, Handler: "VerifyEmail", HandlerInstance: "NewAuthController()", Middleware: []string{"api_auth"}, Category: "auth"},
				Route{Name: "ResendVerification", Method: "POST", Path: "/api/user/resend-verification", RouteType: RouteAPI, Handler: "ResendVerification", HandlerInstance: "NewAuthController()", Middleware: []string{"api_auth"}, Category: "auth"},
			)
		}
		if ep.ForgotPassword.Enabled {
			routes = append(routes,
				Route{Name: "ForgotPassword", Method: "POST", Path: "/api/auth/forgot-password", RouteType: RouteAPI, Handler: "ForgotPassword", HandlerInstance: "NewAuthController()", Category: "auth"},
				Route{Name: "ResetPassword", Method: "POST", Path: "/api/auth/reset-password", RouteType: RouteAPI, Handler: "ResetPassword", HandlerInstance: "NewAuthController()", Category: "auth"},
			)
		}
		if ep.ChangePassword.Enabled {
			routes = append(routes,
				Route{Name: "ChangePassword", Method: "POST", Path: "/api/user/change-password", RouteType: RouteAPI, Handler: "ChangePassword", HandlerInstance: "NewAuthController()", Middleware: []string{"api_auth"}, Category: "auth"},
			)
		}
	}

	// Social auth
	for _, provider := range []string{"google", "facebook"} {
		p, ok := auth.SocialAuth[provider]
		if !ok || !p.Enabled {
			continue
		}
		if p.Endpoints.API.Enabled {
			hName := strings.ToUpper(provider[:1]) + provider[1:] + "Login"
			routes = append(routes,
				Route{Name: hName, Method: "POST", Path: pathJoin("/api/auth", provider), RouteType: RouteAPI, Handler: hName, HandlerInstance: "NewSocialAuthHandler()", Category: "auth"},
			)
		}
	}

	// Web auth
	web := auth.WebAuth
	if web.Enabled {
		eps := web.Endpoints
		basePath := or2(eps.BasePath, "/auth")
		pageMap := map[string]string{"login": "LoginPage", "signup": "SignupPage", "forgot_password": "ForgotPasswordPage", "verify_email": "VerifyEmailPage", "reset_password": "ResetPasswordView"}
		actionMap := map[string]string{"login": "HandleLogin", "signup": "HandleSignup", "forgot_password": "HandleForgotPassword", "reset_password": "HandleResetPassword", "verify_email": "HandleVerifyEmail"}
		pathMap := map[string]string{"login": "/login", "signup": "/signup", "forgot_password": "/forgot-password", "verify_email": "/verify", "reset_password": "/reset-password"}

		for _, key := range []string{"login", "signup", "forgot_password", "reset_password", "verify_email"} {
			ep, ok := getEndpoint(eps, key)
			if !ok || !ep {
				continue
			}
			p := pathJoin(basePath, or2(pathMap[key], pathMap[key]))
			if handler, ok := pageMap[key]; ok {
				routes = append(routes,
					Route{Name: handler, Method: "GET", Path: p, RouteType: RouteWeb, Handler: handler, HandlerInstance: "NewWebAuthHandler()", Category: "auth"},
					Route{Name: actionMap[key], Method: "POST", Path: p, RouteType: RouteWeb, Handler: actionMap[key], HandlerInstance: "NewWebAuthHandler()", Category: "auth"},
				)
			}
		}
		// logout
		if ep, ok := getEndpoint(eps, "logout"); ok && ep {
			routes = append(routes,
				Route{Name: "HandleLogout", Method: "GET", Path: pathJoin(basePath, "/logout"), RouteType: RouteWeb, Handler: "HandleLogout", HandlerInstance: "NewWebAuthHandler()", Category: "auth"},
			)
		}
		// social web
		for _, provider := range []string{"google", "facebook"} {
			p, ok := auth.SocialAuth[provider]
			if !ok || !p.Enabled {
				continue
			}
			if p.Endpoints.Web.Enabled {
				routes = append(routes,
					Route{Name: upperFirst(provider) + "LoginWeb", Method: "GET", Path: pathJoin(basePath, "/"+provider+"/login"), RouteType: RouteWeb, Handler: upperFirst(provider) + "LoginWeb", HandlerInstance: "NewSocialAuthHandler()", Category: "socailauth"},
					Route{Name: upperFirst(provider) + "CallbackWeb", Method: "GET", Path: or2(p.Endpoints.Web.CallbackPath, "/auth/"+provider+"/callback"), RouteType: RouteWeb, Handler: upperFirst(provider) + "CallbackWeb", HandlerInstance: "NewSocialAuthHandler()", Category: "socailauth"},
				)
			}
		}
	}
	return routes
}

// getEndpoint checks if a web_auth endpoint is enabled (returns bool, bool = enabled, found)
func getEndpoint(eps modules.WebAuthEndpoints, key string) (bool, bool) {
	switch key {
	case "login":
		return eps.Login.Enabled, true
	case "signup":
		return eps.Signup.Enabled, true
	case "logout":
		return eps.Logout.Enabled, true
	case "verify_email":
		return eps.VerifyEmail.Enabled, true
	case "forgot_password":
		return eps.ForgotPassword.Enabled, true
	case "reset_password":
		return eps.ResetPassword.Enabled, true
	}
	return false, false
}

func extractModelRoutes(cfg *config.Config) []Route {
	var routes []Route
	rbacOn := cfg.RBAC != nil && cfg.RBAC.Enabled
	rbacSuffix := ""
	if rbacOn {
		rbacSuffix = "rbacSvc"
	}

	for i := range cfg.Models {
		m := &cfg.Models[i]
		ctrl := m.Controller
		if ctrl == nil || !ctrl.Enabled {
			continue
		}
		base := or2(ctrl.BasePath, "/api/"+strings.ToLower(m.Name)+"s")
		ctrlMW := stripGlobalMW(ctrl.Middleware)
		if len(ctrlMW) == 0 {
			ctrlMW = []string{}
		}
		inst := fmt.Sprintf("New%sController(%s)", m.Name, rbacSuffix)

		// CRUD
		crudMap := []struct {
			key, handler, method, path string
		}{
			{"create", "Create" + m.Name, "POST", base},
			{"get", "Get" + m.Name + "ByID", "GET", pathJoin(base, "/:id")},
			{"list", "List" + m.Name + "s", "GET", base},
			{"update", "Update" + m.Name, "PATCH", pathJoin(base, "/:id")},
			{"delete", "Delete" + m.Name, "DELETE", pathJoin(base, "/:id")},
		}
		for _, c := range crudMap {
			op := getCRUDOp(ctrl, c.key)
			if op == nil || !op.Enabled {
				continue
			}
			mw := stripGlobalMW(op.Middleware)
			if len(mw) == 0 {
				mw = ctrlMW
			}
			routes = append(routes, Route{
				Name: c.handler, Method: c.method, Path: c.path, RouteType: RouteAPI,
				Handler: c.handler, HandlerInstance: inst, Middleware: mw, Category: m.Name,
			})
		}

		// Custom getters
		for _, g := range m.CustomGetters {
			gc := g.Controller
			if gc == nil || !gc.Enabled {
				continue
			}
			gName := g.Name
			gMethod := or2(gc.Method, "GET")
			gPath := or2(gc.Path, pathJoin(base, "/"+strings.ToLower(gName)))
			gMW := stripGlobalMW(gc.Middleware)
			if len(gMW) == 0 {
				gMW = ctrlMW
			}
			routes = append(routes, Route{
				Name: gName, Method: strings.ToUpper(gMethod), Path: gPath, RouteType: RouteAPI,
				Handler: or2(gc.FuncName, gName), HandlerInstance: inst, Middleware: gMW, Category: m.Name,
			})
		}

		// Web dashboard pages
		if m.WebDashboard != nil && m.WebDashboard.Enabled {
			wdBase := or2(m.WebDashboard.BasePath, "/dashboard/"+strings.ToLower(m.Name)+"s")
			inst2 := fmt.Sprintf("New%sHandler(dbconn%s)", m.Name, map[bool]string{true: ", " + rbacSuffix, false: ""}[rbacSuffix != ""])
			// Session auth for the dashboard: the configured list, defaulting to web_auth when
			// that middleware is generated. Without it nothing sets user_id/role from the
			// session, so every page would redirect to login.
			wdMW := stripGlobalMW(m.WebDashboard.Middleware)
			if len(wdMW) == 0 && definedMiddleware(cfg)["web_auth"] && frameworkEmitsWebAuth(cfg) {
				wdMW = []string{"web_auth"}
			}
			pages := m.WebDashboard.Pages
			if pages == nil {
				pages = map[string]bool{"create": true, "edit": true, "show": true, "list": true}
			}
			if pages["create"] && crudOpEnabled(ctrl, "create") {
				routes = append(routes, Route{Name: "Create" + m.Name + "Page", Method: "GET", Path: pathJoin(wdBase, "/new-"+strings.ToLower(m.Name)), RouteType: RouteWeb, Handler: "Create" + m.Name + "Page", HandlerInstance: inst2, Middleware: wdMW, Category: m.Name})
			}
			if pages["edit"] && crudOpEnabled(ctrl, "update") {
				routes = append(routes, Route{Name: "Edit" + m.Name + "Page", Method: "GET", Path: pathJoin(wdBase, "/:id/edit"), RouteType: RouteWeb, Handler: "Edit" + m.Name + "Page", HandlerInstance: inst2, Middleware: wdMW, Category: m.Name})
			}
			if pages["show"] && crudOpEnabled(ctrl, "get") {
				routes = append(routes, Route{Name: "Show" + m.Name + "Page", Method: "GET", Path: pathJoin(wdBase, "/:id/get"), RouteType: RouteWeb, Handler: "Show" + m.Name + "Page", HandlerInstance: inst2, Middleware: wdMW, Category: m.Name})
			}
			if pages["list"] && crudOpEnabled(ctrl, "list") {
				routes = append(routes, Route{Name: "List" + m.Name + "sPage", Method: "GET", Path: pathJoin(wdBase, "/"+strings.ToLower(m.Name)+"s"), RouteType: RouteWeb, Handler: "List" + m.Name + "sPage", HandlerInstance: inst2, Middleware: wdMW, Category: m.Name})
			}

			// JSON data endpoints for the dashboard pages. They call the SAME controller methods as the
			// REST API (same validation, DTOs and RBAC checks); only the auth differs — the web session
			// middleware instead of a bearer token. Prefixed /_data so they can never collide with /:id pages.
			dataBase := pathJoin("/_data", wdBase)
			ctlInst := fmt.Sprintf("New%sController(%s)", m.Name, rbacSuffix)
			// Never expose data endpoints without an auth middleware in front of them.
			dataRoutes := []struct{ key, handler, method, path string }{
				{"create", "Create" + m.Name, "POST", dataBase},
				{"get", "Get" + m.Name + "ByID", "GET", pathJoin(dataBase, "/:id")},
				{"list", "List" + m.Name + "s", "GET", dataBase},
				{"update", "Update" + m.Name, "PATCH", pathJoin(dataBase, "/:id")},
				{"delete", "Delete" + m.Name, "DELETE", pathJoin(dataBase, "/:id")},
			}
			for _, d := range dataRoutes {
				if len(wdMW) == 0 {
					break
				}
				if !crudOpEnabled(ctrl, d.key) {
					continue
				}
				routes = append(routes, Route{
					Name: "Data" + d.handler, Method: d.method, Path: d.path, RouteType: RouteWeb,
					Handler: d.handler, HandlerInstance: ctlInst, Middleware: wdMW, Category: m.Name,
					Description: "dashboard data endpoint (session auth, same controller as the API)",
				})
			}
		}
	}
	return routes
}

func getCRUDOp(ctrl *modules.ModelController, key string) *modules.CRUDOperation {
	if ctrl == nil {
		return nil
	}
	switch key {
	case "create":
		return ctrl.CRUDSettings.Create
	case "get":
		return ctrl.CRUDSettings.Get
	case "list":
		return ctrl.CRUDSettings.List
	case "update":
		return ctrl.CRUDSettings.Update
	case "delete":
		return ctrl.CRUDSettings.Delete
	}
	return nil
}

func crudOpEnabled(ctrl *modules.ModelController, key string) bool {
	op := getCRUDOp(ctrl, key)
	return op != nil && op.Enabled
}

func extractRBACRoutes(cfg *config.Config) []Route {
	var routes []Route
	if cfg.RBAC == nil || !cfg.RBAC.Enabled {
		return routes
	}
	ctrl := cfg.RBAC.Controller
	if !ctrl.Enabled {
		return routes
	}
	base := or2(ctrl.BasePath, "/api/rbac")
	ctrlMW := stripGlobalMW(ctrl.Middleware)
	inst := "NewRBACController(rbacSvc)"

	endpoints := []struct {
		key, method, handler, path string
	}{
		{"ListRoles", "GET", "GetRoles", "/roles"},
		{"GetRole", "GET", "GetRolePermissions", "/roles/:roleId"},
		{"CreateRole", "POST", "CreateRole", "/roles"},
		{"DeleteRole", "DELETE", "DeleteRole", "/roles/:roleId"},
		{"ListPermissions", "GET", "GetPermissions", "/permissions"},
		{"GetUserOverrides", "GET", "GetUserPermissionOverrides", "/users/:userId/overrides"},
		{"SetUserOverride", "POST", "CreateUserPermissionOverride", "/users/:userId/overrides"},
		{"SetUserOverride", "PUT", "UpdateUserPermissionOverrides", "/users/:userId/overrides"},
		{"RemoveUserOverride", "DELETE", "DeleteUserPermissionOverride", "/users/overrides/:overrideId"},
		{"BulkUpdateRolePermissions", "PUT", "UpdateRolePermissions", "/roles/:roleId/permissions/bulk"},
		{"GetUserPermissions", "GET", "GetUserRolePermissions", "/users/:userId/permissions"},
		{"InvalidateCache", "POST", "InvalidateUserCache", "/cache/invalidate/:userId"},
	}
	for _, e := range endpoints {
		enabled := true // default: all on when auto_generate_routes
		if ctrl.AutoGenerateRoutes {
			enabled = true
		}
		if !enabled {
			continue
		}
		routes = append(routes, Route{
			Name: e.handler, Method: e.method, Path: pathJoin(base, e.path), RouteType: RouteAPI,
			Handler: e.handler, HandlerInstance: inst, Middleware: ctrlMW, Category: "rbac",
		})
	}
	// GetMyPermissions
	routes = append(routes, Route{
		Name: "GetMyPermissions", Method: "GET", Path: pathJoin(base, "/me/permissions"), RouteType: RouteAPI,
		Handler: "GetMyPermissions", HandlerInstance: inst, Middleware: ctrlMW, Category: "rbac",
	})
	return routes
}

func extractIMAPRoutes(cfg *config.Config) []Route {
	var routes []Route
	if cfg.IMAP == nil || !cfg.IMAP.Enabled {
		return routes
	}
	ctrl := cfg.IMAP.Controller
	if !ctrl.Enabled {
		return routes
	}
	base := or2(ctrl.BasePath, "/api/emails")
	ctrlMW := stripGlobalMW(ctrl.Middleware)
	endpoints := []struct {
		key, method, handler, path string
	}{
		{"GetEmailsList", "GET", "GetEmailsList", "/get-emails-list"},
		{"GetEmailDetail", "GET", "GetEmailDetail", "/get-email-detail/:id"},
		{"SendEmail", "POST", "ComposeEmail", "/send-email"},
		{"MarkEmailRead", "PATCH", "MarkEmailRead", "/mark-email-read/:id"},
		{"RefreshEmails", "POST", "RefreshEmails", "/refresh-emails"},
	}
	for _, e := range endpoints {
		routes = append(routes, Route{
			Name: e.key, Method: e.method, Path: pathJoin(base, e.path), RouteType: RouteAPI,
			Handler: e.handler, HandlerInstance: fmt.Sprintf("NewEmailController(%s)", rbacArgOrNil(cfg)), Middleware: ctrlMW, Category: "email",
		})
	}
	return routes
}

func extractChatRoutes(cfg *config.Config) []Route {
	var routes []Route
	if cfg.Chat == nil || !cfg.Chat.Enabled {
		return routes
	}
	ctrl := cfg.Chat.Controller
	if ctrl == nil || !ctrl.Enabled {
		return routes
	}
	base := or2(ctrl.BasePath, "/api/v1/chat")
	ctrlMW := stripGlobalMW(ctrl.Middleware)
	rbacSuffix := ""
	if cfg.RBAC != nil && cfg.RBAC.Enabled {
		rbacSuffix = "rbacSvc"
	}
	inst := fmt.Sprintf("NewChatController(%s)", rbacSuffix)

	endpoints := []struct {
		key, method, handler, path string
	}{
		{"list_conversations", "GET", "GetConversations", "/conversations"},
		{"get_conversation", "GET", "GetConversation", "/conversations/:id"},
		{"list_messages", "GET", "GetUserChatHistory", "/conversations/:id/messages"},
		{"send_message", "POST", "SendUserMessage", "/conversations/:id/messages"},
		{"mark_as_read", "POST", "MarkConversationAsRead", "/conversations/:id/read"},
		{"close_conversation", "POST", "CloseConversation", "/conversations/:id/close"},
	}
	for _, e := range endpoints {
		routes = append(routes, Route{
			Name: e.handler, Method: e.method, Path: pathJoin(base, e.path), RouteType: RouteAPI,
			Handler: e.handler, HandlerInstance: inst, Middleware: ctrlMW, Category: "chat",
		})
	}
	// Chat web dashboard
	if cfg.Chat.WebDashboard != nil && cfg.Chat.WebDashboard.Enabled {
		wdBase := or2(cfg.Chat.WebDashboard.BasePath, "/dashboard/chat")
		routes = append(routes, Route{
			Name: "GetChatPage", Method: "GET", Path: wdBase, RouteType: RouteWeb,
			Handler: "GetChatPage", HandlerInstance: fmt.Sprintf("NewWebChatHandler(%s)", rbacSuffix), Category: "chat",
		})
	}
	return routes
}

func extractNotificationRoutes(cfg *config.Config) []Route {
	var routes []Route
	if cfg.Notifications == nil || !cfg.Notifications.Enabled {
		return routes
	}
	ctrl := cfg.Notifications.Controller
	if ctrl == nil || !ctrl.Enabled {
		return routes
	}
	base := or2(ctrl.BasePath, "/api/v1/notifications")
	ctrlMW := stripGlobalMW(ctrl.Middleware)

	endpoints := []struct {
		key, method, handler, path string
	}{
		{"list", "GET", "ListNotifications", "/list"},
		{"mark_as_read", "POST", "MarkAsRead", "/:id/read"},
		{"mark_all_as_read", "POST", "MarkAllAsRead", "/read-all"},
		{"bulk_mark_read", "POST", "BulkMarkRead", "/bulk-read"},
		{"unread_count", "GET", "UnreadCount", "/unread-count"},
		{"delete", "DELETE", "DeleteNotification", "/:id"},
		{"delete_all", "DELETE", "DeleteAllNotifications", "/all"},
	}
	for _, e := range endpoints {
		routes = append(routes, Route{
			Name: e.handler, Method: e.method, Path: pathJoin(base, e.path), RouteType: RouteAPI,
			Handler: e.handler, HandlerInstance: fmt.Sprintf("NewNotificationController(%s)", rbacArgOrNil(cfg)), Middleware: ctrlMW, Category: "notification",
		})
	}
	return routes
}

func extractFCMRoutes(cfg *config.Config) []Route {
	var routes []Route
	if cfg.FCM == nil || !cfg.FCM.Enabled {
		return routes
	}
	ctrl := cfg.FCM.Controller
	if ctrl == nil || !ctrl.Enabled {
		return routes
	}
	base := or2(ctrl.BasePath, "/api")
	rbacSuffix := ""
	if cfg.RBAC != nil && cfg.RBAC.Enabled {
		rbacSuffix = "rbacSvc"
	}
	routes = append(routes,
		Route{Name: "SendFCM", Method: "POST", Path: pathJoin(base, "/send-fcm"), RouteType: RouteAPI, Handler: "SendNotification", HandlerInstance: fmt.Sprintf("NewFCMController(%s)", rbacSuffix), Category: "fcm"},
		Route{Name: "SubscribeToTopic", Method: "POST", Path: pathJoin(base, "/subscribe-to-topic"), RouteType: RouteAPI, Handler: "SubscribeToTopic", HandlerInstance: fmt.Sprintf("NewFCMController(%s)", rbacSuffix), Category: "fcm"},
		Route{Name: "GetUsersWithTokens", Method: "GET", Path: pathJoin(base, "/fcm-users"), RouteType: RouteAPI, Handler: "GetUsersWithTokens", HandlerInstance: fmt.Sprintf("NewFCMController(%s)", rbacSuffix), Category: "fcm"},
	)
	// FCM web dashboard
	if cfg.FCM.WebDashboard != nil && cfg.FCM.WebDashboard.Enabled {
		wdBase := or2(cfg.FCM.WebDashboard.BasePath, "/dashboard/notifications")
		routes = append(routes, Route{
			Name: "GetNotificationPage", Method: "GET", Path: pathJoin(wdBase, "/get-notification-page"), RouteType: RouteWeb,
			Handler: "GetNotificationPage", HandlerInstance: fmt.Sprintf("NewFCMHandler(%s)", rbacSuffix), Category: "fcm",
		})
	}
	return routes
}

func extractWebSocketRoutes(cfg *config.Config) []Route {
	var routes []Route
	if cfg.WebSocket == nil || !cfg.WebSocket.Enabled {
		return routes
	}
	ws := cfg.WebSocket
	handlerType := or2(ws.HandlerType, "unified")
	if handlerType == "unified" {
		wsPath := "/ws"
		if ws.Unified != nil {
			wsPath = or2(ws.Unified.APIRoute.Path, "/ws/api")
		}
		routes = append(routes, Route{
			Name: "webSocketUnified", Method: "WS", Path: wsPath, RouteType: RouteWebSocket,
			Handler: "wsbase", HandlerInstance: "UnifiedWebSocketHandler()", Category: "websocket",
			Middleware: []string{}, Description: "Unified WebSocket endpoint",
		})
	} else {
		// Dedicated mode
		dedicated := ws.Dedicated
		if dedicated != nil {
			for _, key := range []string{"chat", "support", "events", "user"} {
				ar, apiOK := dedicated.APIRoutes[key]
				wr, webOK := dedicated.WebRoutes[key]
				if !apiOK && !webOK {
					continue
				}
				if !ar.Enabled && !wr.Enabled {
					continue
				}
				path := or2(ar.Path, or2(wr.Path, "/ws/"+key))
				hInst := upperFirst(key) + "WebSocketHandler()"
				routes = append(routes, Route{
					Name: key + "WebSocket", Method: "WS", Path: path, RouteType: RouteWebSocket,
					Handler: key, HandlerInstance: hInst, Category: key,
				})
			}
		}
	}
	return routes
}

// ──────────────────────────────────────────────────────────────────────
// route map builder
// ──────────────────────────────────────────────────────────────────────

func buildRouteMap(cfg *config.Config) *RouteMap {
	var all []Route
	all = append(all, extractAuthRoutes(cfg)...)
	all = append(all, extractModelRoutes(cfg)...)
	all = append(all, extractRBACRoutes(cfg)...)
	all = append(all, extractIMAPRoutes(cfg)...)
	all = append(all, extractChatRoutes(cfg)...)
	all = append(all, extractNotificationRoutes(cfg)...)
	all = append(all, extractFCMRoutes(cfg)...)
	all = append(all, extractWebSocketRoutes(cfg)...)

	filterUndefinedMiddleware(cfg, all)

	rm := &RouteMap{
		API:        map[string][]Route{},
		Web:        map[string][]Route{},
		APIGrouped: map[string]CategoryGroup{},
		WebGrouped: map[string]CategoryGroup{},
	}
	for _, r := range all {
		switch r.RouteType {
		case RouteAPI:
			rm.API[r.Category] = append(rm.API[r.Category], r)
		case RouteWeb:
			rm.Web[r.Category] = append(rm.Web[r.Category], r)
		case RouteWebSocket:
			rm.WebSocket = append(rm.WebSocket, r)
		}
	}
	// group by category
	for cat, routes := range rm.API {
		rm.APIGrouped[cat] = groupCategory(routes)
	}
	for cat, routes := range rm.Web {
		rm.WebGrouped[cat] = groupCategory(routes)
	}
	return rm
}

func (g *Generator) buildRoutesContext() *RoutesContext {
	cfg := g.Config
	rm := buildRouteMap(cfg)
	wsHandlerType := "unified"
	if cfg.WebSocket != nil {
		wsHandlerType = or2(cfg.WebSocket.HandlerType, "unified")
	}
	rctx := &RoutesContext{
		Config:                cfg,
		Project:               &cfg.Project,
		Paths:                 g.resolvePaths(),
		Routes:                rm,
		UserIDType:            g.resolveUserIDType(),
		SessionEnabled:        cfg.Session != nil && cfg.Session.Enabled,
		RBACEnabled:           cfg.RBAC != nil && cfg.RBAC.Enabled,
		ObservabilityEnabled:  cfg.Observability != nil && cfg.Observability.Enabled,
		TemplateEngineEnabled: cfg.TemplateEngine != nil && cfg.TemplateEngine.Enabled,
		WebSocketEnabled:      cfg.WebSocket != nil && cfg.WebSocket.Enabled,
		WebSocketHandlerType:  wsHandlerType,
		ChatEnabled:           cfg.Chat != nil && cfg.Chat.Enabled,
		ChatSupport:           cfg.Chat != nil && cfg.Chat.Modes.Support,
		ChatWebSocket:         cfg.Chat != nil && cfg.Chat.RealtimeEnabled,
	}

	// Payment flags — auto-wire the payment REST endpoints + webhook routes
	// when payment.controller.enabled = true. The non-webhook routes sit
	// behind the controller's middleware list (auth by default); the webhook
	// routes bypass auth (signature verification instead).
	if cfg.Payment != nil && cfg.Payment.Enabled && cfg.Payment.Controller != nil && cfg.Payment.Controller.Enabled {
		rctx.PaymentEnabled = true
		base := cfg.Payment.Controller.BasePath
		if base == "" {
			base = "/api/payments"
		}
		// Strip trailing slash so the template can do base + "/intent" cleanly.
		for len(base) > 0 && base[len(base)-1] == '/' {
			base = base[:len(base)-1]
		}
		rctx.PaymentControllerPath = base
		rctx.PaymentMiddleware = resolveMiddlewareNames(cfg, "payment routes", cfg.Payment.Controller.Middleware)
	}
	return rctx
}

// GenerateRoutes emits internal/routes/routes.go.
func (g *Generator) GenerateRoutes() error {
	ctx := g.buildRoutesContext()
	if ctx == nil {
		return nil
	}
	dir := g.Config.Project.Dir
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	return g.RenderTo("internal/routes/routes.go", prefix+"internal/routes/routes.go", ctx)
}

// injectStoreArg makes API constructors receive the sqlc Store they all
// require as their first parameter: NewPostController(rbacSvc) →
// NewPostController(dbconn, rbacSvc). Web handlers that query the database
// (auth, chat, email, fcm, rbac pages) get it the same way.
func injectStoreArg(call string) string {
	name := strings.SplitN(call, "(", 2)[0]
	switch {
	case strings.HasSuffix(name, "Controller"):
	case name == "NewSocialAuthHandler", name == "NewWebAuthHandler",
		name == "NewWebChatHandler", name == "NewFCMHandler",
		name == "NewEmailHandler", name == "NewRBACHandler":
	default:
		return call
	}
	open := strings.Index(call, "(")
	if open < 0 || strings.HasPrefix(call[open+1:], "dbconn") {
		return call
	}
	rest := call[open+1:]
	if strings.HasPrefix(rest, ")") {
		return call[:open+1] + "dbconn" + rest
	}
	return call[:open+1] + "dbconn, " + rest
}

// rbacArgOrNil is the RBAC service argument for constructors that always
// take one (email / notification controllers): the real service when RBAC is
// enabled, nil otherwise.
func rbacArgOrNil(cfg *config.Config) string {
	if cfg.RBAC != nil && cfg.RBAC.Enabled {
		return "rbacSvc"
	}
	return "nil"
}

// routeCall renders one Fiber v3 route registration. v3 dropped the v2
// `Add("GET", path, ...)` form: Add now takes a []string of methods, and the
// per-verb helpers (Get, Post, ...) are the idiomatic spelling.
// handlers is the already-joined "mw1, mw2, handler" list.
func routeCall(method, path, handlers string) string {
	verb := map[string]string{
		"GET": "Get", "POST": "Post", "PUT": "Put", "PATCH": "Patch",
		"DELETE": "Delete", "HEAD": "Head", "OPTIONS": "Options",
	}[strings.ToUpper(method)]
	if verb != "" {
		return fmt.Sprintf("g.%s(%q, %s)", verb, path, handlers)
	}
	return fmt.Sprintf("g.Add([]string{%q}, %q, %s)", strings.ToUpper(method), path, handlers)
}

// sortRoutesStaticFirst reorders routes so a literal segment is registered
// before a parameter at the same position (GET /posts/published before
// GET /posts/:slug) — otherwise ":slug" swallows "published". Only routes
// with the same method and segment count are compared; everything else keeps
// its order. It also reports exact duplicates (same method, same shape).
func sortRoutesStaticFirst(routes []Route) (out []Route, warnings []string) {
	out = append([]Route(nil), routes...)
	more := func(a, b Route) bool { // a is more specific than b → a must come first
		if !strings.EqualFold(a.Method, b.Method) {
			return false
		}
		as, bs := strings.Split(a.Path, "/"), strings.Split(b.Path, "/")
		if len(as) != len(bs) {
			return false
		}
		for i := range as {
			ap, bp := strings.HasPrefix(as[i], ":"), strings.HasPrefix(bs[i], ":")
			switch {
			case ap == bp && (ap || as[i] == bs[i]):
				continue
			case !ap && bp:
				return true
			default:
				return false
			}
		}
		return false
	}
	for changed, n := true, 0; changed && n < len(out)*len(out)+1; n++ {
		changed = false
		for i := 0; i < len(out); i++ {
			for j := i + 1; j < len(out); j++ {
				if more(out[j], out[i]) {
					r := out[j]
					copy(out[i+1:j+1], out[i:j])
					out[i] = r
					changed = true
				}
			}
		}
	}
	seen := map[string]string{}
	for _, r := range out {
		segs := strings.Split(r.Path, "/")
		for i, sg := range segs {
			if strings.HasPrefix(sg, ":") {
				segs[i] = ":"
			}
		}
		key := strings.ToUpper(r.Method) + " " + strings.Join(segs, "/")
		if prev, ok := seen[key]; ok {
			warnings = append(warnings, fmt.Sprintf("duplicate route %s %s (also registered as %s) — the second is unreachable", strings.ToUpper(r.Method), r.Path, prev))
			continue
		}
		seen[key] = r.Path
	}
	return out, warnings
}

// middlewareFuncName maps a config middleware name to the Go function the
// middleware template generates for it. `capitalize` only upper-cases the first
// letter, so api_auth would otherwise become Api_authMiddleware.
func middlewareFuncName(name string) string {
	switch strings.ToLower(name) {
	case "api_auth":
		return "ApiAuthMiddleware"
	case "web_auth":
		return "Web_authMiddleware"
	}
	return capitalizeWord(name) + "Middleware"
}

// frameworkEmitsWebAuth reports whether the framework's middleware template generates the
// session-based Web_authMiddleware. Today only Fiber does; Gin and Chi manage sessions
// differently, so the dashboard falls back to whatever middleware the model lists explicitly.
func frameworkEmitsWebAuth(cfg *config.Config) bool {
	return cfg.Project.Framework == "" || strings.EqualFold(cfg.Project.Framework, "fiber")
}

// definedMiddleware is the set of middleware names the middleware template
// really emits a function for (built-ins depend on their enabled flags).
func definedMiddleware(cfg *config.Config) map[string]bool {
	set := map[string]bool{}
	if cfg.Middleware == nil {
		return set
	}
	mw := cfg.Middleware
	authOn := cfg.Authentication != nil && cfg.Authentication.Enabled
	if authOn && mw.APIAuth.Enabled {
		set["api_auth"] = true
	}
	if authOn && mw.WebAuth.Enabled && cfg.Session != nil && cfg.Session.Enabled {
		set["web_auth"] = true
	}
	for _, d := range mw.Definitions {
		set[strings.ToLower(d.Name)] = true
	}
	return set
}

// filterUndefinedMiddleware drops references to middleware that will not be
// generated and says so: a route must never reference a missing function, but
// silently losing a protection is worse, so every drop is reported.
func filterUndefinedMiddleware(cfg *config.Config, routes []Route) {
	defined := definedMiddleware(cfg)
	warned := map[string]bool{}
	for i := range routes {
		var kept []string
		for _, m := range routes[i].Middleware {
			if r, ok := resolveMiddlewareName(m, defined); ok {
				kept = append(kept, r)
				continue
			}
			key := routes[i].Name + "|" + m
			if !warned[key] {
				warned[key] = true
				fmt.Printf("  ⚠️  route %s %s lists middleware %q but it is not defined/enabled — the route is registered WITHOUT it\n",
					routes[i].Method, routes[i].Path, m)
			}
		}
		routes[i].Middleware = kept
	}
}

// routeMiddleware renders a route's own middleware chain: "pkg.AMiddleware(), pkg.BMiddleware()".
// Globally applied middleware (cors, csrf, ...) is not part of the chain.
func routeMiddleware(mws []string, pkg string) string {
	var out []string
	for _, m := range mws {
		if globallyAppliedMW[strings.ToLower(m)] {
			continue
		}
		out = append(out, fmt.Sprintf("%s.%s()", pkg, middlewareFuncName(m)))
	}
	return strings.Join(out, ", ")
}

// routeMiddlewarePre is routeMiddleware with a trailing ", " when non-empty, for
// placing in front of the handler argument.
func routeMiddlewarePre(mws []string, pkg string) string {
	if s := routeMiddleware(mws, pkg); s != "" {
		return s + ", "
	}
	return ""
}

// handlerPackage returns the package a handler constructor lives in. The web
// pages are generated into internal/web/{auth,dashboard}, not internal/api/handlers.
func handlerPackage(call string) string {
	name := strings.SplitN(call, "(", 2)[0]
	switch name {
	case "NewWebAuthHandler":
		return "webauth"
	case "NewPostHandler", "NewWebChatHandler", "NewFCMHandler", "NewEmailHandler", "NewRBACHandler":
		return "dashboard"
	}
	return "handlers"
}

// resolveMiddlewareName maps a configured name onto a middleware that is
// really generated. The only alias: a bare "auth" means the built-in api_auth
// when no definition called "auth" exists (the YAML examples use both).
func resolveMiddlewareName(name string, defined map[string]bool) (string, bool) {
	l := strings.ToLower(name)
	if defined[l] || globallyAppliedMW[l] {
		return name, true
	}
	if l == "auth" && defined["api_auth"] {
		return "api_auth", true
	}
	return name, false
}

// resolveMiddlewareNames resolves a list for a group of routes (payments),
// reporting aliases and — loudly — anything that has to be dropped.
func resolveMiddlewareNames(cfg *config.Config, where string, names []string) []string {
	defined := definedMiddleware(cfg)
	var out []string
	for _, n := range names {
		r, ok := resolveMiddlewareName(n, defined)
		switch {
		case !ok:
			fmt.Printf("  ⚠️  %s list middleware %q, which is not defined or enabled — they are registered WITHOUT it\n", where, n)
		case !strings.EqualFold(r, n):
			fmt.Printf("  ℹ️  %s: middleware %q is not defined — using built-in %q\n", where, n, r)
			out = append(out, r)
		default:
			out = append(out, r)
		}
	}
	return out
}
