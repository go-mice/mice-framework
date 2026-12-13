package restgin

import (
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
)

const contextKeyRequestID = "go_mice_request_id"

func requestObservabilityMiddleware(baseLog *zap.Logger, proxies httpserver.TrustedProxies) gin.HandlerFunc {
	serverLog := baseLog.Named("http-server").WithOptions(zap.WithCaller(false))

	return func(gc *gin.Context) {
		start := time.Now()

		reqID, fields := httpserver.TraceRequest(gc.Request, gc.Writer.Header())
		gc.Set(contextKeyRequestID, reqID)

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

		httpserver.LogRequestCompleted(accessLog, gc.Request, routePath, gc.Writer.Status(), bytes, start, proxies)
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
					if err := httpserver.WriteJSON(gc.Writer, http.StatusInternalServerError, httpserver.ErrorResponse(gc.GetString(contextKeyRequestID))); err != nil {
						logger.FromContext(gc.Request.Context(), serverLog).Error("http error response failed", zap.Error(err))
					}
					gc.Abort()
					return
				}
				gc.Abort()
			}
		}()

		gc.Next()
	}
}
