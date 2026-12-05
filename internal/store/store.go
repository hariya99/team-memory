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
	RepoRoot    string // the enclosing git repository, or "" outside one
	ProjectDir  string // project scope
	PersonalDir string // personal scope
	OrgDir      string // org scope
	StateDir    string // usage log and embedding cache; never committed
}

// fileConfig is the optional .team-memory.json at the repo root.
type fileConfig struct {
	KnowledgeDir string `json:"knowledge_dir"`
	OrgDir       string `json:"org_dir"`
}

// Resolve works out each scope's folder for a session started in start.
//
// The project scope is <repo>/knowledge, where <repo> is the git repository
// containing start. The repository's optional .team-memory.json can rename
// that folder and point at an org checkout. The TM_PROJECT_DIR,
// TM_PERSONAL_DIR, TM_ORG_DIR and TM_STATE_DIR variables override everything.
// Resolve fails only if .team-memory.json is malformed or no project folder
// can be found.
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

// expand resolves a path from .team-memory.json: "~/" means the home folder,
// and a relative path is relative to the repository root, not to wherever
// the command happened to be run.
func expand(p, root, home string) string {
	if len(p) > 1 && p[:2] == "~/" {
		return filepath.Join(home, p[2:])
	}
	if !filepath.IsAbs(p) {
		return filepath.Join(root, p)
	}
	return p
}

// findRepoRoot returns the nearest folder at or above dir that contains a
// .git entry (a folder, or a file in worktrees and submodules), or "" if
// there is none.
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

// Dir returns the folder for scope: "personal", "project" or "org". Any other
// value gets the project folder, the scope shared lessons usually live in.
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

// LoadAll loads the notes of every scope, narrowest first (personal, project,
// org). Search relies on that order to let a narrower note override a broader
// one with the same ID. Errors from individual files are collected, not fatal.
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
