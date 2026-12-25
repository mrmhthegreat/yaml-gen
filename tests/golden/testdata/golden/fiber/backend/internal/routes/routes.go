package routes

import (
	"github.com/gofiber/contrib/v3/websocket"
	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/session"
	wsbase "sandbox/backend/internal/websocket"

	"sandbox/backend/config"
	"sandbox/backend/internal/api/handlers"
	"sandbox/backend/internal/api/middleware"
	webauth "sandbox/backend/internal/web/auth"
	dashboard "sandbox/backend/internal/web/dashboard"
	rbacpkg "sandbox/shared/rbac"
	repopkg "sandbox/shared/repository"
)

func SetupRoutes(
	app *fiber.App,
	store *session.Store,
	dbconn *repopkg.Store,
	cfg *config.Config,
	rbacSvc *rbacpkg.RBACService,
) {
	middleware.RBACService = rbacSvc
	middleware.Store = dbconn
	middleware.SetupGlobalMiddleware(app)
	// idempotency / cache / circuit breakers: after the global middleware, before the routes
	middleware.SetupObservabilityLate(app)
	setupAPIRoutes(app, dbconn, cfg, rbacSvc)
	setupWebRoutes(app, dbconn, store, cfg, rbacSvc)
	setupWebSocketRoutes(app, cfg, dbconn)
	setupPaymentRoutes(app, cfg)
	_ = dbconn
}

func setupAPIRoutes(app *fiber.App, dbconn *repopkg.Store, cfg *config.Config, rbacSvc *rbacpkg.RBACService) {
	// route paths below are already absolute (/api/...), so the group has no prefix
	api := app.Group("")
	_ = api // unused when no model has a controller

	// Comment (3 routes)
	{
		commentController := handlers.NewCommentController(dbconn, rbacSvc)
		g := api.Group("")
		g.Get("/api/comments/:id", middleware.ApiAuthMiddleware(), commentController.GetCommentByID)
		g.Get("/api/comments", middleware.ApiAuthMiddleware(), commentController.ListComments)
		g.Delete("/api/comments/:id", middleware.ApiAuthMiddleware(), commentController.DeleteComment)
	}

	// Post (9 routes)
	{
		postController := handlers.NewPostController(dbconn, rbacSvc)
		g := api.Group("")
		g.Post("/api/posts", middleware.ApiAuthMiddleware(), postController.CreatePost)
		g.Get("/api/posts/published", middleware.ApiAuthMiddleware(), postController.GetPublishedPosts)
		g.Get("/api/posts/:id", middleware.ApiAuthMiddleware(), postController.GetPostByID)
		g.Get("/api/posts", middleware.ApiAuthMiddleware(), postController.ListPosts)
		g.Patch("/api/posts/:id", middleware.ApiAuthMiddleware(), postController.UpdatePost)
		g.Delete("/api/posts/:id", middleware.ApiAuthMiddleware(), postController.DeletePost)
		g.Get("/api/posts/:slug", middleware.ApiAuthMiddleware(), postController.GetBySlug)
		g.Get("/api/users/:author_id/posts", middleware.ApiAuthMiddleware(), postController.GetPostsByAuthor)
		g.Get("/api/users/:user_id/posts", middleware.ApiAuthMiddleware(), postController.GetUserPosts)
	}

	// User (8 routes)
	{
		userController := handlers.NewUserController(dbconn, rbacSvc)
		g := api.Group("")
		g.Post("/api/users", middleware.ApiAuthMiddleware(), userController.CreateUser)
		g.Get("/api/users/by-email", middleware.ApiAuthMiddleware(), userController.GetByEmail)
		g.Get("/api/users/by-username", middleware.ApiAuthMiddleware(), userController.GetByUsername)
		g.Get("/api/users/authors", middleware.ApiAuthMiddleware(), userController.GetActiveAuthors)
		g.Get("/api/users/:id", middleware.ApiAuthMiddleware(), userController.GetUserByID)
		g.Get("/api/users", middleware.ApiAuthMiddleware(), userController.ListUsers)
		g.Patch("/api/users/:id", middleware.ApiAuthMiddleware(), userController.UpdateUser)
		g.Delete("/api/users/:id", middleware.ApiAuthMiddleware(), userController.DeleteUser)
	}

	// auth (9 routes)
	{
		authController := handlers.NewAuthController(dbconn)
		socialAuthHandler := handlers.NewSocialAuthHandler(dbconn)
		g := api.Group("")
		g.Post("/api/auth/register", authController.RegisterUser)
		g.Post("/api/auth/login", authController.LoginUser)
		g.Post("/api/user/verify-email", middleware.ApiAuthMiddleware(), authController.VerifyEmail)
		g.Post("/api/user/resend-verification", middleware.ApiAuthMiddleware(), authController.ResendVerification)
		g.Post("/api/auth/forgot-password", authController.ForgotPassword)
		g.Post("/api/auth/reset-password", authController.ResetPassword)
		g.Post("/api/user/change-password", middleware.ApiAuthMiddleware(), authController.ChangePassword)
		g.Post("/api/auth/google", socialAuthHandler.GoogleLogin)
		g.Post("/api/auth/facebook", socialAuthHandler.FacebookLogin)
	}

	// chat (6 routes)
	{
		chatController := handlers.NewChatController(dbconn, rbacSvc)
		g := api.Group("")
		g.Get("/api/v1/chat/conversations", middleware.ApiAuthMiddleware(), chatController.GetConversations)
		g.Get("/api/v1/chat/conversations/:id", middleware.ApiAuthMiddleware(), chatController.GetConversation)
		g.Get("/api/v1/chat/conversations/:id/messages", middleware.ApiAuthMiddleware(), chatController.GetUserChatHistory)
		g.Post("/api/v1/chat/conversations/:id/messages", middleware.ApiAuthMiddleware(), chatController.SendUserMessage)
		g.Post("/api/v1/chat/conversations/:id/read", middleware.ApiAuthMiddleware(), chatController.MarkConversationAsRead)
		g.Post("/api/v1/chat/conversations/:id/close", middleware.ApiAuthMiddleware(), chatController.CloseConversation)
	}

	// email (5 routes)
	{
		emailController := handlers.NewEmailController(dbconn, rbacSvc)
		g := api.Group("")
		g.Get("/api/emails/get-emails-list", middleware.ApiAuthMiddleware(), emailController.GetEmailsList)
		g.Get("/api/emails/get-email-detail/:id", middleware.ApiAuthMiddleware(), emailController.GetEmailDetail)
		g.Post("/api/emails/send-email", middleware.ApiAuthMiddleware(), emailController.ComposeEmail)
		g.Patch("/api/emails/mark-email-read/:id", middleware.ApiAuthMiddleware(), emailController.MarkEmailRead)
		g.Post("/api/emails/refresh-emails", middleware.ApiAuthMiddleware(), emailController.RefreshEmails)
	}

	// fcm (3 routes)
	{
		fcmController := handlers.NewFCMController(dbconn, rbacSvc)
		g := api.Group("")
		g.Post("/api/send-fcm", fcmController.SendNotification)
		g.Post("/api/subscribe-to-topic", fcmController.SubscribeToTopic)
		g.Get("/api/fcm-users", fcmController.GetUsersWithTokens)
	}

	// notification (7 routes)
	{
		notificationController := handlers.NewNotificationController(dbconn, rbacSvc)
		g := api.Group("")
		g.Get("/api/v1/notifications/list", middleware.ApiAuthMiddleware(), notificationController.ListNotifications)
		g.Post("/api/v1/notifications/:id/read", middleware.ApiAuthMiddleware(), notificationController.MarkAsRead)
		g.Post("/api/v1/notifications/read-all", middleware.ApiAuthMiddleware(), notificationController.MarkAllAsRead)
		g.Post("/api/v1/notifications/bulk-read", middleware.ApiAuthMiddleware(), notificationController.BulkMarkRead)
		g.Get("/api/v1/notifications/unread-count", middleware.ApiAuthMiddleware(), notificationController.UnreadCount)
		g.Delete("/api/v1/notifications/all", middleware.ApiAuthMiddleware(), notificationController.DeleteAllNotifications)
		g.Delete("/api/v1/notifications/:id", middleware.ApiAuthMiddleware(), notificationController.DeleteNotification)
	}

	// rbac (13 routes)
	{
		rbacController := handlers.NewRBACController(dbconn, rbacSvc)
		g := api.Group("")
		g.Get("/api/rbac/roles", middleware.User_authMiddleware(), rbacController.GetRoles)
		g.Get("/api/rbac/roles/:roleId", middleware.User_authMiddleware(), rbacController.GetRolePermissions)
		g.Post("/api/rbac/roles", middleware.User_authMiddleware(), rbacController.CreateRole)
		g.Delete("/api/rbac/roles/:roleId", middleware.User_authMiddleware(), rbacController.DeleteRole)
		g.Get("/api/rbac/permissions", middleware.User_authMiddleware(), rbacController.GetPermissions)
		g.Get("/api/rbac/users/:userId/overrides", middleware.User_authMiddleware(), rbacController.GetUserPermissionOverrides)
		g.Post("/api/rbac/users/:userId/overrides", middleware.User_authMiddleware(), rbacController.CreateUserPermissionOverride)
		g.Put("/api/rbac/users/:userId/overrides", middleware.User_authMiddleware(), rbacController.UpdateUserPermissionOverrides)
		g.Delete("/api/rbac/users/overrides/:overrideId", middleware.User_authMiddleware(), rbacController.DeleteUserPermissionOverride)
		g.Put("/api/rbac/roles/:roleId/permissions/bulk", middleware.User_authMiddleware(), rbacController.UpdateRolePermissions)
		g.Get("/api/rbac/users/:userId/permissions", middleware.User_authMiddleware(), rbacController.GetUserRolePermissions)
		g.Post("/api/rbac/cache/invalidate/:userId", middleware.User_authMiddleware(), rbacController.InvalidateUserCache)
		g.Get("/api/rbac/me/permissions", middleware.User_authMiddleware(), rbacController.GetMyPermissions)
	}
}
func setupWebRoutes(app *fiber.App, dbconn *repopkg.Store, store *session.Store, cfg *config.Config, rbacSvc *rbacpkg.RBACService) {
	web := app.Group("/")
	middleware.SetupWebMiddleware(web, cfg, store)

	// Post web routes
	{
		postHandler := dashboard.NewPostHandler(dbconn, rbacSvc)
		postController := handlers.NewPostController(dbconn, rbacSvc)
		g := web.Group("")
		g.Get("/dashboard/posts/new-post", middleware.Web_authMiddleware(), postHandler.CreatePostPage)
		g.Get("/dashboard/posts/:id/edit", middleware.Web_authMiddleware(), postHandler.EditPostPage)
		g.Get("/dashboard/posts/:id/get", middleware.Web_authMiddleware(), postHandler.ShowPostPage)
		g.Get("/dashboard/posts", middleware.Web_authMiddleware(), postHandler.ListPostsPage)
		g.Post("/_data/dashboard/posts", middleware.Web_authMiddleware(), postController.CreatePost)
		g.Get("/_data/dashboard/posts/:id", middleware.Web_authMiddleware(), postController.GetPostByID)
		g.Get("/_data/dashboard/posts", middleware.Web_authMiddleware(), postController.ListPosts)
		g.Patch("/_data/dashboard/posts/:id", middleware.Web_authMiddleware(), postController.UpdatePost)
		g.Delete("/_data/dashboard/posts/:id", middleware.Web_authMiddleware(), postController.DeletePost)
	}

	// auth web routes
	{
		webAuthHandler := webauth.NewWebAuthHandler(dbconn)
		g := web.Group("")
		g.Get("/user/login", webAuthHandler.LoginPage)
		g.Post("/user/login", webAuthHandler.HandleLogin)
		g.Get("/user/signup", webAuthHandler.SignupPage)
		g.Post("/user/signup", webAuthHandler.HandleSignup)
		g.Get("/user/forgot-password", webAuthHandler.ForgotPasswordPage)
		g.Post("/user/forgot-password", webAuthHandler.HandleForgotPassword)
		g.Get("/user/reset-password", webAuthHandler.ResetPasswordView)
		g.Post("/user/reset-password", webAuthHandler.HandleResetPassword)
		g.Get("/user/verify", webAuthHandler.VerifyEmailPage)
		g.Post("/user/verify", webAuthHandler.HandleVerifyEmail)
		g.Get("/user/logout", webAuthHandler.HandleLogout)
	}

	// chat web routes
	{
		webChatHandler := dashboard.NewWebChatHandler(dbconn, rbacSvc)
		g := web.Group("")
		g.Get("/dashboard/chat", webChatHandler.GetChatPage)
	}

	// fcm web routes
	{
		fcmHandler := dashboard.NewFCMHandler(dbconn, rbacSvc)
		g := web.Group("")
		g.Get("/dashboard/notifications/get-notification-page", fcmHandler.GetNotificationPage)
	}

	// socailauth web routes
	{
		socialAuthHandler := handlers.NewSocialAuthHandler(dbconn)
		g := web.Group("")
		g.Get("/user/google/login", socialAuthHandler.GoogleLoginWeb)
		g.Get("/auth/google/callback", socialAuthHandler.GoogleCallbackWeb)
		g.Get("/user/facebook/login", socialAuthHandler.FacebookLoginWeb)
		g.Get("/auth/facebook/callback", socialAuthHandler.FacebookCallbackWeb)
	}
}
func setupWebSocketRoutes(app *fiber.App, cfg *config.Config, dbconn *repopkg.Store) {
	wsGroup := app.Group("/ws")
	wsGroup.Use(func(c fiber.Ctx) error {
		if websocket.IsWebSocketUpgrade(c) {
			return c.Next()
		}
		return fiber.ErrUpgradeRequired
	})
	wsc := wsbase.NewWSHandler(dbconn)
	wsGroup.Get("/ws/api", websocket.New(wsc.UnifiedWebSocketHandler))
}

// setupPaymentRoutes wires the payment REST endpoints + the webhook routes.
// The non-webhook routes (POST /intent, /confirm, /refund) sit behind the
// controller's middleware list (auth by default — the user can extend in the
// payment.controller.middleware YAML field). The webhook routes (/webhook/stripe,
// /webhook/paypal) bypass auth — they receive gateway callbacks that
// authenticate via signature verification (Stripe: HMAC-SHA256; PayPal:
// VerifyWebhookSignature API call).
func setupPaymentRoutes(app *fiber.App, cfg *config.Config) {
	payHandler := handlers.NewPaymentHandler(config.Store)

	// Non-webhook routes — behind the user's middleware list.
	// The middleware names in the YAML (e.g. "auth") map to middleware.<Name>Middleware()
	// functions generated by the middleware template.
	payGroup := app.Group("/api/payments")
	payGroup.Use(middleware.ApiAuthMiddleware())
	payHandler.RegisterRoutes(payGroup)

	// Webhook routes — NO middleware (signature verification instead).
	// Mounted on the same base path + "/webhook/<provider>".
	webhookGroup := app.Group("/api/payments/webhook")
	payHandler.RegisterWebhookRoutes(webhookGroup)
}
