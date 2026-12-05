package search

import (
	"math"
	"sort"
	"strings"
	"unicode"
)

// stopwords are dropped from both notes and queries.
var stopwords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and are as at be by but for from has have how i if in into is it its
		of on or our so that the their then there these this to was we were what when where which who why will with
		you your do does did not no can should would could may might must just than too very about after before
		again also any all some back ago want wants wanted get got one two three like still really`) {
		stopwords[w] = true
	}
}

// Tokenize lower-cases, splits on anything that is not a letter or digit,
// drops stopwords and applies a light suffix stemmer.
func Tokenize(s string) []string {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	out := fields[:0]
	for _, f := range fields {
		if len(f) < 2 || stopwords[f] {
			continue
		}
		out = append(out, stem(f))
	}
	return out
}

// stem is deliberately tiny: it only has to make "rule", "rules", "approve",
// "approved" and "approving" meet, not to be linguistically right.
func stem(w string) string {
	switch {
	case len(w) > 5 && strings.HasSuffix(w, "ies"):
		w = w[:len(w)-3] + "y"
	case len(w) > 5 && strings.HasSuffix(w, "ing"):
		w = undouble(w[:len(w)-3])
	case len(w) > 4 && strings.HasSuffix(w, "ed"):
		w = undouble(w[:len(w)-2])
	case len(w) > 3 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss"):
		w = w[:len(w)-1]
	}
	if len(w) > 3 && strings.HasSuffix(w, "e") {
		w = w[:len(w)-1]
	}
	return w
}

// bm25 is a small in-memory Okapi BM25 index.
type bm25 struct {
	docs   []map[string]float64 // term frequencies per document
	lens   []float64
	avgLen float64
	df     map[string]int
}

const (
	bm25K1 = 1.2
	bm25B  = 0.75
)

func newBM25(texts [][]string) *bm25 {
	ix := &bm25{df: map[string]int{}}
	total := 0.0
	for _, toks := range texts {
		tf := map[string]float64{}
		for _, t := range toks {
			tf[t]++
		}
		for t := range tf {
			ix.df[t]++
		}
		ix.docs = append(ix.docs, tf)
		ix.lens = append(ix.lens, float64(len(toks)))
		total += float64(len(toks))
	}
	if len(texts) > 0 {
		ix.avgLen = total / float64(len(texts))
	}
	return ix
}

type scored struct {
	idx   int
	score float64
}

// rank returns document indexes with a positive score, best first.
func (ix *bm25) rank(query []string) []scored {
	n := float64(len(ix.docs))
	seen := map[string]bool{}
	var out []scored
	scores := make([]float64, len(ix.docs))
	for _, q := range query {
		if seen[q] {
			continue
		}
		seen[q] = true
		df := float64(ix.df[q])
		if df == 0 {
			continue
		}
		idf := math.Log(1 + (n-df+0.5)/(df+0.5))
		for i, tf := range ix.docs {
			f := tf[q]
			if f == 0 {
				continue
			}
			norm := 1 - bm25B + bm25B*ix.lens[i]/ix.avgLen
			scores[i] += idf * f * (bm25K1 + 1) / (f + bm25K1*norm)
		}
	}
	for i, s := range scores {
		if s > 0 {
			out = append(out, scored{i, s})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].score > out[b].score })
	return out
}

// undouble turns "emitt" (from "emitting") back into "emit".
func undouble(w string) string {
	n := len(w)
	if n > 3 && w[n-1] == w[n-2] && !strings.ContainsRune("aeioulsz", rune(w[n-1])) {
		return w[:n-1]
	}
	return w
}
