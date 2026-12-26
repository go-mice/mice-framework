package adapter

import (
	"context"
	"net/http"
	"runtime/debug"
	"time"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

type requestIDKey struct{}
type routeKey struct{}

type requestRoute struct {
	path string
}

func setRoute(ctx context.Context, path string) {
	if route, ok := ctx.Value(routeKey{}).(*requestRoute); ok {
		route.path = path
	}
}

func withRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

func requestIDFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

type statusResponseWriter struct {
	http.ResponseWriter
	status  int
	bytes   int
	written bool
}

func (w *statusResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *statusResponseWriter) WriteHeader(code int) {
	if !w.written {
		w.status = code
		w.written = true
		w.ResponseWriter.WriteHeader(code)
	}
}

func (w *statusResponseWriter) Write(p []byte) (int, error) {
	if !w.written {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += n
	return n, err
}

func wrapHandler(next http.Handler, baseLog logger.Logger, proxies httpserver.TrustedProxies) http.Handler {
	serverLog := baseLog.Named("http-server").WithoutCaller()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		reqID, fields := httpserver.TraceRequest(r, w.Header())

		reqLog := baseLog.With(fields...)
		accessLog := serverLog.With(fields...)
		route := &requestRoute{path: r.URL.Path}
		ctx := context.WithValue(withRequestID(r.Context(), reqID), routeKey{}, route)
		ctx = logger.WithContext(ctx, reqLog)
		r = r.WithContext(ctx)

		rw := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}

		defer func() {
			if rec := recover(); rec != nil {
				accessLog.Error(r.Context(), "http panic recovered",
					logger.Any("panic", rec),
					logger.String("method", r.Method),
					logger.String("path", route.path),
					logger.ByteString("stack", debug.Stack()),
				)
				if !rw.written {
					if err := httpserver.WriteJSON(rw, http.StatusInternalServerError, httpserver.ErrorResponse(reqID)); err != nil {
						accessLog.Error(r.Context(), "http error response failed", logger.Error(err))
					}
				}
			}

			httpserver.LogRequestCompleted(accessLog, r, route.path, rw.status, rw.bytes, start, proxies)
		}()

		next.ServeHTTP(rw, r)
	})
}
