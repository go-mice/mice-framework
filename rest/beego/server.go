package restbeego

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"

	"github.com/go-mice/mice-framework/core"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type Server struct {
	cfg        *ServerConfig
	handler    http.Handler
	httpServer *http.Server
	logger     logger.Logger

	mu        sync.RWMutex
	boundAddr string
}

func NewServer(lc lifecycle.Lifecycle, cfg *ServerConfig, handler http.Handler, log logger.Logger) *Server {
	httpSrv := httpserver.NewServer(cfg.Addr(), handler, cfg.ReadTimeout, cfg.WriteTimeout, cfg.IdleTimeout)

	srv := &Server{
		cfg:        cfg,
		handler:    handler,
		httpServer: httpSrv,
		logger:     log,
		boundAddr:  cfg.Addr(),
	}

	serverLog := log.Named("http-server").WithoutCaller()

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

			serverLog.Info(ctx, "http server listening",
				logger.String("addr", ln.Addr().String()),
				logger.String("mode", cfg.Mode),
			)

			go func() {
				if serveErr := httpSrv.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
					serverLog.Error(context.Background(), "http server exited unexpectedly", logger.Error(serveErr))
				}
			}()
			return nil
		},
		OnStop: func(ctx context.Context) error {
			shutdownCtx, cancel := context.WithTimeout(ctx, cfg.ShutdownTimeout)
			defer cancel()

			done := core.BeginShutdown(serverLog, "rest-beego/http-server",
				logger.String("addr", srv.Addr()),
				logger.Duration("timeout", cfg.ShutdownTimeout),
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
