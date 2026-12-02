package rbac

import (
	"context"
)

// HasPerm checks if the current user in the context has a specific permission.
// It reads user_id AND role from fiber.Locals (injected by auth middleware) and
// calls HasPermissionWithRole to avoid an unnecessary database lookup.
func HasPerm(role string, userID string, ctx context.Context, rbacService *RBACService, permissionKey string) bool {
	if userID == "" {
		return false
	}

	if role == "" {
		role = "user"
	}

	hasPermission, err := rbacService.HasPermissionWithRole(ctx, userID, role, permissionKey)
	if err != nil {
		return false
	}
	return hasPermission
}

// GetUserPermsMap returns a map of all permissions for the current user.
// Uses role from locals to avoid a DB hit.
func GetUserPermsMap(role string, userID string, ctx context.Context, rbacService *RBACService) map[string]bool {
	if userID == "" {
		return make(map[string]bool)
	}

	if role == "" {
		role = "user"
	}

	perms, err := rbacService.GetUserPermissionsWithRole(ctx, userID, role)
	if err != nil {
		return make(map[string]bool)
	}
	return perms
}

// GetUserPermsForTemplate returns a simplified permission map for templates.
func GetUserPermsForTemplate(role string, userID string, ctx context.Context, rbacService *RBACService) map[string]bool {
	return GetUserPermsMap(role, userID, ctx, rbacService)
}

// CheckOwnership verifies if the user owns a resource.
func CheckOwnership(userID string, resourceOwnerID string) bool {
	return userID == resourceOwnerID
}

// GetDashboardBasePath returns the base path for a user's dashboard based on their role.
// A role without a configured dashboard_path falls back to "/<role>" (not "/"), as documented
// in the model config; an empty role falls back to "/".
func GetDashboardBasePath(role string) string {
	if role == "super_admin" {
		return "/super-admin"
	}
	if role == "admin" {
		return "/admin"
	}
	if role == "moderator" {
		return "/moderator"
	}
	if role == "user" {
		return "/dashboard"
	}
	if role == "" {
		return "/"
	}
	return "/" + role
}
