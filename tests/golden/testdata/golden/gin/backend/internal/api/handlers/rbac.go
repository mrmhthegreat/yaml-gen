package handlers

import (
	"context"
	"github.com/gin-gonic/gin"
	"net/http"
	"regexp"
	"strings"
	"time"

	utilspkg "sandbox/backend/pkg/utils"

	errorspkg "sandbox/backend/pkg/errors"
	"sandbox/shared/db"
	rbacpkg "sandbox/shared/rbac"
	repopkg "sandbox/shared/repository"
	resppkg "sandbox/shared/response"
)

// rbacUserID parses a user_id path param using the project's auth type (string for UUID PKs,
// int64 for numeric PKs). Writes 400 itself and returns ok=false on failure.
func rbacUserID(c *gin.Context, name string) (string, bool) {
	v := utilspkg.Param[string](c, name, "")
	if v == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid " + name})
		return v, false
	}
	return v, true
}

// rbacIntID parses an internal RBAC path param (roleId, overrideId) as int64. These are
// always BIGINT auto-increment on RBAC's own tables — never the user_id type.
func rbacIntID(c *gin.Context, name string) (int64, bool) {
	v := utilspkg.Param[int64](c, name, 0)
	if v <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid " + name})
		return v, false
	}
	return v, true
}

var rbacRoleNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,49}$`)

// RBACCreateRoleRequest is the body of CreateRole.
type RBACCreateRoleRequest struct {
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
}

// RBACOverrideRequest is the body of CreateUserPermissionOverride.
type RBACOverrideRequest struct {
	PermissionKey string     `json:"permission_key"`
	Allow         bool       `json:"allow"`
	Reason        string     `json:"reason"`
	ExpiresAt     *time.Time `json:"expires_at"`
}

// RBACBulkOverridesRequest is the body of UpdateUserPermissionOverrides.
type RBACBulkOverridesRequest struct {
	Overrides []struct {
		PermissionKey string `json:"permission_key"`
		Allow         bool   `json:"allow"`
	} `json:"overrides"`
}

// RBACRolePermissionsRequest is the body of UpdateRolePermissions.
type RBACRolePermissionsRequest struct {
	Permissions map[string]bool `json:"permissions"`
}

// RBACController handles RBAC management API endpoints.
// Uses the sqlc Store (not a GORM repository) for all DB operations.
type RBACController struct {
	Store       *repopkg.Store
	rbacService *rbacpkg.RBACService
}

// NewRBACController creates a new RBAC API controller.
func NewRBACController(store *repopkg.Store, rbacService *rbacpkg.RBACService) *RBACController {
	return &RBACController{
		Store:       store,
		rbacService: rbacService,
	}
}

// fetchUserRole reads the user's role from the DB (via RbacGetUserRole) and falls back to the
// configured default when the column is empty.
func (h *RBACController) fetchUserRole(ctx context.Context, uid string) (string, error) {
	role, err := h.Store.RbacGetUserRole(ctx, uid)
	if err != nil {
		return "", err
	}
	if role == "" {
		role = "user"
	}
	return role, nil
}

// CreateUserPermissionOverride creates (or replaces) a permission override for a user.
// @Summary Create user permission override
// @Tags RBAC Management
// @Accept json
// @Produce json
// @Param userId path string true "User ID"
// @Param input body RBACOverrideRequest true "Override details"
// @Success 201 {object} map[string]interface{}
// @Router /api/rbac/users/{userId}/overrides [post]
func (h *RBACController) CreateUserPermissionOverride(c *gin.Context) {
	uid, ok := rbacUserID(c, "userId")
	if !ok {
		return
	}
	ctx := c.Request.Context()

	var req RBACOverrideRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_request_body")
		return
	}

	userRole, err := h.fetchUserRole(ctx, uid)
	if err != nil {
		errorspkg.SendError(c, http.StatusNotFound, "user_not_found")
		return
	}

	if req.Allow && !h.rbacService.IsPermissionAllowedForRole(userRole, req.PermissionKey) {
		errorspkg.SendError(c, http.StatusForbidden, "permission_not_allowed_for_role")
		return
	}

	perm, err := h.Store.RbacGetPermissionByKey(ctx, req.PermissionKey)
	if err != nil {
		errorspkg.SendError(c, http.StatusNotFound, "permission_not_found")
		return
	}

	// Upsert: ON CONFLICT (user_id, permission_id) replaces the existing row.
	override, err := h.Store.RbacCreateUserOverride(ctx, db.RbacCreateUserOverrideParams{
		UserID:       uid,
		PermissionID: perm.ID,
		Allow:        req.Allow,
		Reason:       req.Reason,
		ExpiresAt:    req.ExpiresAt,
	})
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}

	h.rbacService.InvalidateUserCache(ctx, uid)

	c.JSON(http.StatusCreated, gin.H{
		"message":  "Override created successfully",
		"override": override,
	})
	return
}

// GetRoles returns all roles.
// @Summary Get all roles
// @Tags RBAC Management
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api/rbac/roles [get]
func (h *RBACController) GetRoles(c *gin.Context) {
	ctx := c.Request.Context()
	roles, err := h.Store.RbacListRoles(ctx)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"roles": roles})
	return
}

// GetPermissions returns all permissions grouped by category.
// @Summary Get all permissions
// @Tags RBAC Management
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api/rbac/permissions [get]
func (h *RBACController) GetPermissions(c *gin.Context) {
	ctx := c.Request.Context()
	permissions, err := h.Store.RbacListPermissions(ctx)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}

	grouped := make(map[string][]db.Permission)
	for _, perm := range permissions {
		grouped[perm.Category] = append(grouped[perm.Category], perm)
	}

	roleAllowed := make(map[string][]string)
	for roleName := range h.rbacService.Config.RoleDefaults {
		roleAllowed[roleName] = h.rbacService.GetRoleAllowedPermissions(roleName)
	}

	c.JSON(http.StatusOK, gin.H{
		"permissions":  permissions,
		"grouped":      grouped,
		"role_allowed": roleAllowed,
	})
	return
}

// GetRolePermissions returns all permissions for a specific role.
// @Summary Get role permissions
// @Tags RBAC Management
// @Produce json
// @Param roleId path int true "Role ID"
// @Success 200 {object} map[string]interface{}
// @Router /api/rbac/roles/{roleId} [get]
func (h *RBACController) GetRolePermissions(c *gin.Context) {
	roleID, ok := rbacIntID(c, "roleId")
	if !ok {
		return
	}
	ctx := c.Request.Context()

	role, err := h.Store.RbacGetRole(ctx, roleID)
	if err != nil {
		errorspkg.SendError(c, http.StatusNotFound, "role_not_found")
		return
	}

	rolePerms, err := h.Store.RbacListRolePermissions(ctx, roleID)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}

	permMap := make(map[string]bool)
	for _, rp := range rolePerms {
		permMap[rp.Key] = rp.Allow
	}

	c.JSON(http.StatusOK, gin.H{
		"role":        role,
		"permissions": permMap,
	})
	return
}

// UpdateRolePermissions updates permissions for a role.
// @Summary Update role permissions
// @Tags RBAC Management
// @Accept json
// @Produce json
// @Param roleId path int true "Role ID"
// @Param input body RBACRolePermissionsRequest true "Permissions map"
// @Success 200 {object} map[string]string
// @Router /api/rbac/roles/{roleId}/permissions/bulk [put]
func (h *RBACController) UpdateRolePermissions(c *gin.Context) {
	roleID, ok := rbacIntID(c, "roleId")
	if !ok {
		return
	}
	ctx := c.Request.Context()

	role, err := h.Store.RbacGetRole(ctx, roleID)
	if err != nil {
		errorspkg.SendError(c, http.StatusNotFound, "role_not_found")
		return
	}

	var req RBACRolePermissionsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_request_body")
		return
	}

	// Validate: every allow=true permission must be allowed for this role.
	for permKey, allow := range req.Permissions {
		if allow && !h.rbacService.IsPermissionAllowedForRole(role.Name, permKey) {
			errorspkg.SendError(c, http.StatusForbidden, "invalid_permission_for_role")
			return
		}
	}

	// Fetch all the permission IDs for the requested keys.
	permKeys := make([]string, 0, len(req.Permissions))
	for permKey := range req.Permissions {
		permKeys = append(permKeys, permKey)
	}
	permissions, err := h.Store.RbacGetPermissionsByKeys(ctx, permKeys)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}

	permKeyToID := make(map[string]int64, len(permissions))
	for _, perm := range permissions {
		permKeyToID[perm.Key] = perm.ID
	}

	// Transaction: delete all existing role_permissions, then insert the new set.
	// RbacSetRolePermission is an upsert so it handles both create and update.
	err = h.Store.InTx(ctx, func(q *db.Queries) error {
		if err := q.RbacDeleteRolePermissions(ctx, roleID); err != nil {
			return err
		}
		for permKey, allow := range req.Permissions {
			permID, exists := permKeyToID[permKey]
			if !exists {
				continue // unknown permission key — skip silently (same as old behavior)
			}
			if err := q.RbacSetRolePermission(ctx, db.RbacSetRolePermissionParams{
				RoleID:       roleID,
				PermissionID: permID,
				Allow:        allow,
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}

	h.rbacService.InvalidateRoleCache(ctx, role.Name)
	c.JSON(http.StatusOK, gin.H{"message": "Permissions updated successfully"})
	return
}

// CreateRole creates a new role.
// @Summary Create a new role
// @Tags RBAC Management
// @Accept json
// @Produce json
// @Param input body RBACCreateRoleRequest true "Role details"
// @Success 201 {object} map[string]interface{}
// @Router /api/rbac/roles [post]
func (h *RBACController) CreateRole(c *gin.Context) {
	ctx := c.Request.Context()

	var req RBACCreateRoleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_request_body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if !rbacRoleNamePattern.MatchString(req.Name) {
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_role_name")
		return
	}

	exists, err := h.Store.RbacCountRolesByName(ctx, req.Name)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}
	if exists > 0 {
		errorspkg.SendError(c, http.StatusConflict, "role_already_exists")
		return
	}

	role, err := h.Store.RbacCreateRole(ctx, db.RbacCreateRoleParams{
		Name:        req.Name,
		DisplayName: req.DisplayName,
		IsSystem:    false,
	})
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Role created successfully",
		"role":    role,
	})
	return
}

// DeleteRole deletes a role (only non-system roles that no user holds).
// @Summary Delete a role
// @Tags RBAC Management
// @Produce json
// @Param roleId path int true "Role ID"
// @Success 200 {object} map[string]string
// @Router /api/rbac/roles/{roleId} [delete]
func (h *RBACController) DeleteRole(c *gin.Context) {
	roleID, ok := rbacIntID(c, "roleId")
	if !ok {
		return
	}
	ctx := c.Request.Context()

	role, err := h.Store.RbacGetRole(ctx, roleID)
	if err != nil {
		errorspkg.SendError(c, http.StatusNotFound, "role_not_found")
		return
	}

	if role.IsSystem {
		errorspkg.SendError(c, http.StatusForbidden, "cannot_delete_system_roles")
		return
	}

	// Check if any user still has this role.
	inUse, err := h.Store.RbacCountUsersByRole(ctx, role.Name)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}
	if inUse > 0 {
		c.JSON(http.StatusConflict, gin.H{
			"error": "role_still_assigned",
			"users": inUse,
		})
		return
	}

	// Transaction: delete role_permissions, then the role itself.
	err = h.Store.InTx(ctx, func(q *db.Queries) error {
		if err := q.RbacDeleteRolePermissions(ctx, roleID); err != nil {
			return err
		}
		_, err := q.RbacDeleteRole(ctx, roleID)
		return err
	})
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}

	h.rbacService.InvalidateRoleCache(ctx, role.Name)
	c.JSON(http.StatusOK, gin.H{"message": "Role deleted successfully"})
	return
}

// GetUserPermissionOverrides returns all permission overrides for a user.
// @Summary Get user permission overrides
// @Tags RBAC Management
// @Produce json
// @Param userId path string true "User ID"
// @Success 200 {object} map[string]interface{}
// @Router /api/rbac/users/{userId}/overrides [get]
func (h *RBACController) GetUserPermissionOverrides(c *gin.Context) {
	uid, ok := rbacUserID(c, "userId")
	if !ok {
		return
	}
	ctx := c.Request.Context()

	overrides, err := h.Store.RbacListUserOverrides(ctx, uid)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}

	c.JSON(http.StatusOK, gin.H{"overrides": overrides})
	return
}

// GetMyPermissions returns all permissions for the current user.
// @Summary Get my permissions
// @Tags RBAC Management
// @Produce json
// @Success 200 {object} map[string]interface{}
// @Router /api/rbac/me/permissions [get]
func (h *RBACController) GetMyPermissions(c *gin.Context) {
	userID := utilspkg.Locals[string](c, "user_id")
	if userID == "" {
		errorspkg.SendError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	role := utilspkg.Locals[string](c, "role")

	perms, err := h.rbacService.GetUserPermissionsWithRole(c.Request.Context(), userID, role)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}

	c.JSON(http.StatusOK, gin.H{"permissions": perms})
	return
}

// GetUserRolePermissions returns the effective permissions for a user.
// @Summary Get effective user permissions
// @Tags RBAC Management
// @Produce json
// @Param userId path string true "User ID"
// @Success 200 {object} map[string]interface{}
// @Router /api/rbac/users/{userId}/permissions [get]
func (h *RBACController) GetUserRolePermissions(c *gin.Context) {
	uid, ok := rbacUserID(c, "userId")
	if !ok {
		return
	}
	perms, err := h.rbacService.GetUserPermissions(c.Request.Context(), uid)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{"permissions": perms})
	return
}

// UpdateUserPermissionOverrides replaces all permission overrides of a user.
// @Summary Bulk update user overrides
// @Tags RBAC Management
// @Accept json
// @Produce json
// @Param userId path string true "User ID"
// @Param input body RBACBulkOverridesRequest true "List of overrides"
// @Success 200 {object} map[string]interface{}
// @Router /api/rbac/users/{userId}/overrides [put]
func (h *RBACController) UpdateUserPermissionOverrides(c *gin.Context) {
	uid, ok := rbacUserID(c, "userId")
	if !ok {
		return
	}
	ctx := c.Request.Context()

	var req RBACBulkOverridesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		errorspkg.SendError(c, http.StatusBadRequest, "invalid_request_body")
		return
	}

	userRole, err := h.fetchUserRole(ctx, uid)
	if err != nil {
		errorspkg.SendError(c, http.StatusNotFound, "user_not_found")
		return
	}

	// Validate every allow=true override against the user's role.
	for _, override := range req.Overrides {
		if override.Allow && !h.rbacService.IsPermissionAllowedForRole(userRole, override.PermissionKey) {
			errorspkg.SendError(c, http.StatusForbidden, "invalid_permission_override")
			return
		}
	}

	// Fetch all permission IDs for the requested keys.
	permKeys := make([]string, 0, len(req.Overrides))
	for _, override := range req.Overrides {
		permKeys = append(permKeys, override.PermissionKey)
	}
	permissions, err := h.Store.RbacGetPermissionsByKeys(ctx, permKeys)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}

	permKeyToID := make(map[string]int64, len(permissions))
	for _, perm := range permissions {
		permKeyToID[perm.Key] = perm.ID
	}

	// Transaction: delete all existing overrides, then insert the new set (dedup by permission_id).
	err = h.Store.InTx(ctx, func(q *db.Queries) error {
		if err := q.RbacDeleteAllUserOverrides(ctx, uid); err != nil {
			return err
		}
		seen := make(map[int64]bool)
		for _, override := range req.Overrides {
			permID, exists := permKeyToID[override.PermissionKey]
			if !exists || seen[permID] {
				continue
			}
			seen[permID] = true
			if err := q.RbacSetUserOverride(ctx, db.RbacSetUserOverrideParams{
				UserID:       uid,
				PermissionID: permID,
				Allow:        override.Allow,
				Reason:       "Bulk update from admin panel",
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}

	h.rbacService.InvalidateUserCache(ctx, uid)
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "User overrides updated successfully",
	})
	return
}

// DeleteUserPermissionOverride deletes a specific permission override by its ID.
// @Summary Delete a user override
// @Tags RBAC Management
// @Produce json
// @Param overrideId path int true "Override ID"
// @Success 200 {object} map[string]string
// @Router /api/rbac/users/overrides/{overrideId} [delete]
func (h *RBACController) DeleteUserPermissionOverride(c *gin.Context) {
	overrideID, ok := rbacIntID(c, "overrideId")
	if !ok {
		return
	}
	ctx := c.Request.Context()

	override, err := h.Store.RbacGetOverrideByID(ctx, overrideID)
	if err != nil {
		errorspkg.SendError(c, http.StatusNotFound, "override_not_found")
		return
	}

	_, err = h.Store.RbacDeleteOverrideByID(ctx, overrideID)
	if err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}

	h.rbacService.InvalidateUserCache(ctx, override.UserID)
	c.JSON(http.StatusOK, gin.H{"message": "Override deleted successfully"})
	return
}

// InvalidateUserCache invalidates cache for a specific user.
// @Summary Invalidate user RBAC cache
// @Tags RBAC Management
// @Produce json
// @Param userId path string true "User ID"
// @Success 200 {object} map[string]interface{}
// @Router /api/rbac/cache/invalidate/{userId} [post]
func (h *RBACController) InvalidateUserCache(c *gin.Context) {
	uid, ok := rbacUserID(c, "userId")
	if !ok {
		return
	}
	if err := h.rbacService.InvalidateUserCache(c.Request.Context(), uid); err != nil {
		errorspkg.SendError(c, http.StatusInternalServerError, "server_error")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "User cache invalidated",
	})
	return
}
