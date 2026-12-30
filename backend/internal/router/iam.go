package router

import (
	"github.com/ngq/admin-platform/internal/module/iam"
	gorp "github.com/ngq/gorp"
)

// IAMRoutes IAM 业务域路由注册器（认证、用户、部门、角色、菜单、按钮、API）。
type IAMRoutes struct {
	authH        *iam.AuthHandler
	userH        *iam.UserHandler
	deptH        *iam.DepartmentHandler
	roleH        *iam.RoleHandler
	menuH        *iam.MenuHandler
	buttonH      *iam.ButtonHandler
	apiH         *iam.APIHandler
	patH         *iam.PATHandler
	perspectiveH *iam.PerspectiveHandler
}

func NewIAMRoutes(
	authH *iam.AuthHandler,
	userH *iam.UserHandler,
	deptH *iam.DepartmentHandler,
	roleH *iam.RoleHandler,
	menuH *iam.MenuHandler,
	buttonH *iam.ButtonHandler,
	apiH *iam.APIHandler,
	patH *iam.PATHandler,
	perspectiveH *iam.PerspectiveHandler,
) *IAMRoutes {
	return &IAMRoutes{
		authH:        authH,
		userH:        userH,
		deptH:        deptH,
		roleH:        roleH,
		menuH:        menuH,
		buttonH:      buttonH,
		apiH:         apiH,
		patH:         patH,
		perspectiveH: perspectiveH,
	}
}

func (r *IAMRoutes) RegisterPublic(public gorp.Router) {
	if r == nil {
		return
	}
	public.POST("/auth/login", r.authH.Login)
	public.POST("/auth/refresh", r.authH.RefreshToken)
	public.GET("/auth/captcha", r.authH.Captcha)
}

func (r *IAMRoutes) RegisterAdminAuth(adminAuth gorp.Router) {
	if r == nil {
		return
	}
	adminAuth.POST("/auth/logout", r.authH.Logout)
	adminAuth.GET("/auth/current", r.authH.GetCurrentUser)
	adminAuth.POST("/auth/password", r.authH.ChangePassword)
	adminAuth.GET("/auth/codes", r.authH.GetAccessCodes)
	adminAuth.GET("/menu/all", r.menuH.GetAll)
	adminAuth.GET("/devhub/me/perspective", r.perspectiveH.GetMine)
	adminAuth.POST("/devhub/me/perspective", r.perspectiveH.SaveMine)
	if r.patH != nil {
		adminAuth.GET("/devhub/tokens", r.patH.ListMine)
		adminAuth.POST("/devhub/tokens", r.patH.Create)
		adminAuth.POST("/devhub/tokens/:id/revoke", r.patH.Revoke)
	}
}

func (r *IAMRoutes) RegisterAdmin(admin gorp.Router) {
	if r == nil {
		return
	}
	// Users
	admin.GET("/users", r.userH.List)
	admin.GET("/users/:id", r.userH.Get)
	admin.POST("/users", r.userH.Create)
	admin.POST("/users/:id", r.userH.Update)
	admin.POST("/users/delete/:id", r.userH.Delete)
	admin.POST("/users/password", r.userH.UpdatePassword)
	admin.POST("/users/roles", r.userH.AssignRoles)

	// Departments
	admin.GET("/departments", r.deptH.List)
	admin.GET("/departments/:id", r.deptH.Get)
	admin.POST("/departments", r.deptH.Create)
	admin.POST("/departments/:id", r.deptH.Update)
	admin.POST("/departments/delete/:id", r.deptH.Delete)

	// Roles
	admin.GET("/roles", r.roleH.List)
	admin.GET("/roles/permission-config", r.roleH.GetPermissionConfig)
	admin.POST("/roles/permission-config", r.roleH.AssignPermissionConfig)
	admin.GET("/roles/:id", r.roleH.Get)
	admin.POST("/roles", r.roleH.Create)
	admin.POST("/roles/:id", r.roleH.Update)
	admin.POST("/roles/delete/:id", r.roleH.Delete)
	admin.GET("/roles/menus", r.roleH.GetMenuIDs)
	admin.POST("/roles/menus", r.roleH.AssignMenus)
	admin.GET("/roles/apis", r.roleH.GetAPIIDs)
	admin.POST("/roles/apis", r.roleH.AssignAPIs)
	admin.GET("/roles/buttons", r.roleH.GetButtonIDs)
	admin.POST("/roles/buttons", r.roleH.AssignButtons)

	// Menus
	admin.GET("/menus", r.menuH.List)
	admin.GET("/menus/tree", r.menuH.GetTree)
	admin.GET("/menus/:id", r.menuH.Get)
	admin.POST("/menus", r.menuH.Create)
	admin.POST("/menus/:id", r.menuH.Update)
	admin.POST("/menus/delete/:id", r.menuH.Delete)
	admin.GET("/menus/buttons", r.buttonH.GetByMenuID)

	// Buttons
	admin.POST("/buttons", r.buttonH.Create)
	admin.POST("/buttons/:id", r.buttonH.Update)
	admin.POST("/buttons/delete/:id", r.buttonH.Delete)

	// APIs
	admin.GET("/apis", r.apiH.List)
	admin.GET("/apis/all", r.apiH.GetAll)
	admin.POST("/apis", r.apiH.Create)
	admin.POST("/apis/:id", r.apiH.Update)
	admin.POST("/apis/delete/:id", r.apiH.Delete)
	admin.POST("/apis/batch-delete", r.apiH.BatchDelete)
}
