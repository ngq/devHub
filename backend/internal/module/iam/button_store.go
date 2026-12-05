package iam

import (
	"context"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
)

// Button 按钮权限视图/传输结构。
type Button struct {
	ID          int64     `json:"id"`
	MenuID      int64     `json:"menu_id"`
	Name        string    `json:"name"`
	Code        string    `json:"code"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// ButtonStore 按钮权限存储实现。
type ButtonStore struct {
	data *datainfra.Data
}

func NewButtonStore(d *datainfra.Data) *ButtonStore {
	return &ButtonStore{data: d}
}

func (s *ButtonStore) Create(ctx context.Context, button *Button) error {
	po := &model.ButtonPO{
		MenuID:      button.MenuID,
		Name:        button.Name,
		Code:        button.Code,
		Description: button.Description,
	}
	return s.data.DB(ctx).Create(po).Error
}

func (s *ButtonStore) Update(ctx context.Context, button *Button) error {
	return s.data.DB(ctx).Model(&model.ButtonPO{}).
		Where("id = ?", button.ID).
		Updates(map[string]interface{}{
			"menu_id":     button.MenuID,
			"name":        button.Name,
			"code":        button.Code,
			"description": button.Description,
		}).Error
}

func (s *ButtonStore) Delete(ctx context.Context, id int64) error {
	return s.data.DB(ctx).Delete(&model.ButtonPO{}, id).Error
}

func (s *ButtonStore) GetByMenuID(ctx context.Context, menuID int64) ([]*Button, error) {
	var list []model.ButtonPO
	if err := s.data.DB(ctx).
		Where("menu_id = ?", menuID).
		Order("id ASC").
		Find(&list).Error; err != nil {
		return nil, err
	}

	buttons := make([]*Button, 0, len(list))
	for i := range list {
		buttons = append(buttons, buttonFromPO(&list[i]))
	}
	return buttons, nil
}

func (s *ButtonStore) GetByRoleIDs(ctx context.Context, roleIDs []int64) ([]*Button, error) {
	if len(roleIDs) == 0 {
		return nil, nil
	}

	var buttonIDs []int64
	if err := s.data.DB(ctx).
		Table("sys_role_buttons").
		Where("role_id IN ?", roleIDs).
		Pluck("DISTINCT button_id", &buttonIDs).Error; err != nil {
		return nil, err
	}
	if len(buttonIDs) == 0 {
		return nil, nil
	}

	var list []model.ButtonPO
	if err := s.data.DB(ctx).Where("id IN ?", buttonIDs).Find(&list).Error; err != nil {
		return nil, err
	}

	buttons := make([]*Button, 0, len(list))
	for i := range list {
		buttons = append(buttons, buttonFromPO(&list[i]))
	}
	return buttons, nil
}

func buttonFromPO(b *model.ButtonPO) *Button {
	return &Button{
		ID:          b.ID,
		MenuID:      b.MenuID,
		Name:        b.Name,
		Code:        b.Code,
		Description: b.Description,
		CreatedAt:   b.CreatedAt,
		UpdatedAt:   b.UpdatedAt,
	}
}
