package errors

import "testing"

func TestErrorList_AddError(t *testing.T) {
	l := New()
	l.AddError("auth", "auth.x", "code", "msg %d", 1)
	if len(l.Items()) != 1 {
		t.Fatalf("expected 1 item, got %d", len(l.Items()))
	}
	if !l.HasHard() {
		t.Error("expected HasHard=true")
	}
	if l.HasWarnings() {
		t.Error("expected HasWarnings=false")
	}
}

func TestErrorList_AddWarning(t *testing.T) {
	l := New()
	l.AddWarning("auth", "auth.x", "code", "msg")
	if !l.HasWarnings() {
		t.Error("expected HasWarnings=true")
	}
	if l.HasHard() {
		t.Error("expected HasHard=false")
	}
}

func TestErrorList_AsError_Strict(t *testing.T) {
	l := New()
	l.AddWarning("auth", "x", "c", "m")
	// not strict -> no error
	if err := l.AsError(false); err != nil {
		t.Errorf("expected nil in non-strict mode, got %v", err)
	}
	// strict -> warning becomes error
	if err := l.AsError(true); err == nil {
		t.Error("expected error in strict mode")
	}
}

func TestErrorList_Merge(t *testing.T) {
	a := New()
	a.AddError("a", "x", "c", "m")
	b := New()
	b.AddWarning("b", "x", "c", "m")
	a.Merge(b)
	if len(a.Items()) != 2 {
		t.Errorf("expected 2 items after merge, got %d", len(a.Items()))
	}
}

func TestValidationError_IsHard_IsWarning(t *testing.T) {
	e := ValidationError{Severity: SeverityError}
	if !e.IsHard() || e.IsWarning() {
		t.Error("SeverityError classification wrong")
	}
	w := ValidationError{Severity: SeverityWarning}
	if w.IsHard() || !w.IsWarning() {
		t.Error("SeverityWarning classification wrong")
	}
}

func TestSeverity_String(t *testing.T) {
	if SeverityError.String() != "error" {
		t.Errorf("expected 'error', got %q", SeverityError.String())
	}
	if SeverityWarning.String() != "warning" {
		t.Errorf("expected 'warning', got %q", SeverityWarning.String())
	}
}

func TestErrorList_Hard_Warnings_Filters(t *testing.T) {
	l := New()
	l.AddError("a", "x", "c", "m1")
	l.AddWarning("b", "x", "c", "m2")
	l.AddError("c", "x", "c", "m3")
	if len(l.Hard()) != 2 {
		t.Errorf("expected 2 hard, got %d", len(l.Hard()))
	}
	if len(l.Warnings()) != 1 {
		t.Errorf("expected 1 warning, got %d", len(l.Warnings()))
	}
}
