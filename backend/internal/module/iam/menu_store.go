package iam

import (
	"context"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"gorm.io/gorm"
)

// Menu 菜单视图/传输结构。
type Menu struct {
	ID        int64     `json:"id"`
	ParentID  int64     `json:"parent_id"`
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	Component string    `json:"component"`
	Redirect  string    `json:"redirect"`
	Icon      string    `json:"icon"`
	Sort      int       `json:"sort"`
	Type      int8      `json:"type"`
	Visible   int8      `json:"visible"`
	Status    int8      `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Children  []*Menu   `json:"children"`
}

const (
	MenuTypeDirectory int8 = 1
	MenuTypeMenu      int8 = 2
	MenuTypeButton    int8 = 3
)

// MenuStore 菜单存储实现。
type MenuStore struct {
	data *datainfra.Data
}

func NewMenuStore(d *datainfra.Data) *MenuStore {
	return &MenuStore{data: d}
}

func (s *MenuStore) Create(ctx context.Context, menu *Menu) error {
	menuPO := menuToPO(menu)
	if err := s.data.DB(ctx).Create(menuPO).Error; err != nil {
		return err
	}
	menu.ID = menuPO.ID
	return nil
}

func (s *MenuStore) Update(ctx context.Context, menu *Menu) error {
	return s.data.DB(ctx).Model(&model.MenuPO{}).
		Where("id = ?", menu.ID).
		Updates(map[string]interface{}{
			"parent_id": menu.ParentID,
			"name":      menu.Name,
			"path":      menu.Path,
			"component": menu.Component,
			"redirect":  menu.Redirect,
			"icon":      menu.Icon,
			"sort":      menu.Sort,
			"type":      menu.Type,
			"visible":   menu.Visible,
			"status":    menu.Status,
		}).Error
}

func (s *MenuStore) Delete(ctx context.Context, id int64) error {
	return s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		ids := []int64{id}
		if err := collectMenuIDs(tx, id, &ids); err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM sys_role_menus WHERE menu_id IN ?", ids).Error; err != nil {
			return err
		}
		return tx.Where("id IN ?", ids).Delete(&model.MenuPO{}).Error
	})
}

func collectMenuIDs(tx *gorm.DB, parentID int64, ids *[]int64) error {
	var allMenus []struct {
		ID       int64
		ParentID int64
	}
	if err := tx.Model(&model.MenuPO{}).Select("id, parent_id").Find(&allMenus).Error; err != nil {
		return err
	}

	childrenMap := make(map[int64][]int64)
	for _, m := range allMenus {
		childrenMap[m.ParentID] = append(childrenMap[m.ParentID], m.ID)
	}

	queue := []int64{parentID}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, cid := range childrenMap[current] {
			*ids = append(*ids, cid)
			queue = append(queue, cid)
		}
	}
	return nil
}

func (s *MenuStore) GetByID(ctx context.Context, id int64) (*Menu, error) {
	var menuPO model.MenuPO
	if err := s.data.DB(ctx).First(&menuPO, id).Error; err != nil {
		return nil, err
	}
	return menuFromPO(&menuPO), nil
}

func (s *MenuStore) List(ctx context.Context, page, pageSize int, name, status string) ([]*Menu, int64, error) {
	var list []model.MenuPO
	var count int64

	db := s.data.DB(ctx).Model(&model.MenuPO{})
	if name != "" {
		db = db.Where("name LIKE ?", "%"+name+"%")
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}

	if err := datainfra.Paginate(db, page, pageSize, "sort ASC, id ASC", &list, &count); err != nil {
		return nil, 0, err
	}

	menus := make([]*Menu, 0, len(list))
	for i := range list {
		menus = append(menus, menuFromPO(&list[i]))
	}
	return menus, count, nil
}

func (s *MenuStore) GetTree(ctx context.Context) ([]*Menu, error) {
	var list []model.MenuPO
	if err := s.data.DB(ctx).
		Where("status = 1").
		Order("sort ASC, id ASC").
		Find(&list).Error; err != nil {
		return nil, err
	}

	menus := make([]*Menu, 0, len(list))
	for i := range list {
		menus = append(menus, menuFromPO(&list[i]))
	}
	return buildMenuTree(menus), nil
}

func (s *MenuStore) GetByRoleIDs(ctx context.Context, roleIDs []int64) ([]*Menu, error) {
	if len(roleIDs) == 0 {
		return nil, nil
	}

	var menuIDs []int64
	if err := s.data.DB(ctx).
		Table("sys_role_menus").
		Where("role_id IN ?", roleIDs).
		Pluck("DISTINCT menu_id", &menuIDs).Error; err != nil {
		return nil, err
	}
	if len(menuIDs) == 0 {
		return nil, nil
	}

	var list []model.MenuPO
	if err := s.data.DB(ctx).
		Where("id IN ? AND status = 1", menuIDs).
		Order("sort ASC, id ASC").
		Find(&list).Error; err != nil {
		return nil, err
	}

	menus := make([]*Menu, 0, len(list))
	for i := range list {
		menus = append(menus, menuFromPO(&list[i]))
	}
	return menus, nil
}

func menuFromPO(m *model.MenuPO) *Menu {
	menu := &Menu{
		ID:        m.ID,
		ParentID:  m.ParentID,
		Name:      m.Name,
		Path:      m.Path,
		Component: m.Component,
		Redirect:  m.Redirect,
		Icon:      m.Icon,
		Sort:      m.Sort,
		Type:      m.Type,
		Visible:   m.Visible,
		Status:    m.Status,
		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,
	}
	for i := range m.Children {
		menu.Children = append(menu.Children, menuFromPO(&m.Children[i]))
	}
	return menu
}

func menuToPO(m *Menu) *model.MenuPO {
	return &model.MenuPO{
		ID:        m.ID,
		ParentID:  m.ParentID,
		Name:      m.Name,
		Path:      m.Path,
		Component: m.Component,
		Redirect:  m.Redirect,
		Icon:      m.Icon,
		Sort:      m.Sort,
		Type:      m.Type,
		Visible:   m.Visible,
		Status:    m.Status,
	}
}

func buildMenuTree(menus []*Menu) []*Menu {
	if len(menus) == 0 {
		return menus
	}

	menuMap := make(map[int64]*Menu, len(menus))
	for _, m := range menus {
		menuMap[m.ID] = m
		m.Children = make([]*Menu, 0)
	}

	roots := make([]*Menu, 0)
	for _, m := range menus {
		if m.ParentID == 0 {
			roots = append(roots, m)
		} else if parent, ok := menuMap[m.ParentID]; ok {
			parent.Children = append(parent.Children, m)
		}
	}
	return roots
}

func buildUserMenuTree(menus []*Menu) []*Menu {
	if len(menus) == 0 {
		return menus
	}
	roots := buildMenuTree(menus)
	if len(roots) == 0 {
		return menus
	}
	return roots
}
