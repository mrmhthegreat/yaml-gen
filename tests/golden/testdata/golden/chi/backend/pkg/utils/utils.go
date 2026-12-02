package utils

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"
	"sandbox/backend/pkg/webkit"
)

func GetFormValue(form *multipart.Form, key string) string {
	if values, ok := form.Value[key]; ok && len(values) > 0 {
		return values[0]
	}
	return ""
}

func RoundToTwoDecimals(amount float64) float64 { return math.Round(amount*100) / 100 }
func FixAmount(amount float64) float64          { return RoundToTwoDecimals(amount) }
func StringPtr(s string) *string                { return &s }
func IntPtr(i int) *int                         { return &i }
func BoolPtr(b bool) *bool                      { return &b }

func GenerateRandomString(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = charset[rand.Intn(len(charset))]
	}
	return string(b)
}

func GenerateNumericCode(length int) string {
	const digits = "0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = digits[rand.Intn(len(digits))]
	}
	return string(b)
}

func GenerateRandomState(length ...int) string {
	n := 32
	if len(length) > 0 && length[0] > 0 {
		n = length[0]
	}
	return GenerateRandomString(n)
}

func FormatTime(t time.Time) string         { return t.Format(time.RFC3339) }
func ParseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }
func IsExpired(t time.Time) bool            { return time.Now().After(t) }
func IsValidEmail(email string) bool {
	return len(email) > 3 && strings.Contains(email, "@") && strings.Contains(email, ".")
}

// GoogleUser is the verified payload of a Google ID token.
type GoogleUser struct {
	ID      string `json:"sub"`
	Email   string `json:"email"`
	Name    string `json:"name"`
	Picture string `json:"picture"`
	Aud     string `json:"aud"`
}

// VerifyGoogleIDToken validates an ID token with Google and returns its
// payload. When GOOGLE_CLIENT_ID is set the token's audience must match it.
func VerifyGoogleIDToken(idToken string) (*GoogleUser, error) {
	resp, err := http.Get("https://oauth2.googleapis.com/tokeninfo?id_token=" + url.QueryEscape(idToken))
	if err != nil {
		return nil, fmt.Errorf("token verification failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("invalid google id token")
	}
	var u GoogleUser
	if err := json.NewDecoder(resp.Body).Decode(&u); err != nil {
		return nil, fmt.Errorf("failed to decode: %w", err)
	}
	if u.ID == "" {
		return nil, fmt.Errorf("invalid google id token: no subject")
	}
	if cid := os.Getenv("GOOGLE_CLIENT_ID"); cid != "" && u.Aud != cid {
		return nil, fmt.Errorf("google id token audience mismatch")
	}
	return &u, nil
}

// ── request helpers (mirror fiber.Params / fiber.Query / fiber.Locals) ─────────
// The generated handlers read path params, query values and context values
// through these generics so they look the same on every framework: a missing
// or malformed value yields the default (or the zero value), never an error.

type paramType interface {
	string | int | int8 | int16 | int32 | int64 | uint | uint8 | uint16 | uint32 | uint64 | float32 | float64 | bool
}

// parseParam converts raw into T; ok is false when raw is empty or malformed.
func parseParam[T paramType](raw string) (v T, ok bool) {
	if raw == "" {
		return v, false
	}
	var err error
	switch p := any(&v).(type) {
	case *string:
		*p = raw
	case *bool:
		var b bool
		if b, err = strconv.ParseBool(raw); err == nil {
			*p = b
		}
	case *int:
		var n int64
		if n, err = strconv.ParseInt(raw, 10, strconv.IntSize); err == nil {
			*p = int(n)
		}
	case *int8:
		var n int64
		if n, err = strconv.ParseInt(raw, 10, 8); err == nil {
			*p = int8(n)
		}
	case *int16:
		var n int64
		if n, err = strconv.ParseInt(raw, 10, 16); err == nil {
			*p = int16(n)
		}
	case *int32:
		var n int64
		if n, err = strconv.ParseInt(raw, 10, 32); err == nil {
			*p = int32(n)
		}
	case *int64:
		*p, err = strconv.ParseInt(raw, 10, 64)
	case *uint:
		var n uint64
		if n, err = strconv.ParseUint(raw, 10, strconv.IntSize); err == nil {
			*p = uint(n)
		}
	case *uint8:
		var n uint64
		if n, err = strconv.ParseUint(raw, 10, 8); err == nil {
			*p = uint8(n)
		}
	case *uint16:
		var n uint64
		if n, err = strconv.ParseUint(raw, 10, 16); err == nil {
			*p = uint16(n)
		}
	case *uint32:
		var n uint64
		if n, err = strconv.ParseUint(raw, 10, 32); err == nil {
			*p = uint32(n)
		}
	case *uint64:
		*p, err = strconv.ParseUint(raw, 10, 64)
	case *float32:
		var f float64
		if f, err = strconv.ParseFloat(raw, 32); err == nil {
			*p = float32(f)
		}
	case *float64:
		*p, err = strconv.ParseFloat(raw, 64)
	}
	if err != nil {
		var zero T
		return zero, false
	}
	return v, true
}

func valueOrDefault[T paramType](raw string, def []T) T {
	if v, ok := parseParam[T](raw); ok {
		return v
	}
	var zero T
	if len(def) > 0 {
		return def[0]
	}
	return zero
}

// Param returns the URL parameter key as T (default / zero when missing or malformed).
func Param[T paramType](r *http.Request, key string, def ...T) T {
	return valueOrDefault(chi.URLParam(r, key), def)
}

// Query returns the query value key as T (default / zero when missing or malformed).
func Query[T paramType](r *http.Request, key string, def ...T) T {
	return valueOrDefault(r.URL.Query().Get(key), def)
}

// Locals returns a value stored by middleware with context.WithValue(ctx, key, v)
// (zero value if absent). Keys are plain strings, e.g. "user_id".
func Locals[T any](r *http.Request, key string) T {
	var zero T
	t, ok := r.Context().Value(key).(T)
	if !ok {
		return zero
	}
	return t
}

// FormFile returns the uploaded file header for a multipart form field.
func FormFile(r *http.Request, name string) (*multipart.FileHeader, error) {
	f, fh, err := r.FormFile(name)
	if err != nil {
		return nil, err
	}
	_ = f.Close()
	return fh, nil
}

// JSON writes v as a JSON response with the given status code.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// LocalsAny returns the raw value stored by middleware under key (nil if absent).
func LocalsAny(r *http.Request, key string) any {
	return r.Context().Value(key)
}

// ── request / response helpers used by the middleware ───────────────────────────
// (same names and meaning in the fiber and gin utils; chi's response writer and
// request are separate objects, so SetHeader takes the writer and SetLocals
// returns the request carrying the new value: r = SetLocals(r, key, v))

// Header returns the request header key (def, or "", when absent).
func Header(r *http.Request, key string, def ...string) string {
	if v := r.Header.Get(key); v != "" {
		return v
	}
	if len(def) > 0 {
		return def[0]
	}
	return ""
}

// SetHeader sets a response header.
func SetHeader(w http.ResponseWriter, key, value string) { w.Header().Set(key, value) }

// Path returns the request path.
func Path(r *http.Request) string { return r.URL.Path }

// ClientIP returns the client IP (first X-Forwarded-For hop, else the peer address).
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// SetLocals returns the request carrying value under key; read it with Locals[T].
func SetLocals(r *http.Request, key string, value any) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), key, value))
}

// Sessions is the SCS session manager (set by middleware.SetupGlobalMiddleware).
// Web handlers use it directly: utilspkg.Sessions.Put(r.Context(), "authenticated", true).
var Sessions *scs.SessionManager

// SessionAuthenticated reports whether the session is logged in.
func SessionAuthenticated(r *http.Request) bool {
	return Sessions != nil && Sessions.GetBool(r.Context(), "authenticated")
}

// ── web layer helpers (same names and meaning in the fiber and gin utils) ───────
// chi's response writer and request are separate objects: helpers that answer take
// the writer, helpers that read take the request.

var (
	viewsOnce sync.Once
	viewsInst *webkit.Views
)

func views() *webkit.Views {
	viewsOnce.Do(func() {
		viewsInst = webkit.NewViews("./html/templates", ".html", true, webkit.Funcs())
	})
	return viewsInst
}

// Render renders the html view (path without extension, e.g. "basic/signup").
func Render(w http.ResponseWriter, view string, data any) {
	if err := views().Render(w, http.StatusOK, view, data); err != nil {
		log.Printf("[web] render %q: %v", view, err)
		WebError(w, http.StatusInternalServerError, "template_error")
	}
}

// WebError ends the request with the errors/<status> page (errors/500 as fallback).
func WebError(w http.ResponseWriter, status int, msg string) {
	v := views()
	for _, name := range []string{fmt.Sprintf("errors/%d", status), "errors/500"} {
		if v.Has(name) {
			if err := v.Render(w, status, name, map[string]any{"Status": status, "Message": msg, "status": status, "message": msg}); err == nil {
				return
			}
			break
		}
	}
	http.Error(w, msg, status)
}

// SessionGet reads a value from the current session (nil when absent).
func SessionGet(r *http.Request, key string) any {
	if Sessions == nil {
		return nil
	}
	return Sessions.Get(r.Context(), key)
}

// SessionSet stores a value in the current session; nil removes the key. The session
// is saved by the LoadAndSave middleware when the handler returns.
func SessionSet(r *http.Request, key string, value any) {
	if Sessions == nil {
		return
	}
	if value == nil {
		Sessions.Remove(r.Context(), key)
		return
	}
	Sessions.Put(r.Context(), key, value)
}

// SessionDestroy ends the current session (logout).
func SessionDestroy(r *http.Request) {
	if Sessions != nil {
		_ = Sessions.Destroy(r.Context())
	}
}

// Cookie returns the request cookie name ("" when absent).
func Cookie(r *http.Request, name string) string {
	if ck, err := r.Cookie(name); err == nil {
		return ck.Value
	}
	return ""
}

// FormValue returns a form field (urlencoded or multipart).
func FormValue(r *http.Request, name string) string { return r.FormValue(name) }

// CSRFToken returns the CSRF token for templates. chi protects state-changing requests
// with the stdlib cross-origin check (Sec-Fetch-Site / Origin), which needs no token,
// so this is always "".
func CSRFToken(r *http.Request, localsKey string) string { return "" }

// BindBody decodes the request body (JSON, urlencoded form or multipart) into v.
func BindBody(r *http.Request, v any) error { return webkit.Bind(r, v) }
