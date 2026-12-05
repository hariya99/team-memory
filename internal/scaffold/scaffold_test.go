package scaffold

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallIntoEmptyProject(t *testing.T) {
	dir := t.TempDir()
	written, _, err := Install(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{
		"knowledge/README.md", "knowledge/_template.md", ".claude/skills/lesson/SKILL.md",
		".github/workflows/team-memory.yml", ".github/pull_request_template.md",
		".mcp.json", ".claude/settings.json", "CLAUDE.md", ".github/CODEOWNERS",
	} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("missing %s (wrote %v)", f, written)
		}
	}
}

func TestInstallMergesAndIsIdempotent(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".claude"), 0o755)
	os.WriteFile(filepath.Join(dir, ".claude/settings.json"), []byte(`{"model":"opus","hooks":{"Stop":[{"hooks":[{"type":"command","command":"echo bye"}]}]}}`), 0o644)
	os.WriteFile(filepath.Join(dir, ".mcp.json"), []byte(`{"mcpServers":{"other":{"command":"x"}}}`), 0o644)
	os.WriteFile(filepath.Join(dir, "CLAUDE.md"), []byte("# My project\nUse pnpm."), 0o644)

	for i := 0; i < 2; i++ {
		if _, _, err := Install(dir, false); err != nil {
			t.Fatal(err)
		}
	}

	var settings map[string]any
	data, _ := os.ReadFile(filepath.Join(dir, ".claude/settings.json"))
	json.Unmarshal(data, &settings)
	hooks := settings["hooks"].(map[string]any)
	if settings["model"] != "opus" || hooks["Stop"] == nil || len(hooks["SessionStart"].([]any)) != 1 {
		t.Fatalf("settings not merged once: %s", data)
	}
	var mcp map[string]any
	data, _ = os.ReadFile(filepath.Join(dir, ".mcp.json"))
	json.Unmarshal(data, &mcp)
	servers := mcp["mcpServers"].(map[string]any)
	if servers["other"] == nil || servers["team-memory"] == nil {
		t.Fatalf(".mcp.json not merged: %s", data)
	}
	md, _ := os.ReadFile(filepath.Join(dir, "CLAUDE.md"))
	if !strings.HasPrefix(string(md), "# My project\nUse pnpm.\n") || strings.Count(string(md), marker) != 1 {
		t.Fatalf("CLAUDE.md:\n%s", md)
	}
}
