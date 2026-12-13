package restbeego

import (
	"context"
	"net/http"

	beecontext "github.com/beego/beego/v2/server/web/context"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
)

type beegoContext struct {
	bc *beecontext.Context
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
	return httpserver.WriteJSON(c.bc.ResponseWriter, status, payload)
}

func (c *beegoContext) NoContent(status int) error {
	c.bc.ResponseWriter.WriteHeader(status)
	return nil
}
