package restbeego

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"go.uber.org/zap"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

const (
	headerRequestID   = "X-Request-Id"
	headerTraceparent = "traceparent"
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

func wrapHandler(next http.Handler, baseLog *zap.Logger, proxies httpserver.TrustedProxies) http.Handler {
	serverLog := baseLog.Named("http-server").WithOptions(zap.WithCaller(false))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		reqID := strings.TrimSpace(r.Header.Get(headerRequestID))
		if reqID == "" {
			reqID = newRequestID()
		}
		w.Header().Set(headerRequestID, reqID)

		fields := []zap.Field{
			zap.String("request_id", reqID),
		}
		traceparent := strings.TrimSpace(r.Header.Get(headerTraceparent))
		if traceparent != "" {
			fields = append(fields, zap.String("traceparent", traceparent))
			w.Header().Set(headerTraceparent, traceparent)
		}

		reqLog := baseLog.With(fields...)
		accessLog := serverLog.With(fields...)
		route := &requestRoute{path: r.URL.Path}
		ctx := context.WithValue(withRequestID(r.Context(), reqID), routeKey{}, route)
		ctx = logger.WithContext(ctx, reqLog)
		r = r.WithContext(ctx)

		rw := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}

		defer func() {
			if rec := recover(); rec != nil {
				accessLog.Error("http panic recovered",
					zap.Any("panic", rec),
					zap.String("method", r.Method),
					zap.String("path", route.path),
					zap.ByteString("stack", debug.Stack()),
				)
				if !rw.written {
					_ = writeJSON(rw, http.StatusInternalServerError, map[string]any{
						"error":      http.StatusText(http.StatusInternalServerError),
						"request_id": reqID,
					})
				}
			}

			accessFields := []zap.Field{
				zap.String("method", r.Method),
				zap.String("path", route.path),
				zap.Int("status", rw.status),
				zap.Duration("latency", time.Since(start)),
				zap.String("client_ip", proxies.ClientIP(r)),
				zap.Int("bytes", rw.bytes),
			}

			switch {
			case rw.status >= http.StatusInternalServerError:
				accessLog.Error("http request completed", accessFields...)
			case rw.status >= http.StatusBadRequest:
				accessLog.Warn("http request completed", accessFields...)
			default:
				accessLog.Info("http request completed", accessFields...)
			}
		}()

		next.ServeHTTP(rw, r)
	})
}

func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format("20060102150405.000000000")))
	}
	return hex.EncodeToString(b[:])
}
