package mqrabbitmq

import (
	"github.com/go-mice/mice-framework/core"
	mqcontracts "github.com/go-mice/mice-framework/core/module/mq"
)

func Module() core.Option {
	return core.Module(
		"mq-rabbitmq",
		core.Provide(
			NewConfig,
			NewEngine,
			func(e *Engine) mqcontracts.QueuePublisher { return e },
		),
		core.AsHealthChecker(NewHealthChecker),
		core.Invoke(RegisterConsumers),
	)
}
