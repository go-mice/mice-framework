package server

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"go.uber.org/zap"
)

// TraceRequest propagates tracing headers and returns fields for request logs.
func TraceRequest(r *http.Request, responseHeaders http.Header) (string, []zap.Field) {
	requestID := strings.TrimSpace(r.Header.Get("X-Request-Id"))
	if requestID == "" {
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			requestID = hex.EncodeToString([]byte(time.Now().Format("20060102150405.000000000")))
		} else {
			requestID = hex.EncodeToString(b[:])
		}
	}
	responseHeaders.Set("X-Request-Id", requestID)
	fields := []zap.Field{zap.String("request_id", requestID)}
	if traceparent := strings.TrimSpace(r.Header.Get("traceparent")); traceparent != "" {
		responseHeaders.Set("traceparent", traceparent)
		fields = append(fields, zap.String("traceparent", traceparent))
	}
	return requestID, fields
}

// LogRequestCompleted records the engine-independent access log fields.
func LogRequestCompleted(log *zap.Logger, r *http.Request, path string, status, bytes int, start time.Time, proxies TrustedProxies) {
	fields := []zap.Field{
		zap.String("method", r.Method),
		zap.String("path", path),
		zap.Int("status", status),
		zap.Duration("latency", time.Since(start)),
		zap.String("client_ip", proxies.ClientIP(r)),
		zap.Int("bytes", bytes),
	}
	switch {
	case status >= http.StatusInternalServerError:
		log.Error("http request completed", fields...)
	case status >= http.StatusBadRequest:
		log.Warn("http request completed", fields...)
	default:
		log.Info("http request completed", fields...)
	}
}
