// Package search ranks lesson notes for a query.
//
// Keyword (BM25) ranking always runs. When an embedding client is configured,
// a semantic ranking runs too and the two lists are merged with reciprocal-rank
// fusion. No language model is called while searching.
package search

import (
	"sort"
	"strings"

	"github.com/hariya99/team-memory/internal/embed"
	"github.com/hariya99/team-memory/internal/note"
)

// Options narrow a search.
type Options struct {
	Query          string // a description of the task, in plain words
	Limit          int    // maximum results; 5 when zero
	Domain         string // only this domain, ignoring case
	Type           string // only this note type
	IncludeHistory bool   // include superseded notes
}

// Result is one ranked note.
type Result struct {
	Note      *note.Note
	Score     float64  // only meaningful for comparing results of one search
	MatchedBy []string // "keyword", "semantic"
	Shadows   []string // same lesson in a broader scope, hidden by this one
}

// scopeWeight lets narrower scopes win close calls: a personal note is more
// specific to the person searching than an organization-wide one.
var scopeWeight = map[string]float64{"personal": 1.15, "project": 1.0, "org": 0.9}

// rrfK is the usual reciprocal-rank-fusion constant; larger values flatten
// the difference between neighbouring ranks.
const (
	rrfK         = 60.0
	keywordFloor = 0.3 // keep keyword matches scoring at least 30% of the best
)

// Run returns the notes that best match opts, best first.
//
// Narrower scopes hide notes with the same ID in broader ones, and drafts
// are never returned. Superseded notes are left out unless
// opts.IncludeHistory is set. Results are ranked by keyword relevance and,
// when emb is not nil, by semantic similarity as well, with the two rankings
// merged. Disputed notes rank a little lower than active ones.
//
// If the embeddings endpoint fails, Run reports the problem through warn (if
// not nil) and falls back to keyword results, so search never fails because
// of an optional service.
func Run(notes []*note.Note, opts Options, emb *embed.Client, warn func(string)) []Result {
	if opts.Limit <= 0 {
		opts.Limit = 5
	}
	visible, shadows := resolveScopes(notes)

	var cand []*note.Note
	for _, n := range visible {
		if n.Status == "draft" {
			continue
		}
		if n.Status == "superseded" && !opts.IncludeHistory {
			continue
		}
		if opts.Domain != "" && !strings.EqualFold(n.Domain, opts.Domain) {
			continue
		}
		if opts.Type != "" && n.Type != opts.Type {
			continue
		}
		cand = append(cand, n)
	}
	if len(cand) == 0 {
		return nil
	}

	fused := map[int]float64{}
	matched := map[int][]string{}

	// Keyword leg. Title, "when" and tags are repeated so they weigh more.
	texts := make([][]string, len(cand))
	for i, n := range cand {
		boost := strings.Repeat(n.Title+" "+n.When+" "+strings.Join(n.Tags, " ")+" ", 2)
		texts[i] = Tokenize(boost + n.SearchText())
	}
	// Matches far weaker than the best one are usually a single shared common
	// word; dropping them keeps results short enough for an agent to read.
	kw := newBM25(texts).rank(Tokenize(opts.Query))
	for len(kw) > 1 && kw[len(kw)-1].score < keywordFloor*kw[0].score {
		kw = kw[:len(kw)-1]
	}
	for r, s := range kw {
		fused[s.idx] += 1 / (rrfK + float64(r+1))
		matched[s.idx] = append(matched[s.idx], "keyword")
	}

	// Semantic leg, if configured.
	if emb != nil {
		if q, err := emb.Embed([]string{opts.Query}); err != nil {
			if warn != nil {
				warn("semantic search skipped: " + err.Error())
			}
		} else {
			var sem []scored
			for i, n := range cand {
				v, err := emb.Cached(n.Hash(), n.SearchText())
				if err != nil {
					if warn != nil {
						warn("semantic search skipped: " + err.Error())
					}
					sem = nil
					break
				}
				if s := embed.Cosine(q[0], v); s > 0.2 {
					sem = append(sem, scored{i, s})
				}
			}
			sort.SliceStable(sem, func(a, b int) bool { return sem[a].score > sem[b].score })
			for r, s := range sem {
				fused[s.idx] += 1 / (rrfK + float64(r+1))
				matched[s.idx] = append(matched[s.idx], "semantic")
			}
			_ = emb.Save()
		}
	}

	var out []Result
	for i, s := range fused {
		n := cand[i]
		s *= scopeWeight[n.Scope]
		if n.Status == "disputed" {
			s *= 0.8
		}
		out = append(out, Result{Note: n, Score: s, MatchedBy: matched[i], Shadows: shadows[n]})
	}
	sort.SliceStable(out, func(a, b int) bool {
		if out[a].Score != out[b].Score {
			return out[a].Score > out[b].Score
		}
		return out[a].Note.ID < out[b].Note.ID
	})
	if len(out) > opts.Limit {
		out = out[:opts.Limit]
	}
	return out
}

// resolveScopes applies narrowest-wins: when the same note ID exists in more
// than one scope, only the narrowest is visible and it records what it hides.
// notes must be ordered narrowest scope first (store.LoadAll does this).
func resolveScopes(notes []*note.Note) ([]*note.Note, map[*note.Note][]string) {
	byID := map[string]*note.Note{}
	shadows := map[*note.Note][]string{}
	var visible []*note.Note
	for _, n := range notes {
		if winner, ok := byID[n.ID]; ok {
			shadows[winner] = append(shadows[winner], n.Scope+":"+n.ID)
			continue
		}
		byID[n.ID] = n
		visible = append(visible, n)
	}
	return visible, shadows
}

// Visible returns the notes left after narrowest-wins resolution: for each ID,
// only the note from the narrowest scope. notes must be in LoadAll's order.
func Visible(notes []*note.Note) []*note.Note {
	v, _ := resolveScopes(notes)
	return v
}
