package iam

import (
	"context"

	"github.com/casbin/casbin/v2"
	"github.com/ngq/admin-platform/internal/pkg/errors"
)

// RolePermissionConfig 角色权限配置聚合模型。
type RolePermissionConfig struct {
	Menus             []*Menu        `json:"menus"`
	APIs              []*APIResource `json:"apis"`
	Buttons           []*Button      `json:"buttons"`
	SelectedMenuIDs   []int64        `json:"selected_menu_ids"`
	SelectedAPIIDs    []int64        `json:"selected_api_ids"`
	SelectedButtonIDs []int64        `json:"selected_button_ids"`
}

// RoleService 角色管理服务：角色编码防重、权限聚合配置与 Casbin 策略同步。
type RoleService struct {
	roleStore   *RoleStore
	menuStore   *MenuStore
	apiStore    *APIStore
	buttonStore *ButtonStore
	casbin      *casbin.SyncedEnforcer
}

func NewRoleService(
	roleStore *RoleStore,
	menuStore *MenuStore,
	apiStore *APIStore,
	buttonStore *ButtonStore,
	enforcer *casbin.SyncedEnforcer,
) *RoleService {
	return &RoleService{
		roleStore:   roleStore,
		menuStore:   menuStore,
		apiStore:    apiStore,
		buttonStore: buttonStore,
		casbin:      enforcer,
	}
}

func (s *RoleService) Create(ctx context.Context, role *Role) error {
	existing, err := s.roleStore.GetByCode(ctx, role.Code)
	if err == nil && existing != nil {
		return errors.Conflict("角色编码已存在")
	}
	return s.roleStore.Create(ctx, role)
}

func (s *RoleService) Update(ctx context.Context, role *Role) error {
	return s.roleStore.Update(ctx, role)
}

func (s *RoleService) Delete(ctx context.Context, id int64) error {
	role, err := s.roleStore.GetByID(ctx, id)
	if err != nil {
		return errors.NotFound("角色不存在")
	}

	if err := s.roleStore.Delete(ctx, id); err != nil {
		return err
	}

	if s.casbin != nil {
		_, _ = s.casbin.RemoveFilteredPolicy(0, role.Code)
		_ = s.casbin.SavePolicy()
	}
	return nil
}

func (s *RoleService) GetByID(ctx context.Context, id int64) (*Role, error) {
	role, err := s.roleStore.GetByID(ctx, id)
	if err != nil {
		return nil, errors.NotFound("角色不存在")
	}
	return role, nil
}

func (s *RoleService) List(ctx context.Context, page, pageSize int, name, code, status string) ([]*Role, int64, error) {
	return s.roleStore.List(ctx, page, pageSize, name, code, status)
}

func (s *RoleService) AssignMenus(ctx context.Context, roleID int64, menuIDs []int64) error {
	return s.roleStore.UpdateMenus(ctx, roleID, menuIDs)
}

func (s *RoleService) AssignAPIs(ctx context.Context, roleID int64, apiIDs []int64) error {
	role, err := s.roleStore.GetByID(ctx, roleID)
	if err != nil {
		return errors.NotFound("角色不存在")
	}
	if err := s.roleStore.UpdateAPIs(ctx, roleID, apiIDs); err != nil {
		return err
	}
	return s.syncRoleAPIPolicies(ctx, role, apiIDs)
}

func (s *RoleService) AssignButtons(ctx context.Context, roleID int64, buttonIDs []int64) error {
	return s.roleStore.UpdateButtons(ctx, roleID, buttonIDs)
}

func (s *RoleService) GetPermissionConfig(ctx context.Context, roleID int64) (*RolePermissionConfig, error) {
	if _, err := s.roleStore.GetByID(ctx, roleID); err != nil {
		return nil, errors.NotFound("角色不存在")
	}

	menus, err := s.menuStore.GetTree(ctx)
	if err != nil {
		return nil, err
	}
	apis, err := s.apiStore.GetAll(ctx)
	if err != nil {
		return nil, err
	}
	buttons, err := s.getButtonsForMenus(ctx, menus)
	if err != nil {
		return nil, err
	}
	menuIDs, err := s.roleStore.GetMenuIDs(ctx, roleID)
	if err != nil {
		return nil, err
	}
	apiIDs, err := s.roleStore.GetAPIIDs(ctx, roleID)
	if err != nil {
		return nil, err
	}
	buttonIDs, err := s.roleStore.GetButtonIDs(ctx, roleID)
	if err != nil {
		return nil, err
	}

	return &RolePermissionConfig{
		Menus:             menus,
		APIs:              apis,
		Buttons:           buttons,
		SelectedMenuIDs:   menuIDs,
		SelectedAPIIDs:    apiIDs,
		SelectedButtonIDs: buttonIDs,
	}, nil
}

func (s *RoleService) AssignPermissions(ctx context.Context, roleID int64, menuIDs, apiIDs, buttonIDs []int64) error {
	role, err := s.roleStore.GetByID(ctx, roleID)
	if err != nil {
		return errors.NotFound("角色不存在")
	}
	if err := s.roleStore.UpdatePermissions(ctx, roleID, menuIDs, apiIDs, buttonIDs); err != nil {
		return err
	}
	return s.syncRoleAPIPolicies(ctx, role, apiIDs)
}

func (s *RoleService) GetMenuIDs(ctx context.Context, roleID int64) ([]int64, error) {
	return s.roleStore.GetMenuIDs(ctx, roleID)
}

func (s *RoleService) GetAPIIDs(ctx context.Context, roleID int64) ([]int64, error) {
	return s.roleStore.GetAPIIDs(ctx, roleID)
}

func (s *RoleService) GetButtonIDs(ctx context.Context, roleID int64) ([]int64, error) {
	return s.roleStore.GetButtonIDs(ctx, roleID)
}

func (s *RoleService) getButtonsForMenus(ctx context.Context, menus []*Menu) ([]*Button, error) {
	buttons := make([]*Button, 0)
	var walk func([]*Menu) error
	walk = func(items []*Menu) error {
		for _, menu := range items {
			list, err := s.buttonStore.GetByMenuID(ctx, menu.ID)
			if err != nil {
				return err
			}
			buttons = append(buttons, list...)
			if len(menu.Children) > 0 {
				if err := walk(menu.Children); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(menus); err != nil {
		return nil, err
	}
	return buttons, nil
}

func (s *RoleService) syncRoleAPIPolicies(ctx context.Context, role *Role, apiIDs []int64) error {
	if s.casbin == nil {
		return nil
	}

	_, _ = s.casbin.RemoveFilteredPolicy(0, role.Code)
	if len(apiIDs) > 0 {
		apis, err := s.apiStore.GetByIDs(ctx, apiIDs)
		if err == nil && len(apis) > 0 {
			for _, api := range apis {
				if api.Ignored == 1 || (api.PermissionMode != "" && api.PermissionMode != "casbin") {
					continue
				}
				_, _ = s.casbin.AddPolicy(role.Code, api.Path, api.Method)
			}
		}
	}
	_ = s.casbin.SavePolicy()
	return nil
}

// SyncAllCasbinPolicies 启动时同步所有 Casbin 策略。
func (s *RoleService) SyncAllCasbinPolicies(ctx context.Context) error {
	if s.casbin == nil {
		return nil
	}

	roles, _, err := s.roleStore.List(ctx, 1, 1000, "", "", "")
	if err != nil {
		return err
	}

	s.casbin.ClearPolicy()

	var allPolicies [][]string
	for _, role := range roles {
		if role.Status != 1 {
			continue
		}

		apiIDs, err := s.roleStore.GetAPIIDs(ctx, role.ID)
		if err != nil || len(apiIDs) == 0 {
			continue
		}

		apis, err := s.apiStore.GetByIDs(ctx, apiIDs)
		if err != nil || len(apis) == 0 {
			continue
		}

		for _, api := range apis {
			if api.Ignored == 1 || (api.PermissionMode != "" && api.PermissionMode != "casbin") {
				continue
			}
			allPolicies = append(allPolicies, []string{role.Code, api.Path, api.Method})
		}
	}

	if len(allPolicies) > 0 {
		_, _ = s.casbin.AddPolicies(allPolicies)
	}
	return s.casbin.SavePolicy()
}
