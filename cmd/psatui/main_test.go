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

func TestParseStartFlags(t *testing.T) {
	ok := map[string]struct {
		args []string
		want startFlags
	}{
		"-t N":         {[]string{"-t", "642539"}, startFlags{ticket: 642539}},
		"--ticket N":   {[]string{"--ticket", "642539"}, startFlags{ticket: 642539}},
		"-t=N":         {[]string{"-t=642539"}, startFlags{ticket: 642539}},
		"--ticket=#N":  {[]string{"--ticket=#642539"}, startFlags{ticket: 642539}},
		"-b NAME":      {[]string{"-b", "Help Desk"}, startFlags{board: "Help Desk"}},
		"--board=NAME": {[]string{"--board=Internal Support"}, startFlags{board: "Internal Support"}},
	}
	for name, tt := range ok {
		got, isFlag, err := parseStartFlags(tt.args)
		if !isFlag || err != nil || got != tt.want {
			t.Errorf("%s: got %+v, %v, %v", name, got, isFlag, err)
		}
	}
	bad := [][]string{
		{"-t"},
		{"--ticket", "abc"},
		{"-t", "0"},
		{"-t=-4"},
		{"--ticket="},
		{"-b"},
		{"--board", "  "},
		{"--board="},
		{"-t", "5", "-b", "Help Desk"},
		{"-b", "Help Desk", "extra"},
	}
	for _, args := range bad {
		if _, isFlag, err := parseStartFlags(args); !isFlag || err == nil {
			t.Errorf("%v: isFlag = %v, err = %v; want flag error", args, isFlag, err)
		}
	}
	for _, args := range [][]string{nil, {"cache", "clear"}, {"version"}, {"-tx"}, {"--help"}} {
		if _, isFlag, _ := parseStartFlags(args); isFlag {
			t.Errorf("%v treated as start flags", args)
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
