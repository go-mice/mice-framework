package restgin

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type ginRouter struct {
	engine      *gin.Engine
	group       *gin.RouterGroup
	prefix      string
	logger      *zap.Logger
	registryLog *zap.Logger
	middlewares []httpserver.MiddlewareFunc
}

func newGinRouter(engine *gin.Engine, log *zap.Logger, registryLog *zap.Logger) httpserver.Router {
	if registryLog == nil {
		registryLog = log
	}
	return &ginRouter{
		engine:      engine,
		logger:      log,
		registryLog: registryLog,
	}
}

func (r *ginRouter) routes() gin.IRoutes {
	if r.group != nil {
		return r.group
	}
	return r.engine
}

func (r *ginRouter) Use(middlewares ...httpserver.MiddlewareFunc) {
	r.middlewares = append(r.middlewares, middlewares...)
}

func (r *ginRouter) Group(prefix string, middlewares ...httpserver.MiddlewareFunc) httpserver.Router {
	var subGroup *gin.RouterGroup
	if r.group != nil {
		subGroup = r.group.Group(prefix)
	} else {
		subGroup = r.engine.Group(prefix)
	}

	return &ginRouter{
		engine:      r.engine,
		group:       subGroup,
		prefix:      httpserver.JoinPath(r.prefix, prefix),
		logger:      r.logger,
		registryLog: r.registryLog,
		middlewares: httpserver.CombineMiddleware(r.middlewares, middlewares),
	}
}

func (r *ginRouter) Handle(method, path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	finalHandler := httpserver.Chain(handler, r.middlewares, middlewares)

	r.routes().Handle(method, path, func(gc *gin.Context) {
		ctx := &ginContext{gc: gc}
		httpserver.Execute(ctx, finalHandler, gc.Writer.Written, gc.FullPath(), logger.FromContext(gc.Request.Context(), r.logger))
	})

	httpserver.LogRouteRegistered(r.registryLog, method,
		zap.String("path", httpserver.JoinPath(r.prefix, path)),
	)
}

func (r *ginRouter) GET(path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	r.Handle(http.MethodGet, path, handler, middlewares...)
}

func (r *ginRouter) POST(path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	r.Handle(http.MethodPost, path, handler, middlewares...)
}

func (r *ginRouter) PUT(path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	r.Handle(http.MethodPut, path, handler, middlewares...)
}

func (r *ginRouter) PATCH(path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	r.Handle(http.MethodPatch, path, handler, middlewares...)
}

func (r *ginRouter) DELETE(path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	r.Handle(http.MethodDelete, path, handler, middlewares...)
}
