package search

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hariya99/team-memory/internal/embed"
	"github.com/hariya99/team-memory/internal/note"
)

const examples = "../../examples/acme-shop/knowledge"

func load(t *testing.T) []*note.Note {
	t.Helper()
	ns, errs := note.Load(examples, "project")
	if len(errs) > 0 || len(ns) == 0 {
		t.Fatalf("loading examples: %v", errs)
	}
	return ns
}

func ids(rs []Result) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Note.ID)
	}
	return out
}

func TestKeywordFindsTheRightLesson(t *testing.T) {
	ns := load(t)
	cases := map[string]string{
		"change the refund approval logic for old orders":   "billing/refunds-over-30-days-need-finance-approval",
		"handle duplicate payment webhook events":           "payments/webhooks-arrive-more-than-once",
		"requests timing out under load, postgres pool":     "database/connection-pool-exhaustion-under-load",
		"ship an urgent hotfix to production":               "releases/hotfix-playbook",
		"how should we emit events when an order is placed": "architecture/use-transactional-outbox-for-events",
	}
	for q, want := range cases {
		rs := Run(ns, Options{Query: q}, nil, nil)
		if len(rs) == 0 || rs[0].Note.ID != want {
			t.Errorf("%q: got %v, want %s first", q, ids(rs), want)
		}
	}
}

func TestSupersededHiddenUnlessHistory(t *testing.T) {
	ns := load(t)
	old := "architecture/publish-events-after-commit"
	for _, r := range Run(ns, Options{Query: "publish events after commit", Limit: 10}, nil, nil) {
		if r.Note.ID == old {
			t.Fatal("superseded note returned without include_history")
		}
	}
	found := false
	for _, r := range Run(ns, Options{Query: "publish events after commit", Limit: 10, IncludeHistory: true}, nil, nil) {
		found = found || r.Note.ID == old
	}
	if !found {
		t.Fatal("superseded note missing with include_history")
	}
}

func TestNarrowestScopeWins(t *testing.T) {
	mk := func(scope string) *note.Note {
		return &note.Note{ID: "billing/x", Scope: scope, Title: "refund rule", Status: "active", Body: "refund"}
	}
	personal, project, org := mk("personal"), mk("project"), mk("org")
	rs := Run([]*note.Note{personal, project, org}, Options{Query: "refund"}, nil, nil)
	if len(rs) != 1 || rs[0].Note != personal {
		t.Fatalf("got %v", rs)
	}
	if strings.Join(rs[0].Shadows, ",") != "project:billing/x,org:billing/x" {
		t.Fatalf("shadows = %v", rs[0].Shadows)
	}
}

func TestFiltersAndDrafts(t *testing.T) {
	ns := load(t)
	ns = append(ns, &note.Note{ID: "d", Scope: "personal", Title: "hotfix draft", Status: "draft", Body: "hotfix"})
	rs := Run(ns, Options{Query: "hotfix", Type: "playbook"}, nil, nil)
	if len(rs) != 1 || rs[0].Note.ID != "releases/hotfix-playbook" {
		t.Fatalf("got %v", ids(rs))
	}
	if rs := Run(ns, Options{Query: "hotfix", Domain: "billing"}, nil, nil); len(rs) != 0 {
		t.Fatalf("domain filter leaked: %v", ids(rs))
	}
}

// fakeEmbeddings serves an OpenAI-compatible endpoint whose vectors encode a few
// concepts, so a query sharing no words with a note can still match it.
func fakeEmbeddings(t *testing.T) *httptest.Server {
	concepts := [][]string{
		{"refund", "money back", "reimburs"},
		{"database", "db", "postgres", "connection"},
		{"webhook", "callback"},
		{"hotfix", "urgent fix", "emergency"},
		{"event", "message"},
	}
	vec := func(s string) []float32 {
		s = strings.ToLower(s)
		v := make([]float32, len(concepts)+1)
		v[len(concepts)] = 0.05
		for i, words := range concepts {
			for _, w := range words {
				v[i] += float32(strings.Count(s, w))
			}
		}
		return v
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/embeddings" {
			http.NotFound(w, r)
			return
		}
		var req struct{ Input []string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		type item struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		}
		var out struct {
			Data []item `json:"data"`
		}
		for i, s := range req.Input {
			out.Data = append(out.Data, item{vec(s), i})
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
}

func TestSemanticLegFindsParaphrases(t *testing.T) {
	srv := fakeEmbeddings(t)
	defer srv.Close()
	t.Setenv("TM_EMBED_URL", srv.URL+"/v1")
	emb := embed.FromEnv(t.TempDir())
	ns := load(t)

	q := "customer asks for their money back on a purchase from last quarter"
	rs := Run(ns, Options{Query: q}, emb, func(s string) { t.Log(s) })
	if len(rs) == 0 || rs[0].Note.ID != "billing/refunds-over-30-days-need-finance-approval" {
		t.Fatalf("got %v", ids(rs))
	}
	if !strings.Contains(strings.Join(rs[0].MatchedBy, ","), "semantic") {
		t.Fatalf("expected a semantic match, got %v", rs[0].MatchedBy)
	}
}

func TestSemanticFailureFallsBackToKeyword(t *testing.T) {
	t.Setenv("TM_EMBED_URL", "http://127.0.0.1:1/v1")
	emb := embed.FromEnv("")
	var warned bool
	rs := Run(load(t), Options{Query: "duplicate payment webhook"}, emb, func(string) { warned = true })
	if !warned || len(rs) == 0 || rs[0].Note.ID != "payments/webhooks-arrive-more-than-once" {
		t.Fatalf("warned=%v results=%v", warned, ids(rs))
	}
}

func TestTokenizeStems(t *testing.T) {
	a, b := Tokenize("approved rules timeouts"), Tokenize("approve rule timeout")
	if strings.Join(a, " ") != strings.Join(b, " ") {
		t.Fatalf("%v vs %v", a, b)
	}
}
