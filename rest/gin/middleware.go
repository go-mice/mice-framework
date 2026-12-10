package restgin

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

const (
	headerRequestID   = "X-Request-Id"
	headerTraceparent = "traceparent"

	contextKeyRequestID = "go_mice_request_id"
)

func requestObservabilityMiddleware(baseLog *zap.Logger, proxies httpserver.TrustedProxies) gin.HandlerFunc {
	serverLog := baseLog.Named("http-server").WithOptions(zap.WithCaller(false))

	return func(gc *gin.Context) {
		start := time.Now()

		reqID := strings.TrimSpace(gc.GetHeader(headerRequestID))
		if reqID == "" {
			reqID = newRequestID()
		}
		gc.Set(contextKeyRequestID, reqID)
		gc.Header(headerRequestID, reqID)

		fields := []zap.Field{
			zap.String("request_id", reqID),
		}
		traceparent := strings.TrimSpace(gc.GetHeader(headerTraceparent))
		if traceparent != "" {
			fields = append(fields, zap.String("traceparent", traceparent))
			gc.Header(headerTraceparent, traceparent)
		}

		reqLog := baseLog.With(fields...)
		accessLog := serverLog.With(fields...)
		ctx := logger.WithContext(gc.Request.Context(), reqLog)
		gc.Request = gc.Request.WithContext(ctx)

		gc.Next()

		routePath := gc.FullPath()
		if routePath == "" {
			routePath = gc.Request.URL.Path
		}

		bytes := gc.Writer.Size()
		if bytes < 0 {
			bytes = 0
		}

		status := gc.Writer.Status()
		accessFields := []zap.Field{
			zap.String("method", gc.Request.Method),
			zap.String("path", routePath),
			zap.Int("status", status),
			zap.Duration("latency", time.Since(start)),
			zap.String("client_ip", proxies.ClientIP(gc.Request)),
			zap.Int("bytes", bytes),
		}

		switch {
		case status >= http.StatusInternalServerError:
			accessLog.Error("http request completed", accessFields...)
		case status >= http.StatusBadRequest:
			accessLog.Warn("http request completed", accessFields...)
		default:
			accessLog.Info("http request completed", accessFields...)
		}
	}
}

func recoveryMiddleware(baseLog *zap.Logger) gin.HandlerFunc {
	serverLog := baseLog.Named("http-server").WithOptions(zap.WithCaller(false))

	return func(gc *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				logger.FromContext(gc.Request.Context(), serverLog).Named("http-server").WithOptions(zap.WithCaller(false)).Error("http panic recovered",
					zap.Any("panic", rec),
					zap.String("method", gc.Request.Method),
					zap.String("path", gc.Request.URL.Path),
					zap.ByteString("stack", debug.Stack()),
				)
				if !gc.Writer.Written() {
					gc.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
						"error":      http.StatusText(http.StatusInternalServerError),
						"request_id": gc.GetString(contextKeyRequestID),
					})
					return
				}
				gc.Abort()
			}
		}()

		gc.Next()
	}
}

func newRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format("20060102150405.000000000")))
	}
	return hex.EncodeToString(b[:])
}
