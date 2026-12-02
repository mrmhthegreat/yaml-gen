package routes

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	wsbase "sandbox/backend/internal/websocket"

	"sandbox/backend/config"
	"sandbox/backend/internal/api/handlers"
	mw "sandbox/backend/internal/api/middleware"
	webauth "sandbox/backend/internal/web/auth"
	dashboard "sandbox/backend/internal/web/dashboard"
	rbacpkg "sandbox/shared/rbac"
	repopkg "sandbox/shared/repository"
)

func SetupRoutes(
	app chi.Router,
	dbconn *repopkg.Store,
	cfg *config.Config,
	rbacSvc *rbacpkg.RBACService,
) {
	mw.RBACService = rbacSvc
	// the sqlc store for middleware (ApiAuth, RBAC checks, ...), assigned once like RBACService
	mw.Store = dbconn
	mw.SetupGlobalMiddleware(app)
	// idempotency / cache / circuit breakers: after the global middleware, before the routes
	mw.SetupObservabilityLate(app)
	setupAPIRoutes(app, dbconn, cfg, rbacSvc)
	setupWebSocketRoutes(app, dbconn, cfg)
	setupPaymentRoutes(app, cfg)
	_ = dbconn
}

func chiPathParams(routePath string) string {
	out := ""
	i := 0
	for i < len(routePath) {
		if routePath[i] == ':' {
			// Read until the next non-alphanumeric/_ char.
			j := i + 1
			for j < len(routePath) && (routePath[j] == '_' ||
				(routePath[j] >= 'a' && routePath[j] <= 'z') ||
				(routePath[j] >= 'A' && routePath[j] <= 'Z') ||
				(routePath[j] >= '0' && routePath[j] <= '9')) {
				j++
			}
			if j > i+1 {
				out += "{" + routePath[i+1:j] + "}"
				i = j
				continue
			}
		}
		out += string(routePath[i])
		i++
	}
	return out
}

func setupAPIRoutes(app chi.Router, dbconn *repopkg.Store, cfg *config.Config, rbacSvc *rbacpkg.RBACService) {
	// route paths below are absolute (/api/...), so no prefix mount here
	app.Group(func(r chi.Router) {

		// Comment (3 routes)
		{
			commentController := handlers.NewCommentController(dbconn, rbacSvc)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/comments/:id"), commentController.GetCommentByID)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/comments"), commentController.ListComments)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("DELETE", chiPathParams("/api/comments/:id"), commentController.DeleteComment)
		}

		// Post (9 routes)
		{
			postController := handlers.NewPostController(dbconn, rbacSvc)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/posts"), postController.CreatePost)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/posts/published"), postController.GetPublishedPosts)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/posts/:id"), postController.GetPostByID)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/posts"), postController.ListPosts)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("PATCH", chiPathParams("/api/posts/:id"), postController.UpdatePost)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("DELETE", chiPathParams("/api/posts/:id"), postController.DeletePost)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/posts/:slug"), postController.GetBySlug)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/users/:author_id/posts"), postController.GetPostsByAuthor)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/users/:user_id/posts"), postController.GetUserPosts)
		}

		// User (8 routes)
		{
			userController := handlers.NewUserController(dbconn, rbacSvc)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/users"), userController.CreateUser)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/users/by-email"), userController.GetByEmail)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/users/by-username"), userController.GetByUsername)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/users/authors"), userController.GetActiveAuthors)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/users/:id"), userController.GetUserByID)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/users"), userController.ListUsers)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("PATCH", chiPathParams("/api/users/:id"), userController.UpdateUser)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("DELETE", chiPathParams("/api/users/:id"), userController.DeleteUser)
		}

		// auth (9 routes)
		{
			authController := handlers.NewAuthController(dbconn)
			socialAuthHandler := handlers.NewSocialAuthHandler(dbconn)
			r.MethodFunc("POST", chiPathParams("/api/auth/register"), authController.RegisterUser)
			r.MethodFunc("POST", chiPathParams("/api/auth/login"), authController.LoginUser)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/user/verify-email"), authController.VerifyEmail)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/user/resend-verification"), authController.ResendVerification)
			r.MethodFunc("POST", chiPathParams("/api/auth/forgot-password"), authController.ForgotPassword)
			r.MethodFunc("POST", chiPathParams("/api/auth/reset-password"), authController.ResetPassword)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/user/change-password"), authController.ChangePassword)
			r.MethodFunc("POST", chiPathParams("/api/auth/google"), socialAuthHandler.GoogleLogin)
			r.MethodFunc("POST", chiPathParams("/api/auth/facebook"), socialAuthHandler.FacebookLogin)
		}

		// chat (6 routes)
		{
			chatController := handlers.NewChatController(dbconn, rbacSvc)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/v1/chat/conversations"), chatController.GetConversations)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/v1/chat/conversations/:id"), chatController.GetConversation)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/v1/chat/conversations/:id/messages"), chatController.GetUserChatHistory)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/v1/chat/conversations/:id/messages"), chatController.SendUserMessage)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/v1/chat/conversations/:id/read"), chatController.MarkConversationAsRead)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/v1/chat/conversations/:id/close"), chatController.CloseConversation)
		}

		// email (5 routes)
		{
			emailController := handlers.NewEmailController(dbconn, rbacSvc)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/emails/get-emails-list"), emailController.GetEmailsList)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/emails/get-email-detail/:id"), emailController.GetEmailDetail)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/emails/send-email"), emailController.ComposeEmail)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("PATCH", chiPathParams("/api/emails/mark-email-read/:id"), emailController.MarkEmailRead)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/emails/refresh-emails"), emailController.RefreshEmails)
		}

		// fcm (3 routes)
		{
			fcmController := handlers.NewFCMController(dbconn, rbacSvc)
			r.MethodFunc("POST", chiPathParams("/api/send-fcm"), fcmController.SendNotification)
			r.MethodFunc("POST", chiPathParams("/api/subscribe-to-topic"), fcmController.SubscribeToTopic)
			r.MethodFunc("GET", chiPathParams("/api/fcm-users"), fcmController.GetUsersWithTokens)
		}

		// notification (7 routes)
		{
			notificationController := handlers.NewNotificationController(dbconn, rbacSvc)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/v1/notifications/list"), notificationController.ListNotifications)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/v1/notifications/:id/read"), notificationController.MarkAsRead)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/v1/notifications/read-all"), notificationController.MarkAllAsRead)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("POST", chiPathParams("/api/v1/notifications/bulk-read"), notificationController.BulkMarkRead)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("GET", chiPathParams("/api/v1/notifications/unread-count"), notificationController.UnreadCount)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("DELETE", chiPathParams("/api/v1/notifications/all"), notificationController.DeleteAllNotifications)
			r.With(mw.ApiAuthMiddleware()).MethodFunc("DELETE", chiPathParams("/api/v1/notifications/:id"), notificationController.DeleteNotification)
		}

		// rbac (13 routes)
		{
			rbacController := handlers.NewRBACController(dbconn, rbacSvc)
			r.With(mw.User_authMiddleware()).MethodFunc("GET", chiPathParams("/api/rbac/roles"), rbacController.GetRoles)
			r.With(mw.User_authMiddleware()).MethodFunc("GET", chiPathParams("/api/rbac/roles/:roleId"), rbacController.GetRolePermissions)
			r.With(mw.User_authMiddleware()).MethodFunc("POST", chiPathParams("/api/rbac/roles"), rbacController.CreateRole)
			r.With(mw.User_authMiddleware()).MethodFunc("DELETE", chiPathParams("/api/rbac/roles/:roleId"), rbacController.DeleteRole)
			r.With(mw.User_authMiddleware()).MethodFunc("GET", chiPathParams("/api/rbac/permissions"), rbacController.GetPermissions)
			r.With(mw.User_authMiddleware()).MethodFunc("GET", chiPathParams("/api/rbac/users/:userId/overrides"), rbacController.GetUserPermissionOverrides)
			r.With(mw.User_authMiddleware()).MethodFunc("POST", chiPathParams("/api/rbac/users/:userId/overrides"), rbacController.CreateUserPermissionOverride)
			r.With(mw.User_authMiddleware()).MethodFunc("PUT", chiPathParams("/api/rbac/users/:userId/overrides"), rbacController.UpdateUserPermissionOverrides)
			r.With(mw.User_authMiddleware()).MethodFunc("DELETE", chiPathParams("/api/rbac/users/overrides/:overrideId"), rbacController.DeleteUserPermissionOverride)
			r.With(mw.User_authMiddleware()).MethodFunc("PUT", chiPathParams("/api/rbac/roles/:roleId/permissions/bulk"), rbacController.UpdateRolePermissions)
			r.With(mw.User_authMiddleware()).MethodFunc("GET", chiPathParams("/api/rbac/users/:userId/permissions"), rbacController.GetUserRolePermissions)
			r.With(mw.User_authMiddleware()).MethodFunc("POST", chiPathParams("/api/rbac/cache/invalidate/:userId"), rbacController.InvalidateUserCache)
			r.With(mw.User_authMiddleware()).MethodFunc("GET", chiPathParams("/api/rbac/me/permissions"), rbacController.GetMyPermissions)
		}
	})
}

// setupWebSocketRoutes — chi variant. The connection upgrade happens INSIDE
// UnifiedWebSocketHandler (net/http flow: auth from r.Context(), then
// gorilla upgrader.Upgrade) — routes only wire the handler.
func setupWebSocketRoutes(app chi.Router, dbconn *repopkg.Store, cfg *config.Config) {
	wsHandler := wsbase.NewWSHandler(dbconn)
	app.Route("/ws", func(r chi.Router) {
		r.Get("/api", func(w http.ResponseWriter, r *http.Request) {
			wsHandler.UnifiedWebSocketHandler(w, r)
		})
	})
}

// setupPaymentRoutes — Chi variant. Auto-wires the payment REST endpoints
// on the controller's base path with the user's middleware list applied.
// Webhook routes bypass auth (signature verification instead).
func setupPaymentRoutes(app chi.Router, cfg *config.Config) {
	payHandler := handlers.NewPaymentHandler(config.Store)

	app.Route("/api/payments", func(r chi.Router) {
		r.Use(mw.ApiAuthMiddleware())
		payHandler.RegisterRoutes(r)
	})
	app.Route("/api/payments/webhook", func(r chi.Router) {
		payHandler.RegisterWebhookRoutes(r)
	})
}
