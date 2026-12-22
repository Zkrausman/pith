package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestConfigV2ParserDefaults(t *testing.T) {
	cfg := &Config{}
	initialModel(cfg, []string{"git"})
	if !cfg.EnabledParsers["git"] {
		t.Fatal("an absent parser map should enable available parsers")
	}
	cfg.EnabledParsers["git"] = false
	initialModel(cfg, []string{"git", "go"})
	if cfg.EnabledParsers["git"] || !cfg.EnabledParsers["go"] {
		t.Fatal("new parsers should be enabled without overriding a disabled parser")
	}
}

func TestConfigV2KeysAndSave(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "first-run")
	t.Setenv("PITH_STORAGE", dir)
	cfg := &Config{
		EnabledParsers: map[string]bool{"go": true, "git": true},
		MaxLines:       500, HeadLines: 100, TailLines: 100, TokenHeuristic: 4,
	}
	m := initialModel(cfg, []string{"go", "git"})
	step := func(msg tea.Msg) tea.Cmd {
		t.Helper()
		next, cmd := m.Update(msg)
		m = next.(configModel)
		return cmd
	}
	if view := m.View().Content; !strings.Contains(view, "Pith Configuration") || !strings.Contains(view, "↑/k") {
		t.Fatalf("missing configuration or keyboard help in %q", view)
	}
	step(tea.KeyPressMsg{Code: tea.KeyDown})
	step(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	step(tea.KeyReleaseMsg{Code: tea.KeySpace, Text: " "})
	if m.cursor != 1 || cfg.EnabledParsers["go"] || !cfg.EnabledParsers["git"] {
		t.Fatal("one key press must toggle one sorted parser, even if release events are enabled")
	}
	step(tea.KeyPressMsg{Code: tea.KeyTab})
	step(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.page != settingsPage || !m.inputs[0].Focused() {
		t.Fatal("settings input was not focused")
	}
	step(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	step(tea.PasteMsg{Content: "62"})
	step(tea.KeyPressMsg{Code: '0', Text: "0"})
	step(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.inputs[0].Focused() || m.inputs[0].Value() != "620" || m.focusIdx != 0 {
		t.Fatalf("edit failed: %q", m.inputs[0].Value())
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("editing without a save should not create a directory")
	}
	if cmd := step(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl}); cmd == nil || !m.saving || m.err != nil {
		t.Fatalf("save failed: %v", m.err)
	}
	reloaded, err := LoadConfig()
	if err != nil || reloaded.MaxLines != 620 || reloaded.EnabledParsers["go"] || !reloaded.EnabledParsers["git"] {
		t.Fatalf("edited configuration did not persist: %+v, %v", reloaded, err)
	}
	if runtime.GOOS != "windows" {
		for _, path := range []string{dir, filepath.Join(dir, "config.json")} {
			if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0077 != 0 {
				t.Fatalf("first save should keep %q private", path)
			}
		}
	}
}

func TestConfigV2QuitAndInvalidEdit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PITH_STORAGE", dir)
	m := initialModel(&Config{}, nil)
	for _, key := range []tea.KeyPressMsg{
		{Code: tea.KeyEnter}, {Code: tea.KeyTab}, {Code: tea.KeyEnter},
		{Code: 'x', Text: "x"}, {Code: tea.KeyEsc}, {Code: 's', Mod: tea.ModCtrl},
	} {
		next, _ := m.Update(key)
		m = next.(configModel)
	}
	if m.saving || m.err == nil || !strings.Contains(m.View().Content, "invalid MaxLines") {
		t.Fatal("invalid setting should keep the configuration screen open")
	}
	next, cmd := m.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd == nil || next.View().Content != "" {
		t.Fatal("quit did not dismiss the screen")
	}
	if _, err := os.Stat(filepath.Join(dir, "config.json")); !os.IsNotExist(err) {
		t.Fatal("invalid edit reached disk")
	}
}
