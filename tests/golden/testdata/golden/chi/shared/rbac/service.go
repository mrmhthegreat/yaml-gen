package rbac

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"gopkg.in/yaml.v3"

	"sandbox/shared/db"
)

// PermissionConfig represents the YAML configuration structure (permissions.yaml).
type PermissionConfig struct {
	Permissions []struct {
		Key         string `yaml:"key"`
		DisplayName string `yaml:"display_name"`
		Description string `yaml:"description"`
		Category    string `yaml:"category"`
	} `yaml:"permissions"`
	RoleDefaults map[string][]string `yaml:"role_defaults"`
	FeatureFlags map[string]bool     `yaml:"feature_flags"`
}

// Cache key layout (every key of one user shares a prefix, every key of one role shares a segment):
//
//	<prefix>u:<userID>:r:<role>:p:<permission>     one permission decision
//	<prefix>u:<userID>:r:<role>:all                the full permission map
//
// So InvalidateUserCache  = delete  <prefix>u:<userID>:*
// and InvalidateRoleCache = delete  <prefix>u:*:r:<role>:*   (the role is part of the key, which also
// means a user whose role CHANGES can never be served the old role's cached answers).

// globMatch reports whether s matches pattern, where '*' matches any run of characters
// (including none) and everything else is literal.
func globMatch(pattern, s string) bool {
	p, i, star, mark := 0, 0, -1, 0
	for i < len(s) {
		switch {
		case p < len(pattern) && pattern[p] == '*':
			star, mark = p, i
			p++
		case p < len(pattern) && pattern[p] == s[i]:
			p++
			i++
		case star >= 0:
			p = star + 1
			mark++
			i = mark
		default:
			return false
		}
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}

// cacheEntry holds an in-memory cached item with expiration
type cacheEntry struct {
	value     string
	expiresAt time.Time
}

// LocalCache is a TTL-based in-memory cache used when Redis is disabled.
type LocalCache struct {
	mu      sync.RWMutex
	entries map[string]cacheEntry
	ttl     time.Duration
}

// NewLocalCache creates a new local cache with the given TTL.
func NewLocalCache(ttl time.Duration) *LocalCache {
	return &LocalCache{
		entries: make(map[string]cacheEntry),
		ttl:     ttl,
	}
}

// Get retrieves a value if it exists and has not expired.
func (lc *LocalCache) Get(key string) (string, bool) {
	lc.mu.RLock()
	defer lc.mu.RUnlock()
	entry, ok := lc.entries[key]
	if !ok || time.Now().After(entry.expiresAt) {
		return "", false
	}
	return entry.value, true
}

// Set stores a value with the configured TTL.
func (lc *LocalCache) Set(key string, value string) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	lc.entries[key] = cacheEntry{
		value:     value,
		expiresAt: time.Now().Add(lc.ttl),
	}
}

// ScanDelete removes every key matching a glob pattern ('*' = any run of characters).
// Expired entries are swept as well.
func (lc *LocalCache) ScanDelete(pattern string) {
	lc.mu.Lock()
	defer lc.mu.Unlock()
	now := time.Now()
	for k, e := range lc.entries {
		if now.After(e.expiresAt) || globMatch(pattern, k) {
			delete(lc.entries, k)
		}
	}
}

// RBACService handles permission checking with caching.
type RBACService struct {
	Q           *db.Queries
	localCache  *LocalCache
	Config      *PermissionConfig
	cacheTTL    time.Duration
	cachePrefix string
}

// NewRBACService creates a new RBAC service instance.
func NewRBACService(q *db.Queries) (*RBACService, error) {
	service := &RBACService{
		Q:           q,
		localCache:  NewLocalCache(15 * time.Minute),
		cacheTTL:    15 * time.Minute,
		cachePrefix: "rbac:",
	}
	if err := service.loadConfig(); err != nil {
		return nil, fmt.Errorf("failed to load RBAC config: %w", err)
	}
	return service, nil
}

// loadConfig loads the permissions file: $RBAC_PERMISSIONS_FILE, or ./permissions.yaml.
func (s *RBACService) loadConfig() error {
	path := os.Getenv("RBAC_PERMISSIONS_FILE")
	if path == "" {
		path = "permissions.yaml"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	s.Config = &PermissionConfig{}
	if err := yaml.Unmarshal(data, s.Config); err != nil {
		return err
	}
	log.Printf("[RBAC] Loaded %d permissions from %s", len(s.Config.Permissions), path)
	return nil
}

// ── Cache abstraction ───────────────────────────────────────────────────────

func (s *RBACService) permKey(userID string, role, permission string) string {
	return fmt.Sprintf("%su:%v:r:%s:p:%s", s.cachePrefix, userID, role, permission)
}

func (s *RBACService) allKey(userID string, role string) string {
	return fmt.Sprintf("%su:%v:r:%s:all", s.cachePrefix, userID, role)
}
func (s *RBACService) cacheGet(ctx context.Context, key string) (string, bool) {
	return s.localCache.Get(key)
}

func (s *RBACService) cacheSet(ctx context.Context, key string, value string) {
	s.localCache.Set(key, value)
}

func (s *RBACService) cachePatternDelete(pattern string) {
	s.localCache.ScanDelete(pattern)
}

// ── Permission checking ─────────────────────────────────────────────────────

// HasPermissionWithRole checks permission when the caller already knows the user's role.
// Avoids a database hit to fetch the user record.
func (s *RBACService) HasPermissionWithRole(ctx context.Context, userID string, role string, permissionKey string) (bool, error) {
	if role == "" {
		role = "user"
	}
	cacheKey := s.permKey(userID, role, permissionKey)
	if cached, ok := s.cacheGet(ctx, cacheKey); ok {
		return cached == "1", nil
	}

	if role == "super_admin" {
		s.cacheSet(ctx, cacheKey, "1")
		return true, nil
	}

	// ONE query decides everything the database knows: permission exists?, valid user override?, role?, role grant?
	d, err := s.Q.RbacGetPermissionDecision(ctx, db.RbacGetPermissionDecisionParams{
		UserID:        userID,
		RoleName:      role,
		PermissionKey: permissionKey,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) { // unknown permission key -> deny
			s.cacheSet(ctx, cacheKey, "0")
			return false, nil
		}
		return false, err // a real DB error is never cached as "denied"
	}

	allowed := false
	switch {
	case d.OverrideState >= 0: // a valid user override always wins
		allowed = d.OverrideState == 1
	case !d.RoleExists:
		allowed = false
	case d.RoleState >= 0: // explicit role grant / revoke stored in the database
		allowed = d.RoleState == 1
	default: // no stored row: fall back to permissions.yaml role_defaults
		if defaults, ok := s.Config.RoleDefaults[role]; ok {
			allowed = s.containsPermission(defaults, permissionKey)
		}
	}

	if allowed {
		s.cacheSet(ctx, cacheKey, "1")
	} else {
		s.cacheSet(ctx, cacheKey, "0")
	}
	return allowed, nil
}

// HasPermission checks if a user has a specific permission.
// NOTE: Performs a DB lookup for the user's role. Prefer HasPermissionWithRole if role is known.
func (s *RBACService) HasPermission(ctx context.Context, userID string, permissionKey string) (bool, error) {
	role, err := s.lookupRole(ctx, userID)
	if err != nil {
		return false, err
	}
	return s.HasPermissionWithRole(ctx, userID, role, permissionKey)
}

// lookupRole reads the user's role from the Role column of the user model
// with one narrow query.
func (s *RBACService) lookupRole(ctx context.Context, userID string) (string, error) {
	return s.Q.RbacGetUserRole(ctx, userID)
}

// GetUserPermissionsWithRole returns all permissions for a user when the role is already known.
func (s *RBACService) GetUserPermissionsWithRole(ctx context.Context, userID string, role string) (map[string]bool, error) {
	if role == "" {
		role = "user"
	}
	cacheKey := s.allKey(userID, role)
	if cached, ok := s.cacheGet(ctx, cacheKey); ok {
		var perms map[string]bool
		if err := json.Unmarshal([]byte(cached), &perms); err == nil {
			return perms, nil
		}
	}

	perms := make(map[string]bool)

	allPerms, err := s.Q.RbacListPermissions(ctx)
	if err != nil {
		return nil, err
	}

	if role == "super_admin" {
		for _, p := range allPerms {
			perms[p.Key] = true
		}
		s.cacheAllPermissions(ctx, cacheKey, perms)
		return perms, nil
	}

	for _, perm := range allPerms {
		hasIt, err := s.HasPermissionWithRole(ctx, userID, role, perm.Key)
		if err != nil {
			return nil, err
		}
		perms[perm.Key] = hasIt
	}

	s.cacheAllPermissions(ctx, cacheKey, perms)
	return perms, nil
}

// GetUserPermissions returns all permissions for a user.
// NOTE: Performs a DB lookup for the user's role. Prefer GetUserPermissionsWithRole if role is known.
func (s *RBACService) GetUserPermissions(ctx context.Context, userID string) (map[string]bool, error) {
	role, err := s.lookupRole(ctx, userID)
	if err != nil {
		return nil, err
	}
	return s.GetUserPermissionsWithRole(ctx, userID, role)
}

// InvalidateUserCache invalidates cached permissions for a user (every role they ever had).
func (s *RBACService) InvalidateUserCache(ctx context.Context, userID string) error {
	s.cachePatternDelete(fmt.Sprintf("%su:%v:*", s.cachePrefix, userID))
	return nil
}

// InvalidateRoleCache evicts the cached answers of EVERY user that has the given role.
// Call it after the role's permissions change.
func (s *RBACService) InvalidateRoleCache(ctx context.Context, roleName string) error {
	s.cachePatternDelete(fmt.Sprintf("%su:*:r:%s:*", s.cachePrefix, roleName))
	return nil
}

// GetRoleDefaultPermissions returns the default permissions for a role.
func (s *RBACService) GetRoleDefaultPermissions(roleName string) []string {
	if perms, exists := s.Config.RoleDefaults[roleName]; exists {
		return perms
	}
	return []string{}
}

// GetRoleAllowedPermissions returns the allowed permissions for a role.
func (s *RBACService) GetRoleAllowedPermissions(roleName string) []string {
	return s.GetRoleDefaultPermissions(roleName)
}

// IsPermissionAllowedForRole checks whether a permission key is in the default
// allowed set for a given role.
func (s *RBACService) IsPermissionAllowedForRole(role, permissionKey string) bool {
	return s.containsPermission(s.GetRoleDefaultPermissions(role), permissionKey)
}

// getUserRole returns the stored role, or the configured default when it is empty.
func (s *RBACService) getUserRole(role string) string {
	if role != "" {
		return role
	}
	return "user"
}

func (s *RBACService) containsPermission(perms []string, key string) bool {
	for _, p := range perms {
		if p == key || p == "*" {
			return true
		}
	}
	return false
}

func (s *RBACService) cacheAllPermissions(ctx context.Context, key string, perms map[string]bool) {
	data, err := json.Marshal(perms)
	if err == nil {
		s.cacheSet(ctx, key, string(data))
	}
}

// SeedDefaultRolesAndPermissions seeds permissions, roles and the role defaults from permissions.yaml.
// Idempotent: existing rows are left untouched (upserts), so admin edits survive a restart.
func (s *RBACService) SeedDefaultRolesAndPermissions() error {
	ctx := context.Background()
	permIDs := make(map[string]int64, len(s.Config.Permissions))
	for _, p := range s.Config.Permissions {
		id, err := s.Q.RbacUpsertPermission(ctx, db.RbacUpsertPermissionParams{
			PermissionKey: p.Key,
			DisplayName:   p.DisplayName,
			Description:   p.Description,
			Category:      p.Category,
		})
		if err != nil {
			return fmt.Errorf("seed permission %q: %w", p.Key, err)
		}
		permIDs[p.Key] = id
	}
	{
		roleID, err := s.Q.RbacUpsertRole(ctx, db.RbacUpsertRoleParams{
			Name:        "super_admin",
			DisplayName: "Super_admin",
			IsSystem:    true,
		})
		if err != nil {
			return fmt.Errorf("seed role %q: %w", "super_admin", err)
		}
		for _, permKey := range s.Config.RoleDefaults["super_admin"] {
			permID, ok := permIDs[permKey]
			if !ok {
				continue
			}
			if err := s.Q.RbacSeedRolePermission(ctx, db.RbacSeedRolePermissionParams{
				RoleID: roleID, PermissionID: permID,
			}); err != nil {
				return fmt.Errorf("seed role %q permission %q: %w", "super_admin", permKey, err)
			}
		}
	}
	{
		roleID, err := s.Q.RbacUpsertRole(ctx, db.RbacUpsertRoleParams{
			Name:        "admin",
			DisplayName: "Admin",
			IsSystem:    false,
		})
		if err != nil {
			return fmt.Errorf("seed role %q: %w", "admin", err)
		}
		for _, permKey := range s.Config.RoleDefaults["admin"] {
			permID, ok := permIDs[permKey]
			if !ok {
				continue
			}
			if err := s.Q.RbacSeedRolePermission(ctx, db.RbacSeedRolePermissionParams{
				RoleID: roleID, PermissionID: permID,
			}); err != nil {
				return fmt.Errorf("seed role %q permission %q: %w", "admin", permKey, err)
			}
		}
	}
	{
		roleID, err := s.Q.RbacUpsertRole(ctx, db.RbacUpsertRoleParams{
			Name:        "moderator",
			DisplayName: "Moderator",
			IsSystem:    false,
		})
		if err != nil {
			return fmt.Errorf("seed role %q: %w", "moderator", err)
		}
		for _, permKey := range s.Config.RoleDefaults["moderator"] {
			permID, ok := permIDs[permKey]
			if !ok {
				continue
			}
			if err := s.Q.RbacSeedRolePermission(ctx, db.RbacSeedRolePermissionParams{
				RoleID: roleID, PermissionID: permID,
			}); err != nil {
				return fmt.Errorf("seed role %q permission %q: %w", "moderator", permKey, err)
			}
		}
	}
	{
		roleID, err := s.Q.RbacUpsertRole(ctx, db.RbacUpsertRoleParams{
			Name:        "user",
			DisplayName: "User",
			IsSystem:    false,
		})
		if err != nil {
			return fmt.Errorf("seed role %q: %w", "user", err)
		}
		for _, permKey := range s.Config.RoleDefaults["user"] {
			permID, ok := permIDs[permKey]
			if !ok {
				continue
			}
			if err := s.Q.RbacSeedRolePermission(ctx, db.RbacSeedRolePermissionParams{
				RoleID: roleID, PermissionID: permID,
			}); err != nil {
				return fmt.Errorf("seed role %q permission %q: %w", "user", permKey, err)
			}
		}
	}

	return nil
}
