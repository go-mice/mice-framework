package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"sync"
	"time"

	"go.uber.org/fx"

	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/health"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	mqcontracts "github.com/go-mice/mice-framework/core/module/mq"
	streamcontracts "github.com/go-mice/mice-framework/core/module/streams"
)

type Option struct {
	fxOpt fx.Option
}

type App struct {
	inner     *fx.App
	bootState *bootState
}

type bootState struct {
	mu          sync.Mutex
	errorLogged bool
}

func (a *App) Err() error {
	return a.inner.Err()
}

func (a *App) Start(ctx context.Context) error {
	return a.inner.Start(ctx)
}

func (a *App) Stop(ctx context.Context) error {
	return a.inner.Stop(ctx)
}

func (a *App) Run() {
	if err := a.inner.Err(); err != nil {
		if !a.bootState.errorWasLogged() {
			var configErr *config.Error
			if errors.As(err, &configErr) {
				fmt.Fprintf(os.Stderr, "cannot start due to %s\n", configErr)
			} else {
				fmt.Fprintf(os.Stderr, "cannot start: %v\n", err)
			}
		}
		os.Exit(1)
	}
	a.inner.Run()
}

type HTTPHandlers []httpserver.HTTPHandler
type HTTPMiddlewares []httpserver.MiddlewareFunc
type HealthCheckers []health.HealthChecker
type StreamConsumers []streamcontracts.StreamConsumer
type QueueConsumers []mqcontracts.QueueConsumer

func New(opts ...Option) *App {
	return newApp(time.Time{}, opts...)
}

func Run(opts ...Option) {
	newApp(time.Now(), opts...).Run()
}

func newApp(runStart time.Time, opts ...Option) *App {
	contextStart := time.Now()
	if runStart.IsZero() {
		runStart = contextStart
	}

	fxOpts := make([]fx.Option, 0, len(opts)+2)
	fxOpts = append(fxOpts, fx.Logger(log.New(io.Discard, "", 0)))
	bootState := &bootState{}
	fxOpts = append(fxOpts, fx.Supply(&bootTiming{
		runStart:     runStart,
		contextStart: contextStart,
	}, bootState))
	fxOpts = append(fxOpts, coreModule())
	for _, opt := range opts {
		if opt.fxOpt != nil {
			fxOpts = append(fxOpts, opt.fxOpt)
		}
	}
	return &App{inner: fx.New(fxOpts...), bootState: bootState}
}

func (s *bootState) errorWasLogged() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.errorLogged
}
