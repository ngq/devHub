package audit

import "github.com/google/wire"

// ProviderSet 审计模块 Wire 依赖集合。
var ProviderSet = wire.NewSet(
	NewOperationLogStore,
	NewLoginLogStore,
	NewErrorLogStore,
	NewOperationLogHandler,
	NewLoginLogHandler,
	NewErrorLogHandler,
)
