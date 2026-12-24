package domain

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestStatusOf(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want State
	}{
		{nil, Available},
		{os.ErrPermission, Permission},
		{errors.New("Access is denied."), Permission},
		{errors.New("not implemented yet"), Unsupported},
		{errors.New(`open C:\Users\someone\secret`), Unavailable},
	} {
		got := StatusOf(tc.err, "sensors")
		if got.State != tc.want {
			t.Errorf("StatusOf(%v) = %s, want %s", tc.err, got.State, tc.want)
		}
		if strings.Contains(got.Detail, "secret") {
			t.Errorf("status leaks error text: %s", got.Detail)
		}
	}
}

func TestClean(t *testing.T) {
	if got := Clean("\x1b[31mred\u202e\n"); got != "[31mred" {
		t.Fatalf("Clean() = %q", got)
	}
}

func TestSpan(t *testing.T) {
	for d, want := range map[time.Duration]string{
		0: "less than a second", 12 * time.Second: "12 s", time.Minute: "1 min", 90 * time.Second: "1 min 30 s",
		125 * time.Minute: "2 h 5 min", 76 * time.Hour: "3 d 4 h",
	} {
		if got := Span(d); got != want {
			t.Errorf("Span(%v) = %q, want %q", d, got, want)
		}
	}
}
