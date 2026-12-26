package logger

import (
	"context"
	"strings"

	"go.uber.org/fx/fxevent"
)

type fxEventLogger struct {
	log     Logger
	verbose bool
}

// NewFxEventLogger adapts Fx lifecycle events to the framework logger.
func NewFxEventLogger(log Logger, verbose bool) fxevent.Logger {
	return &fxEventLogger{log: log.Named("fx"), verbose: verbose}
}

func (l *fxEventLogger) logEvent(message string, fields ...Field) {
	if l.verbose {
		l.log.Info(context.Background(), message, fields...)
		return
	}
	l.log.Debug(context.Background(), message, fields...)
}

func moduleField(name string) []Field {
	if name == "" {
		return nil
	}
	return []Field{String("module", name)}
}

func appendModule(fields []Field, name string) []Field {
	return append(fields, moduleField(name)...)
}

func (l *fxEventLogger) LogEvent(event fxevent.Event) {
	switch e := event.(type) {
	case *fxevent.OnStartExecuting:
		l.logEvent("OnStart hook executing", String("callee", e.FunctionName), String("caller", e.CallerName))
	case *fxevent.OnStartExecuted:
		fields := []Field{String("callee", e.FunctionName), String("caller", e.CallerName)}
		if e.Err != nil {
			l.log.Error(context.Background(), "OnStart hook failed", append(fields, Error(e.Err))...)
		} else {
			l.logEvent("OnStart hook executed", append(fields, String("runtime", e.Runtime.String()))...)
		}
	case *fxevent.OnStopExecuting:
		l.logEvent("OnStop hook executing", String("callee", e.FunctionName), String("caller", e.CallerName))
	case *fxevent.OnStopExecuted:
		fields := []Field{String("callee", e.FunctionName), String("caller", e.CallerName)}
		if e.Err != nil {
			l.log.Error(context.Background(), "OnStop hook failed", append(fields, Error(e.Err))...)
		} else {
			l.logEvent("OnStop hook executed", append(fields, String("runtime", e.Runtime.String()))...)
		}
	case *fxevent.Supplied:
		fields := appendModule([]Field{
			String("type", e.TypeName),
			Strings("stacktrace", e.StackTrace),
			Strings("moduletrace", e.ModuleTrace),
		}, e.ModuleName)
		if e.Err != nil {
			l.log.Error(context.Background(), "error encountered while applying options", append(fields, Error(e.Err))...)
		} else {
			l.logEvent("supplied", fields...)
		}
	case *fxevent.Provided:
		base := appendModule([]Field{
			String("constructor", e.ConstructorName),
			Strings("stacktrace", e.StackTrace),
			Strings("moduletrace", e.ModuleTrace),
		}, e.ModuleName)
		for _, output := range e.OutputTypeNames {
			fields := append(append([]Field{}, base...), String("type", output))
			if e.Private {
				fields = append(fields, Bool("private", true))
			}
			l.logEvent("provided", fields...)
		}
		if e.Err != nil {
			l.log.Error(context.Background(), "error encountered while applying options",
				append(appendModule([]Field{
					Strings("stacktrace", e.StackTrace),
					Strings("moduletrace", e.ModuleTrace),
				}, e.ModuleName), Error(e.Err))...)
		}
	case *fxevent.Replaced:
		base := appendModule([]Field{
			Strings("stacktrace", e.StackTrace),
			Strings("moduletrace", e.ModuleTrace),
		}, e.ModuleName)
		for _, output := range e.OutputTypeNames {
			l.logEvent("replaced", append(append([]Field{}, base...), String("type", output))...)
		}
		if e.Err != nil {
			l.log.Error(context.Background(), "error encountered while replacing", append(base, Error(e.Err))...)
		}
	case *fxevent.Decorated:
		base := appendModule([]Field{
			String("decorator", e.DecoratorName),
			Strings("stacktrace", e.StackTrace),
			Strings("moduletrace", e.ModuleTrace),
		}, e.ModuleName)
		for _, output := range e.OutputTypeNames {
			l.logEvent("decorated", append(append([]Field{}, base...), String("type", output))...)
		}
		if e.Err != nil {
			l.log.Error(context.Background(), "error encountered while applying options", append(base, Error(e.Err))...)
		}
	case *fxevent.Run:
		fields := appendModule([]Field{String("name", e.Name), String("kind", e.Kind)}, e.ModuleName)
		if e.Err != nil {
			l.log.Error(context.Background(), "error returned", append(fields, Error(e.Err))...)
		} else {
			l.logEvent("run", append(fields, String("runtime", e.Runtime.String()))...)
		}
	case *fxevent.Invoking:
		l.logEvent("invoking", appendModule([]Field{String("function", e.FunctionName)}, e.ModuleName)...)
	case *fxevent.Invoked:
		if e.Err != nil {
			l.log.Error(context.Background(), "invoke failed", append(appendModule([]Field{
				String("stack", e.Trace),
				String("function", e.FunctionName),
			}, e.ModuleName), Error(e.Err))...)
		}
	case *fxevent.Stopping:
		l.logEvent("received signal", String("signal", strings.ToUpper(e.Signal.String())))
	case *fxevent.Stopped:
		if e.Err != nil {
			l.log.Error(context.Background(), "stop failed", Error(e.Err))
		}
	case *fxevent.RollingBack:
		l.log.Error(context.Background(), "start failed, rolling back", Error(e.StartErr))
	case *fxevent.RolledBack:
		if e.Err != nil {
			l.log.Error(context.Background(), "rollback failed", Error(e.Err))
		}
	case *fxevent.Started:
		if e.Err != nil {
			l.log.Error(context.Background(), "start failed", Error(e.Err))
		} else {
			l.logEvent("started")
		}
	case *fxevent.LoggerInitialized:
		if e.Err != nil {
			l.log.Error(context.Background(), "custom logger initialization failed", Error(e.Err))
		} else {
			l.logEvent("initialized custom fxevent.Logger", String("function", e.ConstructorName))
		}
	}
}
