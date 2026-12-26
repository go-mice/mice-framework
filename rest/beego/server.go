package restbeego

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"

	"go.uber.org/zap"

	"github.com/go-mice/mice-framework/core"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
)

type Server struct {
	cfg        *ServerConfig
	handler    http.Handler
	httpServer *http.Server
	logger     *zap.Logger

	mu        sync.RWMutex
	boundAddr string
}

func NewServer(lc lifecycle.Lifecycle, cfg *ServerConfig, handler http.Handler, log *zap.Logger) *Server {
	httpSrv := httpserver.NewServer(cfg.Addr(), handler, cfg.ReadTimeout, cfg.WriteTimeout, cfg.IdleTimeout)

	srv := &Server{
		cfg:        cfg,
		handler:    handler,
		httpServer: httpSrv,
		logger:     log,
		boundAddr:  cfg.Addr(),
	}

	serverLog := log.Named("http-server").WithOptions(zap.WithCaller(false))

	lc.Append(lifecycle.Hook{
		OnStart: func(ctx context.Context) error {
			var lcListen net.ListenConfig
			ln, err := lcListen.Listen(ctx, "tcp", cfg.Addr())
			if err != nil {
				return fmt.Errorf("rest/beego: listen on %s: %w", cfg.Addr(), err)
			}

			srv.mu.Lock()
			srv.boundAddr = ln.Addr().String()
			srv.mu.Unlock()

			serverLog.Info("http server listening",
				zap.String("addr", ln.Addr().String()),
				zap.String("mode", cfg.Mode),
			)

			go func() {
				if serveErr := httpSrv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
					serverLog.Error("http server exited unexpectedly", zap.Error(serveErr))
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			shutdownCtx, cancel := context.WithTimeout(ctx, cfg.ShutdownTimeout)
			defer cancel()

			done := core.BeginShutdown(serverLog, "rest-beego/http-server",
				zap.String("addr", srv.Addr()),
				zap.Duration("timeout", cfg.ShutdownTimeout),
			)
			if err := httpSrv.Shutdown(shutdownCtx); err != nil {
				err = fmt.Errorf("rest/beego: graceful shutdown: %w", err)
				done(err)
				return err
			}
			done(nil)
			return nil
		},
	})

	return srv
}

func (s *Server) Handler() http.Handler {
	return s.handler
}

func (s *Server) Addr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.boundAddr
}
