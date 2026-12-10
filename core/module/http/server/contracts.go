package server

import (
	"context"
	"net/http"
)

type HandlerFunc func(Context) error

type MiddlewareFunc func(HandlerFunc) HandlerFunc

// Context is the HTTP boundary exposed to transport handlers. Application
// services can depend on smaller, transport-independent interfaces.
type Context interface {
	Context() context.Context
	Request() *http.Request
	Param(name string) string
	Query(name string) string
	DefaultQuery(name, defaultValue string) string
	Header(name string) string
	SetHeader(key, value string)
	RequestID() string
	BindJSON(dst any) error
	JSON(status int, payload any) error
	NoContent(status int) error
}

// Router.Use affects routes subsequently registered on that router and groups
// created after the call; it does not change already-registered routes.
type Router interface {
	Handle(method, path string, handler HandlerFunc, middlewares ...MiddlewareFunc)
	GET(path string, handler HandlerFunc, middlewares ...MiddlewareFunc)
	POST(path string, handler HandlerFunc, middlewares ...MiddlewareFunc)
	PUT(path string, handler HandlerFunc, middlewares ...MiddlewareFunc)
	PATCH(path string, handler HandlerFunc, middlewares ...MiddlewareFunc)
	DELETE(path string, handler HandlerFunc, middlewares ...MiddlewareFunc)
	Group(prefix string, middlewares ...MiddlewareFunc) Router
	Use(middlewares ...MiddlewareFunc)
}

// HTTPHandler is an adapter at the HTTP boundary, not a required application
// layer or a dependency for domain services.
type HTTPHandler interface {
	Version() string
	Method() string
	Path() string
	Handle(ctx Context) error
}

// UnprefixedHTTPHandler opts an automatic handler out of the versioned prefix.
// Its Path must start with "/" and is registered exactly as provided.
type UnprefixedHTTPHandler interface {
	HTTPHandler
	Unprefixed() bool
}

type NamedHTTPHandler interface {
	HTTPHandler
	HandlerName() string
}
