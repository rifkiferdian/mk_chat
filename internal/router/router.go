package router

import (
	"context"
	"database/sql"
	"html/template"
	"net/http"
	"path/filepath"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/middleware"
	"company-chat/internal/modules/announcements"
	"company-chat/internal/modules/audit"
	"company-chat/internal/modules/auth"
	"company-chat/internal/modules/chat"
	"company-chat/internal/modules/dashboard"
	"company-chat/internal/modules/departments"
	"company-chat/internal/modules/invitations"
	"company-chat/internal/modules/profile"
	"company-chat/internal/modules/push"
	"company-chat/internal/modules/rbac"
	"company-chat/internal/modules/settings"
	"company-chat/internal/modules/users"
	"company-chat/internal/platform/httpx"
	"company-chat/internal/platform/paths"
	"company-chat/internal/platform/security"
	platformstorage "company-chat/internal/platform/storage"
	"github.com/gin-gonic/gin"
)

type response struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	Meta    any    `json:"meta"`
}

func New(cfg config.Config, db *sql.DB) (*gin.Engine, error) {
	return NewWithContext(context.Background(), cfg, db)
}

func NewWithContext(ctx context.Context, cfg config.Config, db *sql.DB) (*gin.Engine, error) {
	if cfg.App.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery(), requestLogger())
	r.Use(middleware.APICORS(cfg.CORSOrigins))
	root, err := paths.ProjectRoot()
	if err != nil {
		return nil, err
	}
	t, err := template.ParseGlob(filepath.Join(root, "web", "templates", "*.html"))
	if err != nil {
		return nil, err
	}
	r.SetHTMLTemplate(t)
	r.StaticFS("/static", http.Dir(filepath.Join(root, "web", "static")))
	authRepo := auth.NewRepository(db)
	authService := auth.NewService(authRepo, cfg.Session.TTL)
	csrfManager := security.NewCSRF(cfg.Session.Secret)
	authHandler := auth.NewHandler(authService, cfg, csrfManager, security.NewLoginLimiter(cfg.Auth.LoginAttempts, cfg.Auth.LoginWindow), security.NewLoginLimiter(cfg.Auth.LoginIPAttempts, cfg.Auth.LoginWindow))
	rbacService := rbac.NewService(rbac.NewRepository(db))
	requireAuth := middleware.RequireAuth(authService, cfg.Database.QueryTimeout)
	requireWebAuth := middleware.RequireWebAuth(authService, cfg.Database.QueryTimeout, rbacService)
	auth.RegisterWebRoutes(r, authHandler, requireWebAuth)
	auth.RegisterAPIRoutes(r.Group("/api/v1"), authHandler, requireAuth)
	dashboardHandler := dashboard.NewHandler(dashboard.NewService(dashboard.NewRepository(db)), cfg, csrfManager)
	dashboard.RegisterRoutes(r, dashboardHandler, requireWebAuth)
	r.GET("/api/v1/dashboard", requireAuth, dashboard.Mobile(db, cfg.Database.QueryTimeout, rbacService))

	permission := func(name string) gin.HandlerFunc {
		return middleware.RequirePermission(rbacService, cfg.Database.QueryTimeout, name)
	}
	r.GET("/api/v1/navigation", requireAuth, func(c *gin.Context) {
		user, _ := auth.CurrentUser(c)
		requestContext, cancel := context.WithTimeout(c.Request.Context(), cfg.Database.QueryTimeout)
		defer cancel()
		allowed, err := rbacService.HasPermission(requestContext, user.ID, "outlets.manage")
		if err != nil {
			httpx.Error(c, 500, "Gagal memuat navigasi")
			return
		}
		httpx.Success(c, 200, "OK", gin.H{"outlets_manage": allowed}, nil)
	})
	csrfGuard := middleware.RequireCSRF(csrfManager)
	auditHandler := audit.New(db, cfg.App.Name)
	r.GET("/admin/audit", requireWebAuth, permission("audit_logs.view"), auditHandler.Page)
	r.GET("/api/v1/audit", requireAuth, permission("audit_logs.view"), auditHandler.List)
	settingsHandler := settings.New(db, cfg.App.Name)
	r.GET("/api/v1/settings/public", requireAuth, settingsHandler.Get)
	r.GET("/admin/settings", requireWebAuth, permission("settings.manage"), settingsHandler.Page)
	r.GET("/api/v1/settings", requireAuth, permission("settings.manage"), settingsHandler.Get)
	r.PUT("/api/v1/settings", requireAuth, permission("settings.manage"), csrfGuard, settingsHandler.Save)
	departmentHandler := departments.NewHandler(departments.NewService(departments.NewRepository(db)), cfg)
	departments.RegisterWeb(r, departmentHandler, requireWebAuth, permission("departments.view"))
	departments.RegisterAPI(r.Group("/api/v1"), departmentHandler, requireAuth, csrfGuard, permission("departments.view"), permission("departments.manage"))
	userHandler := users.NewHandler(users.NewService(users.NewRepository(db)), cfg, rbacService)
	invitationHandler := invitations.New(db, cfg, csrfManager)
	r.GET("/activate", invitationHandler.Page)
	r.POST("/activate", invitationHandler.Activate)
	r.POST("/api/v1/users/:id/invitation", requireAuth, csrfGuard, permission("users.create"), invitationHandler.Create)
	userGuards := users.Guards{Auth: requireAuth, CSRF: csrfGuard, View: permission("users.view"), Create: permission("users.create"), Update: permission("users.update"), Deactivate: permission("users.deactivate")}
	users.RegisterAPI(r.Group("/api/v1"), userHandler, userGuards)
	userGuards.Auth = requireWebAuth
	users.RegisterWeb(r, userHandler, userGuards)
	rbacHandler := rbac.NewHandler(rbacService, cfg)
	rbac.RegisterWeb(r, rbacHandler, requireWebAuth, permission("roles.view"))
	rbac.RegisterAPI(r.Group("/api/v1"), rbacHandler, requireAuth, csrfGuard, permission("roles.view"), permission("roles.manage"))
	privateStorage, storageErr := platformstorage.NewLocal(cfg.Storage.Path)
	if storageErr != nil {
		return nil, storageErr
	}
	profileHandler := profile.NewHandler(profile.NewService(profile.NewRepository(db)), privateStorage, cfg)
	profile.RegisterWeb(r, profileHandler, requireWebAuth)
	profile.RegisterAPI(r.Group("/api/v1"), profileHandler, requireAuth, csrfGuard)
	announcementHandler := announcements.NewHandler(announcements.NewRepository(db), rbacService, cfg)
	mobileAnnouncements := r.Group("/api/v1/mobile/announcements", requireAuth, permission("announcements.view"))
	mobileAnnouncements.GET("", announcementHandler.MobileList)
	mobileAnnouncements.GET("/meta", announcementHandler.MobileMeta)
	mobileAnnouncements.GET("/:id", announcementHandler.MobileGet)
	r.GET("/announcements", requireWebAuth, permission("announcements.view"), announcementHandler.Page)
	r.GET("/admin/outlets", requireWebAuth, permission("outlets.manage"), announcementHandler.OutletsPage)
	r.GET("/admin/outlets/:id/members", requireWebAuth, permission("outlets.manage"), announcementHandler.OutletMembersPage)
	announcementAPI := r.Group("/api/v1/announcements", requireAuth, permission("announcements.view"))
	announcementAPI.GET("/meta", announcementHandler.Meta)
	announcementAPI.GET("", announcementHandler.List)
	announcementAPI.GET("/:id", announcementHandler.Get)
	announcementAPI.POST("", csrfGuard, announcementHandler.Save)
	announcementAPI.PATCH("/:id", csrfGuard, announcementHandler.Save)
	outletAPI := r.Group("/api/v1/outlets", requireAuth, permission("outlets.manage"))
	outletAPI.GET("", announcementHandler.Outlets)
	outletAPI.GET("/people", announcementHandler.People)
	outletAPI.POST("", csrfGuard, announcementHandler.SaveOutlet)
	outletAPI.PATCH("/:id", csrfGuard, announcementHandler.SaveOutlet)
	outletAPI.DELETE("/:id", csrfGuard, announcementHandler.DeleteOutlet)
	outletAPI.GET("/:id/members", announcementHandler.Members)
	outletAPI.PUT("/:id/members", csrfGuard, announcementHandler.Assign)
	outletAPI.DELETE("/:id/members/:userID", csrfGuard, announcementHandler.Remove)
	chatHub := chat.NewHub()
	chatCipher, cipherErr := chat.NewMessageCipher(cfg.ChatEncryptionKey)
	if cipherErr != nil {
		return nil, cipherErr
	}
	if cfg.Push.Enabled {
		sender, err := push.NewFirebase(ctx, cfg.Push)
		if err != nil {
			return nil, err
		}
		notifications := push.New(db, sender)
		r.PUT("/api/v1/push/devices", requireAuth, csrfGuard, notifications.Register)
		chatHub.SetMessageHook(notifications.Enqueue)
		go notifications.Run(ctx)
	}
	if ctx.Done() != nil {
		go func() { <-ctx.Done(); chatHub.Close() }()
	}
	chatHandler := chat.NewHandler(chat.NewEncryptedRepository(db, chatCipher), chatHub, authService, cfg)
	chatHandler.SetAttachmentStorage(privateStorage)
	r.GET("/chat", requireWebAuth, chatHandler.Page)
	r.GET("/bookmarks", requireWebAuth, chatHandler.BookmarksPage)
	chatAPI := r.Group("/api/v1/chat", requireAuth)
	chatAPI.GET("/people", chatHandler.People)
	chatAPI.GET("/people/:id/avatar", chatHandler.PersonAvatar)
	chatAPI.GET("/presence", chatHandler.Presence)
	chatAPI.GET("/bookmarks", chatHandler.Bookmarks)
	chatAPI.GET("/notifications", chatHandler.Notifications)
	chatAPI.GET("/unread", chatHandler.Unread)
	chatAPI.POST("/conversations/:id/read", csrfGuard, chatHandler.MarkRead)
	chatAPI.GET("/conversations/:id/receipts", chatHandler.ReadReceipt)
	chatAPI.GET("/conversations", chatHandler.List)
	chatAPI.POST("/direct", csrfGuard, chatHandler.Direct)
	chatAPI.POST("/groups", csrfGuard, permission("groups.create"), chatHandler.CreateGroup)
	chatAPI.GET("/groups/:id", chatHandler.Group)
	chatAPI.GET("/groups/:id/shared", chatHandler.GroupShared)
	chatAPI.PATCH("/groups/:id", csrfGuard, permission("groups.manage_own"), chatHandler.ChangeGroup)
	chatAPI.POST("/groups/:id/members/batch", csrfGuard, permission("groups.manage_own"), chatHandler.AddGroupMembers)
	manageGroup := permission("groups.manage_own")
	chatAPI.POST("/groups/:id/:action", csrfGuard, func(c *gin.Context) {
		if c.Param("action") == "leave" {
			c.Next()
			return
		}
		manageGroup(c)
	}, chatHandler.ChangeGroup)
	chatAPI.GET("/conversations/:id/messages", chatHandler.History)
	chatAPI.POST("/conversations/:id/messages", csrfGuard, chatHandler.SendHTTP)
	chatAPI.GET("/conversations/:id/shared", chatHandler.GroupShared)
	chatAPI.POST("/attachments", csrfGuard, chatHandler.UploadAttachment)
	chatAPI.GET("/attachments/:id", chatHandler.DownloadAttachment)
	chatAPI.PATCH("/conversations/:id/messages/:messageID", csrfGuard, chatHandler.Edit)
	chatAPI.GET("/conversations/:id/saved", chatHandler.Saved)
	chatAPI.PUT("/conversations/:id/messages/:messageID/flags/:kind", csrfGuard, chatHandler.Flag)
	chatAPI.POST("/conversations/:id/messages/:messageID/forward", csrfGuard, chatHandler.Forward)
	chatAPI.GET("/ws", chatHandler.Socket)
	r.GET("/health", func(c *gin.Context) {
		ctx, cancel := contextWithTimeout(c, cfg.Database.QueryTimeout)
		defer cancel()
		if err := db.PingContext(ctx); err != nil {
			c.JSON(http.StatusServiceUnavailable, response{false, "Service unavailable", gin.H{"status": "degraded"}, gin.H{}})
			return
		}
		c.JSON(http.StatusOK, response{true, "OK", gin.H{"status": "healthy", "time": time.Now().UTC()}, gin.H{}})
	})
	return r, nil
}

func contextWithTimeout(c *gin.Context, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(c.Request.Context(), d)
}
