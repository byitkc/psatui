package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/adrg/xdg"

	"github.com/byitkc/psatui/internal/paths"
)

func TestCacheClear(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	xdg.Reload()
	t.Cleanup(xdg.Reload)

	f, err := paths.CacheFile("examplecorp@na.myconnectwise.net/boards.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := paths.WriteFile(f, []byte("{}")); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := run([]string{"cache", "clear"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	if _, err := os.Stat(paths.CacheDir()); !os.IsNotExist(err) {
		t.Errorf("cache dir still exists: %v", err)
	}
	if !strings.Contains(stdout.String(), paths.CacheDir()) {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestUnknownCommandIsUsageError(t *testing.T) {
	for _, args := range [][]string{nil, {"cache"}, {"cache", "nuke"}, {"bogus"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
		if !strings.Contains(stderr.String(), "Usage:") {
			t.Errorf("%v: stderr = %q", args, stderr.String())
		}
	}
}
