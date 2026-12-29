package tui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/NanashiTheNameless/SteamMutator/internal/mods"
)

func newTestModel(t *testing.T) model {
	t.Helper()
	root := t.TempDir()
	for path, content := range map[string]string{
		"usr/local/share/steammutator/examples/00-pacman.sh": "#!/bin/bash\n# Prepares pacman.\nrun true\n",
		"usr/local/share/steammutator/examples/90-ssh.sh":    "#!/bin/bash\n# Enables SSH.\n",
		"usr/local/lib/steammutator/post-install.sh":         "#!/bin/bash\n",
		"etc/rauc/system.conf":                               "[handlers]\npost-install=/usr/lib/rauc/post-install.sh\n",
		"etc/os-release":                                     "ID=steamos\n",
	} {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return newModel(mods.Manager{Root: root, Arch: "x86_64"}, "test")
}

func press(t *testing.T, m model, keys ...string) (model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, key := range keys {
		msg := tea.KeyPressMsg{Text: key, Code: []rune(key)[0]}
		if code, ok := map[string]rune{
			"enter": tea.KeyEnter, "down": tea.KeyDown, "up": tea.KeyUp,
			"left": tea.KeyLeft, "right": tea.KeyRight, "esc": tea.KeyEscape,
			"space": tea.KeySpace,
		}[key]; ok {
			msg = tea.KeyPressMsg{Code: code}
		}
		var next tea.Model
		next, cmd = m.Update(msg)
		m = next.(model)
	}
	return m, cmd
}

func contains(t *testing.T, m model, want string) {
	t.Helper()
	if got := ansi.Strip(m.render()); !strings.Contains(got, want) {
		t.Errorf("%q not in:\n%s", want, got)
	}
}

func TestToggleScript(t *testing.T) {
	m, _ := press(t, newTestModel(t), "down", "down", "enter") // stops at the end
	contains(t, m, "○──  00-pacman.sh")
	contains(t, m, "━━●  90-ssh.sh")
	contains(t, m, "90-ssh.sh enabled")
	m, _ = press(t, m, "space")
	contains(t, m, "○──  90-ssh.sh")
}

func TestHidesUnsupportedScripts(t *testing.T) {
	m, _ := press(t, newTestModel(t), "enter")
	m.mods.Arch = "aarch64"
	m, _ = press(t, m, "r")
	contains(t, m, "━━●  00-pacman.sh ! does not support")
	if strings.Contains(m.render(), "90-ssh.sh") {
		t.Error("unsupported script is visible")
	}
	m, _ = press(t, m, "enter")
	contains(t, m, "No script supports aarch64 yet.")
}

func TestToggleSetting(t *testing.T) {
	m, _ := press(t, newTestModel(t), "right", "enter")
	contains(t, m, "━━●  Use GRUB settings from the update")
}

func TestViewSource(t *testing.T) {
	m, _ := press(t, newTestModel(t), "v")
	contains(t, m, "run true")
	m, cmd := press(t, m, "esc")
	if cmd != nil {
		t.Error("leaving the viewer must not quit")
	}
	contains(t, m, "○──  00-pacman.sh")
}

func TestHookAction(t *testing.T) {
	m := newTestModel(t)
	contains(t, m, "update hook off")
	m, cmd := press(t, m, "3", "enter")
	if cmd == nil {
		t.Fatal("no command started")
	}

	// run it like bubbletea would after releasing the terminal
	a := m.actions()[0]
	e := &execAction{action: a}
	out := new(bytes.Buffer)
	e.SetStdin(strings.NewReader("\n"))
	e.SetStdout(out)
	e.SetStderr(out)
	next, _ := m.Update(actionDone{title: a.title, err: e.Run()})
	contains(t, next.(model), "update hook on")
	contains(t, next.(model), "Disable update hook")
}

func TestConfirmation(t *testing.T) {
	m := newTestModel(t)
	m.pending = &action{confirm: "Sure?", run: func(mods.Streams) error { return nil }}
	contains(t, m, "Sure?")
	declined, cmd := press(t, m, "enter")
	if cmd != nil || declined.pending != nil {
		t.Error("enter must decline")
	}
	if _, cmd = press(t, m, "y"); cmd == nil {
		t.Error("y must start the action")
	}
}

func TestFitsWindow(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: 30, Height: 8}, {Width: 40, Height: 12}, {Width: 80, Height: 24}, {Width: 160, Height: 50}} {
		next, _ := newTestModel(t).Update(size)
		for tab := range tabNames {
			m := next.(model)
			m.tab = tab
			if tab == tabActions {
				m.pending = &action{title: "Title", confirm: strings.Repeat("Long question. ", 20)}
			}
			lines := strings.Split(m.render(), "\n")
			if len(lines) > size.Height {
				t.Errorf("tab %d: %d lines in a window of %d", tab, len(lines), size.Height)
			}
			for _, line := range lines {
				if w := ansi.StringWidth(line); w > size.Width {
					t.Errorf("tab %d: line of width %d in a window of %d", tab, w, size.Width)
				}
			}
		}
	}
}

func TestRequirementWarnings(t *testing.T) {
	m := newTestModel(t)
	path := filepath.Join(m.mods.Root, "etc/steammutator/50-mine.sh.disabled")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("# Mine.\n#\n# Requires: 00-pacman.sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, _ = press(t, m, "r", "down")
	contains(t, m, "✗ 00-pacman.sh")
	m, _ = press(t, m, "enter")
	contains(t, m, "! 50-mine.sh needs 00-pacman.sh, which is not enabled")
	contains(t, m, "50-mine.sh ! needs 00-pacman.sh")

	m, _ = press(t, m, "up", "enter")
	contains(t, m, "00-pacman.sh enabled")
	if strings.Contains(m.render(), "needs") {
		t.Error("still warning although the requirement is enabled")
	}
	m, _ = press(t, m, "enter")
	contains(t, m, "! 00-pacman.sh is still needed by 50-mine.sh")
}

// click presses the mouse in the middle of the given text.
func click(t *testing.T, m model, text string) (model, tea.Cmd) {
	t.Helper()
	for y, line := range strings.Split(ansi.Strip(m.render()), "\n") {
		if before, _, ok := strings.Cut(line, text); ok {
			x := ansi.StringWidth(before) + ansi.StringWidth(text)/2
			next, cmd := m.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
			return next.(model), cmd
		}
	}
	t.Fatalf("%q is not visible", text)
	return m, nil
}

func TestMouse(t *testing.T) {
	for _, size := range []tea.WindowSizeMsg{{Width: 60, Height: 18}, {Width: 80, Height: 24}, {Width: 120, Height: 40}} {
		next, _ := newTestModel(t).Update(size)
		m := next.(model)
		m, _ = click(t, m, "○──  90-ssh.sh") // only selects
		contains(t, m, "○──  90-ssh.sh")
		m, _ = click(t, m, "○──  90-ssh.sh")
		contains(t, m, "━━●  90-ssh.sh")
		m, _ = click(t, m, "○──") // switches work right away
		contains(t, m, "━━●  00-pacman.sh")
		m, _ = click(t, m, "Settings")
		contains(t, m, "○──  Use GRUB settings from the update")
		m, _ = click(t, m, "Actions")
		if _, cmd := click(t, m, "Enable update hook"); m.height >= bigTabsHeight && cmd == nil {
			t.Error("clicking a card must run it")
		}
		if _, cmd := click(t, m, "quit"); cmd == nil {
			t.Error("footer does not work")
		}
	}
}

func TestDialogButtons(t *testing.T) {
	m := newTestModel(t)
	m.pending = &action{title: "Title", confirm: "Sure?", run: func(mods.Streams) error { return nil }}
	if cancelled, cmd := click(t, m, "Cancel"); cmd != nil || cancelled.pending != nil {
		t.Error("cancel button")
	}
	if _, cmd := click(t, m, "Continue"); cmd == nil {
		t.Error("continue button")
	}
	if _, cmd := press(t, m, "left", "enter"); cmd == nil {
		t.Error("choosing the button with the keyboard")
	}
}

func TestViewerOnlyCutsLongLines(t *testing.T) {
	m, _ := press(t, newTestModel(t), "v")
	m.viewport.SetContent(strings.Repeat("short\n", 100) + strings.Repeat("long", 100))
	if strings.Contains(m.render(), "…") {
		t.Errorf("short lines are cut off:\n%s", ansi.Strip(m.render()))
	}
	m.viewport.GotoBottom()
	contains(t, m, "…")
}

func TestDetails(t *testing.T) {
	m := newTestModel(t)
	path := filepath.Join(m.mods.Root, "etc/steammutator/01-fields.sh")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	source := "# Description: Some script.\n# Category: Audio\n# Conflicts: 90-ssh.sh\n# Network: yes\n" +
		"# Tested: SteamOS 3.8\n# Notes:\n#   - " + strings.Repeat("Long note. ", 40) + "\n# Author: Me <https://example.com>\n# Credits: Everyone\n"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	m.reload()
	next, _ := m.Update(tea.WindowSizeMsg{Width: 110, Height: 60})
	m, _ = press(t, next.(model), "down")
	for _, want := range []string{"Some script.", "Category: Audio", "Conflicts", "Network: needed", "Tested on: SteamOS 3.8", "• Long note.", "Author: Me ", "Credits: Everyone"} {
		contains(t, m, want)
	}

	// everything has to be reachable in small windows as well
	for _, size := range []tea.WindowSizeMsg{{Width: 110, Height: 24}, {Width: 60, Height: 24}} {
		next, _ := m.Update(size)
		small := next.(model)
		if strings.Contains(small.render(), "Everyone") {
			t.Fatal("window is not small enough for this test")
		}
		for range 40 {
			small, _ = press(t, small, "pgdown")
		}
		contains(t, small, "Everyone")
		x, y, _, _ := small.detailsArea()
		for range 60 {
			next, _ := small.Update(tea.MouseWheelMsg{X: x + 2, Y: y + 1, Button: tea.MouseWheelUp})
			small = next.(model)
		}
		contains(t, small, "Some script.")
	}
}
