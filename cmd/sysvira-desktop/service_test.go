package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vanam-san/sysvira/internal/config"
	"github.com/vanam-san/sysvira/internal/engine"
)

func TestHistoryIsSavedBeforeSigningOut(t *testing.T) {
	dir := t.TempDir()
	s := &Service{engine: engine.New(engine.Options{Settings: config.Defaults(), DataDir: dir})}
	title := s.engine.TestAlert().Title
	asked := false
	s.finish(func(context.Context) {
		asked = true
		saved, err := os.ReadFile(filepath.Join(dir, "alerts.json"))
		if err != nil || title == "" || !strings.Contains(string(saved), title) {
			t.Errorf("the alert wasn't saved before signing out: %v", err)
		}
	})
	if !asked {
		t.Fatal("the hub session wasn't ended")
	}
}
