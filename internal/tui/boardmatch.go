package tui

import (
	"sort"
	"strings"

	"github.com/byitkc/psatui/internal/psa/model"
)

// boardMatchRank orders how well a board name matches a query; lower is better.
type boardMatchRank int

const (
	rankExact boardMatchRank = iota
	rankPrefix
	rankContains
	rankSubsequence
	rankNone
)

func normalizeBoardName(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// rankBoard ranks name against an already-normalized query.
func rankBoard(name, query string) boardMatchRank {
	n := normalizeBoardName(name)
	switch {
	case n == query:
		return rankExact
	case strings.HasPrefix(n, query):
		return rankPrefix
	case strings.Contains(n, query):
		return rankContains
	case isSubsequence(strings.ReplaceAll(query, " ", ""), n):
		return rankSubsequence
	}
	return rankNone
}

// isSubsequence reports whether every rune of q appears in s, in order
// ("hdsk" matches "help desk").
func isSubsequence(q, s string) bool {
	rs := []rune(s)
	i := 0
	for _, r := range q {
		for i < len(rs) && rs[i] != r {
			i++
		}
		if i == len(rs) {
			return false
		}
		i++
	}
	return true
}

// matchBoards returns the boards matching query. An exact (case- and
// space-insensitive) match is returned alone; otherwise fuzzy matches are
// returned best first, then by name.
func matchBoards(query string, boards []model.Named) []model.Named {
	found := searchBoards(query, boards)
	if len(found) > 0 && rankBoard(found[0].Name, normalizeBoardName(query)) == rankExact {
		return found[:1]
	}
	return found
}

// searchBoards returns every board matching query, best first, then by name.
// An empty query matches nothing.
func searchBoards(query string, boards []model.Named) []model.Named {
	q := normalizeBoardName(query)
	if q == "" {
		return nil
	}
	type ranked struct {
		b    model.Named
		rank boardMatchRank
	}
	var found []ranked
	for _, b := range boards {
		if r := rankBoard(b.Name, q); r != rankNone {
			found = append(found, ranked{b, r})
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].rank != found[j].rank {
			return found[i].rank < found[j].rank
		}
		return found[i].b.Name < found[j].b.Name
	})
	out := make([]model.Named, len(found))
	for i, f := range found {
		out[i] = f.b
	}
	return out
}
