package routes

import (
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	wsbase "sandbox/backend/internal/websocket"
	utilspkg "sandbox/backend/pkg/utils"

	"sandbox/backend/config"
	"sandbox/backend/internal/api/handlers"
	"sandbox/backend/internal/api/middleware"
	webauth "sandbox/backend/internal/web/auth"
	dashboard "sandbox/backend/internal/web/dashboard"
	rbacpkg "sandbox/shared/rbac"
	repopkg "sandbox/shared/repository"
)

func SetupRoutes(
	app *gin.Engine,
	dbconn *repopkg.Store,
	cfg *config.Config,
	rbacSvc *rbacpkg.RBACService,
) {
	middleware.RBACService = rbacSvc
	// the sqlc store for middleware (ApiAuth, RBAC checks, ...), assigned once like RBACService
	middleware.Store = dbconn
	middleware.SetupGlobalMiddleware(app)
	// idempotency / cache / circuit breakers: after the global middleware, before the routes
	middleware.SetupObservabilityLate(app)
	setupAPIRoutes(app, dbconn, cfg, rbacSvc)
	setupWebRoutes(app, dbconn, cfg, rbacSvc)
	setupWebSocketRoutes(app, dbconn, cfg)
	setupPaymentRoutes(app, cfg)
	_ = dbconn
}

func setupAPIRoutes(app *gin.Engine, dbconn *repopkg.Store, cfg *config.Config, rbacSvc *rbacpkg.RBACService) {
	// route paths below are absolute (/api/...), so the group has no prefix
	api := app.Group("")
	_ = api // unused when no model has a controller

	// Comment (3 routes)
	{
		commentController := handlers.NewCommentController(dbconn, rbacSvc)
		g := api.Group("")
		g.Handle("GET", "/api/comments/:id", middleware.ApiAuthMiddleware(), commentController.GetCommentByID)
		g.Handle("GET", "/api/comments", middleware.ApiAuthMiddleware(), commentController.ListComments)
		g.Handle("DELETE", "/api/comments/:id", middleware.ApiAuthMiddleware(), commentController.DeleteComment)
	}

	// Post (9 routes)
	{
		postController := handlers.NewPostController(dbconn, rbacSvc)
		g := api.Group("")
		g.Handle("POST", "/api/posts", middleware.ApiAuthMiddleware(), postController.CreatePost)
		g.Handle("GET", "/api/posts/published", middleware.ApiAuthMiddleware(), postController.GetPublishedPosts)
		g.Handle("GET", "/api/posts/:id", middleware.ApiAuthMiddleware(), postController.GetPostByID)
		g.Handle("GET", "/api/posts", middleware.ApiAuthMiddleware(), postController.ListPosts)
		g.Handle("PATCH", "/api/posts/:id", middleware.ApiAuthMiddleware(), postController.UpdatePost)
		g.Handle("DELETE", "/api/posts/:id", middleware.ApiAuthMiddleware(), postController.DeletePost)
		g.Handle("GET", "/api/posts/:slug", middleware.ApiAuthMiddleware(), postController.GetBySlug)
		g.Handle("GET", "/api/users/:author_id/posts", middleware.ApiAuthMiddleware(), postController.GetPostsByAuthor)
		g.Handle("GET", "/api/users/:user_id/posts", middleware.ApiAuthMiddleware(), postController.GetUserPosts)
	}

	// User (8 routes)
	{
		userController := handlers.NewUserController(dbconn, rbacSvc)
		g := api.Group("")
		g.Handle("POST", "/api/users", middleware.ApiAuthMiddleware(), userController.CreateUser)
		g.Handle("GET", "/api/users/by-email", middleware.ApiAuthMiddleware(), userController.GetByEmail)
		g.Handle("GET", "/api/users/by-username", middleware.ApiAuthMiddleware(), userController.GetByUsername)
		g.Handle("GET", "/api/users/authors", middleware.ApiAuthMiddleware(), userController.GetActiveAuthors)
		g.Handle("GET", "/api/users/:id", middleware.ApiAuthMiddleware(), userController.GetUserByID)
		g.Handle("GET", "/api/users", middleware.ApiAuthMiddleware(), userController.ListUsers)
		g.Handle("PATCH", "/api/users/:id", middleware.ApiAuthMiddleware(), userController.UpdateUser)
		g.Handle("DELETE", "/api/users/:id", middleware.ApiAuthMiddleware(), userController.DeleteUser)
	}

	// auth (9 routes)
	{
		authController := handlers.NewAuthController(dbconn)
		socialAuthHandler := handlers.NewSocialAuthHandler(dbconn)
		g := api.Group("")
		g.Handle("POST", "/api/auth/register", authController.RegisterUser)
		g.Handle("POST", "/api/auth/login", authController.LoginUser)
		g.Handle("POST", "/api/user/verify-email", middleware.ApiAuthMiddleware(), authController.VerifyEmail)
		g.Handle("POST", "/api/user/resend-verification", middleware.ApiAuthMiddleware(), authController.ResendVerification)
		g.Handle("POST", "/api/auth/forgot-password", authController.ForgotPassword)
		g.Handle("POST", "/api/auth/reset-password", authController.ResetPassword)
		g.Handle("POST", "/api/user/change-password", middleware.ApiAuthMiddleware(), authController.ChangePassword)
		g.Handle("POST", "/api/auth/google", socialAuthHandler.GoogleLogin)
		g.Handle("POST", "/api/auth/facebook", socialAuthHandler.FacebookLogin)
	}

	// chat (6 routes)
	{
		chatController := handlers.NewChatController(dbconn, rbacSvc)
		g := api.Group("")
		g.Handle("GET", "/api/v1/chat/conversations", middleware.ApiAuthMiddleware(), chatController.GetConversations)
		g.Handle("GET", "/api/v1/chat/conversations/:id", middleware.ApiAuthMiddleware(), chatController.GetConversation)
		g.Handle("GET", "/api/v1/chat/conversations/:id/messages", middleware.ApiAuthMiddleware(), chatController.GetUserChatHistory)
		g.Handle("POST", "/api/v1/chat/conversations/:id/messages", middleware.ApiAuthMiddleware(), chatController.SendUserMessage)
		g.Handle("POST", "/api/v1/chat/conversations/:id/read", middleware.ApiAuthMiddleware(), chatController.MarkConversationAsRead)
		g.Handle("POST", "/api/v1/chat/conversations/:id/close", middleware.ApiAuthMiddleware(), chatController.CloseConversation)
	}

	// email (5 routes)
	{
		emailController := handlers.NewEmailController(dbconn, rbacSvc)
		g := api.Group("")
		g.Handle("GET", "/api/emails/get-emails-list", middleware.ApiAuthMiddleware(), emailController.GetEmailsList)
		g.Handle("GET", "/api/emails/get-email-detail/:id", middleware.ApiAuthMiddleware(), emailController.GetEmailDetail)
		g.Handle("POST", "/api/emails/send-email", middleware.ApiAuthMiddleware(), emailController.ComposeEmail)
		g.Handle("PATCH", "/api/emails/mark-email-read/:id", middleware.ApiAuthMiddleware(), emailController.MarkEmailRead)
		g.Handle("POST", "/api/emails/refresh-emails", middleware.ApiAuthMiddleware(), emailController.RefreshEmails)
	}

	// fcm (3 routes)
	{
		fcmController := handlers.NewFCMController(dbconn, rbacSvc)
		g := api.Group("")
		g.Handle("POST", "/api/send-fcm", fcmController.SendNotification)
		g.Handle("POST", "/api/subscribe-to-topic", fcmController.SubscribeToTopic)
		g.Handle("GET", "/api/fcm-users", fcmController.GetUsersWithTokens)
	}

	// notification (7 routes)
	{
		notificationController := handlers.NewNotificationController(dbconn, rbacSvc)
		g := api.Group("")
		g.Handle("GET", "/api/v1/notifications/list", middleware.ApiAuthMiddleware(), notificationController.ListNotifications)
		g.Handle("POST", "/api/v1/notifications/:id/read", middleware.ApiAuthMiddleware(), notificationController.MarkAsRead)
		g.Handle("POST", "/api/v1/notifications/read-all", middleware.ApiAuthMiddleware(), notificationController.MarkAllAsRead)
		g.Handle("POST", "/api/v1/notifications/bulk-read", middleware.ApiAuthMiddleware(), notificationController.BulkMarkRead)
		g.Handle("GET", "/api/v1/notifications/unread-count", middleware.ApiAuthMiddleware(), notificationController.UnreadCount)
		g.Handle("DELETE", "/api/v1/notifications/all", middleware.ApiAuthMiddleware(), notificationController.DeleteAllNotifications)
		g.Handle("DELETE", "/api/v1/notifications/:id", middleware.ApiAuthMiddleware(), notificationController.DeleteNotification)
	}

	// rbac (13 routes)
	{
		rbacController := handlers.NewRBACController(dbconn, rbacSvc)
		g := api.Group("")
		g.Handle("GET", "/api/rbac/roles", middleware.User_authMiddleware(), rbacController.GetRoles)
		g.Handle("GET", "/api/rbac/roles/:roleId", middleware.User_authMiddleware(), rbacController.GetRolePermissions)
		g.Handle("POST", "/api/rbac/roles", middleware.User_authMiddleware(), rbacController.CreateRole)
		g.Handle("DELETE", "/api/rbac/roles/:roleId", middleware.User_authMiddleware(), rbacController.DeleteRole)
		g.Handle("GET", "/api/rbac/permissions", middleware.User_authMiddleware(), rbacController.GetPermissions)
		g.Handle("GET", "/api/rbac/users/:userId/overrides", middleware.User_authMiddleware(), rbacController.GetUserPermissionOverrides)
		g.Handle("POST", "/api/rbac/users/:userId/overrides", middleware.User_authMiddleware(), rbacController.CreateUserPermissionOverride)
		g.Handle("PUT", "/api/rbac/users/:userId/overrides", middleware.User_authMiddleware(), rbacController.UpdateUserPermissionOverrides)
		g.Handle("DELETE", "/api/rbac/users/overrides/:overrideId", middleware.User_authMiddleware(), rbacController.DeleteUserPermissionOverride)
		g.Handle("PUT", "/api/rbac/roles/:roleId/permissions/bulk", middleware.User_authMiddleware(), rbacController.UpdateRolePermissions)
		g.Handle("GET", "/api/rbac/users/:userId/permissions", middleware.User_authMiddleware(), rbacController.GetUserRolePermissions)
		g.Handle("POST", "/api/rbac/cache/invalidate/:userId", middleware.User_authMiddleware(), rbacController.InvalidateUserCache)
		g.Handle("GET", "/api/rbac/me/permissions", middleware.User_authMiddleware(), rbacController.GetMyPermissions)
	}
}
func setupWebRoutes(app *gin.Engine, dbconn *repopkg.Store, cfg *config.Config, rbacSvc *rbacpkg.RBACService) {
	web := app.Group("/")
	middleware.SetupWebMiddleware(web, cfg)

	// Post web routes
	{
		postHandler := dashboard.NewPostHandler(dbconn, rbacSvc)
		g := web.Group("")
		g.Handle("GET", "/dashboard/posts/new-post", postHandler.CreatePostPage)
		g.Handle("GET", "/dashboard/posts/:id/edit", postHandler.EditPostPage)
		g.Handle("GET", "/dashboard/posts/:id/get", postHandler.ShowPostPage)
		g.Handle("GET", "/dashboard/posts", postHandler.ListPostsPage)
	}

	// auth web routes
	{
		webAuthHandler := webauth.NewWebAuthHandler(dbconn)
		g := web.Group("")
		g.Handle("GET", "/user/login", webAuthHandler.LoginPage)
		g.Handle("POST", "/user/login", webAuthHandler.HandleLogin)
		g.Handle("GET", "/user/signup", webAuthHandler.SignupPage)
		g.Handle("POST", "/user/signup", webAuthHandler.HandleSignup)
		g.Handle("GET", "/user/forgot-password", webAuthHandler.ForgotPasswordPage)
		g.Handle("POST", "/user/forgot-password", webAuthHandler.HandleForgotPassword)
		g.Handle("GET", "/user/reset-password", webAuthHandler.ResetPasswordView)
		g.Handle("POST", "/user/reset-password", webAuthHandler.HandleResetPassword)
		g.Handle("GET", "/user/verify", webAuthHandler.VerifyEmailPage)
		g.Handle("POST", "/user/verify", webAuthHandler.HandleVerifyEmail)
		g.Handle("GET", "/user/logout", webAuthHandler.HandleLogout)
	}

	// chat web routes
	{
		webChatHandler := dashboard.NewWebChatHandler(dbconn, rbacSvc)
		g := web.Group("")
		g.Handle("GET", "/dashboard/chat", webChatHandler.GetChatPage)
	}

	// fcm web routes
	{
		fcmHandler := dashboard.NewFCMHandler(dbconn, rbacSvc)
		g := web.Group("")
		g.Handle("GET", "/dashboard/notifications/get-notification-page", fcmHandler.GetNotificationPage)
	}

	// socailauth web routes
	{
		socialAuthHandler := handlers.NewSocialAuthHandler(dbconn)
		g := web.Group("")
		g.Handle("GET", "/user/google/login", socialAuthHandler.GoogleLoginWeb)
		g.Handle("GET", "/auth/google/callback", socialAuthHandler.GoogleCallbackWeb)
		g.Handle("GET", "/user/facebook/login", socialAuthHandler.FacebookLoginWeb)
		g.Handle("GET", "/auth/facebook/callback", socialAuthHandler.FacebookCallbackWeb)
	}
}

// setupWebSocketRoutes — Gin variant. Gin doesn't ship a websocket helper:
// the route closure extracts user_id + role from the gin context (c.Set by
// the auth middleware) and passes them with the raw writer + request — the
// gorilla upgrade happens inside UnifiedWebSocketHandler.
func setupWebSocketRoutes(app *gin.Engine, dbconn *repopkg.Store, cfg *config.Config) {
	wsHandler := wsbase.NewWSHandler(dbconn)
	wsGroup := app.Group("/ws")
	wsGroup.GET("/api", func(c *gin.Context) {
		_ = wsHandler.UnifiedWebSocketHandler(c.Writer, c.Request,
			utilspkg.Locals[string](c, "user_id"),
			utilspkg.Locals[string](c, "role"))
	})
}

// setupPaymentRoutes — Gin variant. Auto-wires the payment REST endpoints
// (POST /intent /confirm /refund) on the controller's base path with the
// user's middleware list applied. Webhook routes bypass auth (signature
// verification instead).
func setupPaymentRoutes(app *gin.Engine, cfg *config.Config) {
	payHandler := handlers.NewPaymentHandler(config.Store)

	payGroup := app.Group("/api/payments")
	payGroup.Use(middleware.ApiAuthMiddleware())
	payHandler.RegisterRoutes(payGroup)

	webhookGroup := app.Group("/api/payments/webhook")
	payHandler.RegisterWebhookRoutes(webhookGroup)
}
