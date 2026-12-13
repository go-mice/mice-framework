package restbeego

import (
	"net/http"

	"github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
	"go.uber.org/zap"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type beegoRouter struct {
	reg         *web.ControllerRegister
	prefix      string
	logger      *zap.Logger
	registryLog *zap.Logger
	middlewares []httpserver.MiddlewareFunc
}

func newBeegoRouter(reg *web.ControllerRegister, log *zap.Logger, registryLog *zap.Logger) httpserver.Router {
	if registryLog == nil {
		registryLog = log
	}
	return &beegoRouter{
		reg:         reg,
		logger:      log,
		registryLog: registryLog,
	}
}

func (r *beegoRouter) Use(middlewares ...httpserver.MiddlewareFunc) {
	r.middlewares = append(r.middlewares, middlewares...)
}

func (r *beegoRouter) Group(prefix string, middlewares ...httpserver.MiddlewareFunc) httpserver.Router {
	return &beegoRouter{
		reg:         r.reg,
		prefix:      httpserver.JoinPath(r.prefix, prefix),
		logger:      r.logger,
		registryLog: r.registryLog,
		middlewares: httpserver.CombineMiddleware(r.middlewares, middlewares),
	}
}

func (r *beegoRouter) Handle(method, path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	finalHandler := httpserver.Chain(handler, r.middlewares, middlewares)

	fullPath := httpserver.JoinPath(r.prefix, path)
	r.reg.AddMethod(method, fullPath, func(bc *beecontext.Context) {
		setRoute(bc.Request.Context(), fullPath)
		ctx := &beegoContext{bc: bc}
		httpserver.Execute(ctx, finalHandler, func() bool { return bc.ResponseWriter.Started }, fullPath, logger.FromContext(bc.Request.Context(), r.logger))
	})

	httpserver.LogRouteRegistered(r.registryLog, method,
		zap.String("path", fullPath),
	)
}

func (r *beegoRouter) GET(path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	r.Handle(http.MethodGet, path, handler, middlewares...)
}

func (r *beegoRouter) POST(path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	r.Handle(http.MethodPost, path, handler, middlewares...)
}

func (r *beegoRouter) PUT(path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	r.Handle(http.MethodPut, path, handler, middlewares...)
}

func (r *beegoRouter) PATCH(path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	r.Handle(http.MethodPatch, path, handler, middlewares...)
}

func (r *beegoRouter) DELETE(path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	r.Handle(http.MethodDelete, path, handler, middlewares...)
}
