// Package errors defines typed validation errors and warnings produced by the
// config loader, the coercion layer, and every module's Validate() method.
//
// A ValidationError is EITHER a hard error (SeverityError) — generation would
// fail or produce broken code — OR a warning (SeverityWarning) — generation
// continues but a fix is recommended. The CLI's --strict flag promotes every
// warning to a hard error so CI can reject noisy configs.
//
// Errors are accumulated (never panicked) so the user sees ALL problems from
// ONE generator run instead of fix-one-rerun-fix-the-next-one loops.
package errors

import (
	"fmt"
	"strings"
)

// Severity classifies how a config problem should be treated.
type Severity int

const (
	// SeverityError: generation would fail or produce broken code.
	SeverityError Severity = iota
	// SeverityWarning: generation continues but a fix is recommended.
	SeverityWarning
)

// String returns the human-readable label ("error" / "warning").
func (s Severity) String() string {
	switch s {
	case SeverityError:
		return "error"
	case SeverityWarning:
		return "warning"
	}
	return "unknown"
}

// ValidationError is one problem found in the loaded config.
//
// Path is a dotted accessor ("models[User].fields[Email].validate") so a user
// can jump straight to the offending YAML block. Module is the top-level
// section name ("authentication", "rbac", "models", ...) for filtering by
// --module. Code is a stable identifier ("auth.requires_session",
// "rbac.role_not_listed", ...) so a CI tool can match on it without parsing
// the human message.
type ValidationError struct {
	Severity Severity
	Module   string
	Path     string
	Code     string
	Message  string
}

// Error implements the error interface. Hard errors and warnings both render;
// callers that want only hard errors should filter on Severity.
func (e ValidationError) Error() string {
	return fmt.Sprintf("[%s] %s: %s (%s; code=%s)",
		e.Severity, e.Path, e.Message, e.Module, e.Code)
}

// IsHard reports whether this is a SeverityError.
func (e ValidationError) IsHard() bool { return e.Severity == SeverityError }

// IsWarning reports whether this is a SeverityWarning.
func (e ValidationError) IsWarning() bool { return e.Severity == SeverityWarning }

// ErrorList is the ordered, append-only list of validation problems produced
// by a Validate() pass.
type ErrorList struct {
	items []ValidationError
}

// New returns an empty ErrorList.
func New() *ErrorList { return &ErrorList{} }

// Add records one problem.
func (l *ErrorList) Add(e ValidationError) { l.items = append(l.items, e) }

// AddError is a shortcut for a hard error.
func (l *ErrorList) AddError(module, path, code, msg string, args ...interface{}) {
	l.Add(ValidationError{
		Severity: SeverityError,
		Module:   module,
		Path:     path,
		Code:     code,
		Message:  fmt.Sprintf(msg, args...),
	})
}

// AddWarning is a shortcut for a warning.
func (l *ErrorList) AddWarning(module, path, code, msg string, args ...interface{}) {
	l.Add(ValidationError{
		Severity: SeverityWarning,
		Module:   module,
		Path:     path,
		Code:     code,
		Message:  fmt.Sprintf(msg, args...),
	})
}

// Items returns the underlying slice (read-only by convention).
func (l *ErrorList) Items() []ValidationError { return l.items }

// Hard returns only the SeverityError items.
func (l *ErrorList) Hard() []ValidationError {
	out := make([]ValidationError, 0, len(l.items))
	for _, e := range l.items {
		if e.IsHard() {
			out = append(out, e)
		}
	}
	return out
}

// Warnings returns only the SeverityWarning items.
func (l *ErrorList) Warnings() []ValidationError {
	out := make([]ValidationError, 0, len(l.items))
	for _, e := range l.items {
		if e.IsWarning() {
			out = append(out, e)
		}
	}
	return out
}

// HasHard reports whether at least one SeverityError is present.
func (l *ErrorList) HasHard() bool {
	for _, e := range l.items {
		if e.IsHard() {
			return true
		}
	}
	return false
}

// HasWarnings reports whether at least one SeverityWarning is present.
func (l *ErrorList) HasWarnings() bool {
	for _, e := range l.items {
		if e.IsWarning() {
			return true
		}
	}
	return false
}

// Len returns the total number of items (errors + warnings).
func (l *ErrorList) Len() int { return len(l.items) }

// AsError returns nil if there are no hard errors, otherwise an error whose
// message lists every hard error. Useful for the loader's last-mile return.
func (l *ErrorList) AsError(strict bool) error {
	failures := l.Hard()
	if strict && l.HasWarnings() {
		failures = append(failures, l.Warnings()...)
	}
	if len(failures) == 0 {
		return nil
	}
	parts := make([]string, len(failures))
	for i, e := range failures {
		parts[i] = e.Error()
	}
	return fmt.Errorf("%d validation failure(s):\n  - %s",
		len(failures), strings.Join(parts, "\n  - "))
}

// Merge appends every item from other into l.
func (l *ErrorList) Merge(other *ErrorList) {
	if other == nil {
		return
	}
	l.items = append(l.items, other.items...)
}
