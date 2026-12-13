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

func TestTicketFlag(t *testing.T) {
	ok := map[string][]string{
		"-t N":        {"-t", "642539"},
		"--ticket N":  {"--ticket", "642539"},
		"-t=N":        {"-t=642539"},
		"--ticket=#N": {"--ticket=#642539"},
	}
	for name, args := range ok {
		id, isFlag, err := ticketFlag(args)
		if !isFlag || err != nil || id != 642539 {
			t.Errorf("%s: got %d, %v, %v", name, id, isFlag, err)
		}
	}
	for _, args := range [][]string{{"-t"}, {"--ticket", "abc"}, {"-t", "0"}, {"-t=-4"}, {"--ticket="}} {
		if _, isFlag, err := ticketFlag(args); !isFlag || err == nil {
			t.Errorf("%v: isFlag = %v, err = %v; want flag error", args, isFlag, err)
		}
	}
	for _, args := range [][]string{nil, {"cache", "clear"}, {"version"}, {"-tx"}} {
		if _, isFlag, _ := ticketFlag(args); isFlag {
			t.Errorf("%v treated as a ticket flag", args)
		}
	}
}

func TestBadTicketFlagIsUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--ticket", "abc"}, &stdout, &stderr); code != 2 {
		t.Errorf("exit %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), `invalid ticket number "abc"`) || !strings.Contains(stderr.String(), "--ticket NUMBER") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestUnknownCommandIsUsageError(t *testing.T) {
	for _, args := range [][]string{{"cache"}, {"cache", "nuke"}, {"bogus"}} {
		var stdout, stderr bytes.Buffer
		if code := run(args, &stdout, &stderr); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
		if !strings.Contains(stderr.String(), "Usage:") {
			t.Errorf("%v: stderr = %q", args, stderr.String())
		}
	}
}
