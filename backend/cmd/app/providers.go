package main

import (
	"github.com/casbin/casbin/v2"
	"github.com/mojocn/base64Captcha"
	"github.com/ngq/admin-platform/internal/middleware"
	"github.com/ngq/admin-platform/internal/module/iam"
	"github.com/ngq/admin-platform/internal/module/setup"
	"github.com/ngq/admin-platform/internal/pkg/datainfra"
	"github.com/ngq/admin-platform/internal/router"
	gorp "github.com/ngq/gorp"
	datacontract "github.com/ngq/gorp/framework/contract/data"
	securitycontract "github.com/ngq/gorp/framework/contract/security"
)

// AppContainer Wire 装配后的应用顶层依赖容器。
type AppContainer struct {
	Data           *datainfra.Data
	Routes         *router.RouteRegistry
	RoleSvc        *iam.RoleService
	TokenBlacklist middleware.TokenBlacklistChecker
	OpLogWriter    middleware.OperationLogWriter
	PATAuth        middleware.PATAuthenticator
}

func newAppContainer(
	data *datainfra.Data,
	routes *router.RouteRegistry,
	roleSvc *iam.RoleService,
	tokenBlacklist middleware.TokenBlacklistChecker,
	opLogWriter middleware.OperationLogWriter,
	patAuth middleware.PATAuthenticator,
) *AppContainer {
	return &AppContainer{
		Data:           data,
		Routes:         routes,
		RoleSvc:        roleSvc,
		TokenBlacklist: tokenBlacklist,
		OpLogWriter:    opLogWriter,
		PATAuth:        patAuth,
	}
}

func provideDataInfra(rt *gorp.HTTPRuntime) *datainfra.Data {
	casbinModelPath := ""
	if rt.Config != nil {
		casbinModelPath = rt.Config.GetString("casbin.model_path")
	}
	return datainfra.NewData(rt.DB, casbinModelPath)
}

func provideCasbinEnforcer(d *datainfra.Data) *casbin.SyncedEnforcer {
	return d.Casbin
}

func provideJWTService(rt *gorp.HTTPRuntime) securitycontract.JWTService {
	return rt.JWT
}

func provideRedis(rt *gorp.HTTPRuntime) datacontract.Redis {
	return rt.Redis
}

func provideCaptchaStore(redis datacontract.Redis) base64Captcha.Store {
	return iam.NewRedisCaptchaStore(redis)
}

func provideSetupOptions(rt *gorp.HTTPRuntime) setup.Options {
	activeDriver := ""
	activeDSN := ""
	if rt.Config != nil {
		activeDriver = rt.Config.GetString("database.driver")
		activeDSN = rt.Config.GetString("database.dsn")
	}
	return setup.Options{
		Initialized:  true,
		ActiveDriver: activeDriver,
		ActiveDSN:    activeDSN,
	}
}
