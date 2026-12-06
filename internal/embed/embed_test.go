package embed

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
)

// recorder serves an OpenAI-compatible endpoint that returns a fixed vector
// per input and records every input text it receives.
func recorder(t *testing.T) (*httptest.Server, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input []string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		got = append(got, req.Input...)
		mu.Unlock()
		type item struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		}
		var out struct {
			Data []item `json:"data"`
		}
		for i := range req.Input {
			out.Data = append(out.Data, item{[]float32{1, 0}, i})
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), got...)
	}
}

// TestPrefixesSentToEndpoint checks that queries and notes reach the endpoint
// with the prefixes chosen for each model and by the override variables.
func TestPrefixesSentToEndpoint(t *testing.T) {
	cases := []struct {
		name, model     string
		env             map[string]string
		wantQ, wantNote string
	}{
		{"nomic default", "nomic-embed-text", nil, "search_query: q", "search_document: n"},
		{"nomic ollama tag", "nomic-embed-text:v1.5", nil, "search_query: q", "search_document: n"},
		{"unknown model", "text-embedding-3-small", nil, "q", "n"},
		{"override", "my-model", map[string]string{"TM_EMBED_QUERY_PREFIX": "query: ", "TM_EMBED_DOC_PREFIX": "passage: "}, "query: q", "passage: n"},
		{"override to empty", "nomic-embed-text", map[string]string{"TM_EMBED_QUERY_PREFIX": "", "TM_EMBED_DOC_PREFIX": ""}, "q", "n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, got := recorder(t)
			t.Setenv("TM_EMBED_URL", srv.URL)
			t.Setenv("TM_EMBED_MODEL", tc.model)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			c := FromEnv(t.TempDir())
			if _, err := c.EmbedQuery("q"); err != nil {
				t.Fatal(err)
			}
			if _, err := c.Cached("k", "n"); err != nil {
				t.Fatal(err)
			}
			g := got()
			if len(g) != 2 || g[0] != tc.wantQ || g[1] != tc.wantNote {
				t.Fatalf("endpoint got %q, want [%q %q]", g, tc.wantQ, tc.wantNote)
			}
		})
	}
}

// TestCacheFileFollowsDocPrefix checks that a different document prefix uses
// a different cache file, so vectors made with another prefix are never
// reused, and that a model without a prefix keeps the plain file name.
func TestCacheFileFollowsDocPrefix(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TM_EMBED_URL", "http://127.0.0.1:1")
	t.Setenv("TM_EMBED_MODEL", "nomic-embed-text")
	withDefault := FromEnv(dir).CachePath
	t.Setenv("TM_EMBED_DOC_PREFIX", "passage: ")
	withOverride := FromEnv(dir).CachePath
	t.Setenv("TM_EMBED_DOC_PREFIX", "")
	without := FromEnv(dir).CachePath

	if withDefault == withOverride || withDefault == without || withOverride == without {
		t.Fatalf("cache paths not distinct: %s %s %s", withDefault, withOverride, without)
	}
	if filepath.Base(without) != "embeddings-nomic-embed-text.json" {
		t.Fatalf("unprefixed cache = %s", filepath.Base(without))
	}
}
