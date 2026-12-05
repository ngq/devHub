//go:build wireinject

package main

import (
	"github.com/google/wire"
	"github.com/ngq/admin-platform/internal/middleware"
	"github.com/ngq/admin-platform/internal/module/audit"
	"github.com/ngq/admin-platform/internal/module/iam"
	"github.com/ngq/admin-platform/internal/module/system"
	"github.com/ngq/admin-platform/internal/router"
	gorp "github.com/ngq/gorp"
)

func initApp(rt *gorp.HTTPRuntime) *AppContainer {
	wire.Build(
		provideDataInfra,
		provideCasbinEnforcer,
		provideJWTService,
		provideRedis,
		provideCaptchaStore,
		provideSetupOptions,
		router.ProviderSet,
		wire.Bind(new(iam.SysParamReader), new(*system.ParamStore)),
		wire.Bind(new(iam.LoginLogRecorder), new(*audit.LoginLogStore)),
		wire.Bind(new(middleware.TokenBlacklistChecker), new(*iam.TokenBlacklistStore)),
		wire.Bind(new(middleware.OperationLogWriter), new(*audit.OperationLogStore)),
		wire.Bind(new(middleware.PATAuthenticator), new(*iam.PATStore)),
		newAppContainer,
	)
	return nil
}
