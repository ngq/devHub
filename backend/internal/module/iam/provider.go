package iam

import "github.com/google/wire"

// ProviderSet IAM 模块 Wire 依赖集合。
var ProviderSet = wire.NewSet(
	NewUserStore,
	NewDepartmentStore,
	NewRoleStore,
	NewMenuStore,
	NewButtonStore,
	NewAPIStore,
	NewPATStore,
	NewTokenBlacklistStore,
	NewAuthService,
	NewUserService,
	NewRoleService,
	NewAuthHandler,
	NewUserHandler,
	NewDepartmentHandler,
	NewRoleHandler,
	NewMenuHandler,
	NewButtonHandler,
	NewAPIHandler,
	NewPATHandler,
)
