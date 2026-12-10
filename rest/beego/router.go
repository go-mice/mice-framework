package restbeego

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/beego/beego/v2/server/web"
	beecontext "github.com/beego/beego/v2/server/web/context"
	"go.uber.org/zap"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type beegoContext struct {
	bc      *beecontext.Context
	written bool
}

func (c *beegoContext) Context() context.Context {
	return c.bc.Request.Context()
}

func (c *beegoContext) Request() *http.Request {
	return c.bc.Request
}

func (c *beegoContext) Param(name string) string {
	if v := c.bc.Input.Param(":" + name); v != "" {
		return v
	}
	return c.bc.Input.Param(name)
}

func (c *beegoContext) Query(name string) string {
	return c.bc.Input.Query(name)
}

func (c *beegoContext) DefaultQuery(name, defaultValue string) string {
	if values, ok := c.bc.Request.URL.Query()[name]; ok && len(values) > 0 {
		return values[0]
	}
	return defaultValue
}

func (c *beegoContext) Header(name string) string {
	return c.bc.Request.Header.Get(name)
}

func (c *beegoContext) SetHeader(key, value string) {
	c.bc.ResponseWriter.Header().Set(key, value)
}

func (c *beegoContext) RequestID() string {
	return requestIDFromContext(c.bc.Request.Context())
}

func (c *beegoContext) BindJSON(dst any) error {
	return httpserver.BindJSON(c.bc.Request.Body, dst)
}

func (c *beegoContext) JSON(status int, payload any) error {
	c.written = true
	return writeJSON(c.bc.ResponseWriter, status, payload)
}

func (c *beegoContext) NoContent(status int) error {
	c.written = true
	c.bc.ResponseWriter.WriteHeader(status)
	return nil
}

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
	combined := make([]httpserver.MiddlewareFunc, 0, len(r.middlewares)+len(middlewares))
	combined = append(combined, r.middlewares...)
	combined = append(combined, middlewares...)

	return &beegoRouter{
		reg:         r.reg,
		prefix:      httpserver.JoinPath(r.prefix, prefix),
		logger:      r.logger,
		registryLog: r.registryLog,
		middlewares: combined,
	}
}

func (r *beegoRouter) Handle(method, path string, handler httpserver.HandlerFunc, middlewares ...httpserver.MiddlewareFunc) {
	chain := make([]httpserver.MiddlewareFunc, 0, len(r.middlewares)+len(middlewares))
	chain = append(chain, r.middlewares...)
	chain = append(chain, middlewares...)

	finalHandler := handler
	for i := len(chain) - 1; i >= 0; i-- {
		finalHandler = chain[i](finalHandler)
	}

	fullPath := httpserver.JoinPath(r.prefix, path)
	r.reg.AddMethod(method, fullPath, func(bc *beecontext.Context) {
		setRoute(bc.Request.Context(), fullPath)
		ctx := &beegoContext{bc: bc}
		if err := finalHandler(ctx); err != nil {
			reqLog := logger.FromContext(bc.Request.Context(), r.logger)
			reqLog.Error("http handler returned error",
				zap.String("method", bc.Request.Method),
				zap.String("path", fullPath),
				zap.Error(err),
			)
			if !ctx.written {
				_ = writeJSON(bc.ResponseWriter, http.StatusInternalServerError, map[string]any{
					"error":      http.StatusText(http.StatusInternalServerError),
					"request_id": ctx.RequestID(),
				})
			}
		}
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

func writeJSON(w http.ResponseWriter, status int, payload any) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, err = w.Write(body)
	return err
}
