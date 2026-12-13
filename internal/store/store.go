// Package store caches PSA setup data (company info, boards, statuses, types,
// priorities, members) in memory and on disk under the cache directory.
//
// It never stores customer data: no tickets, notes, time entries, companies,
// or contacts.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/byitkc/psatui/internal/paths"
)

// DefaultTTL is how long cached lookups stay fresh.
const DefaultTTL = 24 * time.Hour

// Store is a two-level (memory, then disk) cache with expiry. Keys are
// namespaced per PSA company and site so switching config never serves
// another company's data. It is safe for concurrent use.
type Store struct {
	namespace string
	ttl       time.Duration
	now       func() time.Time
	log       *slog.Logger

	mu  sync.Mutex
	mem map[string]memEntry
}

type memEntry struct {
	fetchedAt time.Time
	value     any
}

// diskEntry is the on-disk JSON format of one cached key.
type diskEntry struct {
	FetchedAt time.Time       `json:"fetched_at"`
	Data      json.RawMessage `json:"data"`
}

// New returns a Store for one PSA company on one site. log may be nil.
func New(companyID, site string, ttl time.Duration, log *slog.Logger) *Store {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Store{
		namespace: Namespace(companyID, site),
		ttl:       ttl,
		now:       time.Now,
		log:       log,
		mem:       map[string]memEntry{},
	}
}

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9._@-]`)

// Namespace returns the cache subfolder name for a company on a site, safe as a
// file name on every OS.
func Namespace(companyID, site string) string {
	return unsafeChars.ReplaceAllString(companyID+"@"+site, "_")
}

func (s *Store) file(key string) (string, error) {
	return paths.CacheFile(s.namespace + "/" + key + ".json")
}

// Get returns the cached value for key, calling fetch on a miss or when the
// entry is older than the TTL. A missing, corrupt, or unreadable cache file is
// a miss. Failing to write the cache is logged, not returned: the fetched value
// is still good.
func Get[T any](ctx context.Context, s *Store, key string, fetch func(context.Context) (T, error)) (T, error) {
	now := s.now()

	s.mu.Lock()
	e, ok := s.mem[key]
	s.mu.Unlock()
	if ok && s.fresh(e.fetchedAt, now) {
		if v, ok := e.value.(T); ok {
			return v, nil
		}
	}

	if v, fetchedAt, ok := readDisk[T](s, key); ok && s.fresh(fetchedAt, now) {
		s.remember(key, fetchedAt, v)
		return v, nil
	}

	v, err := fetch(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	s.remember(key, now, v)
	if err := writeDisk(s, key, now, v); err != nil {
		s.log.Warn("cache write failed", slog.String("key", key), slog.Any("error", err))
	}
	return v, nil
}

func (s *Store) fresh(fetchedAt, now time.Time) bool {
	age := now.Sub(fetchedAt)
	return age >= 0 && age < s.ttl
}

func (s *Store) remember(key string, fetchedAt time.Time, v any) {
	s.mu.Lock()
	s.mem[key] = memEntry{fetchedAt: fetchedAt, value: v}
	s.mu.Unlock()
}

func readDisk[T any](s *Store, key string) (v T, fetchedAt time.Time, ok bool) {
	path, err := s.file(key)
	if err != nil {
		s.log.Debug("cache path unavailable", slog.String("key", key), slog.Any("error", err))
		return v, fetchedAt, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.log.Debug("cache read failed", slog.String("key", key), slog.Any("error", err))
		}
		return v, fetchedAt, false
	}
	var e diskEntry
	if err := json.Unmarshal(data, &e); err != nil || len(e.Data) == 0 {
		s.log.Debug("cache file corrupt", slog.String("key", key))
		return v, fetchedAt, false
	}
	if err := json.Unmarshal(e.Data, &v); err != nil {
		s.log.Debug("cache data corrupt", slog.String("key", key))
		return v, fetchedAt, false
	}
	return v, e.FetchedAt, true
}

func writeDisk[T any](s *Store, key string, fetchedAt time.Time, v T) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode %s: %w", key, err)
	}
	out, err := json.Marshal(diskEntry{FetchedAt: fetchedAt, Data: data})
	if err != nil {
		return fmt.Errorf("encode %s: %w", key, err)
	}
	path, err := s.file(key)
	if err != nil {
		return err
	}
	return paths.WriteFile(path, out)
}

// Invalidate drops key from memory and disk so the next Get fetches it.
func (s *Store) Invalidate(key string) error {
	s.mu.Lock()
	delete(s.mem, key)
	s.mu.Unlock()
	path, err := s.file(key)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove cache %s: %w", key, err)
	}
	return nil
}

// Clear drops every key in this store's namespace from memory and disk.
func (s *Store) Clear() error {
	s.mu.Lock()
	s.mem = map[string]memEntry{}
	s.mu.Unlock()
	if err := os.RemoveAll(filepath.Join(paths.CacheDir(), s.namespace)); err != nil {
		return fmt.Errorf("clear cache: %w", err)
	}
	return nil
}
