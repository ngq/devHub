package iam

import (
	"context"

	"github.com/ngq/admin-platform/internal/pkg/errors"
)

// UserService 承载用户领域复杂逻辑（数据权限计算、密码复杂度校验与哈希、创建防重）。
type UserService struct {
	userStore   *UserStore
	roleStore   *RoleStore
	deptStore   *DepartmentStore
	paramReader SysParamReader
}

func NewUserService(
	userStore *UserStore,
	roleStore *RoleStore,
	deptStore *DepartmentStore,
	paramReader SysParamReader,
) *UserService {
	return &UserService{
		userStore:   userStore,
		roleStore:   roleStore,
		deptStore:   deptStore,
		paramReader: paramReader,
	}
}

func (s *UserService) Create(ctx context.Context, user *User) error {
	existing, err := s.userStore.GetByUsername(ctx, user.Username)
	if err == nil && existing != nil {
		return errors.UserAlreadyExists()
	}

	if err := validatePasswordComplexity(ctx, s.paramReader, user.Password); err != nil {
		return err
	}

	hashedPwd, err := HashPassword(user.Password)
	if err != nil {
		return errors.InternalError("密码哈希失败")
	}
	user.Password = hashedPwd

	return s.userStore.Create(ctx, user)
}

func (s *UserService) GetByID(ctx context.Context, id int64) (*User, error) {
	user, err := s.userStore.GetByID(ctx, id)
	if err != nil {
		return nil, errors.UserNotFound()
	}
	return user, nil
}

func (s *UserService) ListByCurrentUserScope(ctx context.Context, currentUserID int64, page, pageSize int, username, status string, deptID int64) ([]*User, int64, error) {
	currentUser, err := s.userStore.GetByID(ctx, currentUserID)
	if err != nil {
		return nil, 0, errors.UserNotFound()
	}
	roles, err := s.roleStore.GetByUserID(ctx, currentUserID)
	if err != nil {
		return nil, 0, err
	}

	dataScope := widestDataScope(roles)
	scope := DataPermissionScope{
		DataScope: dataScope,
		UserID:    currentUserID,
		DeptID:    currentUser.DeptID,
	}

	if dataScope == DataScopeDeptSub && currentUser.DeptID > 0 && s.deptStore != nil {
		deptIDs, err := s.deptStore.GetDescendantIDs(ctx, currentUser.DeptID)
		if err != nil {
			return nil, 0, err
		}
		scope.DeptIDs = deptIDs
	}

	if dataScope != DataScopeAll && s.deptStore != nil {
		managedDeptIDs, err := s.deptStore.GetManagedDeptIDs(ctx, currentUserID)
		if err != nil {
			return nil, 0, err
		}
		if len(managedDeptIDs) > 0 {
			scope.DataScope = DataScopeDeptSub
			scope.DeptIDs = mergeDeptIDs(scope.DeptIDs, managedDeptIDs)
			for _, managedID := range managedDeptIDs {
				descendantIDs, err := s.deptStore.GetDescendantIDs(ctx, managedID)
				if err != nil {
					return nil, 0, err
				}
				scope.DeptIDs = mergeDeptIDs(scope.DeptIDs, descendantIDs)
			}
		}
	}

	return s.userStore.ListByDataScope(ctx, page, pageSize, username, status, deptID, scope)
}

func (s *UserService) ResetPassword(ctx context.Context, userID int64, newPassword string) error {
	if err := validatePasswordComplexity(ctx, s.paramReader, newPassword); err != nil {
		return err
	}
	hashedPwd, err := HashPassword(newPassword)
	if err != nil {
		return errors.InternalError("密码哈希失败")
	}
	return s.userStore.SetPassword(ctx, userID, hashedPwd)
}

func mergeDeptIDs(base, extra []int64) []int64 {
	seen := make(map[int64]struct{}, len(base)+len(extra))
	result := make([]int64, 0, len(base)+len(extra))
	for _, id := range append(base, extra...) {
		if id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}
