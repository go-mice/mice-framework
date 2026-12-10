package restgin

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type ginContext struct {
	gc *gin.Context
}

func (c *ginContext) Context() context.Context {
	return c.gc.Request.Context()
}

func (c *ginContext) Request() *http.Request {
	return c.gc.Request
}

func (c *ginContext) Param(name string) string {
	return c.gc.Param(name)
}

func (c *ginContext) Query(name string) string {
	return c.gc.Query(name)
}

func (c *ginContext) DefaultQuery(name, defaultValue string) string {
	return c.gc.DefaultQuery(name, defaultValue)
}

func (c *ginContext) Header(name string) string {
	return c.gc.GetHeader(name)
}

func (c *ginContext) SetHeader(key, value string) {
	c.gc.Header(key, value)
}

func (c *ginContext) RequestID() string {
	return c.gc.GetString(contextKeyRequestID)
}

func (c *ginContext) BindJSON(dst any) error {
	return c.gc.ShouldBindJSON(dst)
}

func (c *ginContext) JSON(status int, payload any) error {
	c.gc.JSON(status, payload)
	return nil
}

func (c *ginContext) NoContent(status int) error {
	c.gc.Status(status)
	return nil
}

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

	combined := make([]httpserver.MiddlewareFunc, 0, len(r.middlewares)+len(middlewares))
	combined = append(combined, r.middlewares...)
	combined = append(combined, middlewares...)

	return &ginRouter{
		engine:      r.engine,
		group:       subGroup,
		prefix:      httpserver.JoinPath(r.prefix, prefix),
		logger:      r.logger,
		registryLog: r.registryLog,
		middlewares: combined,
	}
}

func (r *ginRouter) Handle(method, path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	chain := make([]httpserver.MiddlewareFunc, 0, len(r.middlewares)+len(middlewares))
	chain = append(chain, r.middlewares...)
	chain = append(chain, middlewares...)

	finalHandler := handler
	for i := len(chain) - 1; i >= 0; i-- {
		finalHandler = chain[i](finalHandler)
	}

	r.routes().Handle(method, path, func(gc *gin.Context) {
		ctx := &ginContext{gc: gc}
		if err := finalHandler(ctx); err != nil {
			reqLog := logger.FromContext(gc.Request.Context(), r.logger)
			reqLog.Error("http handler returned error",
				zap.String("method", gc.Request.Method),
				zap.String("path", gc.FullPath()),
				zap.Error(err),
			)
			if !gc.Writer.Written() {
				gc.JSON(http.StatusInternalServerError, gin.H{
					"error":      http.StatusText(http.StatusInternalServerError),
					"request_id": ctx.RequestID(),
				})
			}
		}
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
