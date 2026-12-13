package server

import (
	"errors"
	"fmt"
	"reflect"
	"testing"
)

type declaringHandler func(RouteRegistrar) RouteRegistrar

var _ HTTPHandler = declaringHandler(nil)

func (h declaringHandler) Register(r RouteRegistrar) RouteRegistrar { return h(r) }

type recordedRouter struct {
	Router
	routes []string
}

func (r *recordedRouter) Handle(method, path string, _ HandlerFunc, _ ...MiddlewareFunc) {
	r.routes = append(r.routes, method+" "+path)
}

func TestRegisterHandlerVersions(t *testing.T) {
	for _, version := range []string{"v1", "v1.0", "v1.0.1", "v0", "v123.004.5"} {
		t.Run(version, func(t *testing.T) {
			recorded := &recordedRouter{}
			h := declaringHandler(func(r RouteRegistrar) RouteRegistrar {
				return r.Version(version).GET("example/hola", func(Context) error { return nil })
			})
			if err := RegisterHandler(h, "/service", "demo", true, func(string) Router { return recorded }); err != nil {
				t.Fatal(err)
			}
			want := []string{"GET /service/" + version + "/demo/example/hola"}
			if !reflect.DeepEqual(recorded.routes, want) {
				t.Fatalf("routes = %v, want %v", recorded.routes, want)
			}
		})
	}
	for _, version := range []string{"", "v1.rc.1", "vbeta", "v1.*", "v1.^", "v1.0.0-beta.1", "v1.0.0+build", "1.0.0", " v1", "v1 ", "v1\n", "v1.2.3.4", "v-1", "v１"} {
		t.Run("invalid_"+version, func(t *testing.T) {
			recorded := &recordedRouter{}
			h := declaringHandler(func(r RouteRegistrar) RouteRegistrar {
				return r.Version("v1").GET("valid", func(Context) error { return nil }).
					Version(version).GET("invalid", func(Context) error { return nil })
			})
			err := RegisterHandler(h, "", "", false, func(string) Router { return recorded })
			var configErr *RouteConfigError
			want := fmt.Sprintf("cannot register declaringHandler: invalid route version %q (expected a numeric version like \"v1\", \"v1.0\", or \"v1.0.1\" without tags or wildcards)", version)
			if !errors.As(err, &configErr) || err.Error() != want || len(recorded.routes) != 0 {
				t.Fatalf("error = %v, registered = %v", err, recorded.routes)
			}
		})
	}
}

func TestRegisterHandlerDeclarations(t *testing.T) {
	handle := func(Context) error { return nil }
	for _, tc := range []struct {
		name string
		h    declaringHandler
		want []string
		fail bool
	}{
		{"multiple", func(r RouteRegistrar) RouteRegistrar {
			return r.Version("v1").GET("a", handle).POST("b", handle).
				Version("v2.1").OPTIONS("c", handle).HEAD("d", handle).
				Unversioned().GET("/hook", handle)
		}, []string{"GET /api/v1/a", "POST /api/v1/b", "OPTIONS /api/v2.1/c", "HEAD /api/v2.1/d", "GET /hook"}, false},
		{"missing version", func(r RouteRegistrar) RouteRegistrar { return r.GET("a", handle) }, nil, true},
		{"relative unversioned", func(r RouteRegistrar) RouteRegistrar { return r.Unversioned().GET("a", handle) }, nil, true},
		{"missing path", func(r RouteRegistrar) RouteRegistrar { return r.Version("v1").GET("", handle) }, nil, true},
		{"missing handler", func(r RouteRegistrar) RouteRegistrar { return r.Version("v1").GET("a", nil) }, nil, true},
		{"invalid method", func(r RouteRegistrar) RouteRegistrar { return r.Version("v1").Method("*", "a", handle) }, nil, true},
		{"no routes", func(r RouteRegistrar) RouteRegistrar { return r.Version("v1") }, nil, true},
		{"nil return", func(r RouteRegistrar) RouteRegistrar { r.Version("v1").GET("a", handle); return nil }, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorded := &recordedRouter{}
			err := RegisterHandler(tc.h, "", "ignored", false, func(string) Router { return recorded })
			if (err != nil) != tc.fail || !reflect.DeepEqual(recorded.routes, tc.want) {
				t.Fatalf("error = %v, routes = %v, want %v", err, recorded.routes, tc.want)
			}
		})
	}
}

func TestChainMiddlewareOrder(t *testing.T) {
	var calls []string
	middleware := func(name string) MiddlewareFunc {
		return func(next HandlerFunc) HandlerFunc {
			return func(c Context) error {
				calls = append(calls, name+" before")
				err := next(c)
				calls = append(calls, name+" after")
				return err
			}
		}
	}
	h := Chain(func(Context) error { calls = append(calls, "handler"); return nil },
		[]MiddlewareFunc{middleware("global"), middleware("group")}, []MiddlewareFunc{middleware("route")})
	if err := h(nil); err != nil {
		t.Fatal(err)
	}
	want := []string{"global before", "group before", "route before", "handler", "route after", "group after", "global after"}
	if !reflect.DeepEqual(calls, want) {
		t.Fatalf("got %v, want %v", calls, want)
	}
}
