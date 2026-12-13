// Package paths is the only place that resolves PSATUI's on-disk locations.
//
// Locations come from github.com/adrg/xdg so they follow each OS's conventions
// (Linux, macOS, Windows) and honor the XDG_* environment variables. State and
// cache live in their own subfolders because on macOS and Windows the config
// and state base directories are the same.
package paths

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/adrg/xdg"
)

const (
	appDir     = "psatui"
	configName = "config.yaml"
	stateDir   = appDir + "/state"
	cacheDir   = appDir + "/cache"
)

// ConfigFile returns the path of config.yaml, creating its parent directory.
func ConfigFile() (string, error) {
	return xdg.ConfigFile(appDir + "/" + configName)
}

// StateFile returns the path of name inside the state directory, creating the
// directory.
func StateFile(name string) (string, error) {
	return xdg.StateFile(stateDir + "/" + name)
}

// CacheFile returns the path of name inside the cache directory, creating the
// directory.
func CacheFile(name string) (string, error) {
	return xdg.CacheFile(cacheDir + "/" + name)
}

// CacheDir returns the cache directory without creating it.
func CacheDir() string {
	return filepath.Join(xdg.CacheHome, filepath.FromSlash(cacheDir))
}

// ClearCache removes the cache directory and everything in it. A missing
// directory is not an error.
func ClearCache() error {
	return os.RemoveAll(CacheDir())
}

// WriteFile writes data to path atomically with 0600 permissions: it writes a
// temp file in the same directory, then renames it over path, so readers never
// see a partial file.
func WriteFile(path string, data []byte) (err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	// CreateTemp already uses 0600; Chmod keeps that explicit across platforms.
	if err := tmp.Chmod(0o600); err != nil {
		return fmt.Errorf("chmod %s: %w", tmp.Name(), err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("write %s: %w", tmp.Name(), err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("sync %s: %w", tmp.Name(), err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close %s: %w", tmp.Name(), err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("rename to %s: %w", path, err)
	}
	return nil
}
