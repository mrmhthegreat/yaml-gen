package utils

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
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

// Param returns the path parameter key as T (default / zero when missing or malformed).
func Param[T paramType](c *gin.Context, key string, def ...T) T {
	return valueOrDefault(c.Param(key), def)
}

// Query returns the query value key as T (default / zero when missing or malformed).
func Query[T paramType](c *gin.Context, key string, def ...T) T {
	return valueOrDefault(c.Query(key), def)
}

// Locals returns a value stored by middleware with c.Set(key, v) (zero value if absent).
func Locals[T any](c *gin.Context, key string) T {
	var zero T
	v, ok := c.Get(key)
	if !ok {
		return zero
	}
	t, _ := v.(T)
	return t
}

// LocalsAny returns the raw value stored by middleware under key (nil if absent).
func LocalsAny(c *gin.Context, key string) any {
	v, _ := c.Get(key)
	return v
}

// ── request / response helpers used by the middleware ───────────────────────────
// (same names and meaning in the fiber and chi utils)

// Header returns the request header key (def, or "", when absent).
func Header(c *gin.Context, key string, def ...string) string {
	if v := c.GetHeader(key); v != "" {
		return v
	}
	if len(def) > 0 {
		return def[0]
	}
	return ""
}

// SetHeader sets a response header.
func SetHeader(c *gin.Context, key, value string) { c.Header(key, value) }

// Path returns the request path.
func Path(c *gin.Context) string { return c.Request.URL.Path }

// ClientIP returns the client IP address.
func ClientIP(c *gin.Context) string { return c.ClientIP() }

// SetLocals stores a value for later handlers; read it with Locals[T].
func SetLocals(c *gin.Context, key string, value any) { c.Set(key, value) }

// SessionAuthenticated reports whether the current session is logged in.
func SessionAuthenticated(c *gin.Context) bool {
	return sessions.Default(c).Get("authenticated") == true
}

// ── web layer helpers (same names and meaning in the fiber and chi utils) ───────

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
func Render(c *gin.Context, view string, data any) {
	if err := views().Render(c.Writer, http.StatusOK, view, data); err != nil {
		log.Printf("[web] render %q: %v", view, err)
		WebError(c, http.StatusInternalServerError, "template_error")
	}
}

// WebError ends the request with the errors/<status> page (errors/500 as fallback).
func WebError(c *gin.Context, status int, msg string) {
	v := views()
	for _, name := range []string{fmt.Sprintf("errors/%d", status), "errors/500"} {
		if v.Has(name) {
			if err := v.Render(c.Writer, status, name, gin.H{"Status": status, "Message": msg, "status": status, "message": msg}); err == nil {
				c.Abort()
				return
			}
			break
		}
	}
	c.String(status, msg)
	c.Abort()
}

// SessionGet reads a value from the current session (nil when absent).
func SessionGet(c *gin.Context, key string) any { return sessions.Default(c).Get(key) }

// SessionSet stores a value in the current session; nil removes the key.
func SessionSet(c *gin.Context, key string, value any) {
	s := sessions.Default(c)
	if value == nil {
		s.Delete(key)
	} else {
		s.Set(key, value)
	}
	_ = s.Save()
}

// SessionDestroy ends the current session (logout).
func SessionDestroy(c *gin.Context) {
	s := sessions.Default(c)
	s.Clear()
	s.Options(sessions.Options{Path: "/", MaxAge: -1})
	_ = s.Save()
}

// Cookie returns the request cookie name ("" when absent).
func Cookie(c *gin.Context, name string) string {
	v, _ := c.Cookie(name)
	return v
}

// FormValue returns a form field (urlencoded or multipart).
func FormValue(c *gin.Context, name string) string { return c.PostForm(name) }

// BindBody decodes the request body (JSON, urlencoded form or multipart) into v.
func BindBody(c *gin.Context, v any) error { return webkit.Bind(c.Request, v) }

// CSRFToken returns the CSRF token the csrf middleware stored under localsKey (the
// default key is "csrf_token"); "" when CSRF is off or the route is not covered.
func CSRFToken(c *gin.Context, localsKey string) string {
	if localsKey == "" {
		localsKey = "csrf_token"
	}
	return c.GetString(localsKey)
}
