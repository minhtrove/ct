// Package page defines HTTP handlers for the web application.
package page

import (
	"github.com/gofiber/fiber/v2"

	"github.com/minhtranin/ct/internal/authz"
	"github.com/minhtranin/ct/internal/handler"
	"github.com/minhtranin/ct/internal/models"
	"github.com/minhtranin/ct/internal/render"
	view "github.com/minhtranin/ct/internal/view/components"
	"github.com/minhtranin/ct/internal/view/layouts"
)

// RolesPage handles the roles management page
func RolesPage(f *fiber.Ctx) error {
	user, err := getUser(f)
	if err != nil {
		return f.Redirect("/signin")
	}

	// Build role data with permissions matrix
	roles := authz.GetAllRoles()
	roleDataList := make([]view.RoleData, len(roles))

	builtInRoles := map[string]bool{
		authz.RoleDev:     true,
		authz.RoleAdmin:   true,
		authz.RoleManager: true,
		authz.RoleCEO:     true,
	}

	for i, role := range roles {
		roleDataList[i] = view.RoleData{
			Role:        role,
			DisplayName: authz.GetRoleDisplayName(role),
			Permissions: make(map[string]map[string]bool),
			IsBuiltIn:   builtInRoles[role],
			ParentRoles: authz.GetParentRoles(role),
		}

		// Initialize permissions map for each resource
		for _, resource := range authz.GetAllResources() {
			roleDataList[i].Permissions[resource] = make(map[string]bool)
			for _, action := range authz.GetAllActions() {
				// Check if this role has this permission
				roleDataList[i].Permissions[resource][action] = authz.HasPolicy(role, resource, action)
			}
		}
	}

	// Build resource data
	resources := authz.GetAllResources()
	resourceDataList := make([]view.ResourceData, len(resources))
	for i, resource := range resources {
		resourceDataList[i] = view.ResourceData{
			Resource:    resource,
			DisplayName: authz.ResourceDisplayNames[resource],
		}
	}

	// Build action data
	actions := authz.GetAllActions()
	actionDataList := make([]view.ActionData, len(actions))
	for i, action := range actions {
		actionDataList[i] = view.ActionData{
			Action:      action,
			DisplayName: authz.ActionDisplayNames[action],
		}
	}

	// Get role inheritances
	inheritancePolicies := authz.GetGroupingPolicies()
	inheritances := make([]view.RoleInheritance, len(inheritancePolicies))
	for i, p := range inheritancePolicies {
		inheritances[i] = view.RoleInheritance{
			ChildRole:  p[0],
			ParentRole: p[1],
		}
	}

	// Check if current user can update roles
	canUpdateRoles := authz.CanAccess(user.Role, authz.ResourceRoles, authz.ActionUpdate)

	// Get notification policies (only if user can update roles)
	var notificationPolicies []view.NotificationPolicyData
	if canUpdateRoles {
		if svc := handler.GetNotificationService(); svc != nil {
			// Build notification policies for each role
			notificationTypes := []string{
				models.NotificationTypeBudgetAlert,
				models.NotificationTypeDailyReport,
				models.NotificationTypeTransactionCreated,
				models.NotificationTypeApprovalResult,
			}

			for _, role := range roles {
				policy := view.NotificationPolicyData{Role: role}
				for _, notifType := range notificationTypes {
					enabled := svc.IsNotificationEnabledForRole(role, notifType)
					switch notifType {
					case models.NotificationTypeBudgetAlert:
						policy.BudgetAlert = enabled
					case models.NotificationTypeDailyReport:
						policy.DailyReport = enabled
					case models.NotificationTypeTransactionCreated:
						policy.TransactionCreated = enabled
					case models.NotificationTypeApprovalResult:
						policy.ApprovalResult = enabled
					}
				}
				notificationPolicies = append(notificationPolicies, policy)
			}
		}
	}

	data := view.RolesPageData{
		Roles:                roleDataList,
		Resources:            resourceDataList,
		Actions:              actionDataList,
		CanUpdateRoles:       canUpdateRoles,
		Inheritances:         inheritances,
		NotificationPolicies: notificationPolicies,
	}

	// Check if HTMX request - return only content
	if isHTMXRequest(f) {
		return render.HTML(f, view.RolesPage(data))
	}

	// Read sidebar state from cookie
	collapsed := false
	if f.Cookies("sidebar_state") == "false" {
		collapsed = true
	}

	// Get unread notification count
	unreadCount := getUnreadNotificationCount(user.ID)

	return render.HTML(
		f,
		layouts.Dashboard("Role Management", view.RolesPage(data), collapsed, user.Email, user.Role, f.Path(), unreadCount),
	)
}
