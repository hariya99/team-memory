// Package store finds the knowledge folders for each scope and loads notes.
//
// Scopes, narrowest first:
//
//	personal  ~/.team-memory/personal   your own notes, never committed
//	project   <repo>/knowledge          reviewed lessons for this repo
//	org       $TM_ORG_DIR               optional shared knowledge repo checkout
package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/hariya99/team-memory/internal/note"
)

// Config holds the resolved folders. Empty means the scope is not in use.
type Config struct {
	RepoRoot    string
	ProjectDir  string
	PersonalDir string
	OrgDir      string
	StateDir    string // usage log and embedding cache; never committed
}

// fileConfig is the optional .team-memory.json at the repo root.
type fileConfig struct {
	KnowledgeDir string `json:"knowledge_dir"`
	OrgDir       string `json:"org_dir"`
}

// Resolve works out the folders from the current directory, the optional
// .team-memory.json file and environment variables (which win).
func Resolve(start string) (*Config, error) {
	home, _ := os.UserHomeDir()
	c := &Config{
		PersonalDir: filepath.Join(home, ".team-memory", "personal"),
		StateDir:    filepath.Join(home, ".team-memory", "state"),
	}
	root := findRepoRoot(start)
	c.RepoRoot = root
	knowledge := "knowledge"
	if root != "" {
		if data, err := os.ReadFile(filepath.Join(root, ".team-memory.json")); err == nil {
			var fc fileConfig
			if err := json.Unmarshal(data, &fc); err != nil {
				return nil, errors.New(".team-memory.json: " + err.Error())
			}
			if fc.KnowledgeDir != "" {
				knowledge = fc.KnowledgeDir
			}
			if fc.OrgDir != "" {
				c.OrgDir = expand(fc.OrgDir, root, home)
			}
		}
		c.ProjectDir = filepath.Join(root, knowledge)
	}
	if v := os.Getenv("TM_PROJECT_DIR"); v != "" {
		c.ProjectDir = v
	}
	if v := os.Getenv("TM_PERSONAL_DIR"); v != "" {
		c.PersonalDir = v
	}
	if v := os.Getenv("TM_ORG_DIR"); v != "" {
		c.OrgDir = v
	}
	if v := os.Getenv("TM_STATE_DIR"); v != "" {
		c.StateDir = v
	}
	if c.ProjectDir == "" {
		return nil, errors.New("not inside a git repository; run from your project or set TM_PROJECT_DIR")
	}
	return c, nil
}

func expand(p, root, home string) string {
	if len(p) > 1 && p[:2] == "~/" {
		return filepath.Join(home, p[2:])
	}
	if !filepath.IsAbs(p) {
		return filepath.Join(root, p)
	}
	return p
}

func findRepoRoot(dir string) string {
	dir, _ = filepath.Abs(dir)
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// Dir returns the folder for a scope.
func (c *Config) Dir(scope string) string {
	switch scope {
	case "personal":
		return c.PersonalDir
	case "org":
		return c.OrgDir
	default:
		return c.ProjectDir
	}
}

// LoadAll loads every scope, narrowest first.
func (c *Config) LoadAll() ([]*note.Note, []error) {
	var all []*note.Note
	var errs []error
	for _, s := range []string{"personal", "project", "org"} {
		ns, es := note.Load(c.Dir(s), s)
		all = append(all, ns...)
		errs = append(errs, es...)
	}
	return all, errs
}
