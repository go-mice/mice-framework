package lifecycle

import "context"

type Hook struct {
	OnStart func(context.Context) error
	OnStop  func(context.Context) error
}

type Lifecycle interface {
	Append(Hook)
}

type Shutdowner interface {
	Shutdown() error
}
