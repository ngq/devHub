package iam

import (
	"context"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
)

// APIResource API 资源视图/传输结构。
type APIResource struct {
	ID             int64
	Group          string
	Path           string
	Method         string
	Description    string
	MenuID         int64
	ActionType     string
	PermissionMode string
	Ignored        int8
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// APIStore API 资源存储实现。
type APIStore struct {
	data *datainfra.Data
}

func NewAPIStore(d *datainfra.Data) *APIStore {
	return &APIStore{data: d}
}

func (s *APIStore) Create(ctx context.Context, api *APIResource) error {
	return s.data.DB(ctx).Create(apiToPO(api)).Error
}

func (s *APIStore) Update(ctx context.Context, api *APIResource) error {
	apiPO := apiToPO(api)
	return s.data.DB(ctx).Model(&model.APIPO{}).
		Where("id = ?", api.ID).
		Updates(map[string]interface{}{
			"group_name":      apiPO.Group,
			"path":            apiPO.Path,
			"method":          apiPO.Method,
			"description":     apiPO.Description,
			"menu_id":         apiPO.MenuID,
			"action_type":     apiPO.ActionType,
			"permission_mode": apiPO.PermissionMode,
			"ignored":         apiPO.Ignored,
		}).Error
}

func (s *APIStore) Delete(ctx context.Context, id int64) error {
	return s.data.DB(ctx).Delete(&model.APIPO{}, id).Error
}

func (s *APIStore) GetByID(ctx context.Context, id int64) (*APIResource, error) {
	var apiPO model.APIPO
	if err := s.data.DB(ctx).First(&apiPO, id).Error; err != nil {
		return nil, err
	}
	return apiFromPO(&apiPO), nil
}

func (s *APIStore) GetByIDs(ctx context.Context, ids []int64) ([]*APIResource, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var list []model.APIPO
	if err := s.data.DB(ctx).Where("id IN ?", ids).Find(&list).Error; err != nil {
		return nil, err
	}
	apis := make([]*APIResource, 0, len(list))
	for i := range list {
		apis = append(apis, apiFromPO(&list[i]))
	}
	return apis, nil
}

func (s *APIStore) List(ctx context.Context, page, pageSize int, group, path, method string) ([]*APIResource, int64, error) {
	var list []model.APIPO
	var count int64

	db := s.data.DB(ctx).Model(&model.APIPO{})
	if group != "" {
		db = db.Where("group_name = ?", group)
	}
	if path != "" {
		db = db.Where("path LIKE ?", "%"+path+"%")
	}
	if method != "" {
		db = db.Where("method = ?", method)
	}

	if err := datainfra.Paginate(db, page, pageSize, "id DESC", &list, &count); err != nil {
		return nil, 0, err
	}

	apis := make([]*APIResource, 0, len(list))
	for i := range list {
		apis = append(apis, apiFromPO(&list[i]))
	}
	return apis, count, nil
}

func (s *APIStore) GetAll(ctx context.Context) ([]*APIResource, error) {
	var list []model.APIPO
	if err := s.data.DB(ctx).
		Where("ignored = 0").
		Where("permission_mode = ? OR permission_mode = '' OR permission_mode IS NULL", "casbin").
		Find(&list).Error; err != nil {
		return nil, err
	}

	apis := make([]*APIResource, 0, len(list))
	for i := range list {
		apis = append(apis, apiFromPO(&list[i]))
	}
	return apis, nil
}

func (s *APIStore) BatchDelete(ctx context.Context, ids []int64) error {
	return s.data.DB(ctx).Where("id IN ?", ids).Delete(&model.APIPO{}).Error
}

func apiFromPO(a *model.APIPO) *APIResource {
	return &APIResource{
		ID:             a.ID,
		Group:          a.Group,
		Path:           a.Path,
		Method:         a.Method,
		Description:    a.Description,
		MenuID:         a.MenuID,
		ActionType:     normalizeAPIActionType(a.ActionType),
		PermissionMode: normalizeAPIPermissionMode(a.PermissionMode, a.Ignored),
		Ignored:        a.Ignored,
		CreatedAt:      a.CreatedAt,
		UpdatedAt:      a.UpdatedAt,
	}
}

func apiToPO(a *APIResource) *model.APIPO {
	mode := normalizeAPIPermissionMode(a.PermissionMode, a.Ignored)
	ignored := a.Ignored
	if mode == "ignored" {
		ignored = 1
	}
	return &model.APIPO{
		ID:             a.ID,
		Group:          a.Group,
		Path:           a.Path,
		Method:         a.Method,
		Description:    a.Description,
		MenuID:         a.MenuID,
		ActionType:     normalizeAPIActionType(a.ActionType),
		PermissionMode: mode,
		Ignored:        ignored,
	}
}

func normalizeAPIActionType(actionType string) string {
	if actionType == "" {
		return "other"
	}
	return actionType
}

func normalizeAPIPermissionMode(mode string, ignored int8) string {
	if ignored == 1 {
		return "ignored"
	}
	if mode != "" {
		return mode
	}
	return "casbin"
}
