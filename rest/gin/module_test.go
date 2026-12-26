package restgin_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/health"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/logger"
	restgin "github.com/go-mice/mice-framework/rest/gin"
)

type testRootConfig struct {
	App    config.AppConfig     `mapstructure:"app"`
	Server restgin.ServerConfig `mapstructure:"server"`
}

type testItemHandler struct {
	log logger.Logger
}

func newTestItemHandler(log logger.Logger) *testItemHandler {
	return &testItemHandler{log: log}
}

func (h *testItemHandler) Register(r httpserver.RouteRegistrar) httpserver.RouteRegistrar {
	return r.Version("v1").GET("items/:id", h.Handle)
}

func (h *testItemHandler) Handle(ctx httpserver.Context) error {
	h.log.Info(ctx.Context(), "item lookup", logger.String("item_id", ctx.Param("id")))

	return ctx.JSON(http.StatusOK, map[string]any{
		"id":         ctx.Param("id"),
		"q":          ctx.Query("q"),
		"request_id": ctx.RequestID(),
	})
}

type testPanicHandler struct{}

var (
	_ httpserver.HTTPHandler = (*testItemHandler)(nil)
	_ httpserver.HTTPHandler = (*testPanicHandler)(nil)
)

func newTestPanicHandler() *testPanicHandler { return &testPanicHandler{} }

func (h *testPanicHandler) Register(r httpserver.RouteRegistrar) httpserver.RouteRegistrar {
	return r.Version("v1").GET("panic", h.Handle)
}
func (h *testPanicHandler) Handle(httpserver.Context) error {
	panic("simulated handler panic")
}

type stubHealthChecker struct {
	name string
	err  error
}

func (h *stubHealthChecker) Name() string                { return h.name }
func (h *stubHealthChecker) Check(context.Context) error { return h.err }

func writeTestYAML(t *testing.T, port int) string {
	t.Helper()
	dir := t.TempDir()
	content := `
app:
  name: test-rest-service
  env: test
  log:
    level: info
    format: json
server:
  host: 127.0.0.1
  port: ` + itoa(port) + `
  mode: test
  read_timeout: 5s
  write_timeout: 5s
  idle_timeout: 15s
  shutdown_timeout: 3s
`
	if err := os.WriteFile(filepath.Join(dir, "application.yaml"), []byte(content), 0o600); err != nil {
		t.Fatalf("write application.yaml: %v", err)
	}
	return dir
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func TestRestGinHealthRoutesObservabilityAndRecovery(t *testing.T) {
	cfgDir := writeTestYAML(t, 0)
	observedLogger, observedLogs := logger.NewObserver(logger.InfoLevel)

	var srv *restgin.Server
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
		restgin.Module(),
		core.AsHTTPHandler(newTestItemHandler),
		core.AsHTTPHandler(newTestPanicHandler),
		core.AsHealthChecker(func() health.HealthChecker {
			return &stubHealthChecker{name: "cache", err: nil}
		}),
		core.Populate(&srv),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}

	// 1. Verify /health/live via httptest.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health/live", nil)
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health/live: got %d, want 200", rec.Code)
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatal("expected generated X-Request-Id response header")
	}

	// 2. Verify /health/ready with healthy checker.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health/ready: got %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var readyResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &readyResp); err != nil {
		t.Fatalf("decode ready response: %v", err)
	}
	if readyResp["status"] != "UP" {
		t.Fatalf("expected status UP, got %v", readyResp["status"])
	}

	// 3. Verify auto-registered route + X-Request-Id + traceparent propagation into Zap.
	const reqID = "req-abc-123"
	const traceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/test-rest-service/items/42?q=widgets", nil)
	req.Header.Set("X-Request-Id", reqID)
	req.Header.Set("traceparent", traceparent)
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/test-rest-service/items/42: got %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Request-Id"); got != reqID {
		t.Fatalf("X-Request-Id header: got %q, want %q", got, reqID)
	}
	if got := rec.Header().Get("traceparent"); got != traceparent {
		t.Fatalf("traceparent header: got %q, want %q", got, traceparent)
	}

	var itemResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &itemResp); err != nil {
		t.Fatalf("decode item response: %v", err)
	}
	if itemResp["id"] != "42" || itemResp["q"] != "widgets" || itemResp["request_id"] != reqID {
		t.Fatalf("unexpected item response: %+v", itemResp)
	}

	// Verify Zap received request_id and traceparent fields inside the handler log.
	itemLogs := observedLogs.FilterMessage("item lookup").All()
	if len(itemLogs) != 1 {
		t.Fatalf("expected 1 'item lookup' log entry, got %d", len(itemLogs))
	}
	ctxFields := itemLogs[0].ContextMap()
	if ctxFields["request_id"] != reqID {
		t.Errorf("log request_id: got %v, want %q", ctxFields["request_id"], reqID)
	}
	if ctxFields["traceparent"] != traceparent {
		t.Errorf("log traceparent: got %v, want %q", ctxFields["traceparent"], traceparent)
	}
	access := observedLogs.FilterMessage("http request completed").All()
	last := access[len(access)-1].ContextMap()
	if last["path"] != "/api/v1/test-rest-service/items/:id" || last["method"] != "GET" || last["status"] != int64(http.StatusOK) || last["request_id"] != reqID || last["traceparent"] != traceparent || last["client_ip"] == "" || last["latency"] == nil {
		t.Fatalf("unexpected access log: %+v", last)
	}

	// 4. Verify panic recovery returns 500 JSON and logs the panic safely.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/test-rest-service/panic", nil)
	req.Header.Set("X-Request-Id", "panic-req-1")
	req.Header.Set("traceparent", traceparent)
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("GET /api/v1/test-rest-service/panic: got %d, want 500", rec.Code)
	}
	if observedLogs.FilterMessage("http panic recovered").Len() != 1 {
		t.Fatal("expected 'http panic recovered' error log entry")
	}
	panicLog := observedLogs.FilterMessage("http panic recovered").All()[0].ContextMap()
	if panicLog["request_id"] != "panic-req-1" || panicLog["traceparent"] != traceparent {
		t.Fatalf("missing panic context: %+v", panicLog)
	}
}

func TestRestGinHealthReadyReturns503WhenDegraded(t *testing.T) {
	cfgDir := writeTestYAML(t, 0)
	observedLogger, observedLogs := logger.NewObserver(logger.ErrorLevel)

	var srv *restgin.Server
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
		restgin.Module(),
		core.AsHealthChecker(func() health.HealthChecker {
			return &stubHealthChecker{name: "cache", err: nil}
		}),
		core.AsHealthChecker(func() health.HealthChecker {
			return &stubHealthChecker{name: "postgres", err: errors.New("dial tcp timeout")}
		}),
		core.Populate(&srv),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health/ready", nil)
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /health/ready degraded: got %d, want 503", rec.Code)
	}

	var resp struct {
		Status string `json:"status"`
		Checks map[string]struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode degraded response: %v", err)
	}
	if resp.Status != "DOWN" {
		t.Fatalf("expected overall status DOWN, got %q", resp.Status)
	}
	if resp.Checks["postgres"].Status != "DOWN" || resp.Checks["cache"].Status != "UP" {
		t.Fatalf("unexpected checks breakdown: %+v", resp.Checks)
	}
	if resp.Checks["postgres"].Error != "check failed" {
		t.Fatalf("unexpected public error: %q", resp.Checks["postgres"].Error)
	}
	logs := observedLogs.FilterMessage("readiness check failed").All()
	if len(logs) != 1 || logs[0].ContextMap()["error"] != "dial tcp timeout" || logs[0].ContextMap()["check"] != "postgres" {
		t.Fatalf("expected detailed structured log, got %+v", logs)
	}
}

func TestRestGinLifecycleEphemeralPort(t *testing.T) {
	cfgDir := writeTestYAML(t, 0)

	var srv *restgin.Server
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		restgin.Module(),
		core.AsHTTPHandler(newTestItemHandler),
		core.AsHTTPHandler(newTestPanicHandler),
		core.AsHealthChecker(func() health.HealthChecker {
			return &stubHealthChecker{name: "disk", err: nil}
		}),
		core.Populate(&srv),
	)

	startCtx, startCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer startCancel()
	if err := app.Start(startCtx); err != nil {
		t.Fatalf("app.Start failed: %v", err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		if err := app.Stop(stopCtx); err != nil {
			t.Errorf("app.Stop failed: %v", err)
		}
	}()

	baseURL := "http://" + srv.Addr()
	client := &http.Client{Timeout: 3 * time.Second}

	resp, err := client.Get(baseURL + "/health/ready")
	if err != nil {
		t.Fatalf("GET /health/ready over TCP failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /health/ready: got %d, want 200", resp.StatusCode)
	}

	itemResp, err := client.Get(baseURL + "/api/v1/test-rest-service/items/99?q=live")
	if err != nil {
		t.Fatalf("GET /api/v1/test-rest-service/items/99 over TCP failed: %v", err)
	}
	defer itemResp.Body.Close()
	if itemResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/test-rest-service/items/99: got %d, want 200", itemResp.StatusCode)
	}
}

func TestRestGinRouteRegistrationListeningAndShutdownLogs(t *testing.T) {
	cfgDir := writeTestYAML(t, 0)
	observedLogger, observedLogs := logger.NewObserver(logger.InfoLevel)

	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
		restgin.Module(),
		core.AsHTTPHandler(newTestItemHandler),
		core.AsHTTPHandler(newTestPanicHandler),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}

	routeLogs := observedLogs.FilterMessage(httpserver.RouteRegisteredMessage("GET")).All()
	gotRoutes := make(map[string]logger.LoggedEntry, len(routeLogs))
	for _, entry := range routeLogs {
		ctxMap := entry.ContextMap()
		if _, hasOwner := ctxMap["owner"]; hasOwner {
			t.Errorf("route log must not contain 'owner': %+v", ctxMap)
		}
		if _, hasMethod := ctxMap["method"]; hasMethod {
			t.Errorf("route log must not contain 'method': %+v", ctxMap)
		}
		gotRoutes[ctxMap["path"].(string)] = entry
	}
	for healthPath, wantHandler := range map[string]string{
		"/health/live":  "HealthLiveHandler",
		"/health/ready": "HealthReadyHandler",
	} {
		entry, ok := gotRoutes[healthPath]
		if !ok {
			t.Errorf("expected get route registered log for %q", healthPath)
			continue
		}
		if entry.LoggerName != "auto-registry" || entry.ContextMap()["handler"] != wantHandler {
			t.Errorf("unexpected health route log for %q: %+v", healthPath, entry)
		}
	}
	for handlerPath, wantHandler := range map[string]string{
		"/api/v1/test-rest-service/items/:id": "testItemHandler",
		"/api/v1/test-rest-service/panic":     "testPanicHandler",
	} {
		entry, ok := gotRoutes[handlerPath]
		if !ok {
			t.Errorf("expected get route registered log for %q", handlerPath)
			continue
		}
		ctxMap := entry.ContextMap()
		if entry.LoggerName != wantHandler {
			t.Errorf("expected origin %q for %q, got %q", wantHandler, handlerPath, entry.LoggerName)
		}
		if _, ok := ctxMap["handler"]; ok {
			t.Errorf("unexpected duplicate handler field for %q: %+v", handlerPath, ctxMap)
		}
		if ctxMap["version"] != "v1" {
			t.Errorf("expected version 'v1' for %q, got %v", handlerPath, ctxMap["version"])
		}
	}

	startCtx, startCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer startCancel()
	if err := app.Start(startCtx); err != nil {
		t.Fatalf("app.Start failed: %v", err)
	}

	listenLogs := observedLogs.FilterMessage("http server listening").All()
	if len(listenLogs) != 1 {
		t.Fatalf("expected 1 'http server listening' log, got %d", len(listenLogs))
	}
	if listenLogs[0].LoggerName != "http-server" {
		t.Errorf("expected logger name 'http-server', got %q", listenLogs[0].LoggerName)
	}
	listenCtx := listenLogs[0].ContextMap()
	if _, ok := listenCtx["addr"]; !ok {
		t.Error("expected 'addr' in http server listening log")
	}
	if listenCtx["mode"] != "test" {
		t.Errorf("expected mode 'test' in http server listening log, got %v", listenCtx["mode"])
	}
	for _, forbidden := range []string{"app", "env", "version"} {
		if _, exists := listenCtx[forbidden]; exists {
			t.Errorf("http server listening log should not repeat %q", forbidden)
		}
	}

	stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer stopCancel()
	if err := app.Stop(stopCtx); err != nil {
		t.Fatalf("app.Stop failed: %v", err)
	}

	shutdownLogs := observedLogs.FilterMessage("shutting down").All()
	if len(shutdownLogs) != 2 {
		t.Fatalf("expected 2 'shutting down' logs, got %d", len(shutdownLogs))
	}
	if shutdownLogs[0].ContextMap()["component"] != "rest-gin/http-server" {
		t.Errorf("expected first shutdown component 'rest-gin/http-server', got %v", shutdownLogs[0].ContextMap()["component"])
	}
	if shutdownLogs[1].ContextMap()["component"] != "core/runtime" {
		t.Errorf("expected second shutdown component 'core/runtime', got %v", shutdownLogs[1].ContextMap()["component"])
	}
}

func TestRestGinIncludeAppNameToggle(t *testing.T) {
	cases := []struct {
		name        string
		extraYAML   string
		env         string
		wantPath    string
		missingPath string
	}{
		{
			name:        "default includes app name",
			wantPath:    "/api/v1/test-rest-service/items/7",
			missingPath: "/api/v1/items/7",
		},
		{
			name:        "yaml false removes app name",
			extraYAML:   "  include_app_name: false\n",
			wantPath:    "/api/v1/items/7",
			missingPath: "/api/v1/test-rest-service/items/7",
		},
		{
			name:        "env false removes app name",
			env:         "false",
			wantPath:    "/api/v1/items/7",
			missingPath: "/api/v1/test-rest-service/items/7",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfgDir := writeTestYAML(t, 0)
			if tc.extraYAML != "" {
				f, err := os.OpenFile(filepath.Join(cfgDir, "application.yaml"), os.O_APPEND|os.O_WRONLY, 0o600)
				if err != nil {
					t.Fatalf("open yaml: %v", err)
				}
				if _, err := f.WriteString(tc.extraYAML); err != nil {
					t.Fatalf("append yaml: %v", err)
				}
				_ = f.Close()
			}
			if tc.env != "" {
				t.Setenv("SERVER_INCLUDE_APP_NAME", tc.env)
			}

			var srv *restgin.Server
			app := core.New(
				core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
				core.ProvideRootConfig[testRootConfig](),
				restgin.Module(),
				core.AsHTTPHandler(newTestItemHandler),
				core.Populate(&srv),
			)
			if err := app.Err(); err != nil {
				t.Fatalf("core.New failed: %v", err)
			}

			rec := httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.wantPath, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s: got %d, want 200", tc.wantPath, rec.Code)
			}

			rec = httptest.NewRecorder()
			srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.missingPath, nil))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("GET %s: got %d, want 404", tc.missingPath, rec.Code)
			}
		})
	}
}

func TestRestGin404LogsWarnAndNormalizesBytes(t *testing.T) {
	cfgDir := writeTestYAML(t, 0)
	observedLogger, observedLogs := logger.NewObserver(logger.InfoLevel)

	var srv *restgin.Server
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
		restgin.Module(),
		core.AsHTTPHandler(newTestItemHandler),
		core.Populate(&srv),
	)
	if err := app.Err(); err != nil {
		t.Fatalf("core.New failed: %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/favicon.ico", nil)
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /favicon.ico: got %d, want 404", rec.Code)
	}

	accessLogs := observedLogs.FilterMessage("http request completed").All()
	if len(accessLogs) != 1 {
		t.Fatalf("expected 1 'http request completed' log, got %d", len(accessLogs))
	}
	entry := accessLogs[0]
	if entry.Level != logger.WarnLevel {
		t.Errorf("expected WarnLevel for 404, got %v", entry.Level)
	}
	if entry.Stack != "" {
		t.Errorf("expected empty stack on 404 Warn log, got %q", entry.Stack)
	}
	ctxMap := entry.ContextMap()
	if ctxMap["status"] != int64(http.StatusNotFound) {
		t.Errorf("expected status 404, got %v", ctxMap["status"])
	}
	if b, ok := ctxMap["bytes"].(int64); !ok || b < 0 {
		t.Errorf("expected non-negative bytes, got %v", ctxMap["bytes"])
	}
}
