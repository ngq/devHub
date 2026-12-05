package iam

import (
	"context"
	"fmt"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
)

// Department 组织部门视图/传输结构。
type Department struct {
	ID           int64         `json:"id"`
	ParentID     int64         `json:"parent_id"`
	Name         string        `json:"name"`
	LeaderUserID int64         `json:"leader_user_id"`
	Sort         int           `json:"sort"`
	Status       int8          `json:"status"`
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
	Children     []*Department `json:"children,omitempty"`
}

const (
	DepartmentStatusNormal   int8 = 1
	DepartmentStatusDisabled int8 = 2
)

// DepartmentStore 部门存储实现。
type DepartmentStore struct {
	data *datainfra.Data
}

func NewDepartmentStore(d *datainfra.Data) *DepartmentStore {
	return &DepartmentStore{data: d}
}

func (s *DepartmentStore) Create(ctx context.Context, dept *Department) error {
	deptPO := &model.DepartmentPO{
		ParentID:     dept.ParentID,
		Name:         dept.Name,
		LeaderUserID: dept.LeaderUserID,
		Sort:         dept.Sort,
		Status:       dept.Status,
	}
	if err := s.data.DB(ctx).Create(deptPO).Error; err != nil {
		return err
	}
	dept.ID = deptPO.ID
	return nil
}

func (s *DepartmentStore) Update(ctx context.Context, dept *Department) error {
	return s.data.DB(ctx).Model(&model.DepartmentPO{}).
		Where("id = ?", dept.ID).
		Updates(map[string]interface{}{
			"parent_id":      dept.ParentID,
			"name":           dept.Name,
			"leader_user_id": dept.LeaderUserID,
			"sort":           dept.Sort,
			"status":         dept.Status,
		}).Error
}

func (s *DepartmentStore) Delete(ctx context.Context, id int64) error {
	var childCount int64
	if err := s.data.DB(ctx).Model(&model.DepartmentPO{}).Where("parent_id = ?", id).Count(&childCount).Error; err != nil {
		return err
	}
	if childCount > 0 {
		return fmt.Errorf("存在下级部门，不能删除")
	}
	var userCount int64
	if err := s.data.DB(ctx).Model(&model.AdminUserPO{}).Where("dept_id = ?", id).Count(&userCount).Error; err != nil {
		return err
	}
	if userCount > 0 {
		return fmt.Errorf("存在归属该部门的用户，不能删除")
	}
	return s.data.DB(ctx).Delete(&model.DepartmentPO{}, id).Error
}

func (s *DepartmentStore) GetByID(ctx context.Context, id int64) (*Department, error) {
	var deptPO model.DepartmentPO
	if err := s.data.DB(ctx).First(&deptPO, id).Error; err != nil {
		return nil, err
	}
	return departmentFromPO(&deptPO), nil
}

func (s *DepartmentStore) List(ctx context.Context, name, status string) ([]*Department, error) {
	var list []model.DepartmentPO
	db := s.data.DB(ctx).Model(&model.DepartmentPO{})
	if name != "" {
		db = db.Where("name LIKE ?", "%"+name+"%")
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	if err := db.Order("sort ASC, id ASC").Find(&list).Error; err != nil {
		return nil, err
	}
	depts := make([]*Department, 0, len(list))
	for i := range list {
		depts = append(depts, departmentFromPO(&list[i]))
	}
	return depts, nil
}

func (s *DepartmentStore) ListTree(ctx context.Context, name, status string) ([]*Department, error) {
	depts, err := s.List(ctx, name, status)
	if err != nil {
		return nil, err
	}
	return buildDepartmentTree(depts), nil
}

func (s *DepartmentStore) GetDescendantIDs(ctx context.Context, id int64) ([]int64, error) {
	all, err := s.List(ctx, "", "")
	if err != nil {
		return nil, err
	}
	children := make(map[int64][]int64, len(all))
	for _, dept := range all {
		children[dept.ParentID] = append(children[dept.ParentID], dept.ID)
	}
	result := []int64{id}
	queue := []int64{id}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, childID := range children[current] {
			result = append(result, childID)
			queue = append(queue, childID)
		}
	}
	return result, nil
}

func (s *DepartmentStore) GetManagedDeptIDs(ctx context.Context, leaderUserID int64) ([]int64, error) {
	if leaderUserID <= 0 {
		return []int64{}, nil
	}
	var ids []int64
	if err := s.data.DB(ctx).
		Model(&model.DepartmentPO{}).
		Where("leader_user_id = ?", leaderUserID).
		Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	return ids, nil
}

func departmentFromPO(d *model.DepartmentPO) *Department {
	return &Department{
		ID:           d.ID,
		ParentID:     d.ParentID,
		Name:         d.Name,
		LeaderUserID: d.LeaderUserID,
		Sort:         d.Sort,
		Status:       d.Status,
		CreatedAt:    d.CreatedAt,
		UpdatedAt:    d.UpdatedAt,
	}
}

func buildDepartmentTree(depts []*Department) []*Department {
	if len(depts) == 0 {
		return depts
	}
	deptMap := make(map[int64]*Department, len(depts))
	for _, dept := range depts {
		dept.Children = make([]*Department, 0)
		deptMap[dept.ID] = dept
	}

	roots := make([]*Department, 0)
	for _, dept := range depts {
		if dept.ParentID == 0 {
			roots = append(roots, dept)
			continue
		}
		if parent, ok := deptMap[dept.ParentID]; ok {
			parent.Children = append(parent.Children, dept)
		} else {
			roots = append(roots, dept)
		}
	}
	return roots
}
