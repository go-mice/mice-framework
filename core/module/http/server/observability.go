package server

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"github.com/go-mice/mice-framework/core/module/logger"
)

// TraceRequest propagates tracing headers and returns fields for request logs.
func TraceRequest(r *http.Request, responseHeaders http.Header) (string, []logger.Field) {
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
	fields := []logger.Field{logger.String("request_id", requestID)}
	if traceparent := strings.TrimSpace(r.Header.Get("traceparent")); traceparent != "" {
		responseHeaders.Set("traceparent", traceparent)
		fields = append(fields, logger.String("traceparent", traceparent))
	}
	return requestID, fields
}

// LogRequestCompleted records the engine-independent access log fields.
func LogRequestCompleted(log logger.Logger, r *http.Request, path string, status, bytes int, start time.Time, proxies TrustedProxies) {
	fields := []logger.Field{
		logger.String("method", r.Method),
		logger.String("path", path),
		logger.Int("status", status),
		logger.Duration("latency", time.Since(start)),
		logger.String("client_ip", proxies.ClientIP(r)),
		logger.Int("bytes", bytes),
	}
	switch {
	case status >= http.StatusInternalServerError:
		log.Error(r.Context(), "http request completed", fields...)
	case status >= http.StatusBadRequest:
		log.Warn(r.Context(), "http request completed", fields...)
	default:
		log.Info(r.Context(), "http request completed", fields...)
	}
}
