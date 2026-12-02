package utils

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/csrf"
	"github.com/gofiber/fiber/v3/middleware/session"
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

// ── request helpers ──────────────────────────────────────────────────────────
// Handlers and middleware read path params, query values and context values
// ONLY through these three generics (the same names exist in the gin and chi
// utils), so the framework is touched in exactly one place: this file.
// A missing / malformed value yields the default (or the zero value), never an
// error — callers validate with a zero-value check.

type paramType interface {
	string | int | int8 | int16 | int32 | int64 | uint | uint8 | uint16 | uint32 | uint64 | float32 | float64 | bool
}

// Param returns the path parameter key as T.
func Param[T paramType](c fiber.Ctx, key string, def ...T) T {
	return fiber.Params[T](c, key, def...)
}

// Query returns the query value key as T.
func Query[T paramType](c fiber.Ctx, key string, def ...T) T {
	return fiber.Query[T](c, key, def...)
}

// Locals returns a value stored by middleware with c.Locals(key, v) (zero value if absent).
func Locals[T any](c fiber.Ctx, key string) T {
	return fiber.Locals[T](c, key)
}

// LocalsAny returns the raw value stored under key (nil if absent).
func LocalsAny(c fiber.Ctx, key string) any {
	return c.Locals(key)
}

// CSRFToken returns the CSRF token of the current request for templates.
// It asks the csrf middleware first (csrf.TokenFromContext) and falls back to
// the configured locals key (Locals[string]). It never panics: an empty
// string means "no token" (CSRF disabled or middleware not on this route).
func CSRFToken(c fiber.Ctx, localsKey string) string {
	if t := csrf.TokenFromContext(c); t != "" {
		return t
	}
	if localsKey == "" {
		return ""
	}
	return Locals[string](c, localsKey)
}

// ── request / response helpers used by the middleware ───────────────────────────
// (same names and meaning in the gin and chi utils)

// Header returns the request header key (def, or "", when absent).
func Header(c fiber.Ctx, key string, def ...string) string { return c.Get(key, def...) }

// SetHeader sets a response header.
func SetHeader(c fiber.Ctx, key, value string) { c.Set(key, value) }

// Path returns the request path.
func Path(c fiber.Ctx) string { return c.Path() }

// ClientIP returns the client IP address.
func ClientIP(c fiber.Ctx) string { return c.IP() }

// SetLocals stores a value for later handlers; read it with Locals[T].
func SetLocals(c fiber.Ctx, key string, value any) { c.Locals(key, value) }

// SessionAuthenticated reports whether the current session is logged in.
func SessionAuthenticated(c fiber.Ctx) bool {
	sess := session.FromContext(c)
	return sess != nil && sess.Get("authenticated") == true
}

// ── web layer helpers (same names and meaning in the gin and chi utils) ─────────
// Server-rendered handlers only talk to these, never to the framework directly.

// Render renders the html view (path without extension, e.g. "basic/signup").
func Render(c fiber.Ctx, view string, data any) error { return c.Render(view, data) }

// WebError ends the request with an error page (rendered by the app's error handler).
func WebError(c fiber.Ctx, status int, msg string) error { return fiber.NewError(status, msg) }

// SessionGet reads a value from the current session (nil when absent / no session).
func SessionGet(c fiber.Ctx, key string) any {
	if sess := session.FromContext(c); sess != nil {
		return sess.Get(key)
	}
	return nil
}

// SessionSet stores a value in the current session; nil removes the key.
func SessionSet(c fiber.Ctx, key string, value any) {
	sess := session.FromContext(c)
	if sess == nil {
		return
	}
	if value == nil {
		sess.Delete(key)
		return
	}
	sess.Set(key, value)
}

// SessionDestroy ends the current session (logout).
func SessionDestroy(c fiber.Ctx) {
	if sess := session.FromContext(c); sess != nil {
		_ = sess.Destroy()
	}
}

// Cookie returns the request cookie name ("" when absent).
func Cookie(c fiber.Ctx, name string) string { return c.Cookies(name) }

// FormValue returns a form field (urlencoded or multipart).
func FormValue(c fiber.Ctx, name string) string { return c.FormValue(name) }

// BindBody decodes the request body (JSON, urlencoded form or multipart) into v.
func BindBody(c fiber.Ctx, v any) error { return c.Bind().Body(v) }
