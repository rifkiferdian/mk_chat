package dashboard

import (
	"context"
	"net/http"
	"strings"
	"time"

	"company-chat/internal/config"
	"company-chat/internal/modules/auth"
	"company-chat/internal/platform/security"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
	cfg     config.Config
	csrf    *security.CSRF
}

func NewHandler(service *Service, cfg config.Config, csrf *security.CSRF) *Handler {
	return &Handler{service: service, cfg: cfg, csrf: csrf}
}

func (h *Handler) Index(c *gin.Context) {
	user, ok := auth.CurrentUser(c)
	if !ok {
		c.Redirect(http.StatusSeeOther, "/login")
		return
	}
	token, err := h.csrf.Issue()
	if err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	h.setCSRFCookie(c, token)
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.cfg.Database.QueryTimeout)
	defer cancel()
	vm, loadErr := h.service.Summary(ctx, user.ID)
	allowed := map[string]bool{}
	for _, p := range vm.Permissions {
		allowed[p] = true
	}
	if !allowed["users.view"] {
		vm.RecentUsers = nil
	}
	if !allowed["departments.view"] {
		vm.RecentDepartments = nil
	}
	if !allowed["audit_logs.view"] {
		vm.RecentAudits = nil
	}
	managerView := allowed["users.view"] || allowed["outlets.manage"] || allowed["roles.view"] || allowed["audit_logs.view"] || allowed["settings.manage"]
	groups := menuForPermissions(vm.Permissions)
	data := gin.H{"Title": "Dashboard", "AppName": h.cfg.App.Name, "User": user, "CSRFToken": token, "Stats": vm.Stats, "Personal": vm.Personal, "ManagerView": managerView, "Roles": vm.Roles, "MenuGroups": groups, "RecentUsers": vm.RecentUsers, "RecentDepartments": vm.RecentDepartments, "RecentAudits": vm.RecentAudits, "Active": "dashboard"}
	if loadErr != nil {
		data["Error"] = "Ringkasan dashboard belum dapat dimuat. Silakan muat ulang halaman."
	}
	c.HTML(http.StatusOK, "dashboard", data)
}
func menuForPermissions(permissions []string) []MenuGroup {
	allowed := map[string]bool{}
	for _, p := range permissions {
		allowed[p] = true
	}
	groups := make([]MenuGroup, len(PlannedMenuGroups))
	for i, g := range PlannedMenuGroups {
		groups[i] = MenuGroup{Label: g.Label, Items: append([]MenuItem(nil), g.Items...)}
		for j := range groups[i].Items {
			item := &groups[i].Items[j]
			if item.Permission != "" {
				item.Enabled = allowed[item.Permission]
			}
		}
	}
	return groups
}

func (h *Handler) setCSRFCookie(c *gin.Context, token string) {
	secure := h.cfg.App.Environment == "production" || strings.HasPrefix(strings.ToLower(h.cfg.App.BaseURL), "https://")
	http.SetCookie(c.Writer, &http.Cookie{Name: security.CSRFCookieName, Value: token, Path: "/", MaxAge: int(h.cfg.Session.TTL.Seconds()), Expires: time.Now().Add(h.cfg.Session.TTL), Secure: secure, HttpOnly: false, SameSite: http.SameSiteLaxMode})
}
