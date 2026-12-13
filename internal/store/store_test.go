package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrg/xdg"

	"github.com/byitkc/psatui/internal/paths"
	"github.com/byitkc/psatui/internal/psa/model"
)

func useTempCache(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	xdg.Reload()
	t.Cleanup(xdg.Reload)
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func newTestStore(c *clock) *Store {
	s := New("examplecorp", "na.myconnectwise.net", time.Hour, nil)
	s.now = c.now
	return s
}

// counter returns a fetch func that returns value and counts calls.
func counter[T any](value T, calls *int) func(context.Context) (T, error) {
	return func(context.Context) (T, error) {
		*calls++
		return value, nil
	}
}

var boards = []model.Named{{ID: 1, Name: "Help Desk"}, {ID: 2, Name: "Projects"}}

func TestGetCachesInMemoryAndOnDisk(t *testing.T) {
	useTempCache(t)
	clk := &clock{t: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)}
	ctx := context.Background()
	var calls int

	s := newTestStore(clk)
	for range 2 {
		got, err := Get(ctx, s, "boards", counter(boards, &calls))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || got[0].Name != "Help Desk" {
			t.Fatalf("got %+v", got)
		}
	}
	if calls != 1 {
		t.Errorf("fetches = %d, want 1 (memory hit)", calls)
	}

	// A new Store (new process) reads from disk without fetching.
	s2 := newTestStore(clk)
	got, err := Get(ctx, s2, "boards", counter(boards, &calls))
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(got) != 2 || got[1].Name != "Projects" {
		t.Errorf("disk hit: fetches = %d, got %+v", calls, got)
	}
}

func TestGetRefetchesAfterTTL(t *testing.T) {
	useTempCache(t)
	clk := &clock{t: time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)}
	ctx := context.Background()
	var calls int
	s := newTestStore(clk)

	if _, err := Get(ctx, s, "boards", counter(boards, &calls)); err != nil {
		t.Fatal(err)
	}
	clk.t = clk.t.Add(59 * time.Minute)
	if _, err := Get(ctx, s, "boards", counter(boards, &calls)); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("fetches before expiry = %d, want 1", calls)
	}

	clk.t = clk.t.Add(2 * time.Minute)
	if _, err := Get(ctx, newTestStore(clk), "boards", counter(boards, &calls)); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("fetches after expiry = %d, want 2 (disk entry expired too)", calls)
	}
}

func TestCorruptCacheFileIsAMiss(t *testing.T) {
	useTempCache(t)
	clk := &clock{t: time.Now()}
	s := newTestStore(clk)
	path, err := s.file("boards")
	if err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"{not json", `{"fetched_at":"2026-12-13T09:00:00Z"}`, `{"fetched_at":"2026-12-13T09:00:00Z","data":{"wrong":"shape"}}`} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		var calls int
		got, err := Get(context.Background(), newTestStore(clk), "boards", counter(boards, &calls))
		if err != nil {
			t.Fatalf("%q: %v", content, err)
		}
		if calls != 1 || len(got) != 2 {
			t.Errorf("%q: fetches = %d, got %+v", content, calls, got)
		}
	}
}

func TestFetchErrorIsNotCached(t *testing.T) {
	useTempCache(t)
	s := newTestStore(&clock{t: time.Now()})
	boom := errors.New("psa down")

	_, err := Get(context.Background(), s, "boards", func(context.Context) ([]model.Named, error) {
		return nil, boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	var calls int
	if _, err := Get(context.Background(), s, "boards", counter(boards, &calls)); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Errorf("fetches = %d, want 1", calls)
	}
}

func TestNamespacesAreIsolated(t *testing.T) {
	useTempCache(t)
	ctx := context.Background()
	var calls int

	a := New("companya", "na.myconnectwise.net", time.Hour, nil)
	b := New("companyb", "na.myconnectwise.net", time.Hour, nil)
	if _, err := Get(ctx, a, "boards", counter(boards, &calls)); err != nil {
		t.Fatal(err)
	}
	other := []model.Named{{ID: 9, Name: "Other"}}
	got, err := Get(ctx, b, "boards", counter(other, &calls))
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(got) != 1 || got[0].Name != "Other" {
		t.Errorf("company b saw company a's cache: fetches = %d, got %+v", calls, got)
	}
}

func TestInvalidateAndClear(t *testing.T) {
	useTempCache(t)
	clk := &clock{t: time.Now()}
	ctx := context.Background()
	var calls int
	s := newTestStore(clk)

	for _, key := range []string{"boards", "priorities"} {
		if _, err := Get(ctx, s, key, counter(boards, &calls)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Invalidate("boards"); err != nil {
		t.Fatal(err)
	}
	if _, err := Get(ctx, newTestStore(clk), "priorities", counter(boards, &calls)); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("invalidate removed other keys: fetches = %d", calls)
	}
	if _, err := Get(ctx, s, "boards", counter(boards, &calls)); err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Fatalf("invalidated key not refetched: fetches = %d", calls)
	}
	if err := s.Invalidate("never-cached"); err != nil {
		t.Errorf("invalidating missing key: %v", err)
	}

	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.CacheDir(), s.namespace)); !os.IsNotExist(err) {
		t.Errorf("namespace dir still exists: %v", err)
	}
	if _, err := Get(ctx, s, "priorities", counter(boards, &calls)); err != nil {
		t.Fatal(err)
	}
	if calls != 4 {
		t.Errorf("clear did not drop memory: fetches = %d", calls)
	}
}

func TestNamespace(t *testing.T) {
	tests := []struct{ company, site, want string }{
		{"examplecorp", "na.myconnectwise.net", "examplecorp@na.myconnectwise.net"},
		{"ex corp", "psa.example.com:8443", "ex_corp@psa.example.com_8443"},
		{"../etc", "x", ".._etc@x"},
	}
	for _, tt := range tests {
		if got := Namespace(tt.company, tt.site); got != tt.want {
			t.Errorf("Namespace(%q, %q) = %q, want %q", tt.company, tt.site, got, tt.want)
		}
	}
}
