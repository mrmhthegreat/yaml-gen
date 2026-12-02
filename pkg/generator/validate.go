package generator

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mrmhthegreat/yaml-gen/pkg/coercion"
)

// plain Go check lines (no reflection, no go-playground tags) and provides
// the static FieldErrors runtime emitted once per project as
// pkg/dto/validate.go.

var numericGoTypes = map[string]bool{
	"int": true, "int32": true, "int64": true, "uint": true,
	"uint32": true, "uint64": true, "float32": true, "float64": true,
}

var cmpOps = map[string]string{
	"min": "<", "max": ">", "len": "!=", "gt": "<=", "gte": "<", "lt": ">=", "lte": ">",
}

var cmpMsg = map[string]string{
	"min": "must be at least", "max": "must be at most", "len": "must have length",
	"gt": "must be greater than", "gte": "must be at least", "lt": "must be less than", "lte": "must be at most",
}

// fieldChecks generates the Go validation lines for one field.
// member is the Go accessor, e.g. `r.Title`.
func fieldChecks(f *coercion.Field, member string, isPtr, partial bool) []string {
	rules := []string{}
	for _, r := range strings.Split(f.Validate, ",") {
		if s := strings.TrimSpace(r); s != "" {
			rules = append(rules, s)
		}
	}
	omit := partial || containsStr(rules, "omitempty")
	filtered := []string{}
	for _, r := range rules {
		if r != "omitempty" && r != "dive" {
			filtered = append(filtered, r)
		}
	}
	if len(filtered) == 0 {
		return nil
	}
	kind := f.Kind
	base := strings.TrimPrefix(f.Type, "*")
	var typ string
	switch {
	case kind == coercion.KindEnum:
		typ = "enum"
	case kind == coercion.KindArray:
		typ = "slice"
	case base == "string":
		typ = "str"
	case numericGoTypes[base]:
		typ = "num"
	}
	if typ == "" {
		return nil
	}
	key := f.JSON
	if key == "" {
		key = strings.ToLower(f.Name)
	}
	zero := map[string]string{"str": `v == ""`, "num": "v == 0", "slice": "len(v) == 0", "enum": `v == ""`}[typ]
	size := map[string]string{"str": "Len(v)", "slice": "len(v)", "num": "v", "enum": "Len(string(v))"}[typ]

	required := containsStr(filtered, "required") && !omit
	type cond struct{ c, msg string }
	conds := []cond{}
	if required {
		conds = append(conds, cond{zero, "is required"})
	}
	if typ == "enum" {
		conds = append(conds, cond{"!v.IsValid()", "is not a valid value"})
	}
	for _, r := range filtered {
		name, arg := r, ""
		if i := strings.Index(r, "="); i >= 0 {
			name, arg = r[:i], r[i+1:]
		}
		switch {
		case name == "required":
			// handled above
		case name == "email" && typ == "str":
			conds = append(conds, cond{"!IsEmail(v)", "must be a valid email"})
		case name == "alphanum" && typ == "str":
			conds = append(conds, cond{"!IsAlnum(v)", "must be letters and digits only"})
		case cmpOps[name] != "":
			if typ == "str" && (name == "min" || name == "max" || name == "len") {
				// length compare for strings
				op := map[string]string{"min": "<", "max": ">", "len": "!="}[name]
				conds = append(conds, cond{fmt.Sprintf("Len(v) %s %s", op, arg), fmt.Sprintf("%s %s", cmpMsg[name], arg)})
			} else {
				conds = append(conds, cond{fmt.Sprintf("%s %s %s", size, cmpOps[name], arg), fmt.Sprintf("%s %s", cmpMsg[name], arg)})
			}
		case name == "oneof" && typ == "str":
			vals := strings.Fields(arg)
			notEq := []string{}
			for _, v := range vals {
				b, _ := json.Marshal(v)
				notEq = append(notEq, fmt.Sprintf("v != %s", string(b)))
			}
			quoted := []string{}
			for _, v := range vals {
				quoted = append(quoted, fmt.Sprintf("%q", v))
			}
			conds = append(conds, cond{strings.Join(notEq, " && "), "must be one of: " + strings.Join(quoted, ", ")})
		case name == "oneof" && typ == "enum":
			// IsValid() covers it
		}
	}
	if len(conds) == 0 {
		return nil
	}

	// build the if/else-if chain
	var chain []string
	for i, c := range conds {
		prefix := "} else "
		if i == 0 {
			prefix = ""
		}
		chain = append(chain, fmt.Sprintf("%sif %s {", prefix, c.c))
		chain = append(chain, fmt.Sprintf("\terrs[%q] = %q", key, c.msg))
	}
	chain = append(chain, "}")

	var L []string
	k, _ := json.Marshal(key)
	if isPtr {
		L = append(L, fmt.Sprintf("if %s != nil {", member))
		L = append(L, fmt.Sprintf("\tv := *%s", member))
		for _, c := range chain {
			L = append(L, "\t"+c)
		}
		if required {
			L = append(L, "} else {")
			L = append(L, fmt.Sprintf("\terrs[%s] = \"is required\"", string(k)))
		}
		L = append(L, "}")
	} else {
		L = append(L, "{")
		L = append(L, fmt.Sprintf("\tv := %s", member))
		if omit {
			L = append(L, fmt.Sprintf("\tif !(%s) {", zero))
			for _, c := range chain {
				L = append(L, "\t\t"+c)
			}
			L = append(L, "\t}")
		} else {
			for _, c := range chain {
				L = append(L, "\t"+c)
			}
		}
		L = append(L, "}")
	}
	return L
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// fieldErrorsRuntime is the static FieldErrors + helpers emitted once per
const fieldErrorsRuntime = `package dto

import (
	"net/mail"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// FieldErrors maps json field name -> message.
type FieldErrors map[string]string

func (e FieldErrors) Error() string {
	keys := make([]string, 0, len(e))
	for k := range e {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+" "+e[k])
	}
	return strings.Join(parts, "; ")
}
func (e FieldErrors) Add(field, msg string) {
	if _, ok := e[field]; !ok {
		e[field] = msg
	}
}

// OrNil returns nil when there are no errors (avoids the typed-nil error trap).
func (e FieldErrors) OrNil() error {
	if len(e) == 0 {
		return nil
	}
	return e
}

var alnum = regexp.MustCompile(` + "`" + `^[a-zA-Z0-9]+$` + "`" + `)

func IsEmail(s string) bool { a, err := mail.ParseAddress(s); return err == nil && a.Address == s }
func IsAlnum(s string) bool { return alnum.MatchString(s) }
func Len(s string) int      { return utf8.RuneCountInString(s) }
`

// basicResponseRuntime is emitted once per project as
// pkg/response/basic_response.go (formatTime helpers used by converters).
const basicResponseRuntime = `package response

import "time"

// SuccessResponse is a generic success response
type SuccessResponse struct {
	Status  string      ` + "`json:\"status\"`" + `
	Message string      ` + "`json:\"message\"`" + `
	Data    interface{} ` + "`json:\"data,omitempty\"`" + `
}

// ErrorResponse is a generic error response
type ErrorResponse struct {
	Error   string       ` + "`json:\"error\"`" + `
	Message *string      ` + "`json:\"message,omitempty\"`" + `
	Details *interface{} ` + "`json:\"details,omitempty\"`" + `
}

// formatTime returns an ISO 8601 formatted string
func formatTime(t time.Time) string {
	return t.Format(time.RFC3339)
}

// formatTimePtr returns an ISO 8601 formatted string for a pointer, nil-safe
func formatTimePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format(time.RFC3339)
	return &s
}
`
