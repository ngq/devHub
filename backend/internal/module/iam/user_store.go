package iam

import (
	"context"
	"fmt"
	"time"

	"github.com/ngq/admin-platform/internal/model"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"gorm.io/gorm"
)

// User 用户视图/传输结构。
type User struct {
	ID          int64      `json:"id"`
	Username    string     `json:"username"`
	Password    string     `json:"-"`
	Nickname    string     `json:"nickname"`
	DeptID      int64      `json:"dept_id"`
	DeptName    string     `json:"dept_name,omitempty"`
	Email       string     `json:"email"`
	Phone       string     `json:"phone"`
	Avatar      string     `json:"avatar"`
	Status      int8       `json:"status"`
	LastLoginAt *time.Time `json:"last_login_at,omitempty"`
	LastLoginIP string     `json:"last_login_ip"`
	Roles       []*Role    `json:"roles"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

const (
	UserStatusNormal   int8 = 1
	UserStatusDisabled int8 = 2
	UserStatusLocked   int8 = 3
)

func (u *User) IsNormal() bool {
	return u.Status == UserStatusNormal
}

// DataPermissionScope 按当前登录人计算出的数据权限过滤条件。
type DataPermissionScope struct {
	DataScope int8
	UserID    int64
	DeptID    int64
	DeptIDs   []int64
}

func widestDataScope(roles []*Role) int8 {
	if len(roles) == 0 {
		return DataScopeSelf
	}
	hasDeptSub := false
	hasDept := false
	for _, role := range roles {
		switch role.DataScope {
		case DataScopeAll:
			return DataScopeAll
		case DataScopeDeptSub:
			hasDeptSub = true
		case DataScopeDept:
			hasDept = true
		}
	}
	if hasDeptSub {
		return DataScopeDeptSub
	}
	if hasDept {
		return DataScopeDept
	}
	return DataScopeSelf
}

// UserStore 用户存储实现。
type UserStore struct {
	data *datainfra.Data
}

func NewUserStore(d *datainfra.Data) *UserStore {
	return &UserStore{data: d}
}

func (s *UserStore) Create(ctx context.Context, user *User) error {
	userPO := userToPO(user)
	return s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(userPO).Error; err != nil {
			return err
		}
		if len(userPO.Roles) > 0 {
			if err := tx.Model(userPO).Association("Roles").Replace(userPO.Roles); err != nil {
				return err
			}
		}
		user.ID = userPO.ID
		return nil
	})
}

func (s *UserStore) Update(ctx context.Context, user *User) error {
	updates := map[string]interface{}{
		"nickname": user.Nickname,
		"dept_id":  user.DeptID,
		"email":    user.Email,
		"phone":    user.Phone,
		"avatar":   user.Avatar,
		"status":   user.Status,
	}
	if user.Username != "" {
		updates["username"] = user.Username
	}
	return s.data.DB(ctx).Model(&model.AdminUserPO{}).
		Where("id = ?", user.ID).
		Updates(updates).Error
}

func (s *UserStore) Delete(ctx context.Context, id int64) error {
	return s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("sys_user_roles").Where("user_id = ?", id).Delete(nil).Error; err != nil {
			return err
		}
		return tx.Delete(&model.AdminUserPO{}, id).Error
	})
}

func (s *UserStore) GetByID(ctx context.Context, id int64) (*User, error) {
	var userPO model.AdminUserPO
	if err := s.data.DB(ctx).Preload("Roles").First(&userPO, id).Error; err != nil {
		return nil, err
	}
	user := userFromPO(&userPO)
	s.attachDeptNames(ctx, []*User{user})
	return user, nil
}

func (s *UserStore) GetByUsername(ctx context.Context, username string) (*User, error) {
	var userPO model.AdminUserPO
	if err := s.data.DB(ctx).Preload("Roles").Where("username = ?", username).First(&userPO).Error; err != nil {
		return nil, err
	}
	user := userFromPO(&userPO)
	s.attachDeptNames(ctx, []*User{user})
	return user, nil
}

func (s *UserStore) List(ctx context.Context, page, pageSize int, username, status string) ([]*User, int64, error) {
	var list []model.AdminUserPO
	var count int64

	db := s.data.DB(ctx).Model(&model.AdminUserPO{})
	if username != "" {
		db = db.Where("username LIKE ?", "%"+username+"%")
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}

	if err := datainfra.Paginate(db.Preload("Roles"), page, pageSize, "id DESC", &list, &count); err != nil {
		return nil, 0, err
	}

	users := make([]*User, 0, len(list))
	for i := range list {
		users = append(users, userFromPO(&list[i]))
	}
	s.attachDeptNames(ctx, users)
	return users, count, nil
}

func (s *UserStore) ListByDataScope(ctx context.Context, page, pageSize int, username, status string, deptID int64, scope DataPermissionScope) ([]*User, int64, error) {
	var list []model.AdminUserPO
	var count int64

	db := s.data.DB(ctx).Model(&model.AdminUserPO{})
	if username != "" {
		db = db.Where("username LIKE ?", "%"+username+"%")
	}
	if status != "" {
		db = db.Where("status = ?", status)
	}
	if deptID > 0 {
		db = db.Where("dept_id = ?", deptID)
	}

	switch scope.DataScope {
	case DataScopeAll:
		// no-op
	case DataScopeDept:
		if scope.DeptID <= 0 {
			db = db.Where("id = ?", scope.UserID)
		} else {
			db = db.Where("dept_id = ?", scope.DeptID)
		}
	case DataScopeDeptSub:
		deptIDs := scope.DeptIDs
		if len(deptIDs) == 0 && scope.DeptID > 0 {
			deptIDs = []int64{scope.DeptID}
		}
		if len(deptIDs) == 0 {
			db = db.Where("id = ?", scope.UserID)
		} else {
			db = db.Where("dept_id IN ?", deptIDs)
		}
	default:
		db = db.Where("id = ?", scope.UserID)
	}

	if err := datainfra.Paginate(db.Preload("Roles"), page, pageSize, "id DESC", &list, &count); err != nil {
		return nil, 0, err
	}

	users := make([]*User, 0, len(list))
	for i := range list {
		users = append(users, userFromPO(&list[i]))
	}
	s.attachDeptNames(ctx, users)
	return users, count, nil
}

func (s *UserStore) UpdateRoles(ctx context.Context, userID int64, roleIDs []int64) error {
	return s.data.DB(ctx).Transaction(func(tx *gorm.DB) error {
		var userPO model.AdminUserPO
		if err := tx.First(&userPO, userID).Error; err != nil {
			return err
		}
		var roles []model.RolePO
		if len(roleIDs) > 0 {
			if err := tx.Where("id IN ?", roleIDs).Find(&roles).Error; err != nil {
				return err
			}
			if len(roles) != len(roleIDs) {
				return fmt.Errorf("部分角色ID不存在，期望 %d 个，实际找到 %d 个", len(roleIDs), len(roles))
			}
		}
		return tx.Model(&userPO).Association("Roles").Replace(roles)
	})
}

func (s *UserStore) SetPassword(ctx context.Context, id int64, hashedPassword string) error {
	return s.data.DB(ctx).Model(&model.AdminUserPO{}).
		Where("id = ?", id).
		Update("password", hashedPassword).Error
}

func (s *UserStore) UpdateLastLogin(ctx context.Context, id int64, ip string) error {
	now := time.Now()
	return s.data.DB(ctx).Model(&model.AdminUserPO{}).
		Where("id = ?", id).
		Updates(map[string]interface{}{
			"last_login_at": now,
			"last_login_ip": ip,
		}).Error
}

func (s *UserStore) attachDeptNames(ctx context.Context, users []*User) {
	deptIDs := make([]int64, 0)
	seen := make(map[int64]struct{})
	for _, user := range users {
		if user.DeptID <= 0 {
			continue
		}
		if _, ok := seen[user.DeptID]; ok {
			continue
		}
		seen[user.DeptID] = struct{}{}
		deptIDs = append(deptIDs, user.DeptID)
	}
	if len(deptIDs) == 0 {
		return
	}
	var depts []model.DepartmentPO
	if err := s.data.DB(ctx).Where("id IN ?", deptIDs).Find(&depts).Error; err != nil {
		return
	}
	names := make(map[int64]string, len(depts))
	for _, dept := range depts {
		names[dept.ID] = dept.Name
	}
	for _, user := range users {
		user.DeptName = names[user.DeptID]
	}
}

func userFromPO(u *model.AdminUserPO) *User {
	user := &User{
		ID:          u.ID,
		Username:    u.Username,
		Password:    u.Password,
		Nickname:    u.Nickname,
		DeptID:      u.DeptID,
		DeptName:    u.DeptName,
		Email:       u.Email,
		Phone:       u.Phone,
		Avatar:      u.Avatar,
		Status:      u.Status,
		LastLoginAt: u.LastLoginAt,
		LastLoginIP: u.LastLoginIP,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
	for i := range u.Roles {
		user.Roles = append(user.Roles, roleFromPO(&u.Roles[i]))
	}
	return user
}

func userToPO(u *User) *model.AdminUserPO {
	po := &model.AdminUserPO{
		ID:          u.ID,
		Username:    u.Username,
		Password:    u.Password,
		Nickname:    u.Nickname,
		DeptID:      u.DeptID,
		Email:       u.Email,
		Phone:       u.Phone,
		Avatar:      u.Avatar,
		Status:      u.Status,
		LastLoginAt: u.LastLoginAt,
		LastLoginIP: u.LastLoginIP,
	}
	for _, r := range u.Roles {
		po.Roles = append(po.Roles, *roleToPO(r))
	}
	return po
}
