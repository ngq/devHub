package iam

import (
	"context"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"gorm.io/gorm"
)

// Role 角色视图/传输结构。
type Role struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	ParentID    int64     `json:"parent_id"`
	Sort        int       `json:"sort"`
	DataScope   int8      `json:"data_scope"`
	Status      int8      `json:"status"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

const (
	DataScopeAll     int8 = 1
	DataScopeDept    int8 = 2
	DataScopeDeptSub int8 = 3
	DataScopeSelf    int8 = 4
)

// RoleStore 角色存储实现。
type RoleStore struct {
	data *datainfra.Data
}

func NewRoleStore(d *datainfra.Data) *RoleStore {
	return &RoleStore{data: d}
}

func (s *RoleStore) Create(ctx context.Context, role *Role) error {
	rolePO := roleToPO(role)
	if err := s.data.DB(ctx).Create(rolePO).Error; err != nil {
		return err
	}
	role.ID = rolePO.ID
	return nil
}

func (s *RoleStore) Update(ctx context.Context, role *Role) error {
	return s.data.DB(ctx).Model(&model.RolePO{}).
		Where("id = ?", role.ID).
		Updates(map[string]interface{}{
			"name":        role.Name,
			"code":        role.Code,
			"parent_id":   role.ParentID,
			"sort":        role.Sort,
			"data_scope":  role.DataScope,
			"status":      role.Status,
			"description": role.Description,
		}).Error
}

func (s *RoleStore) Delete(ctx context.Context, id int64) error {
	return s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("sys_role_menus").Where("role_id = ?", id).Delete(nil).Error; err != nil {
			return err
		}
		if err := tx.Table("sys_role_apis").Where("role_id = ?", id).Delete(nil).Error; err != nil {
			return err
		}
		if err := tx.Table("sys_role_buttons").Where("role_id = ?", id).Delete(nil).Error; err != nil {
			return err
		}
		return tx.Delete(&model.RolePO{}, id).Error
	})
}

func (s *RoleStore) GetByID(ctx context.Context, id int64) (*Role, error) {
	var rolePO model.RolePO
	if err := s.data.DB(ctx).First(&rolePO, id).Error; err != nil {
		return nil, err
	}
	return roleFromPO(&rolePO), nil
}

func (s *RoleStore) GetByCode(ctx context.Context, code string) (*Role, error) {
	var rolePO model.RolePO
	if err := s.data.DB(ctx).Where("code = ?", code).First(&rolePO).Error; err != nil {
		return nil, err
	}
	return roleFromPO(&rolePO), nil
}

func (s *RoleStore) List(ctx context.Context, page, pageSize int, name, code, status string) ([]*Role, int64, error) {
	var list []model.RolePO
	var count int64

	db := s.data.DB(ctx).Model(&model.RolePO{})
	if name != "" {
		db = db.Where("name LIKE ?", "%"+name+"%")
	}
	if code != "" {
		db = db.Where("code LIKE ?", "%"+code+"%")
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}

	if err := datainfra.Paginate(db, page, pageSize, "sort ASC, id DESC", &list, &count); err != nil {
		return nil, 0, err
	}

	roles := make([]*Role, 0, len(list))
	for i := range list {
		roles = append(roles, roleFromPO(&list[i]))
	}
	return roles, count, nil
}

func (s *RoleStore) GetByUserID(ctx context.Context, userID int64) ([]*Role, error) {
	var roleIDs []int64
	if err := s.data.DB(ctx).
		Table("sys_user_roles").
		Where("user_id = ?", userID).
		Pluck("role_id", &roleIDs).Error; err != nil {
		return nil, err
	}
	if len(roleIDs) == 0 {
		return nil, nil
	}

	var list []model.RolePO
	if err := s.data.DB(ctx).
		Where("id IN ? AND status = 1", roleIDs).
		Find(&list).Error; err != nil {
		return nil, err
	}

	roles := make([]*Role, 0, len(list))
	for i := range list {
		roles = append(roles, roleFromPO(&list[i]))
	}
	return roles, nil
}

func (s *RoleStore) UpdateMenus(ctx context.Context, roleID int64, menuIDs []int64) error {
	return s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		return replaceRoleRelations(tx, "sys_role_menus", "menu_id", roleID, menuIDs)
	})
}

func (s *RoleStore) UpdateAPIs(ctx context.Context, roleID int64, apiIDs []int64) error {
	return s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		return replaceRoleRelations(tx, "sys_role_apis", "api_id", roleID, apiIDs)
	})
}

func (s *RoleStore) UpdateButtons(ctx context.Context, roleID int64, buttonIDs []int64) error {
	return s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		return replaceRoleRelations(tx, "sys_role_buttons", "button_id", roleID, buttonIDs)
	})
}

func (s *RoleStore) UpdatePermissions(ctx context.Context, roleID int64, menuIDs, apiIDs, buttonIDs []int64) error {
	return s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := replaceRoleRelations(tx, "sys_role_menus", "menu_id", roleID, menuIDs); err != nil {
			return err
		}
		if err := replaceRoleRelations(tx, "sys_role_apis", "api_id", roleID, apiIDs); err != nil {
			return err
		}
		return replaceRoleRelations(tx, "sys_role_buttons", "button_id", roleID, buttonIDs)
	})
}

func replaceRoleRelations(tx *gorm.DB, table, targetColumn string, roleID int64, targetIDs []int64) error {
	if err := tx.Table(table).Where("role_id = ?", roleID).Delete(nil).Error; err != nil {
		return err
	}
	if len(targetIDs) == 0 {
		return nil
	}

	records := make([]map[string]interface{}, 0, len(targetIDs))
	for _, targetID := range targetIDs {
		records = append(records, map[string]interface{}{
			"role_id":    roleID,
			targetColumn: targetID,
		})
	}
	return tx.Table(table).Create(records).Error
}

func (s *RoleStore) GetMenuIDs(ctx context.Context, roleID int64) ([]int64, error) {
	var ids []int64
	err := s.data.DB(ctx).Table("sys_role_menus").Where("role_id = ?", roleID).Pluck("menu_id", &ids).Error
	return ids, err
}

func (s *RoleStore) GetAPIIDs(ctx context.Context, roleID int64) ([]int64, error) {
	var ids []int64
	err := s.data.DB(ctx).Table("sys_role_apis").Where("role_id = ?", roleID).Pluck("api_id", &ids).Error
	return ids, err
}

func (s *RoleStore) GetButtonIDs(ctx context.Context, roleID int64) ([]int64, error) {
	var ids []int64
	err := s.data.DB(ctx).Table("sys_role_buttons").Where("role_id = ?", roleID).Pluck("button_id", &ids).Error
	return ids, err
}

func roleFromPO(r *model.RolePO) *Role {
	return &Role{
		ID:          r.ID,
		Name:        r.Name,
		Code:        r.Code,
		ParentID:    r.ParentID,
		Sort:        r.Sort,
		DataScope:   r.DataScope,
		Status:      r.Status,
		Description: r.Description,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
}

func roleToPO(r *Role) *model.RolePO {
	return &model.RolePO{
		ID:          r.ID,
		Name:        r.Name,
		Code:        r.Code,
		ParentID:    r.ParentID,
		Sort:        r.Sort,
		DataScope:   r.DataScope,
		Status:      r.Status,
		Description: r.Description,
	}
}
