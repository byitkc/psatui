package state

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/adrg/xdg"

	"github.com/byitkc/psatui/internal/paths"
)

func useTempState(t *testing.T) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	xdg.Reload()
	t.Cleanup(xdg.Reload)
}

func TestFiltersRoundTrip(t *testing.T) {
	useTempState(t)
	var fs Filters

	got, err := fs.Load()
	if err != nil || len(got) != 0 {
		t.Fatalf("missing file: got %v, %v", got, err)
	}

	want := []Filter{
		{Name: "Help desk", View: View{Kind: ViewBoard, BoardID: 3, BoardName: "Help Desk", StatusIDs: []int{5, 6}, StatusNames: []string{"New", "Waiting"}}},
		{Name: "Printers", View: View{Kind: ViewSearch, Query: "printer"}},
	}
	if err := fs.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err = fs.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestFiltersCorruptFileIsAnError(t *testing.T) {
	useTempState(t)
	path, err := paths.StateFile(filtersFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := (Filters{}).Load(); err == nil || !strings.Contains(err.Error(), "parse") {
		t.Errorf("err = %v, want parse error (user data must not be silently dropped)", err)
	}
}

func TestPrefsRoundTrip(t *testing.T) {
	useTempState(t)
	var pf PrefsFile

	got, err := pf.Load()
	if err != nil || got.NotesNewestFirst {
		t.Fatalf("missing file: got %+v, %v", got, err)
	}
	want := Prefs{NotesNewestFirst: true, BoardStatuses: map[int][]int{3: {11, 13}, 27: {5}, 40: {}}}
	if err := pf.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err = pf.Load()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("after save: got %+v, %v; want %+v", got, err, want)
	}

	// A prefs file from before board statuses existed still loads.
	path, _ := paths.StateFile(prefsFile)
	if err := os.WriteFile(path, []byte(`{"notes_newest_first": true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := pf.Load(); err != nil || !got.NotesNewestFirst || got.BoardStatuses != nil {
		t.Errorf("old file: got %+v, %v", got, err)
	}

	if err := os.WriteFile(path, []byte("{bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := pf.Load(); err == nil || got.NotesNewestFirst {
		t.Errorf("corrupt file: got %+v, %v; want error and defaults", got, err)
	}
}

func TestUpsertAndRemove(t *testing.T) {
	fs := []Filter{{Name: "a"}, {Name: "b"}}
	fs = Upsert(fs, Filter{Name: "a", View: View{Kind: ViewSearch, Query: "x"}})
	if len(fs) != 2 || fs[0].Name != "a" || fs[0].Query != "x" {
		t.Errorf("upsert replace keeps position: %+v", fs)
	}
	fs = Upsert(fs, Filter{Name: "c"})
	if len(fs) != 3 {
		t.Errorf("upsert add: %+v", fs)
	}
	fs = Remove(fs, "b")
	if len(fs) != 2 || fs[0].Name != "a" || fs[1].Name != "c" {
		t.Errorf("remove: %+v", fs)
	}
}

func TestReplace(t *testing.T) {
	names := func(fs []Filter) string {
		var s []string
		for _, f := range fs {
			s = append(s, f.Name)
		}
		return strings.Join(s, ",")
	}
	fs := []Filter{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	if got := names(Replace(fs, "b", Filter{Name: "x"})); got != "a,x,c" {
		t.Errorf("rename keeps position: %s", got)
	}
	if got := names(Replace(fs, "b", Filter{Name: "b", View: View{Query: "q"}})); got != "a,b,c" {
		t.Errorf("same name: %s", got)
	}
	if got := names(Replace(fs, "a", Filter{Name: "c"})); got != "c,b" {
		t.Errorf("rename onto existing name drops the other: %s", got)
	}
	if got := names(Replace(fs, "gone", Filter{Name: "d"})); got != "a,b,c,d" {
		t.Errorf("missing old appends: %s", got)
	}
}

func TestStarredFilters(t *testing.T) {
	names := func(fs []Filter) string {
		var s []string
		for _, f := range fs {
			n := f.Name
			if f.Starred {
				n = "*" + n
			}
			s = append(s, n)
		}
		return strings.Join(s, ",")
	}
	fs := []Filter{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}}
	fs = ToggleStar(fs, "c")
	fs = ToggleStar(fs, "d")
	if got := names(fs); got != "*c,*d,a,b" {
		t.Errorf("starring moves to top in order: %s", got)
	}
	if got := names(ToggleStar(fs, "c")); got != "*d,c,a,b" {
		t.Errorf("unstarred goes to the top of the rest: %s", got)
	}
	if got := names(fs); got != "*c,*d,a,b" {
		t.Errorf("ToggleStar changed its input: %s", got)
	}
	if got := names(Upsert(fs, Filter{Name: "d", View: View{Query: "q"}})); got != "*c,*d,a,b" {
		t.Errorf("overwrite keeps star and position: %s", got)
	}
	if got := names(Replace(fs, "c", Filter{Name: "e"})); got != "*e,*d,a,b" {
		t.Errorf("rename keeps star: %s", got)
	}
}

func TestLoadListsStarredFirst(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	if err := (Filters{}).Save([]Filter{{Name: "a"}, {Name: "b", Starred: true}, {Name: "c"}}); err != nil {
		t.Fatal(err)
	}
	fs, err := (Filters{}).Load()
	if err != nil || len(fs) != 3 || fs[0].Name != "b" || !fs[0].Starred || fs[1].Name != "a" || fs[2].Name != "c" {
		t.Errorf("Load = %+v, %v", fs, err)
	}
}

func TestViewTitle(t *testing.T) {
	tests := map[string]View{
		"My tickets":                       {Kind: ViewMine},
		"Board: Help Desk":                 {Kind: ViewBoard, BoardName: "Help Desk"},
		"Board: Help Desk · New, Assigned": {Kind: ViewBoard, BoardName: "Help Desk", StatusNames: []string{"New", "Assigned"}},
		"Board: Help Desk · 4 statuses": {
			Kind: ViewBoard, BoardName: "Help Desk",
			StatusNames: []string{"New", "Assigned", "Waiting on Customer", "Scheduled - Onsite Visit"},
		},
		"Board: Help Desk · Closed": {Kind: ViewBoard, BoardName: "Help Desk", Closed: true, StatusNames: []string{"New"}},
		"Search: printer":           {Kind: ViewSearch, Query: "printer"},
		"Filter: All boards · Open": {Kind: ViewCustom},
		`Filter: Help Desk · New · P1, P2 · Owner: Jane Doe · Company: "acme" · Open`: {
			Kind:    ViewCustom,
			BoardID: 1, BoardName: "Help Desk", StatusNames: []string{"New"}, PriorityNames: []string{"P1", "P2"},
			OwnerIdentifier: "jdoe", OwnerName: "Jane Doe", Company: "acme",
		},
		"Filter: All boards · Owner: bsmith · Closed": {Kind: ViewCustom, OwnerIdentifier: "bsmith", Closed: true},
	}
	for want, v := range tests {
		if got := v.Title(); got != want {
			t.Errorf("Title() = %q, want %q", got, want)
		}
	}
}
