package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"go.uber.org/fx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"

	"github.com/go-mice/mice-framework/core/config"
)

type richSecretError struct{}

func (richSecretError) Error() string { return "secret-error-value" }
func (richSecretError) Format(s fmt.State, _ rune) {
	_, _ = io.WriteString(s, "secret-verbose-value")
}

type panickingSecretStringer struct{}

func (panickingSecretStringer) String() string { panic("secret-panic-value") }

func TestBlacklistEncoding(t *testing.T) {
	for _, format := range []string{"json", "console"} {
		t.Run(format, func(t *testing.T) {
			cfg := &config.AppConfig{Log: config.LogSettings{
				Level: "info", Format: format,
				Blacklist: []config.LogBlacklistEntry{
					{ID: "password", Strict: true},
					{ID: "token"},
					{ID: "card_number"},
				},
			}}
			zapCfg, layout, color, err := newZapConfig(cfg, func() bool { return false }, noEnv)
			if err != nil {
				t.Fatal(err)
			}
			zapCfg.OutputPaths = []string{filepath.Join(t.TempDir(), "output.log")}
			rules, err := blacklistRules(cfg.Log.Blacklist)
			if err != nil {
				t.Fatal(err)
			}
			log, err := buildFromZapConfigWithRules(zapCfg, layout, color, rules)
			if err != nil {
				t.Fatal(err)
			}

			log.With(zap.String("TOKEN", "1234567890"), zap.String("request_id", "req-1")).Info("masked",
				zap.String("Password", "very-secret"),
				zap.Int64("card_number", 1234567890),
				zap.String("traceparent", "trace-1"),
				zap.Object("object", zapcore.ObjectMarshalerFunc(func(enc zapcore.ObjectEncoder) error {
					enc.AddString("token", "abc")
					return enc.AddArray("items", zapcore.ArrayMarshalerFunc(func(arr zapcore.ArrayEncoder) error {
						return arr.AppendObject(zapcore.ObjectMarshalerFunc(func(enc zapcore.ObjectEncoder) error {
							enc.AddString("password", "nested-secret")
							return nil
						}))
					}))
				})),
				zap.Reflect("payload", map[string]any{"items": []any{map[string]any{"token": "abcdef", "password": "json-secret"}}}),
				zap.Inline(zapcore.ObjectMarshalerFunc(func(enc zapcore.ObjectEncoder) error {
					enc.AddString("password", "inline-secret")
					return nil
				})),
				zap.Array("reflected", zapcore.ArrayMarshalerFunc(func(enc zapcore.ArrayEncoder) error {
					return enc.AppendReflected(map[string]any{"password": "array-secret"})
				})),
				zap.Object("password", zapcore.ObjectMarshalerFunc(func(enc zapcore.ObjectEncoder) error {
					enc.AddString("other", "object-secret")
					return nil
				})),
			)
			log.Info("namespace", zap.Namespace("password"), zap.String("unlisted", "namespace-secret"))
			log.Info("errors", zap.NamedError("password", richSecretError{}), zap.Stringer("password", panickingSecretStringer{}))
			if err := log.Sync(); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(zapCfg.OutputPaths[0])
			if err != nil {
				t.Fatal(err)
			}
			out := string(raw)
			for _, secret := range []string{"1234567890", "very-secret", "nested-secret", "json-secret", "inline-secret", "array-secret", "object-secret", "namespace-secret", "secret-error-value", "secret-verbose-value", "secret-panic-value", `"token":"abc"`} {
				if strings.Contains(out, secret) {
					t.Fatalf("unmasked %q in %s", secret, out)
				}
			}
			for _, expected := range []string{"******7890", "[REDACTED]", "***", "**cdef", "trace-1", "req-1"} {
				if !strings.Contains(out, expected) {
					t.Fatalf("missing %q in %s", expected, out)
				}
			}
			if format == "json" {
				var entry map[string]any
				if err := json.Unmarshal(bytes.Split(raw, []byte("\n"))[0], &entry); err != nil {
					t.Fatal(err)
				}
				if entry["TOKEN"] != "******7890" || entry["Password"] != redacted || entry["card_number"] != "******7890" || entry["request_id"] != "req-1" || entry["traceparent"] != "trace-1" {
					t.Fatalf("unexpected fields: %#v", entry)
				}
			}
		})
	}
}

func TestMaskUnicodeAndInvalidRules(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"", "*"}, {"1234", "****"}, {"12345", "*2345"}, {"áβ猫犬馬魚", "**猫犬馬魚"},
	} {
		if got := maskValue(tc.input, false); got != tc.want {
			t.Errorf("mask %q = %q, want %q", tc.input, got, tc.want)
		}
		if got := maskValue(tc.input, true); got != redacted {
			t.Errorf("strict mask = %q", got)
		}
	}
	for _, entries := range [][]config.LogBlacklistEntry{
		{{ID: " "}}, {{ID: "Token"}, {ID: "token", Strict: true}},
	} {
		if _, err := blacklistRules(entries); err == nil {
			t.Fatal("expected invalid blacklist error")
		}
	}
}

func TestFxLoggerModule(t *testing.T) {
	if os.Getenv("MICE_LOGGER_FX_TEST") == "" {
		for _, tc := range []struct {
			name, setting, yamlSetting, want string
		}{
			{"default", "", "", redacted},
			{"enabled-env", "true", "", redacted},
			{"disabled-env", "false", "", "fx-secret"},
			{"disabled-yaml", "", "false", "fx-secret"},
			{"env-overrides-yaml", "true", "false", redacted},
		} {
			t.Run(tc.name, func(t *testing.T) {
				cmd := exec.Command(os.Args[0], "-test.run=^TestFxLoggerModule$")
				for _, env := range os.Environ() {
					if !strings.HasPrefix(env, "APP_LOG_MASKING_ENABLED=") && !strings.HasPrefix(env, "MICE_LOGGER_YAML_SETTING=") {
						cmd.Env = append(cmd.Env, env)
					}
				}
				cmd.Env = append(cmd.Env, "MICE_LOGGER_FX_TEST=1")
				if tc.yamlSetting != "" {
					cmd.Env = append(cmd.Env, "MICE_LOGGER_YAML_SETTING="+tc.yamlSetting)
				}
				if tc.setting != "" {
					cmd.Env = append(cmd.Env, "APP_LOG_MASKING_ENABLED="+tc.setting)
				}
				raw, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("child failed: %v: %s", err, raw)
				}
				var entry map[string]any
				for _, line := range bytes.Split(raw, []byte("\n")) {
					if json.Unmarshal(line, &entry) == nil && entry["msg"] == "fx test" {
						if entry["password"] != tc.want {
							t.Fatalf("unexpected logger output: %s", line)
						}
						return
					}
				}
				t.Fatalf("missing logger output: %s", raw)
			})
		}
		return
	}

	dir := t.TempDir()
	yaml := "app:\n  log:\n    format: json\n    blacklist:\n      - id: password\n        strict: true\n"
	if setting := os.Getenv("MICE_LOGGER_YAML_SETTING"); setting != "" {
		yaml += "    masking:\n      enabled: " + setting + "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "application.yaml"), []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	var log Logger
	app := fx.New(Module,
		fx.Supply(&config.Options{ConfigDir: dir}),
		fx.Supply(config.NewRootBinding[struct {
			App config.AppConfig `mapstructure:"app"`
		}]()),
		fx.Provide(config.NewFxLoader, config.NewAppConfig),
		fx.Populate(&log), fx.NopLogger,
	)
	if err := app.Err(); err != nil {
		t.Fatal(err)
	}
	if log == nil {
		t.Fatal("logger was not provided")
	}
	if err := app.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	log.Info(context.Background(), "fx test", String("password", "fx-secret"))
	if err := app.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
}

type capturedLifecycle struct{ hook fx.Hook }

func (l *capturedLifecycle) Append(h fx.Hook) { l.hook = h }

type syncSink struct {
	err    error
	called bool
}

func (*syncSink) Write(p []byte) (int, error) { return len(p), nil }
func (s *syncSink) Sync() error               { s.called = true; return s.err }

func TestSyncHook(t *testing.T) {
	for _, tc := range []struct {
		err       error
		wantError bool
	}{
		{nil, false}, {syscall.EINVAL, false}, {syscall.EIO, true},
		{errors.Join(syscall.EINVAL, syscall.ENOTTY), false},
		{errors.Join(syscall.EINVAL, syscall.EIO), true},
	} {
		sink := &syncSink{err: tc.err}
		log := wrapZap(zap.New(zapcore.NewCore(zapcore.NewJSONEncoder(zap.NewProductionEncoderConfig()), sink, zap.InfoLevel)))
		lc := &capturedLifecycle{}
		registerSync(lc, log)
		err := lc.hook.OnStop(context.Background())
		if !sink.called || (err != nil) != tc.wantError {
			t.Fatalf("sync called=%v error=%v", sink.called, err)
		}
	}
}
