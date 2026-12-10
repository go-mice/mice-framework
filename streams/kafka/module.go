package streamskafka

import (
	"github.com/go-mice/mice-framework/core"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
)

func Module() core.Option {
	return core.Module(
		"streams-kafka",
		core.Provide(
			NewConfig,
			NewPublisher,
			func(p *Publisher) streamcontracts.StreamPublisher { return p },
			NewEngine,
		),
		core.AsHealthChecker(NewHealthChecker),
		core.Invoke(func(*Engine) {}),
	)
}
