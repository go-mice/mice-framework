package server

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"strings"

	"github.com/go-mice/mice-framework/core/module/logger"
)

// routeVerbWidth fits the longest standard HTTP method (CONNECT, OPTIONS).
const routeVerbWidth = 7

// RouteRegisteredMessage returns the route registration message with the verb padded
// to a fixed width so the message column stays aligned in console output.
func RouteRegisteredMessage(method string) string {
	return fmt.Sprintf("%-*s route registered", routeVerbWidth, strings.ToLower(strings.TrimSpace(method)))
}

// LogRouteRegistered emits the aligned route registration message with the
// structured fields (handler, version, path, ...) kept at the end.
func LogRouteRegistered(log logger.Logger, method string, fields ...logger.Field) {
	log.Info(context.Background(), RouteRegisteredMessage(method), fields...)
}

// HandlerName returns the handler's explicit name or its concrete type name.
func HandlerName(handler HTTPHandler) string {
	if named, ok := handler.(NamedHTTPHandler); ok {
		if name := named.HandlerName(); name != "" {
			return name
		}
	}
	t := reflect.TypeOf(handler)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil {
		return "unknown"
	}
	if t.Name() != "" {
		return t.Name()
	}
	return t.String()
}

// HandlerRouteLogger uses the handler name as the registration log origin.
func HandlerRouteLogger(log logger.Logger, name, version string) logger.Logger {
	return log.Named(name).WithoutCaller().With(
		logger.String("version", version),
	)
}

func JoinPath(prefix, routePath string) string {
	left := strings.TrimRight(prefix, "/")
	right := strings.TrimLeft(routePath, "/")
	if left == "" {
		return "/" + right
	}
	if !strings.HasPrefix(left, "/") {
		left = "/" + left
	}
	if right == "" {
		return left
	}
	return left + "/" + right
}

var routeVersion = regexp.MustCompile(`^v[0-9]+(\.[0-9]+){0,2}$`)

// RouteConfigError describes an invalid automatic route declaration.
type RouteConfigError struct {
	HandlerName string
	Version     string
}

func (e *RouteConfigError) Error() string {
	return fmt.Sprintf(
		"cannot register %s: invalid route version %q (expected a numeric version like \"v1\", \"v1.0\", or \"v1.0.1\" without tags or wildcards)",
		e.HandlerName,
		e.Version,
	)
}

type routeDeclaration struct {
	method, path, version string
	handler               HandlerFunc
	middlewares           []MiddlewareFunc
}

type routeRegistrar struct {
	base, app   string
	handlerName string
	includeApp  bool
	version     string
	selected    bool
	err         error
	routes      []routeDeclaration
}

func (*routeRegistrar) routeRegistrar() {}

func (r *routeRegistrar) Version(v string) RouteRegistrar {
	if !routeVersion.MatchString(v) && r.err == nil {
		r.err = &RouteConfigError{HandlerName: r.handlerName, Version: v}
	}
	r.version, r.selected = v, true
	return r
}

func (r *routeRegistrar) Unversioned() RouteRegistrar {
	r.version, r.selected = "", true
	return r
}

func (r *routeRegistrar) Method(method, path string, handler HandlerFunc, middlewares ...MiddlewareFunc) RouteRegistrar {
	if r.err != nil {
		return r
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete,
		http.MethodOptions, http.MethodHead, http.MethodConnect, http.MethodTrace:
	default:
		r.err = fmt.Errorf("unsupported HTTP method %q", method)
		return r
	}
	if !r.selected || path == "" || strings.TrimSpace(path) != path || handler == nil {
		r.err = fmt.Errorf("route %s %q requires a version (or Unversioned), a path and a handler", method, path)
		return r
	}
	if r.version == "" {
		if !strings.HasPrefix(path, "/") {
			r.err = fmt.Errorf("unversioned route path %q must begin with /", path)
			return r
		}
	} else {
		base := r.base
		if strings.TrimSpace(base) == "" {
			base = "/api"
		}
		prefix := JoinPath(base, r.version)
		if r.includeApp {
			prefix = JoinPath(prefix, strings.Trim(strings.TrimSpace(r.app), "/"))
		}
		path = JoinPath(prefix, path)
	}
	r.routes = append(r.routes, routeDeclaration{method, path, r.version, handler, append([]MiddlewareFunc(nil), middlewares...)})
	return r
}

func (r *routeRegistrar) GET(p string, h HandlerFunc, m ...MiddlewareFunc) RouteRegistrar {
	return r.Method(http.MethodGet, p, h, m...)
}
func (r *routeRegistrar) POST(p string, h HandlerFunc, m ...MiddlewareFunc) RouteRegistrar {
	return r.Method(http.MethodPost, p, h, m...)
}
func (r *routeRegistrar) PUT(p string, h HandlerFunc, m ...MiddlewareFunc) RouteRegistrar {
	return r.Method(http.MethodPut, p, h, m...)
}
func (r *routeRegistrar) PATCH(p string, h HandlerFunc, m ...MiddlewareFunc) RouteRegistrar {
	return r.Method(http.MethodPatch, p, h, m...)
}
func (r *routeRegistrar) DELETE(p string, h HandlerFunc, m ...MiddlewareFunc) RouteRegistrar {
	return r.Method(http.MethodDelete, p, h, m...)
}
func (r *routeRegistrar) OPTIONS(p string, h HandlerFunc, m ...MiddlewareFunc) RouteRegistrar {
	return r.Method(http.MethodOptions, p, h, m...)
}
func (r *routeRegistrar) HEAD(p string, h HandlerFunc, m ...MiddlewareFunc) RouteRegistrar {
	return r.Method(http.MethodHead, p, h, m...)
}

// RegisterHandler validates all declarations before registering them with the adapter.
func RegisterHandler(handler HTTPHandler, base, app string, includeApp bool, router func(version string) Router) error {
	r := &routeRegistrar{base: base, app: app, includeApp: includeApp, handlerName: HandlerName(handler)}
	result := handler.Register(r)
	if r.err != nil {
		return r.err
	}
	if returned, ok := result.(*routeRegistrar); !ok || returned != r {
		return fmt.Errorf("handler must return its route registrar")
	}
	if len(r.routes) == 0 {
		return fmt.Errorf("handler must register at least one route")
	}
	for _, route := range r.routes {
		router(route.version).Handle(route.method, route.path, route.handler, route.middlewares...)
	}
	return nil
}

// RegisterHandlers registers automatic handlers and identifies invalid ones.
func RegisterHandlers(handlers []HTTPHandler, base, app string, includeApp bool, router func(name, version string) Router) error {
	for _, handler := range handlers {
		if handler == nil {
			continue
		}
		name := HandlerName(handler)
		if err := RegisterHandler(handler, base, app, includeApp, func(version string) Router {
			return router(name, version)
		}); err != nil {
			return err
		}
	}
	return nil
}
