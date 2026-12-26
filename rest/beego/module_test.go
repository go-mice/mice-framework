package restbeego_test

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
	restbeego "github.com/go-mice/mice-framework/rest/beego"
)

type testRootConfig struct {
	App    config.AppConfig       `mapstructure:"app"`
	Server restbeego.ServerConfig `mapstructure:"server"`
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
	panic("simulated beego panic")
}

type stubHealthChecker struct {
	name string
	err  error
}

func (h *stubHealthChecker) Name() string                { return h.name }
func (h *stubHealthChecker) Check(context.Context) error { return h.err }

func writeTestYAML(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	content := `
app:
  name: test-beego-service
  env: test
  banner:
    enabled: false
  log:
    level: info
    format: json
server:
  host: 127.0.0.1
  port: 0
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

func TestRestBeegoRoutesHealthObservabilityAndRecovery(t *testing.T) {
	cfgDir := writeTestYAML(t)
	observedLogger, observedLogs := logger.NewObserver(logger.InfoLevel)

	var srv *restbeego.Server
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
		restbeego.Module(),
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

	routeLogs := observedLogs.FilterMessage(httpserver.RouteRegisteredMessage("GET")).All()
	if len(routeLogs) != 4 {
		t.Fatalf("expected 4 'get route registered' logs, got %d", len(routeLogs))
	}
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
	for path, handler := range map[string]string{
		"/health/live":  "HealthLiveHandler",
		"/health/ready": "HealthReadyHandler",
	} {
		entry, ok := gotRoutes[path]
		if !ok || entry.LoggerName != "auto-registry" || entry.ContextMap()["handler"] != handler {
			t.Errorf("unexpected health route log for %q: %+v", path, entry)
		}
	}
	for path, handler := range map[string]string{
		"/api/v1/test-beego-service/items/:id": "testItemHandler",
		"/api/v1/test-beego-service/panic":     "testPanicHandler",
	} {
		entry, ok := gotRoutes[path]
		if !ok {
			t.Errorf("missing route log for %q", path)
			continue
		}
		fields := entry.ContextMap()
		if _, hasHandler := fields["handler"]; entry.LoggerName != handler || fields["version"] != "v1" || hasHandler {
			t.Errorf("unexpected handler route log for %q: %+v, fields: %+v", path, entry, fields)
		}
	}

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health/live: got %d, want 200", rec.Code)
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatal("expected generated X-Request-Id response header")
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /health/ready: got %d, want 200", rec.Code)
	}

	const reqID = "beego-req-1"
	const traceparent = "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/test-beego-service/items/77?q=beego", nil)
	req.Header.Set("X-Request-Id", reqID)
	req.Header.Set("traceparent", traceparent)
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/test-beego-service/items/77: got %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Request-Id") != reqID || rec.Header().Get("traceparent") != traceparent {
		t.Fatalf("unexpected observability headers: %v", rec.Header())
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload["id"] != "77" || payload["q"] != "beego" || payload["request_id"] != reqID {
		t.Fatalf("unexpected payload: %+v", payload)
	}

	itemLogs := observedLogs.FilterMessage("item lookup").All()
	if len(itemLogs) != 1 || itemLogs[0].ContextMap()["traceparent"] != traceparent || itemLogs[0].ContextMap()["request_id"] != reqID {
		t.Fatalf("expected traceparent in handler log, got %+v", itemLogs)
	}
	access := observedLogs.FilterMessage("http request completed").All()
	last := access[len(access)-1].ContextMap()
	if last["path"] != "/api/v1/test-beego-service/items/:id" || last["method"] != "GET" || last["status"] != int64(http.StatusOK) || last["request_id"] != reqID || last["traceparent"] != traceparent || last["client_ip"] == "" || last["latency"] == nil {
		t.Fatalf("unexpected access log: %+v", last)
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/test-beego-service/panic", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("GET /api/v1/test-beego-service/panic: got %d, want 500", rec.Code)
	}

	rec = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /missing: got %d, want 404", rec.Code)
	}
}

func TestRestBeegoHealthReadyDegradedAndLifecycle(t *testing.T) {
	cfgDir := writeTestYAML(t)
	observedLogger, observedLogs := logger.NewObserver(logger.ErrorLevel)

	var srv *restbeego.Server
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		core.Decorate(func(logger.Logger) logger.Logger { return observedLogger }),
		restbeego.Module(),
		core.AsHTTPHandler(newTestItemHandler),
		core.AsHTTPHandler(newTestPanicHandler),
		core.AsHealthChecker(func() health.HealthChecker {
			return &stubHealthChecker{name: "db", err: errors.New("connection refused")}
		}),
		core.Populate(&srv),
	)

	startCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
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

	resp, err := http.Get("http://" + srv.Addr() + "/health/ready")
	if err != nil {
		t.Fatalf("GET /health/ready failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for degraded health, got %d", resp.StatusCode)
	}
	var result struct {
		Checks map[string]struct {
			Error string `json:"error"`
		} `json:"checks"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Checks["db"].Error != "check failed" {
		t.Fatalf("unexpected public error: %q", result.Checks["db"].Error)
	}
	logs := observedLogs.FilterMessage("readiness check failed").All()
	if len(logs) != 1 || logs[0].ContextMap()["error"] != "connection refused" || logs[0].ContextMap()["check"] != "db" {
		t.Fatalf("expected detailed structured log, got %+v", logs)
	}
}

func TestDefaultQueryDistinguishesEmptyFromMissing(t *testing.T) {
	cfgDir := writeTestYAML(t)
	var srv *restbeego.Server
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: cfgDir}),
		core.ProvideRootConfig[testRootConfig](),
		restbeego.Module(),
		core.Invoke(func(router httpserver.Router) {
			router.GET("/query", func(ctx httpserver.Context) error {
				return ctx.JSON(http.StatusOK, map[string]string{"value": ctx.DefaultQuery("q", "fallback")})
			})
		}),
		core.Populate(&srv),
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, want string }{{"/query", "fallback"}, {"/query?q=", ""}, {"/query?q=value", "value"}} {
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		var got map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got["value"] != tc.want {
			t.Errorf("%s: status=%d body=%s err=%v", tc.path, rec.Code, rec.Body.String(), err)
		}
	}
}
