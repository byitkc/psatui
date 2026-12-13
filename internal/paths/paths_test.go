package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/adrg/xdg"
)

// useTempXDG points every XDG base dir at a fresh temp dir.
func useTempXDG(t *testing.T) (config, state, cache string) {
	t.Helper()
	root := t.TempDir()
	config = filepath.Join(root, "config")
	state = filepath.Join(root, "state")
	cache = filepath.Join(root, "cache")
	t.Setenv("XDG_CONFIG_HOME", config)
	t.Setenv("XDG_STATE_HOME", state)
	t.Setenv("XDG_CACHE_HOME", cache)
	xdg.Reload()
	t.Cleanup(xdg.Reload)
	return config, state, cache
}

func TestLocationsAreSeparated(t *testing.T) {
	config, state, cache := useTempXDG(t)

	got, err := ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(config, "psatui", "config.yaml"); got != want {
		t.Errorf("ConfigFile = %q, want %q", got, want)
	}

	got, err = StateFile("psatui.log")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(state, "psatui", "state", "psatui.log"); got != want {
		t.Errorf("StateFile = %q, want %q", got, want)
	}

	got, err = CacheFile("boards.json")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(cache, "psatui", "cache", "boards.json"); got != want {
		t.Errorf("CacheFile = %q, want %q", got, want)
	}
	if want := filepath.Join(cache, "psatui", "cache"); CacheDir() != want {
		t.Errorf("CacheDir = %q, want %q", CacheDir(), want)
	}
}

func TestStateAndCacheDoNotCollideWithConfigWhenBaseDirsMatch(t *testing.T) {
	// macOS and Windows resolve config and state to the same base dir.
	shared := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", shared)
	t.Setenv("XDG_STATE_HOME", shared)
	t.Setenv("XDG_CACHE_HOME", shared)
	xdg.Reload()
	t.Cleanup(xdg.Reload)

	cfg, err := ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	state, err := StateFile("config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cache, err := CacheFile("config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if cfg == state || cfg == cache || state == cache {
		t.Fatalf("paths collide: config=%q state=%q cache=%q", cfg, state, cache)
	}
}

func TestClearCacheRemovesOnlyCache(t *testing.T) {
	useTempXDG(t)

	cachePath, err := CacheFile("boards.json")
	if err != nil {
		t.Fatal(err)
	}
	statePath, err := StateFile("filters.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{cachePath, statePath} {
		if err := WriteFile(p, []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}

	if err := ClearCache(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(CacheDir()); !os.IsNotExist(err) {
		t.Errorf("cache dir still exists: %v", err)
	}
	if _, err := os.Stat(statePath); err != nil {
		t.Errorf("state file removed: %v", err)
	}
	// Clearing an already-missing cache is fine.
	if err := ClearCache(); err != nil {
		t.Errorf("second ClearCache: %v", err)
	}
}

func TestWriteFileReplacesAtomically(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested")
	path := filepath.Join(dir, "data.json")

	if err := WriteFile(path, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(path, []byte("second")); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "second" {
		t.Errorf("content = %q, want %q", got, "second")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("leftover temp files: %v", names)
	}

	if runtime.GOOS == "windows" {
		return // Unix permission bits do not apply.
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("file perm = %o, want 600", perm)
	}
	dinfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := dinfo.Mode().Perm(); perm != 0o700 {
		t.Errorf("dir perm = %o, want 700", perm)
	}
}
