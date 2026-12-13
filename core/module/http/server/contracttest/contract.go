// Package contracttest runs shared behavioral checks against HTTP adapters.
package contracttest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"github.com/go-mice/mice-framework/core"
	"github.com/go-mice/mice-framework/core/config"
	"github.com/go-mice/mice-framework/core/module/health"
	httpserver "github.com/go-mice/mice-framework/core/module/http/server"
	"github.com/go-mice/mice-framework/core/module/lifecycle"
)

// RunAddressInUse checks startup failure and rollback for an HTTP adapter.
func RunAddressInUse(t *testing.T, module core.Option) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	dir := t.TempDir()
	data := fmt.Sprintf("app:\n  banner:\n    enabled: false\nserver:\n  host: 127.0.0.1\n  port: %d\n  mode: test\n", listener.Addr().(*net.TCPAddr).Port)
	if err := os.WriteFile(filepath.Join(dir, "application.yaml"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	obsCore, logs := observer.New(zap.DebugLevel)
	observedLogger := zap.New(obsCore, zap.AddStacktrace(zap.ErrorLevel))
	stopped := false
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: dir}),
		core.Decorate(func(*zap.Logger) *zap.Logger { return observedLogger }),
		core.Module("rollback-test", core.OnLifecycle(lifecycle.Hook{
			OnStart: func(context.Context) error { return nil },
			OnStop: func(context.Context) error {
				stopped = true
				return nil
			},
		})),
		module,
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err = app.Start(ctx)
	if !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatalf("start error = %v, want address in use", err)
	}
	if !stopped {
		t.Fatal("previously started component was not stopped during rollback")
	}
	errorLogs := logs.FilterLevelExact(zap.ErrorLevel).All()
	if len(errorLogs) != 1 {
		t.Fatalf("expected one error log, got %+v", errorLogs)
	}
	entry := errorLogs[0]
	want := fmt.Sprintf("cannot start: port %d is already in use; stop the other service or configure a different port", listener.Addr().(*net.TCPAddr).Port)
	if entry.Message != want ||
		len(entry.Context) != 0 || entry.Stack != "" {
		t.Fatalf("unexpected startup log: %+v, fields: %+v", entry, entry.ContextMap())
	}
}

type handler struct {
	path, method string
	raw          bool
}

type namedHandler struct{ *handler }

func (*namedHandler) HandlerName() string { return "WebhookHandler" }

type multiHandler struct{}

func (*multiHandler) Register(r httpserver.RouteRegistrar) httpserver.RouteRegistrar {
	return r.Version("v1.0.1").
		GET("error", func(httpserver.Context) error { return errors.New("private error") }).
		GET("marshal", func(c httpserver.Context) error { return c.JSON(http.StatusOK, make(chan int)) }).
		GET("written", func(c httpserver.Context) error {
			if err := c.JSON(http.StatusAccepted, map[string]string{"result": "kept"}); err != nil {
				return err
			}
			return errors.New("after JSON")
		}).
		GET("empty", func(c httpserver.Context) error {
			if err := c.NoContent(http.StatusNoContent); err != nil {
				return err
			}
			return errors.New("after NoContent")
		}).
		POST("second", func(c httpserver.Context) error { return c.NoContent(http.StatusNoContent) }).
		OPTIONS("options", func(c httpserver.Context) error { return c.NoContent(http.StatusNoContent) }).
		HEAD("head", func(c httpserver.Context) error { return c.NoContent(http.StatusNoContent) }).
		Version("v2").GET("new", func(c httpserver.Context) error { return c.NoContent(http.StatusNoContent) })
}

type invalidHandler struct{}

func (*invalidHandler) HandlerName() string { return "InvalidRouteHandler" }

func (*invalidHandler) Register(r httpserver.RouteRegistrar) httpserver.RouteRegistrar {
	return r.Version("v1.0.0-beta.1").GET("bad", func(httpserver.Context) error { return nil })
}

type failingWriter struct {
	header http.Header
	status int
	writes int
}

func (w *failingWriter) Header() http.Header    { return w.header }
func (w *failingWriter) WriteHeader(status int) { w.status = status }
func (w *failingWriter) Write([]byte) (int, error) {
	w.writes++
	return 0, errors.New("write failed")
}

func (h *handler) Register(r httpserver.RouteRegistrar) httpserver.RouteRegistrar {
	if h.raw {
		return r.Unversioned().Method(h.method, h.path, h.Handle)
	}
	return r.Version("v3").Method(h.method, h.path, h.Handle)
}
func (h *handler) Handle(c httpserver.Context) error {
	if h.method == http.MethodPost {
		var payload struct {
			Name string `json:"name" binding:"required"`
		}
		if err := c.BindJSON(&payload); err != nil {
			return c.JSON(http.StatusBadRequest, map[string]string{"error": "invalid"})
		}
		return c.JSON(http.StatusOK, map[string]string{"name": payload.Name})
	}
	return c.JSON(http.StatusOK, map[string]string{"value": c.DefaultQuery("q", "fallback")})
}

type checker struct{}

func (checker) Name() string                { return "database" }
func (checker) Check(context.Context) error { return errors.New("private database detail") }

func header(name string) httpserver.MiddlewareFunc {
	return func(next httpserver.HandlerFunc) httpserver.HandlerFunc {
		return func(c httpserver.Context) error {
			c.SetHeader(name, "yes")
			return next(c)
		}
	}
}

// Run executes the same contract against either adapter's Module.
func Run(t *testing.T, module core.Option) {
	t.Helper()
	dir := t.TempDir()
	data := `app:
  name: demo
  banner:
    enabled: false
server:
  mode: test
  base_path: /service
  include_app_name: false
  trusted_proxies:
    - 10.0.0.0/8
`
	if err := os.WriteFile(filepath.Join(dir, "application.yaml"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	obsCore, logs := observer.New(zap.InfoLevel)
	var router httpserver.Router
	var engine http.Handler
	app := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: dir}),
		core.Decorate(func(*zap.Logger) *zap.Logger { return zap.New(obsCore) }),
		module,
		core.AsHTTPHandler(func() httpserver.HTTPHandler { return &handler{path: "/auto", method: http.MethodGet} }),
		core.AsHTTPHandler(func() httpserver.HTTPHandler {
			return &namedHandler{&handler{path: "/webhook", method: http.MethodPost, raw: true}}
		}),
		core.AsHTTPHandler(func() httpserver.HTTPHandler { return &multiHandler{} }),
		core.AsHTTPMiddleware(func() httpserver.MiddlewareFunc { return header("X-Global") }),
		core.AsHealthChecker(func() health.HealthChecker { return checker{} }),
		core.Invoke(func(r httpserver.Router) {
			router = r
			r.Use(header("X-Local"))
			r.Group("/group", header("X-Group")).GET("/manual", func(c httpserver.Context) error {
				return c.NoContent(http.StatusNoContent)
			}, header("X-Route"))
		}),
		core.Populate(&engine),
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}
	if router == nil || engine == nil {
		t.Fatal("adapter did not provide router and HTTP handler")
	}
	for _, tc := range []struct {
		path, method, origin, handler, version string
	}{
		{"/health/live", "GET", "auto-registry", "HealthLiveHandler", ""},
		{"/health/ready", "GET", "auto-registry", "HealthReadyHandler", ""},
		{"/service/v3/auto", "GET", "handler", "handler", "v3"},
		{"/webhook", "POST", "WebhookHandler", "WebhookHandler", ""},
		{"/group/manual", "GET", "router", "", ""},
	} {
		entries := logs.FilterMessage(httpserver.RouteRegisteredMessage(tc.method)).FilterField(zap.String("path", tc.path)).All()
		if len(entries) != 1 {
			t.Errorf("%s: expected one registration log, got %d", tc.path, len(entries))
			continue
		}
		entry := entries[0]
		fields := entry.ContextMap()
		if entry.LoggerName != tc.origin {
			t.Errorf("%s: origin = %q, want %q", tc.path, entry.LoggerName, tc.origin)
		}
		switch tc.origin {
		case "auto-registry":
			if fields["handler"] != tc.handler {
				t.Errorf("%s: handler = %v, want %q", tc.path, fields["handler"], tc.handler)
			}
		case "router":
			if _, ok := fields["handler"]; ok {
				t.Errorf("%s: unexpected handler field: %v", tc.path, fields)
			}
		default:
			if _, ok := fields["handler"]; ok {
				t.Errorf("%s: duplicate handler field: %v", tc.path, fields)
			}
			if fields["version"] != tc.version {
				t.Errorf("%s: version = %v, want %q", tc.path, fields["version"], tc.version)
			}
		}
	}
	do := func(method, path, body, remote, forwarded string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", forwarded)
		req.Header.Set("X-Request-Id", "contract-id")
		req.Header.Set("traceparent", "contract-trace")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}
	for _, tc := range []struct {
		path, body string
	}{
		{"/service/v3/auto", `"value":"fallback"`},
		{"/service/v3/auto?q=", `"value":""`},
		{"/service/v3/auto?q=ok", `"value":"ok"`},
	} {
		rec := do("GET", tc.path, "", "203.0.113.1:123", "198.51.100.1")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), tc.body) || rec.Header().Get("X-Global") != "yes" || rec.Header().Get("X-Local") != "" {
			t.Errorf("%s: status=%d headers=%v body=%s", tc.path, rec.Code, rec.Header(), rec.Body.String())
		}
		if rec.Header().Get("X-Request-Id") != "contract-id" || rec.Header().Get("traceparent") != "contract-trace" {
			t.Errorf("missing tracing headers: %v", rec.Header())
		}
	}
	rec := do("GET", "/api/v3/demo/auto", "", "203.0.113.1:123", "")
	if rec.Code != http.StatusNotFound {
		t.Errorf("unexpected default path while custom prefix is configured: %d", rec.Code)
	}
	for _, tc := range []struct {
		body string
		code int
	}{{`{"name":"ok"}`, 200}, {`{}`, 400}, {`{`, 400}} {
		rec := do("POST", "/webhook", tc.body, "10.0.0.1:123", "198.51.100.2")
		if rec.Code != tc.code || rec.Header().Get("X-Global") != "yes" {
			t.Errorf("binding %s: status=%d body=%s", tc.body, rec.Code, rec.Body.String())
		}
	}
	rec = do("GET", "/group/manual", "", "203.0.113.1:123", "")
	for _, name := range []string{"X-Global", "X-Local", "X-Group", "X-Route"} {
		if rec.Code != 204 || rec.Header().Get(name) != "yes" {
			t.Errorf("manual route: status=%d headers=%v", rec.Code, rec.Header())
		}
	}
	for _, path := range []string{"error", "marshal"} {
		rec = do("GET", "/service/v1.0.1/"+path, "", "203.0.113.1:123", "")
		var payload map[string]string
		err := json.Unmarshal(rec.Body.Bytes(), &payload)
		if rec.Code != 500 || err != nil || len(payload) != 2 || payload["error"] != "Internal Server Error" || payload["request_id"] != "contract-id" {
			t.Errorf("%s: status=%d body=%s err=%v", path, rec.Code, rec.Body.String(), err)
		}
	}
	rec = do("GET", "/service/v1.0.1/written", "", "203.0.113.1:123", "")
	var written map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &written); err != nil || rec.Code != 202 || len(written) != 1 || written["result"] != "kept" {
		t.Errorf("written response: status=%d body=%s err=%v", rec.Code, rec.Body.String(), err)
	}
	for _, tc := range []struct{ method, path string }{
		{"GET", "/service/v1.0.1/empty"}, {"POST", "/service/v1.0.1/second"},
		{"OPTIONS", "/service/v1.0.1/options"}, {"HEAD", "/service/v1.0.1/head"},
		{"GET", "/service/v2/new"},
	} {
		rec = do(tc.method, tc.path, "", "203.0.113.1:123", "")
		if rec.Code != 204 || rec.Body.Len() != 0 {
			t.Errorf("%s: status=%d body=%s", tc.path, rec.Code, rec.Body.String())
		}
	}
	if n := logs.FilterMessage("http handler returned error").Len(); n != 4 {
		t.Errorf("handler error logs = %d, want 4", n)
	}
	for _, tc := range []struct {
		path   string
		status int
	}{{"error", 500}, {"written", 202}} {
		writer := &failingWriter{header: make(http.Header)}
		engine.ServeHTTP(writer, httptest.NewRequest(http.MethodGet, "/service/v1.0.1/"+tc.path, nil))
		if writer.status != tc.status || writer.writes != 1 {
			t.Errorf("%s write failure: status=%d writes=%d", tc.path, writer.status, writer.writes)
		}
	}
	if n := logs.FilterMessage("http error response failed").Len(); n != 1 {
		t.Errorf("error response failure logs = %d, want 1", n)
	}
	rec = do("GET", "/health/ready", "", "203.0.113.1:123", "")
	if rec.Code != 503 || strings.Contains(rec.Body.String(), "private database detail") || !strings.Contains(rec.Body.String(), "check failed") || rec.Header().Get("X-Global") != "" {
		t.Errorf("readiness: status=%d headers=%v body=%s", rec.Code, rec.Header(), rec.Body.String())
	}
	rec = do("GET", "/health/live", "", "203.0.113.1:123", "")
	if rec.Code != 200 || rec.Header().Get("X-Global") != "" {
		t.Errorf("liveness: status=%d headers=%v", rec.Code, rec.Header())
	}
	seen := map[string]bool{}
	for _, entry := range logs.FilterMessage("http request completed").All() {
		seen[fmt.Sprint(entry.ContextMap()["client_ip"])] = true
	}
	if !seen["203.0.113.1"] || !seen["198.51.100.2"] || seen["198.51.100.1"] {
		t.Errorf("unexpected trusted proxy handling: %v", seen)
	}

	invalidCore, invalidLogs := observer.New(zap.DebugLevel)
	invalidApp := core.New(
		core.WithConfigOptions(config.Options{ConfigDir: dir}),
		core.Decorate(func(*zap.Logger) *zap.Logger { return zap.New(invalidCore) }),
		module,
		core.AsHTTPHandler(func() httpserver.HTTPHandler { return &invalidHandler{} }),
	)
	err := invalidApp.Err()
	var routeErr *httpserver.RouteConfigError
	wantRouteError := `cannot register InvalidRouteHandler: invalid route version "v1.0.0-beta.1" (expected a numeric version like "v1", "v1.0", or "v1.0.1" without tags or wildcards)`
	if !errors.As(err, &routeErr) || routeErr.Error() != wantRouteError {
		t.Errorf("invalid version startup error = %v", err)
	}
	errorLogs := invalidLogs.FilterLevelExact(zap.ErrorLevel).All()
	if len(errorLogs) != 1 {
		t.Fatalf("invalid version error logs = %+v, want exactly one", errorLogs)
	}
	if entry := errorLogs[0]; entry.LoggerName != "InvalidRouteHandler" || entry.Message != wantRouteError || entry.Stack != "" || len(entry.Context) != 0 {
		t.Errorf("invalid version error log = %+v", entry)
	}
}
