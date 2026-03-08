// Package handler provides HTTP handlers for the application
package handler

import (
	"github.com/gofiber/fiber/v2"
	"github.com/minhtranin/ct/internal/authz"
)

// GetRoles returns all available roles and their permissions
func GetRoles(c *fiber.Ctx) error {
	roles := authz.GetAllRoles()

	type RoleWithPermissions struct {
		Role        string             `json:"role"`
		DisplayName string             `json:"display_name"`
		Permissions []authz.Permission `json:"permissions"`
	}

	result := make([]RoleWithPermissions, len(roles))
	for i, role := range roles {
		result[i] = RoleWithPermissions{
			Role:        role,
			DisplayName: authz.GetRoleDisplayName(role),
			Permissions: authz.GetPermissionsForRole(role),
		}
	}

	return c.JSON(result)
}

// GetRolePermissions returns all permissions for a specific role
func GetRolePermissions(c *fiber.Ctx) error {
	role := c.Params("role")

	if !authz.IsValidRole(role) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Invalid role",
		})
	}

	permissions := authz.GetPermissionsForRole(role)
	return c.JSON(fiber.Map{
		"role":        role,
		"permissions": permissions,
	})
}

// UpdateRolePermissionRequest represents the request body for updating a role permission
type UpdateRolePermissionRequest struct {
	Resource string `json:"resource" form:"resource"`
	Action   string `json:"action" form:"action"`
}

// UpdateRolePermission toggles a permission for a role (add if not exists, remove if exists)
func UpdateRolePermission(c *fiber.Ctx) error {
	role := c.Params("role")

	if !authz.RoleExists(role) {
		return ToastError(c, "Error", "Invalid role")
	}

	var req UpdateRolePermissionRequest
	if err := c.BodyParser(&req); err != nil {
		return ToastError(c, "Error", "Invalid request body")
	}

	if req.Resource == "" || req.Action == "" {
		return ToastError(c, "Error", "Resource and action are required")
	}

	// Check if permission exists - toggle behavior
	if authz.HasPolicy(role, req.Resource, req.Action) {
		// Permission exists, remove it
		removed, err := authz.RemovePolicy(role, req.Resource, req.Action)
		if err != nil {
			return ToastError(c, "Error", "Failed to remove permission: "+err.Error())
		}
		if !removed {
			return ToastInfo(c, "Info", "Permission was already removed")
		}
		// Reload policy cache so changes take effect immediately
		if err := authz.ReloadPolicy(); err != nil {
			return ToastError(c, "Error", "Failed to reload policies: "+err.Error())
		}
		return ToastSuccessWithRefresh(c, "Success", "Permission removed")
	} else {
		// Permission doesn't exist, add it
		added, err := authz.AddPolicy(role, req.Resource, req.Action)
		if err != nil {
			return ToastError(c, "Error", "Failed to add permission: "+err.Error())
		}
		if !added {
			return ToastInfo(c, "Info", "Permission already exists")
		}
		// Reload policy cache so changes take effect immediately
		if err := authz.ReloadPolicy(); err != nil {
			return ToastError(c, "Error", "Failed to reload policies: "+err.Error())
		}
		return ToastSuccessWithRefresh(c, "Success", "Permission added")
	}
}

// DeleteRolePermission removes a permission from a role
func DeleteRolePermission(c *fiber.Ctx) error {
	role := c.Params("role")

	if !authz.RoleExists(role) {
		return ToastError(c, "Error", "Invalid role")
	}

	var req UpdateRolePermissionRequest
	if err := c.BodyParser(&req); err != nil {
		return ToastError(c, "Error", "Invalid request body")
	}

	if req.Resource == "" || req.Action == "" {
		return ToastError(c, "Error", "Resource and action are required")
	}

	// Remove the permission
	removed, err := authz.RemovePolicy(role, req.Resource, req.Action)
	if err != nil {
		return ToastError(c, "Error", "Failed to remove permission: "+err.Error())
	}

	if !removed {
		return ToastInfo(c, "Info", "Permission does not exist")
	}

	// Reload policy cache so changes take effect immediately
	if err := authz.ReloadPolicy(); err != nil {
		return ToastError(c, "Error", "Failed to reload policies: "+err.Error())
	}

	return ToastSuccess(c, "Success", "Permission removed successfully")
}

// CreateRoleRequest represents the request body for creating a new role
type CreateRoleRequest struct {
	Role        string `json:"role" form:"role"`
	DisplayName string `json:"display_name" form:"display_name"`
	ParentRole  string `json:"parent_role" form:"parent_role"` // Optional: inherit from parent
}

// CreateRole creates a new custom role
func CreateRole(c *fiber.Ctx) error {
	var req CreateRoleRequest
	if err := c.BodyParser(&req); err != nil {
		return ToastError(c, "Error", "Invalid request body")
	}

	if req.Role == "" {
		return ToastError(c, "Error", "Role name is required")
	}

	if req.DisplayName == "" {
		req.DisplayName = req.Role
	}

	// Add the custom role
	if err := authz.AddCustomRole(GetDB(), req.Role, req.DisplayName); err != nil {
		return ToastError(c, "Error", err.Error())
	}

	// If parent role specified, create inheritance
	if req.ParentRole != "" {
		if _, err := authz.AddGroupingPolicy(req.Role, req.ParentRole); err != nil {
			return ToastError(c, "Error", "Role created but failed to set parent: "+err.Error())
		}
	}

	// Reload policy cache so changes take effect immediately
	if err := authz.ReloadPolicy(); err != nil {
		return ToastError(c, "Error", "Failed to reload policies: "+err.Error())
	}

	return ToastSuccessWithRefresh(c, "Success", "Role '"+req.DisplayName+"' created successfully")
}

// DeleteRole removes a custom role
func DeleteRole(c *fiber.Ctx) error {
	role := c.Params("role")

	if role == "" {
		return ToastError(c, "Error", "Role name is required")
	}

	if err := authz.RemoveCustomRole(GetDB(), role); err != nil {
		return ToastError(c, "Error", err.Error())
	}

	// Reload policy cache so changes take effect immediately
	if err := authz.ReloadPolicy(); err != nil {
		return ToastError(c, "Error", "Failed to reload policies: "+err.Error())
	}

	return ToastSuccessWithRefresh(c, "Success", "Role deleted successfully")
}

// GroupingPolicyRequest represents the request for role inheritance
type GroupingPolicyRequest struct {
	ChildRole  string `json:"child_role" form:"child_role"`
	ParentRole string `json:"parent_role" form:"parent_role"`
}

// AddRoleInheritance adds a role inheritance relationship
func AddRoleInheritance(c *fiber.Ctx) error {
	var req GroupingPolicyRequest
	if err := c.BodyParser(&req); err != nil {
		return ToastError(c, "Error", "Invalid request body")
	}

	if req.ChildRole == "" || req.ParentRole == "" {
		return ToastError(c, "Error", "Both child role and parent role are required")
	}

	added, err := authz.AddGroupingPolicy(req.ChildRole, req.ParentRole)
	if err != nil {
		return ToastError(c, "Error", "Failed to add role inheritance: "+err.Error())
	}

	if !added {
		return ToastInfo(c, "Info", "Role inheritance already exists")
	}

	// Reload policy cache so changes take effect immediately
	if err := authz.ReloadPolicy(); err != nil {
		return ToastError(c, "Error", "Failed to reload policies: "+err.Error())
	}

	return ToastSuccessWithRefresh(c, "Success", req.ChildRole+" now inherits from "+req.ParentRole)
}

// RemoveRoleInheritance removes a role inheritance relationship
func RemoveRoleInheritance(c *fiber.Ctx) error {
	var req GroupingPolicyRequest
	if err := c.BodyParser(&req); err != nil {
		return ToastError(c, "Error", "Invalid request body")
	}

	if req.ChildRole == "" || req.ParentRole == "" {
		return ToastError(c, "Error", "Both child role and parent role are required")
	}

	removed, err := authz.RemoveGroupingPolicy(req.ChildRole, req.ParentRole)
	if err != nil {
		return ToastError(c, "Error", "Failed to remove role inheritance: "+err.Error())
	}

	if !removed {
		return ToastInfo(c, "Info", "Role inheritance does not exist")
	}

	// Reload policy cache so changes take effect immediately
	if err := authz.ReloadPolicy(); err != nil {
		return ToastError(c, "Error", "Failed to reload policies: "+err.Error())
	}

	return ToastSuccessWithRefresh(c, "Success", "Role inheritance removed")
}

// GetRoleInheritances returns all role inheritance relationships
func GetRoleInheritances(c *fiber.Ctx) error {
	policies := authz.GetGroupingPolicies()

	type Inheritance struct {
		ChildRole  string `json:"child_role"`
		ParentRole string `json:"parent_role"`
	}

	result := make([]Inheritance, len(policies))
	for i, p := range policies {
		result[i] = Inheritance{
			ChildRole:  p[0],
			ParentRole: p[1],
		}
	}

	return c.JSON(result)
}
