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
	Register(RouteRegistrar) RouteRegistrar
}

// RouteRegistrar collects routes for an HTTP handler. Version or Unversioned
// must be selected before adding routes. Registration errors stop startup.
type RouteRegistrar interface {
	Version(string) RouteRegistrar
	Unversioned() RouteRegistrar
	Method(method, path string, handler HandlerFunc, middlewares ...MiddlewareFunc) RouteRegistrar
	GET(path string, handler HandlerFunc, middlewares ...MiddlewareFunc) RouteRegistrar
	POST(path string, handler HandlerFunc, middlewares ...MiddlewareFunc) RouteRegistrar
	PUT(path string, handler HandlerFunc, middlewares ...MiddlewareFunc) RouteRegistrar
	PATCH(path string, handler HandlerFunc, middlewares ...MiddlewareFunc) RouteRegistrar
	DELETE(path string, handler HandlerFunc, middlewares ...MiddlewareFunc) RouteRegistrar
	OPTIONS(path string, handler HandlerFunc, middlewares ...MiddlewareFunc) RouteRegistrar
	HEAD(path string, handler HandlerFunc, middlewares ...MiddlewareFunc) RouteRegistrar
	routeRegistrar()
}

type NamedHTTPHandler interface {
	HTTPHandler
	HandlerName() string
}
