// Package embed calls an OpenAI-compatible embeddings endpoint. Ollama, OpenAI,
// LM Studio, vLLM and most gateways speak this protocol, so one client covers
// them all. Embedding is optional: when no endpoint is configured, search is
// keyword-only.
package embed

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Client embeds text through the endpoint and caches note vectors on disk,
// keyed by a hash of the note's content, so an unchanged note is embedded
// only once. A Client is safe for concurrent use.
type Client struct {
	URL   string // base URL, e.g. http://localhost:11434/v1
	Model string // e.g. nomic-embed-text
	Key   string // API key; empty for Ollama

	CachePath string // JSON file of cached vectors; empty disables the disk cache
	http      *http.Client
	mu        sync.Mutex
	cache     map[string][]float32
	dirty     bool
}

// FromEnv returns a client configured by TM_EMBED_URL, TM_EMBED_MODEL and
// TM_EMBED_KEY, or nil when TM_EMBED_URL is unset.
func FromEnv(cacheDir string) *Client {
	url := strings.TrimRight(os.Getenv("TM_EMBED_URL"), "/")
	if url == "" {
		return nil
	}
	model := os.Getenv("TM_EMBED_MODEL")
	if model == "" {
		model = "nomic-embed-text"
	}
	c := &Client{
		URL:   url,
		Model: model,
		Key:   os.Getenv("TM_EMBED_KEY"),
		http:  &http.Client{Timeout: 20 * time.Second},
	}
	if cacheDir != "" {
		c.CachePath = filepath.Join(cacheDir, "embeddings-"+safe(model)+".json")
	}
	c.load()
	return c
}

// safe turns a model name such as "text-embedding-3-small" or
// "org/model:tag" into a string usable in a file name, so that each model
// keeps its own cache file.
func safe(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '.' {
			return r
		}
		return '_'
	}, s)
}

// load reads the disk cache. A missing or corrupt cache file starts an empty
// cache: it only costs extra embedding calls, never a failed search.
func (c *Client) load() {
	c.cache = map[string][]float32{}
	if c.CachePath == "" {
		return
	}
	data, err := os.ReadFile(c.CachePath)
	if err == nil {
		_ = json.Unmarshal(data, &c.cache)
	}
}

// Save writes the cache to disk if any vector was added since the last save.
// Call it after a batch of Cached calls; it does nothing without a CachePath.
func (c *Client) Save() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.dirty || c.CachePath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(c.CachePath), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(c.cache)
	if err != nil {
		return err
	}
	c.dirty = false
	return os.WriteFile(c.CachePath, data, 0o644)
}

// Cached returns the vector stored under key, embedding text and storing the
// result if there is none yet. key should identify the content of text, such
// as note.Note.Hash, so that editing a note gives it a fresh vector.
func (c *Client) Cached(key, text string) ([]float32, error) {
	c.mu.Lock()
	v, ok := c.cache[key]
	c.mu.Unlock()
	if ok {
		return v, nil
	}
	vs, err := c.Embed([]string{text})
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.cache[key] = vs[0]
	c.dirty = true
	c.mu.Unlock()
	return vs[0], nil
}

// Embed returns one vector per text, in the same order, by calling the
// endpoint's /embeddings route. It fails on any non-200 response or if the
// endpoint returns a different number of vectors than texts sent.
func (c *Client) Embed(texts []string) ([][]float32, error) {
	body, _ := json.Marshal(map[string]any{"model": c.Model, "input": texts})
	req, err := http.NewRequest("POST", c.URL+"/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Key != "" {
		req.Header.Set("Authorization", "Bearer "+c.Key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embeddings endpoint returned %s", resp.Status)
	}
	var out struct {
		Data []struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Data) != len(texts) {
		return nil, errors.New("embeddings endpoint returned the wrong number of vectors")
	}
	vs := make([][]float32, len(texts))
	for i, d := range out.Data {
		idx := d.Index
		if idx < 0 || idx >= len(vs) {
			idx = i
		}
		vs[idx] = d.Embedding
	}
	return vs, nil
}

// Cosine returns the cosine similarity of a and b, from -1 to 1. It returns 0
// for vectors of different lengths or zero length, so a model mismatch
// degrades to "no match" rather than a panic.
func Cosine(a, b []float32) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}
