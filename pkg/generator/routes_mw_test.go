package generator

import (
	"reflect"
	"testing"
)

func TestMiddlewareFuncName(t *testing.T) {
	cases := map[string]string{
		"api_auth":    "ApiAuthMiddleware",
		"API_AUTH":    "ApiAuthMiddleware",
		"web_auth":    "Web_authMiddleware",
		"user_auth":   "User_authMiddleware",
		"super_admin": "Super_adminMiddleware",
	}
	for in, want := range cases {
		if got := middlewareFuncName(in); got != want {
			t.Errorf("middlewareFuncName(%q) = %q, want %q", in, got, want)
		}
	}
}

// Each route carries its own chain; globally applied middleware is not part of it.
func TestRouteMiddleware(t *testing.T) {
	if got := routeMiddleware([]string{"api_auth", "cors", "user_auth"}, "middleware"); got !=
		"middleware.ApiAuthMiddleware(), middleware.User_authMiddleware()" {
		t.Errorf("chain = %q", got)
	}
	if got := routeMiddleware(nil, "middleware"); got != "" {
		t.Errorf("empty chain = %q", got)
	}
	if got := routeMiddlewarePre([]string{"api_auth"}, "mw"); got != "mw.ApiAuthMiddleware(), " {
		t.Errorf("pre = %q", got)
	}
	if got := routeMiddlewarePre(nil, "mw"); got != "" {
		t.Errorf("pre(empty) = %q", got)
	}
}

// api_auth / web_auth must NOT be treated as globally applied (nothing applies them
// globally, so stripping them left every route unauthenticated).
func TestAuthMiddlewareIsNotGlobal(t *testing.T) {
	for _, n := range []string{"api_auth", "web_auth"} {
		if globallyAppliedMW[n] {
			t.Errorf("%s must stay on the routes that list it", n)
		}
	}
	if got := stripGlobalMW([]string{"api_auth", "cors", "logging"}); !reflect.DeepEqual(got, []string{"api_auth"}) {
		t.Errorf("stripGlobalMW = %v", got)
	}
}

func TestResolveMiddlewareName(t *testing.T) {
	defined := map[string]bool{"api_auth": true, "user_auth": true}
	if n, ok := resolveMiddlewareName("user_auth", defined); !ok || n != "user_auth" {
		t.Errorf("defined name: %q %v", n, ok)
	}
	if n, ok := resolveMiddlewareName("auth", defined); !ok || n != "api_auth" {
		t.Errorf(`bare "auth" should alias api_auth: %q %v`, n, ok)
	}
	if _, ok := resolveMiddlewareName("auth", map[string]bool{}); ok {
		t.Error(`"auth" with no api_auth must be reported as undefined`)
	}
	if _, ok := resolveMiddlewareName("nope", defined); ok {
		t.Error("unknown middleware must be reported")
	}
	if _, ok := resolveMiddlewareName("cors", defined); !ok {
		t.Error("globally applied middleware is always acceptable")
	}
}

func TestSortRoutesStaticFirstAndDuplicates(t *testing.T) {
	routes := []Route{
		{Method: "GET", Path: "/api/posts/:id"},
		{Method: "GET", Path: "/api/posts/published"},
		{Method: "POST", Path: "/api/posts/:id"},
		{Method: "GET", Path: "/api/users/:a/posts"},
		{Method: "GET", Path: "/api/users/:b/posts"},
	}
	out, warns := sortRoutesStaticFirst(routes)
	if out[0].Path != "/api/posts/published" {
		t.Errorf("static route must be registered before the :param route, got %v", out)
	}
	if len(warns) != 1 {
		t.Errorf("want 1 duplicate warning (/users/:a/posts vs /:b/posts), got %v", warns)
	}
}

func TestRouteCallVerbs(t *testing.T) {
	if got := routeCall("GET", "/x", "h"); got != `g.Get("/x", h)` {
		t.Errorf("GET: %s", got)
	}
	if got := routeCall("TRACE", "/x", "h"); got != `g.Add([]string{"TRACE"}, "/x", h)` {
		t.Errorf("TRACE: %s", got)
	}
}
