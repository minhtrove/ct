// Package authz provides Casbin-based authorization for the application
package authz

import (
	"database/sql"
	"fmt"
	"sync"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
)

// Role constants for the application
const (
	RoleDev        = "dev"         // Can only view dashboard, team list, and storybook
	RoleAdmin      = "admin"       // All access except user role management and roles page
	RoleManager    = "manager"     // All account operations
	RoleCEO        = "ceo"         // Full access except roles management
	RoleSuperAdmin = "super_admin" // Super Admin - full access including roles management
)

// Action constants
const (
	ActionView   = "view"
	ActionCreate = "create"
	ActionUpdate = "update"
	ActionDelete = "delete"
)

// Resource constants for pages/features
const (
	ResourceDashboard    = "/dashboard"
	ResourceTransactions = "/transactions"
	ResourceApprovals    = "/approvals"
	ResourceReports      = "/reports"
	ResourceAudit        = "/audit"
	ResourceAccounts     = "/accounts"
	ResourceCategories   = "/categories"
	ResourceBudgets      = "/budgets"
	ResourceSettings     = "/settings"
	ResourceTeam         = "/team"
	ResourceRoles        = "/roles"
	ResourceStory        = "/story"

	// API resources
	ResourceAPITransactions = "/api/transactions/*"
	ResourceAPIAccounts     = "/api/accounts/*"
	ResourceAPICategories   = "/api/categories/*"
	ResourceAPIBudgets      = "/api/budgets/*"
	ResourceAPIUsers        = "/api/users/*"
	ResourceAPIRoles        = "/api/roles/*"
)

// RoleDisplayNames provides human-readable names for roles
var RoleDisplayNames = map[string]string{
	RoleDev:        "Developer",
	RoleAdmin:      "Administrator",
	RoleManager:    "Manager",
	RoleCEO:        "CEO",
	RoleSuperAdmin: "Super Admin",
}

// ValidRoles returns all valid role strings
func ValidRoles() []string {
	return []string{RoleDev, RoleAdmin, RoleManager, RoleCEO, RoleSuperAdmin}
}

// IsValidRole checks if a role string is valid
func IsValidRole(role string) bool {
	for _, r := range ValidRoles() {
		if role == r {
			return true
		}
	}
	return false
}

// RoleDisplayName returns the display name for a role
func RoleDisplayName(role string) string {
	if name, ok := RoleDisplayNames[role]; ok {
		return name
	}
	return role
}

var (
	enforcer     *casbin.Enforcer
	enforcerOnce sync.Once
	initErr      error
)

// ModelText is the RBAC model configuration
const ModelText = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && keyMatch2(r.obj, p.obj) && r.act == p.act
`

// InitEnforcer initializes the Casbin enforcer with SQLite database
func InitEnforcer(sqlDB *sql.DB) error {
	enforcerOnce.Do(func() {
		// Create custom adapter using existing DB connection
		adapter := NewSQLiteAdapter(sqlDB)

		// Create model from string
		m, err := model.NewModelFromString(ModelText)
		if err != nil {
			initErr = fmt.Errorf("create model: %w", err)
			return
		}

		// Create enforcer
		e, err := casbin.NewEnforcer(m, adapter)
		if err != nil {
			initErr = fmt.Errorf("create enforcer: %w", err)
			return
		}

		// Enable auto-save
		e.EnableAutoSave(true)

		// Load policies from database
		if err := e.LoadPolicy(); err != nil {
			initErr = fmt.Errorf("load policy: %w", err)
			return
		}

		enforcer = e
	})

	return initErr
}

// GetEnforcer returns the singleton enforcer instance
func GetEnforcer() *casbin.Enforcer {
	return enforcer
}

// Enforce checks if a user has permission to perform an action on a resource
func Enforce(userRole, resource, action string) (bool, error) {
	if enforcer == nil {
		return false, fmt.Errorf("enforcer not initialized")
	}
	return enforcer.Enforce(userRole, resource, action)
}

// CanAccess is a helper that checks permission without returning error
func CanAccess(userRole, resource, action string) bool {
	allowed, err := Enforce(userRole, resource, action)
	if err != nil {
		return false
	}
	return allowed
}

// AddRoleForUser assigns a role to a user
func AddRoleForUser(userID string, role string) (bool, error) {
	if enforcer == nil {
		return false, fmt.Errorf("enforcer not initialized")
	}
	return enforcer.AddRoleForUser(userID, role)
}

// RemoveRoleForUser removes a role from a user
func RemoveRoleForUser(userID string, role string) (bool, error) {
	if enforcer == nil {
		return false, fmt.Errorf("enforcer not initialized")
	}
	return enforcer.DeleteRoleForUser(userID, role)
}

// GetRolesForUser returns all roles for a user
func GetRolesForUser(userID string) ([]string, error) {
	if enforcer == nil {
		return nil, fmt.Errorf("enforcer not initialized")
	}
	return enforcer.GetRolesForUser(userID)
}

// AddPolicy adds a permission policy
func AddPolicy(role, resource, action string) (bool, error) {
	if enforcer == nil {
		return false, fmt.Errorf("enforcer not initialized")
	}
	return enforcer.AddPolicy(role, resource, action)
}

// RemovePolicy removes a permission policy
func RemovePolicy(role, resource, action string) (bool, error) {
	if enforcer == nil {
		return false, fmt.Errorf("enforcer not initialized")
	}
	return enforcer.RemovePolicy(role, resource, action)
}

// GetPoliciesForRole returns all policies for a role
func GetPoliciesForRole(role string) [][]string {
	if enforcer == nil {
		return nil
	}
	policies, _ := enforcer.GetFilteredPolicy(0, role)
	return policies
}

// GetAllPolicies returns all policies
func GetAllPolicies() [][]string {
	if enforcer == nil {
		return nil
	}
	policies, _ := enforcer.GetPolicy()
	return policies
}

// HasPolicy checks if a policy exists
func HasPolicy(role, resource, action string) bool {
	if enforcer == nil {
		return false
	}
	has, _ := enforcer.HasPolicy(role, resource, action)
	return has
}

// Permission represents a single permission entry
type Permission struct {
	Role     string `json:"role"`
	Resource string `json:"resource"`
	Action   string `json:"action"`
}

// GetAllPermissions returns all permissions as structured data
func GetAllPermissions() []Permission {
	policies := GetAllPolicies()
	permissions := make([]Permission, len(policies))
	for i, p := range policies {
		permissions[i] = Permission{
			Role:     p[0],
			Resource: p[1],
			Action:   p[2],
		}
	}
	return permissions
}

// GetPermissionsForRole returns all permissions for a specific role
func GetPermissionsForRole(role string) []Permission {
	policies := GetPoliciesForRole(role)
	permissions := make([]Permission, len(policies))
	for i, p := range policies {
		permissions[i] = Permission{
			Role:     p[0],
			Resource: p[1],
			Action:   p[2],
		}
	}
	return permissions
}

// AddGroupingPolicy adds a role inheritance (child role inherits from parent role)
// g, child_role, parent_role
func AddGroupingPolicy(childRole, parentRole string) (bool, error) {
	if enforcer == nil {
		return false, fmt.Errorf("enforcer not initialized")
	}
	return enforcer.AddGroupingPolicy(childRole, parentRole)
}

// RemoveGroupingPolicy removes a role inheritance
func RemoveGroupingPolicy(childRole, parentRole string) (bool, error) {
	if enforcer == nil {
		return false, fmt.Errorf("enforcer not initialized")
	}
	return enforcer.RemoveGroupingPolicy(childRole, parentRole)
}

// GetGroupingPolicies returns all role inheritance relationships
func GetGroupingPolicies() [][]string {
	if enforcer == nil {
		return nil
	}
	policies, _ := enforcer.GetGroupingPolicy()
	return policies
}

// GetParentRoles returns all parent roles for a given role
func GetParentRoles(role string) []string {
	if enforcer == nil {
		return nil
	}
	roles, _ := enforcer.GetRolesForUser(role)
	return roles
}

// GetChildRoles returns all child roles for a given role
func GetChildRoles(parentRole string) []string {
	if enforcer == nil {
		return nil
	}
	users, _ := enforcer.GetUsersForRole(parentRole)
	// Filter to return only roles (not actual users)
	var childRoles []string
	for _, u := range users {
		if IsValidRole(u) || isCustomRole(u) {
			childRoles = append(childRoles, u)
		}
	}
	return childRoles
}

// Custom roles storage (dynamic roles created at runtime)
var customRoles = make(map[string]string) // role -> display_name
var customRolesMu sync.RWMutex

// AddCustomRole registers a new custom role
func AddCustomRole(role, displayName string) error {
	customRolesMu.Lock()
	defer customRolesMu.Unlock()

	// Check if role already exists
	if IsValidRole(role) {
		return fmt.Errorf("role %s already exists as a built-in role", role)
	}
	if _, exists := customRoles[role]; exists {
		return fmt.Errorf("role %s already exists", role)
	}

	customRoles[role] = displayName
	return nil
}

// RemoveCustomRole removes a custom role
func RemoveCustomRole(role string) error {
	customRolesMu.Lock()
	defer customRolesMu.Unlock()

	if IsValidRole(role) {
		return fmt.Errorf("cannot remove built-in role %s", role)
	}

	delete(customRoles, role)

	// Also remove all policies for this role
	if enforcer != nil {
		enforcer.DeleteRole(role)
	}

	return nil
}

// GetCustomRoles returns all custom roles
func GetCustomRoles() map[string]string {
	customRolesMu.RLock()
	defer customRolesMu.RUnlock()

	result := make(map[string]string)
	for k, v := range customRoles {
		result[k] = v
	}
	return result
}

// isCustomRole checks if a role is a custom role
func isCustomRole(role string) bool {
	customRolesMu.RLock()
	defer customRolesMu.RUnlock()
	_, exists := customRoles[role]
	return exists
}

// IsCustomRole checks if a role is a custom role (exported)
func IsCustomRole(role string) bool {
	return isCustomRole(role)
}

// RoleExists checks if a role exists (built-in or custom)
func RoleExists(role string) bool {
	return IsValidRole(role) || isCustomRole(role)
}

// GetAllRoles returns both built-in and custom roles
func GetAllRoles() []string {
	roles := ValidRoles()

	customRolesMu.RLock()
	defer customRolesMu.RUnlock()

	for role := range customRoles {
		roles = append(roles, role)
	}
	return roles
}

// GetRoleDisplayName returns the display name for any role (built-in or custom)
func GetRoleDisplayName(role string) string {
	if name, ok := RoleDisplayNames[role]; ok {
		return name
	}

	customRolesMu.RLock()
	defer customRolesMu.RUnlock()
	if name, ok := customRoles[role]; ok {
		return name
	}

	return role
}
