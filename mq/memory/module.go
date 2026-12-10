package mqmemory

import (
	"github.com/go-mice/mice-framework/core"
	mqcontracts "github.com/go-mice/mice-framework/core/module/mq"
)

func Module() core.Option {
	return core.Module(
		"mq-memory",
		core.Provide(
			NewConfig,
			NewBroker,
			func(b *Broker) mqcontracts.QueuePublisher { return b },
		),
		core.AsHealthChecker(NewHealthChecker),
		core.Invoke(RegisterConsumers),
	)
}
