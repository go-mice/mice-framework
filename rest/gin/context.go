package restgin

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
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
	return httpserver.WriteJSON(c.gc.Writer, status, payload)
}

func (c *ginContext) NoContent(status int) error {
	c.gc.Status(status)
	c.gc.Writer.WriteHeaderNow()
	return nil
}
