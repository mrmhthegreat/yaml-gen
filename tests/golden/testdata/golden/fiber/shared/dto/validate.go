package dto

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

var alnum = regexp.MustCompile(`^[a-zA-Z0-9]+$`)

func IsEmail(s string) bool { a, err := mail.ParseAddress(s); return err == nil && a.Address == s }
func IsAlnum(s string) bool { return alnum.MatchString(s) }
func Len(s string) int      { return utf8.RuneCountInString(s) }
