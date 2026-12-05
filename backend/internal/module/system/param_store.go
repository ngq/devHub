package system

import (
	"context"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"gorm.io/gorm/clause"
)

const (
	SysParamStatusNormal   int8 = 1
	SysParamStatusDisabled int8 = 2
)

// SysParam 系统参数视图/传输结构。
type SysParam struct {
	ID          int64
	Key         string
	Value       string
	Category    string
	Description string
	Status      int8
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ParamStore 系统参数存储实现。
type ParamStore struct {
	data *datainfra.Data
}

func NewParamStore(d *datainfra.Data) *ParamStore {
	return &ParamStore{data: d}
}

func (s *ParamStore) Create(ctx context.Context, p *SysParam) error {
	paramPO := &model.SysParamPO{
		Key:         p.Key,
		Value:       p.Value,
		Category:    p.Category,
		Description: p.Description,
		Status:      p.Status,
	}
	if err := s.data.DB(ctx).Create(paramPO).Error; err != nil {
		return err
	}
	p.ID = paramPO.ID
	return nil
}

func (s *ParamStore) Update(ctx context.Context, p *SysParam) error {
	return s.data.DB(ctx).Model(&model.SysParamPO{}).
		Where("id = ?", p.ID).
		Updates(map[string]interface{}{
			"key":         p.Key,
			"value":       p.Value,
			"category":    p.Category,
			"description": p.Description,
			"status":      p.Status,
		}).Error
}

func (s *ParamStore) Delete(ctx context.Context, id int64) error {
	return s.data.DB(ctx).Delete(&model.SysParamPO{}, id).Error
}

func (s *ParamStore) GetByID(ctx context.Context, id int64) (*SysParam, error) {
	var paramPO model.SysParamPO
	if err := s.data.DB(ctx).First(&paramPO, id).Error; err != nil {
		return nil, err
	}
	return paramFromPO(&paramPO), nil
}

func (s *ParamStore) GetByKey(ctx context.Context, key string) (*SysParam, error) {
	var paramPO model.SysParamPO
	if err := s.data.DB(ctx).Where(clause.Eq{Column: clause.Column{Name: "key"}, Value: key}).First(&paramPO).Error; err != nil {
		return nil, err
	}
	return paramFromPO(&paramPO), nil
}

// GetValueByKey 供跨域最小接口查询系统参数值。
func (s *ParamStore) GetValueByKey(ctx context.Context, key string) (string, error) {
	p, err := s.GetByKey(ctx, key)
	if err != nil {
		return "", err
	}
	return p.Value, nil
}

func (s *ParamStore) List(ctx context.Context, page, pageSize int, category, key string) ([]*SysParam, int64, error) {
	var list []model.SysParamPO
	var count int64

	db := s.data.DB(ctx).Model(&model.SysParamPO{})
	if category != "" {
		db = db.Where("category = ?", category)
	}
	if key != "" {
		db = db.Where(clause.Like{Column: clause.Column{Name: "key"}, Value: "%" + key + "%"})
	}

	if err := datainfra.Paginate(db, page, pageSize, "id DESC", &list, &count); err != nil {
		return nil, 0, err
	}

	params := make([]*SysParam, 0, len(list))
	for i := range list {
		params = append(params, paramFromPO(&list[i]))
	}
	return params, count, nil
}

func paramFromPO(p *model.SysParamPO) *SysParam {
	return &SysParam{
		ID:          p.ID,
		Key:         p.Key,
		Value:       p.Value,
		Category:    p.Category,
		Description: p.Description,
		Status:      p.Status,
		CreatedAt:   p.CreatedAt,
		UpdatedAt:   p.UpdatedAt,
	}
}
