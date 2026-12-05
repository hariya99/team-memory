// Package scaffold installs team-memory into a project: the knowledge folder,
// the /lesson skill, the session-start hook, the MCP server entry, CI, and
// a CLAUDE.md section. Existing files are merged or left alone.
package scaffold

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

//go:embed all:files
var files embed.FS

const marker = "<!-- team-memory -->"

// ClaudeSnippet is added to the project's CLAUDE.md.
const ClaudeSnippet = marker + `
## Team memory

This project keeps approved lessons from past sessions in ` + "`knowledge/`" + `.

- Before starting a task, use the team-memory ` + "`search`" + ` tool with a sentence
  describing the task, and read the notes that match. Follow active notes; treat
  disputed ones as open questions and mention them to the user.
- If a lesson turns out to be wrong or outdated, tell the user and suggest updating it.
- At the end of a session where something was learned, offer to run ` + "`/lesson`" + `.
  Only record lessons the user approves.
`

const codeownersBlock = `
# team-memory: lessons are reviewed by the people who own each domain.
# Replace these with real handles or teams, one line per knowledge/<domain>/ folder.
/knowledge/            @your-github-handle
# /knowledge/billing/  @finance-lead @billing-team
`

const hookCommand = "command -v tm >/dev/null 2>&1 && tm map --hook || true"

// Install writes the scaffold into dir.
func Install(dir string, force bool) (written, skipped []string, err error) {
	if _, err := os.Stat(dir); err != nil {
		return nil, nil, err
	}
	err = fs.WalkDir(files, "files", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(p, "files/")
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if _, err := os.Stat(dst); err == nil && !force {
			skipped = append(skipped, rel)
			return nil
		}
		data, err := files.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
		written = append(written, rel)
		return nil
	})
	if err != nil {
		return
	}

	steps := []struct {
		name string
		fn   func(string) (bool, error)
	}{
		{".mcp.json", mergeMCP},
		{".claude/settings.json", mergeSettings},
		{"CLAUDE.md", appendClaudeMD},
		{".github/CODEOWNERS", appendCodeowners},
	}
	for _, s := range steps {
		changed, e := s.fn(filepath.Join(dir, filepath.FromSlash(s.name)))
		if e != nil {
			return written, skipped, errors.New(s.name + ": " + e.Error())
		}
		if changed {
			written = append(written, s.name+" (updated)")
		} else {
			skipped = append(skipped, s.name)
		}
	}
	return
}

func readJSON(path string) (map[string]any, error) {
	m := map[string]any{}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(data)) == "" {
		return m, nil
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, errors.New("not valid JSON; add the team-memory entries by hand (see README)")
	}
	return m, nil
}

func writeJSON(path string, m map[string]any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false) // keep ">" and "&" readable in hook commands
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return err
	}
	data := bytes.TrimRight(buf.Bytes(), "\n")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func obj(m map[string]any, key string) map[string]any {
	if v, ok := m[key].(map[string]any); ok {
		return v
	}
	v := map[string]any{}
	m[key] = v
	return v
}

// mergeMCP registers the server so Claude Code starts it for this project.
func mergeMCP(path string) (bool, error) {
	m, err := readJSON(path)
	if err != nil {
		return false, err
	}
	servers := obj(m, "mcpServers")
	if _, ok := servers["team-memory"]; ok {
		return false, nil
	}
	servers["team-memory"] = map[string]any{"command": "tm", "args": []any{"serve"}}
	return true, writeJSON(path, m)
}

// mergeSettings adds the session-start hook that shows the knowledge map.
func mergeSettings(path string) (bool, error) {
	m, err := readJSON(path)
	if err != nil {
		return false, err
	}
	hooks := obj(m, "hooks")
	list, _ := hooks["SessionStart"].([]any)
	for _, g := range list {
		if gm, ok := g.(map[string]any); ok {
			if hs, ok := gm["hooks"].([]any); ok {
				for _, h := range hs {
					if hm, ok := h.(map[string]any); ok {
						if c, _ := hm["command"].(string); strings.Contains(c, "tm map --hook") {
							return false, nil
						}
					}
				}
			}
		}
	}
	list = append(list, map[string]any{
		"hooks": []any{map[string]any{"type": "command", "command": hookCommand}},
	})
	hooks["SessionStart"] = list
	return true, writeJSON(path, m)
}

func appendClaudeMD(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if strings.Contains(string(data), marker) {
		return false, nil
	}
	text := string(data)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if text != "" {
		text += "\n"
	}
	return true, os.WriteFile(path, []byte(text+ClaudeSnippet), 0o644)
}

func appendCodeowners(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, err
	}
	if strings.Contains(string(data), "/knowledge/") {
		return false, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, err
	}
	text := string(data)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return true, os.WriteFile(path, []byte(text+codeownersBlock), 0o644)
}
