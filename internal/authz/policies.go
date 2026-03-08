// Package authz provides Casbin-based authorization for the application
package authz

import (
	"fmt"

	"github.com/casbin/casbin/v2"
)

// SeedDefaultPolicies adds the default role permissions
// Call this after InitEnforcer to set up initial permissions
func SeedDefaultPolicies() error {
	e := GetEnforcer()
	if e == nil {
		return fmt.Errorf("enforcer not initialized")
	}

	// Check if policies already exist
	existing, _ := e.GetPolicy()
	if len(existing) > 0 {
		fmt.Println("[Casbin] Policies already exist, checking for updates...")
		return syncPolicies(e)
	}

	fmt.Println("[Casbin] Seeding default policies...")

	// Define all permissions for each role
	policies := getDefaultPolicies()

	// Add all policies
	for _, p := range policies {
		added, err := e.AddPolicy(p[0], p[1], p[2])
		if err != nil {
			return fmt.Errorf("add policy %v: %w", p, err)
		}
		if added {
			fmt.Printf("[Casbin] Added policy: %s can %s on %s\n", p[0], p[2], p[1])
		}
	}

	// Save policies to database
	if err := e.SavePolicy(); err != nil {
		return fmt.Errorf("save policies: %w", err)
	}

	fmt.Println("[Casbin] Default policies seeded successfully")
	return nil
}

// ResetPolicies removes all existing policies and re-seeds defaults
func ResetPolicies() error {
	e := GetEnforcer()
	if e == nil {
		return fmt.Errorf("enforcer not initialized")
	}

	// Clear all policies
	e.ClearPolicy()

	// Re-seed defaults
	return seedPoliciesForce(e)
}

// syncPolicies ensures the database matches the default policies
// Adds missing policies and removes policies not in defaults
func syncPolicies(e *casbin.Enforcer) error {
	defaults := getDefaultPolicies()
	defaultSet := make(map[string]bool)

	// Build set of default policies
	for _, p := range defaults {
		key := fmt.Sprintf("%s|%s|%s", p[0], p[1], p[2])
		defaultSet[key] = true
	}

	// Get current policies
	current, _ := e.GetPolicy()
	currentSet := make(map[string]bool)
	for _, p := range current {
		key := fmt.Sprintf("%s|%s|%s", p[0], p[1], p[2])
		currentSet[key] = true
	}

	added := 0
	removed := 0

	// Add missing policies
	for _, p := range defaults {
		key := fmt.Sprintf("%s|%s|%s", p[0], p[1], p[2])
		if !currentSet[key] {
			ok, err := e.AddPolicy(p)
			if err != nil {
				return fmt.Errorf("add policy %v: %w", p, err)
			}
			if ok {
				fmt.Printf("[Casbin] Added: %s can %s on %s\n", p[0], p[2], p[1])
				added++
			}
		}
	}

	// Remove policies not in defaults (only for built-in roles)
	builtInRoles := map[string]bool{
		RoleDev:        true,
		RoleAdmin:      true,
		RoleManager:    true,
		RoleCEO:        true,
		RoleSuperAdmin: true,
	}

	for _, p := range current {
		// Only remove if it's a built-in role and not in defaults
		if builtInRoles[p[0]] {
			key := fmt.Sprintf("%s|%s|%s", p[0], p[1], p[2])
			if !defaultSet[key] {
				ok, err := e.RemovePolicy(p)
				if err != nil {
					return fmt.Errorf("remove policy %v: %w", p, err)
				}
				if ok {
					fmt.Printf("[Casbin] Removed: %s can %s on %s\n", p[0], p[2], p[1])
					removed++
				}
			}
		}
	}

	if added > 0 || removed > 0 {
		if err := e.SavePolicy(); err != nil {
			return fmt.Errorf("save policies: %w", err)
		}
		fmt.Printf("[Casbin] Synced policies: %d added, %d removed\n", added, removed)
	} else {
		fmt.Println("[Casbin] All policies are up to date")
	}

	return nil
}

// seedPoliciesForce adds policies without checking if they exist
func seedPoliciesForce(e *casbin.Enforcer) error {
	policies := getDefaultPolicies()

	for _, p := range policies {
		_, err := e.AddPolicy(p[0], p[1], p[2])
		if err != nil {
			return fmt.Errorf("add policy %v: %w", p, err)
		}
	}

	return e.SavePolicy()
}

// getDefaultPolicies returns the default policy list
// SUPER_ADMIN = Full access including roles management (only role with /roles access)
// CEO = Full access except roles management
// MANAGER = All operations except roles management
// ADMIN = All access except user role management and roles page
// DEV = Can only view dashboard, team list, and storybook
func getDefaultPolicies() [][]string {
	return [][]string{
		// ============================================
		// DEV role - Can only view dashboard, team list, and storybook
		// ============================================
		{RoleDev, ResourceDashboard, ActionView},
		{RoleDev, ResourceTeam, ActionView},
		{RoleDev, ResourceStory, ActionView},

		// ============================================
		// ADMIN role - All access EXCEPT user role management and roles page
		// ============================================
		{RoleAdmin, ResourceDashboard, ActionView},
		{RoleAdmin, ResourceTransactions, ActionView},
		{RoleAdmin, ResourceTransactions, ActionCreate},
		{RoleAdmin, ResourceTransactions, ActionUpdate},
		{RoleAdmin, ResourceTransactions, ActionDelete},
		{RoleAdmin, ResourceApprovals, ActionView},
		{RoleAdmin, ResourceApprovals, ActionUpdate},
		{RoleAdmin, ResourceReports, ActionView},
		{RoleAdmin, ResourceAudit, ActionView},
		{RoleAdmin, ResourceAccounts, ActionView},
		{RoleAdmin, ResourceAccounts, ActionCreate},
		{RoleAdmin, ResourceAccounts, ActionUpdate},
		{RoleAdmin, ResourceAccounts, ActionDelete},
		{RoleAdmin, ResourceCategories, ActionView},
		{RoleAdmin, ResourceCategories, ActionCreate},
		{RoleAdmin, ResourceCategories, ActionUpdate},
		{RoleAdmin, ResourceCategories, ActionDelete},
		{RoleAdmin, ResourceBudgets, ActionView},
		{RoleAdmin, ResourceBudgets, ActionCreate},
		{RoleAdmin, ResourceBudgets, ActionUpdate},
		{RoleAdmin, ResourceBudgets, ActionDelete},
		{RoleAdmin, ResourceSettings, ActionView},
		{RoleAdmin, ResourceSettings, ActionUpdate},
		{RoleAdmin, ResourceTeam, ActionView},
		{RoleAdmin, ResourceStory, ActionView},
		// Admin API access
		{RoleAdmin, ResourceAPITransactions, ActionView},
		{RoleAdmin, ResourceAPITransactions, ActionCreate},
		{RoleAdmin, ResourceAPITransactions, ActionUpdate},
		{RoleAdmin, ResourceAPITransactions, ActionDelete},
		{RoleAdmin, ResourceAPIAccounts, ActionView},
		{RoleAdmin, ResourceAPIAccounts, ActionCreate},
		{RoleAdmin, ResourceAPIAccounts, ActionUpdate},
		{RoleAdmin, ResourceAPIAccounts, ActionDelete},
		{RoleAdmin, ResourceAPICategories, ActionView},
		{RoleAdmin, ResourceAPICategories, ActionCreate},
		{RoleAdmin, ResourceAPICategories, ActionUpdate},
		{RoleAdmin, ResourceAPICategories, ActionDelete},
		{RoleAdmin, ResourceAPIBudgets, ActionView},
		{RoleAdmin, ResourceAPIBudgets, ActionCreate},
		{RoleAdmin, ResourceAPIBudgets, ActionUpdate},
		{RoleAdmin, ResourceAPIBudgets, ActionDelete},
		{RoleAdmin, ResourceAPIUsers, ActionView},

		// ============================================
		// MANAGER role - All operations EXCEPT roles management
		// ============================================
		{RoleManager, ResourceDashboard, ActionView},
		{RoleManager, ResourceTransactions, ActionView},
		{RoleManager, ResourceTransactions, ActionCreate},
		{RoleManager, ResourceTransactions, ActionUpdate},
		{RoleManager, ResourceTransactions, ActionDelete},
		{RoleManager, ResourceApprovals, ActionView},
		{RoleManager, ResourceApprovals, ActionUpdate},
		{RoleManager, ResourceReports, ActionView},
		{RoleManager, ResourceAudit, ActionView},
		{RoleManager, ResourceAccounts, ActionView},
		{RoleManager, ResourceAccounts, ActionCreate},
		{RoleManager, ResourceAccounts, ActionUpdate},
		{RoleManager, ResourceAccounts, ActionDelete},
		{RoleManager, ResourceCategories, ActionView},
		{RoleManager, ResourceCategories, ActionCreate},
		{RoleManager, ResourceCategories, ActionUpdate},
		{RoleManager, ResourceCategories, ActionDelete},
		{RoleManager, ResourceBudgets, ActionView},
		{RoleManager, ResourceBudgets, ActionCreate},
		{RoleManager, ResourceBudgets, ActionUpdate},
		{RoleManager, ResourceBudgets, ActionDelete},
		{RoleManager, ResourceSettings, ActionView},
		{RoleManager, ResourceSettings, ActionUpdate},
		{RoleManager, ResourceTeam, ActionView},
		{RoleManager, ResourceTeam, ActionUpdate},
		{RoleManager, ResourceStory, ActionView},
		// Manager API access (no roles)
		{RoleManager, ResourceAPITransactions, ActionView},
		{RoleManager, ResourceAPITransactions, ActionCreate},
		{RoleManager, ResourceAPITransactions, ActionUpdate},
		{RoleManager, ResourceAPITransactions, ActionDelete},
		{RoleManager, ResourceAPIAccounts, ActionView},
		{RoleManager, ResourceAPIAccounts, ActionCreate},
		{RoleManager, ResourceAPIAccounts, ActionUpdate},
		{RoleManager, ResourceAPIAccounts, ActionDelete},
		{RoleManager, ResourceAPICategories, ActionView},
		{RoleManager, ResourceAPICategories, ActionCreate},
		{RoleManager, ResourceAPICategories, ActionUpdate},
		{RoleManager, ResourceAPICategories, ActionDelete},
		{RoleManager, ResourceAPIBudgets, ActionView},
		{RoleManager, ResourceAPIBudgets, ActionCreate},
		{RoleManager, ResourceAPIBudgets, ActionUpdate},
		{RoleManager, ResourceAPIBudgets, ActionDelete},
		{RoleManager, ResourceAPIUsers, ActionView},
		{RoleManager, ResourceAPIUsers, ActionUpdate},

		// ============================================
		// CEO role - All operations EXCEPT roles management
		// ============================================
		{RoleCEO, ResourceDashboard, ActionView},
		{RoleCEO, ResourceTransactions, ActionView},
		{RoleCEO, ResourceTransactions, ActionCreate},
		{RoleCEO, ResourceTransactions, ActionUpdate},
		{RoleCEO, ResourceTransactions, ActionDelete},
		{RoleCEO, ResourceApprovals, ActionView},
		{RoleCEO, ResourceApprovals, ActionUpdate},
		{RoleCEO, ResourceReports, ActionView},
		{RoleCEO, ResourceAudit, ActionView},
		{RoleCEO, ResourceAccounts, ActionView},
		{RoleCEO, ResourceAccounts, ActionCreate},
		{RoleCEO, ResourceAccounts, ActionUpdate},
		{RoleCEO, ResourceAccounts, ActionDelete},
		{RoleCEO, ResourceCategories, ActionView},
		{RoleCEO, ResourceCategories, ActionCreate},
		{RoleCEO, ResourceCategories, ActionUpdate},
		{RoleCEO, ResourceCategories, ActionDelete},
		{RoleCEO, ResourceBudgets, ActionView},
		{RoleCEO, ResourceBudgets, ActionCreate},
		{RoleCEO, ResourceBudgets, ActionUpdate},
		{RoleCEO, ResourceBudgets, ActionDelete},
		{RoleCEO, ResourceSettings, ActionView},
		{RoleCEO, ResourceSettings, ActionUpdate},
		{RoleCEO, ResourceTeam, ActionView},
		{RoleCEO, ResourceTeam, ActionUpdate},
		{RoleCEO, ResourceStory, ActionView},
		// CEO API access (no roles)
		{RoleCEO, ResourceAPITransactions, ActionView},
		{RoleCEO, ResourceAPITransactions, ActionCreate},
		{RoleCEO, ResourceAPITransactions, ActionUpdate},
		{RoleCEO, ResourceAPITransactions, ActionDelete},
		{RoleCEO, ResourceAPIAccounts, ActionView},
		{RoleCEO, ResourceAPIAccounts, ActionCreate},
		{RoleCEO, ResourceAPIAccounts, ActionUpdate},
		{RoleCEO, ResourceAPIAccounts, ActionDelete},
		{RoleCEO, ResourceAPICategories, ActionView},
		{RoleCEO, ResourceAPICategories, ActionCreate},
		{RoleCEO, ResourceAPICategories, ActionUpdate},
		{RoleCEO, ResourceAPICategories, ActionDelete},
		{RoleCEO, ResourceAPIBudgets, ActionView},
		{RoleCEO, ResourceAPIBudgets, ActionCreate},
		{RoleCEO, ResourceAPIBudgets, ActionUpdate},
		{RoleCEO, ResourceAPIBudgets, ActionDelete},
		{RoleCEO, ResourceAPIUsers, ActionView},
		{RoleCEO, ResourceAPIUsers, ActionUpdate},

		// ============================================
		// SUPER_ADMIN role - FULL ACCESS (only role with /roles management)
		// ============================================
		{RoleSuperAdmin, ResourceDashboard, ActionView},
		{RoleSuperAdmin, ResourceTransactions, ActionView},
		{RoleSuperAdmin, ResourceTransactions, ActionCreate},
		{RoleSuperAdmin, ResourceTransactions, ActionUpdate},
		{RoleSuperAdmin, ResourceTransactions, ActionDelete},
		{RoleSuperAdmin, ResourceApprovals, ActionView},
		{RoleSuperAdmin, ResourceApprovals, ActionUpdate},
		{RoleSuperAdmin, ResourceReports, ActionView},
		{RoleSuperAdmin, ResourceAudit, ActionView},
		{RoleSuperAdmin, ResourceAccounts, ActionView},
		{RoleSuperAdmin, ResourceAccounts, ActionCreate},
		{RoleSuperAdmin, ResourceAccounts, ActionUpdate},
		{RoleSuperAdmin, ResourceAccounts, ActionDelete},
		{RoleSuperAdmin, ResourceCategories, ActionView},
		{RoleSuperAdmin, ResourceCategories, ActionCreate},
		{RoleSuperAdmin, ResourceCategories, ActionUpdate},
		{RoleSuperAdmin, ResourceCategories, ActionDelete},
		{RoleSuperAdmin, ResourceBudgets, ActionView},
		{RoleSuperAdmin, ResourceBudgets, ActionCreate},
		{RoleSuperAdmin, ResourceBudgets, ActionUpdate},
		{RoleSuperAdmin, ResourceBudgets, ActionDelete},
		{RoleSuperAdmin, ResourceSettings, ActionView},
		{RoleSuperAdmin, ResourceSettings, ActionUpdate},
		{RoleSuperAdmin, ResourceTeam, ActionView},
		{RoleSuperAdmin, ResourceTeam, ActionUpdate},
		// SUPER_ADMIN has FULL roles access (view, create, update, delete) - ONLY this role
		{RoleSuperAdmin, ResourceRoles, ActionView},
		{RoleSuperAdmin, ResourceRoles, ActionCreate},
		{RoleSuperAdmin, ResourceRoles, ActionUpdate},
		{RoleSuperAdmin, ResourceRoles, ActionDelete},
		{RoleSuperAdmin, ResourceStory, ActionView},
		// Super Admin API access (full)
		{RoleSuperAdmin, ResourceAPITransactions, ActionView},
		{RoleSuperAdmin, ResourceAPITransactions, ActionCreate},
		{RoleSuperAdmin, ResourceAPITransactions, ActionUpdate},
		{RoleSuperAdmin, ResourceAPITransactions, ActionDelete},
		{RoleSuperAdmin, ResourceAPIAccounts, ActionView},
		{RoleSuperAdmin, ResourceAPIAccounts, ActionCreate},
		{RoleSuperAdmin, ResourceAPIAccounts, ActionUpdate},
		{RoleSuperAdmin, ResourceAPIAccounts, ActionDelete},
		{RoleSuperAdmin, ResourceAPICategories, ActionView},
		{RoleSuperAdmin, ResourceAPICategories, ActionCreate},
		{RoleSuperAdmin, ResourceAPICategories, ActionUpdate},
		{RoleSuperAdmin, ResourceAPICategories, ActionDelete},
		{RoleSuperAdmin, ResourceAPIBudgets, ActionView},
		{RoleSuperAdmin, ResourceAPIBudgets, ActionCreate},
		{RoleSuperAdmin, ResourceAPIBudgets, ActionUpdate},
		{RoleSuperAdmin, ResourceAPIBudgets, ActionDelete},
		{RoleSuperAdmin, ResourceAPIUsers, ActionView},
		{RoleSuperAdmin, ResourceAPIUsers, ActionUpdate},
		{RoleSuperAdmin, ResourceAPIRoles, ActionView},
		{RoleSuperAdmin, ResourceAPIRoles, ActionCreate},
		{RoleSuperAdmin, ResourceAPIRoles, ActionUpdate},
		{RoleSuperAdmin, ResourceAPIRoles, ActionDelete},
	}
}

// GetAllResources returns all defined resources
func GetAllResources() []string {
	return []string{
		ResourceDashboard,
		ResourceTransactions,
		ResourceApprovals,
		ResourceReports,
		ResourceAudit,
		ResourceAccounts,
		ResourceCategories,
		ResourceBudgets,
		ResourceSettings,
		ResourceTeam,
		ResourceRoles,
		ResourceStory,
	}
}

// GetAllActions returns all defined actions
func GetAllActions() []string {
	return []string{
		ActionView,
		ActionCreate,
		ActionUpdate,
		ActionDelete,
	}
}

// ResourceDisplayNames provides human-readable names for resources
var ResourceDisplayNames = map[string]string{
	ResourceDashboard:    "Dashboard",
	ResourceTransactions: "Transactions",
	ResourceApprovals:    "Approvals",
	ResourceReports:      "Reports",
	ResourceAudit:        "Audit Log",
	ResourceAccounts:     "Accounts",
	ResourceCategories:   "Categories",
	ResourceBudgets:      "Budgets",
	ResourceSettings:     "Settings",
	ResourceTeam:         "Team",
	ResourceRoles:        "Roles",
	ResourceStory:        "Developer Tools",
}

// ActionDisplayNames provides human-readable names for actions
var ActionDisplayNames = map[string]string{
	ActionView:   "View",
	ActionCreate: "Create",
	ActionUpdate: "Update",
	ActionDelete: "Delete",
}
