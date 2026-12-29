// Package tui implements the interactive interface.
package tui

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"github.com/NanashiTheNameless/SteamMutator/internal/mods"
)

const (
	applyNowTitle = "Apply now without updating"
	repairTitle   = "Repair pacman keyring"
)

const (
	tabScripts = iota
	tabSettings
	tabActions
	tabStatus
)

var tabNames = []string{"Scripts", "Settings", "Actions", "Status"}

type action struct {
	icon        string
	title       string
	description string
	confirm     string // asked before running, if set
	run         func(mods.Streams) error
}

type actionDone struct {
	title string
	err   error
}

type model struct {
	mods    mods.Manager
	version string

	width, height int
	tab, cursor   int
	scroll        int // of the details

	scripts  []mods.Script
	hidden   int // scripts for other architectures
	settings []mods.Setting
	checks   []mods.Check
	hook     bool

	message   string
	warning   bool
	failed    bool
	pending   *action // waiting for confirmation
	confirmed bool    // whether the dialog has its confirming button selected
	question  *question
	leaving   bool   // whether to quit after the running action
	keyring   bool   // whether the user was asked about the keyring
	viewing   string // name of the script in the viewer
	viewport  viewport.Model
}

// Run shows the interface until the user quits.
func Run(m mods.Manager, version string) error {
	_, err := tea.NewProgram(newModel(m, version)).Run()
	return err
}

func newModel(m mods.Manager, version string) model {
	ui := model{mods: m, version: version, width: 80, height: 24}
	ui.reload()
	return ui
}

func (m model) Init() tea.Cmd { return nil }

// reload rereads all state from disk.
func (m *model) reload() {
	var errs [3]error
	m.scripts, errs[0] = m.mods.Scripts()
	// enabled ones stay visible, there would be no way to disable them otherwise
	all := len(m.scripts)
	m.scripts = slices.DeleteFunc(m.scripts, func(s mods.Script) bool { return s.Unsupported && !s.Enabled })
	m.hidden = all - len(m.scripts)
	m.settings, errs[1] = m.mods.Settings()
	m.hook, errs[2] = m.mods.HookEnabled()
	m.checks = m.mods.Checks()
	// an unreadable RAUC configuration is already covered by the checks
	if err := errors.Join(errs[:2]...); err != nil {
		m.fail(err)
	}
	m.cursor = max(0, min(m.cursor, m.rows()-1))
}

func (m *model) fail(err error) {
	m.message, m.failed, m.warning = err.Error(), true, false
}

func (m *model) succeed(message string) {
	m.message, m.failed, m.warning = message, false, false
}

func (m *model) warn(message string) {
	m.message, m.failed, m.warning = message, false, true
}

func (m model) rows() int {
	switch m.tab {
	case tabScripts:
		return len(m.scripts)
	case tabSettings:
		return len(m.settings)
	case tabActions:
		return len(m.actions())
	default:
		return len(m.checks)
	}
}

func (m model) actions() []action {
	hook := action{
		icon:        "↻",
		title:       "Enable update hook",
		description: "Run all enabled scripts on every SteamOS update and keep this toolkit installed.",
		run:         func(mods.Streams) error { return m.setHook(true) },
	}
	if m.hook {
		hook.title = "Disable update hook"
		hook.description = "Restore the original hook. Modifications will be lost on the next update."
		hook.run = func(mods.Streams) error { return m.setHook(false) }
	}
	list := []action{hook}
	if !m.mods.IsLive() {
		return list
	}
	update := "This downloads several GB and installs SteamOS next to the running system. The result is used after the next restart. "
	if !m.hook {
		update += "It also enables the update hook, since scripts do not run without it. "
	}
	return append(list,
		action{
			icon:        "◌",
			title:       "Dry run",
			description: "Show what the enabled scripts would do during an update, without changing the updated system.",
			run:         m.mods.DryRun,
		},
		action{
			icon:        "⇩",
			title:       "Update and apply now",
			description: "Download and install the latest SteamOS, even if you already have it, and run all enabled scripts on it.",
			confirm:     update + "Continue?",
			run:         m.mods.Apply,
		},
		action{
			icon:        "◆",
			title:       applyNowTitle,
			description: "Run all enabled scripts on the running system. Faster, but there is no previous version to go back to.",
			confirm:     "This modifies the running system. If a script breaks something, there is no previous version to go back to. Continue?",
			run:         m.mods.ApplyInPlace,
		},
		action{
			icon:        "✦",
			title:       repairTitle,
			description: "Set up the package signing keys again. SteamOS updates delete them unless 00-pacman.sh is enabled.",
			run:         m.mods.RepairKeyring,
		},
		action{
			icon:        "▣",
			title:       "Restore development files",
			description: "Set up pacman and restore the files needed to compile software on the running system.",
			confirm:     "This modifies the running system and downloads about 1 GB. Continue?",
			run:         m.mods.Prepare,
		},
	)
}

func (m model) setHook(enabled bool) error {
	if err := m.mods.SetHook(enabled); err != nil {
		return err
	}
	if err := m.mods.RestartRauc(); err != nil {
		return fmt.Errorf("saved, but restarting RAUC failed: %w", err)
	}
	return nil
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		width, height := m.viewerSize()
		m.viewport.SetWidth(width)
		m.viewport.SetHeight(height)
		return m, nil
	case actionDone:
		if msg.err != nil {
			m.fail(fmt.Errorf("%s: %w", msg.title, msg.err))
		} else {
			m.succeed(msg.title + ": done")
		}
		m.reload()
		if m.leaving {
			m.leaving = false
			if msg.err == nil {
				return m.quit()
			}
		}
		return m, nil
	case tea.KeyPressMsg:
		return m.handleKey(msg.String())
	case tea.MouseClickMsg:
		if msg.Button == tea.MouseLeft {
			return m.handleClick(msg.X, msg.Y)
		}
	case tea.MouseWheelMsg:
		switch {
		case m.pending != nil || m.question != nil:
		case m.viewing == "" && m.overDetails(msg.X, msg.Y):
			if msg.Button == tea.MouseWheelUp {
				m.scrollDetails(-2)
			} else if msg.Button == tea.MouseWheelDown {
				m.scrollDetails(2)
			}
		case msg.Button == tea.MouseWheelUp:
			return m.handleKey("up")
		case msg.Button == tea.MouseWheelDown:
			return m.handleKey("down")
		}
	}
	return m, nil
}

func (m model) handleClick(x, y int) (tea.Model, tea.Cmd) {
	for _, z := range m.layout().zones {
		if !z.contains(x, y) {
			continue
		}
		switch {
		case z.key != "":
			return m.handleKey(z.key)
		case m.pending != nil || m.question != nil:
		case z.tab >= 0:
			m.tab, m.cursor, m.scroll, m.message = z.tab, 0, 0, ""
		case z.row >= 0:
			if z.row != m.cursor {
				m.scroll = 0
			}
			m.cursor, m.message = z.row, ""
			if z.activate {
				return m.activate()
			}
		}
		return m, nil
	}
	return m, nil
}

func (m model) handleKey(key string) (tea.Model, tea.Cmd) {
	if key == "ctrl+c" {
		return m, tea.Quit
	}

	if m.question != nil {
		return m.answer(key)
	}

	if m.pending != nil {
		switch key {
		case "left", "right", "tab", "shift+tab", "h", "l":
			m.confirmed = !m.confirmed
			return m, nil
		}
		a := *m.pending
		m.pending = nil
		if key == "y" || key == "Y" || (m.confirmed && (key == "enter" || key == "space")) {
			return m, start(a)
		}
		m.succeed("Cancelled")
		return m, nil
	}

	if m.viewing != "" {
		switch key {
		case "q", "esc", "v", "left":
			m.viewing = ""
		case "up", "k":
			m.viewport.ScrollUp(2)
		case "down", "j":
			m.viewport.ScrollDown(2)
		case "pgup":
			m.viewport.PageUp()
		case "pgdown", "space":
			m.viewport.PageDown()
		case "home", "g":
			m.viewport.GotoTop()
		case "end", "G":
			m.viewport.GotoBottom()
		}
		return m, nil
	}

	m.message = ""
	switch key {
	case "pgup", "pgdown":
		_, _, _, height := m.detailsArea()
		if key == "pgup" {
			height = -height
		}
		m.scrollDetails(height / 2)
		return m, nil
	case "q", "esc":
		return m.quit()
	case "enter", "space", "r", "v":
	default:
		m.scroll = 0
	}
	switch key {
	case "tab", "right", "l":
		m.tab, m.cursor = (m.tab+1)%len(tabNames), 0
	case "shift+tab", "left", "h":
		m.tab, m.cursor = (m.tab+len(tabNames)-1)%len(tabNames), 0
	case "1", "2", "3", "4":
		m.tab, m.cursor = int(key[0]-'1'), 0
	case "up", "k":
		m.cursor = max(0, m.cursor-1)
	case "down", "j":
		m.cursor = max(0, min(m.cursor+1, m.rows()-1))
	case "r":
		m.reload()
	case "v":
		if m.tab == tabScripts && m.cursor < len(m.scripts) {
			m.view(m.scripts[m.cursor])
		}
	case "enter", "space":
		return m.activate()
	}
	return m, nil
}

// activate toggles or runs the selected row.
func (m model) activate() (tea.Model, tea.Cmd) {
	if m.cursor >= m.rows() {
		return m, nil
	}
	var name string
	var enabled bool
	var err error
	switch m.tab {
	case tabScripts:
		s := m.scripts[m.cursor]
		name, enabled = s.Name, !s.Enabled
		err = m.mods.SetEnabled(name, enabled)
	case tabSettings:
		s := m.settings[m.cursor]
		name, enabled = s.Title, !s.Enabled
		err = m.mods.SetSetting(s.Key, enabled)
	case tabActions:
		a := m.actions()[m.cursor]
		if a.confirm != "" {
			m.pending, m.confirmed = &a, false
			return m, nil
		}
		return m, start(a)
	default:
		return m, nil
	}
	if err != nil {
		m.fail(err)
	} else if enabled {
		m.succeed(name + " enabled")
	} else {
		m.succeed(name + " disabled")
	}
	m.reload()
	if err == nil && m.tab == tabScripts {
		if warning := mods.Warning(m.scripts, name); warning != "" {
			m.warn(warning)
		}
	}
	return m, nil
}

// detailsArea returns where the details are, all zero if they are not visible.
func (m model) detailsArea() (x, y, width, height int) {
	if m.viewing != "" || m.pending != nil || m.question != nil {
		return 0, 0, 0, 0
	}
	d := m.layout().details
	return d.x, d.y, d.width, d.height
}

func (m model) overDetails(x, y int) bool {
	left, top, width, height := m.detailsArea()
	return zone{x: left, y: top, width: width, height: height}.contains(x, y)
}

func (m *model) scrollDetails(lines int) {
	_, _, width, height := m.detailsArea()
	if height == 0 {
		return
	}
	total := len(m.detailLines(width))
	m.scroll = max(0, min(m.scroll+lines, total-(height-2)))
}

func (m *model) view(s mods.Script) {
	data, err := os.ReadFile(s.Path)
	if err != nil {
		m.fail(err)
		return
	}
	m.viewing = s.Name
	width, height := m.viewerSize()
	m.viewport = viewport.New(viewport.WithWidth(width), viewport.WithHeight(height))
	m.viewport.SetContent(highlight(string(data)))
}

func (m model) viewerSize() (int, int) {
	// message, footer, and the border and padding of the panel
	return max(1, m.width-4), max(1, m.height-4-strings.Count(m.header(), "\n")-1)
}

func (m model) View() tea.View {
	view := tea.NewView(m.render())
	view.AltScreen = true
	view.MouseMode = tea.MouseModeCellMotion
	view.WindowTitle = "Steam Mutator"
	return view
}

// start runs an action on the regular terminal screen, so that its output is
// visible and prompts work.
func start(a action) tea.Cmd {
	return tea.Exec(&execAction{action: a}, func(err error) tea.Msg {
		return actionDone{title: a.title, err: err}
	})
}

type execAction struct {
	action  action
	streams mods.Streams
}

func (e *execAction) SetStdin(r io.Reader)  { e.streams.In = r }
func (e *execAction) SetStdout(w io.Writer) { e.streams.Out = w }
func (e *execAction) SetStderr(w io.Writer) { e.streams.Err = w }

func (e *execAction) Run() error {
	fmt.Fprintf(e.streams.Out, "== %s\n\n", e.action.title)
	err := e.action.run(e.streams)
	if err != nil {
		fmt.Fprintf(e.streams.Err, "\nFailed: %v\n", err)
	}
	fmt.Fprint(e.streams.Out, "\nPress Enter to return. ")
	_, _ = bufio.NewReader(e.streams.In).ReadString('\n')
	return err
}
