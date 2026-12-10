package server

import (
	"fmt"
	"reflect"
	"strings"

	"go.uber.org/zap"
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
func LogRouteRegistered(log *zap.Logger, method string, fields ...zap.Field) {
	log.Info(RouteRegisteredMessage(method), fields...)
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
func HandlerRouteLogger(log *zap.Logger, name, version string) *zap.Logger {
	return log.Named(name).WithOptions(zap.WithCaller(false)).With(
		zap.String("version", version),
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

// HandlerRoute builds the automatic route or preserves an explicitly unprefixed path.
func HandlerRoute(handler HTTPHandler, base, app string, includeApp bool) (method, path string, err error) {
	method = strings.ToUpper(strings.TrimSpace(handler.Method()))
	rawPath := handler.Path()
	path = strings.TrimSpace(rawPath)
	if method == "" || path == "" {
		return "", "", fmt.Errorf("handler must define a non-empty method and path")
	}
	if raw, ok := handler.(UnprefixedHTTPHandler); ok && raw.Unprefixed() {
		if !strings.HasPrefix(rawPath, "/") {
			return "", "", fmt.Errorf("unprefixed handler path must begin with /")
		}
		return method, rawPath, nil
	}
	version := strings.Trim(strings.TrimSpace(handler.Version()), "/")
	if version == "" {
		return "", "", fmt.Errorf("handler must define a non-empty version")
	}
	if strings.TrimSpace(base) == "" {
		base = "/api"
	}
	prefix := JoinPath(base, version)
	if includeApp {
		prefix = JoinPath(prefix, strings.Trim(strings.TrimSpace(app), "/"))
	}
	return method, JoinPath(prefix, path), nil
}
