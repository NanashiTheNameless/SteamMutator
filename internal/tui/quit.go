package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/NanashiTheNameless/SteamMutator/internal/mods"
)

// question lets the user pick one of several choices.
type question struct {
	title, text string
	choices     []choice
	cursor      int
}

type choice struct {
	label, description string
	action             *action // runs before quitting, if set
	back               bool    // return to the interface instead of quitting
}

var goBack = choice{label: "Go back", description: "Return without quitting.", back: true}

// quit leaves the interface, but first offers to repair the keyring and to apply
// the enabled scripts if that is still to be done.
func (m model) quit() (tea.Model, tea.Cmd) {
	enabled, _ := m.counts()
	switch {
	case !m.mods.IsLive():
	case !m.keyring && !m.mods.HasKeyring():
		m.question = m.keyringQuestion()
		return m, nil
	case enabled > 0 && !m.applied:
		m.question = m.applyQuestion(enabled)
		return m, nil
	}
	return m, tea.Quit
}

func (m model) keyringQuestion() *question {
	return &question{
		title: "Repair the pacman keyring?",
		text:  "The package signing keys are missing. Without them, installing packages fails.",
		choices: []choice{
			{
				label:       "Repair it now",
				description: "Set up the keys on the running system.",
				action:      &action{title: repairTitle, run: m.mods.RepairKeyring},
			},
			{label: "Skip", description: "Leave the running system without the keys."},
			goBack,
		},
	}
}

func (m model) applyQuestion(enabled int) *question {
	now := "Run them on the running system. If a script breaks something, there is no previous version to go back to."
	update := "Download several GB, install SteamOS next to the running system and run them there. Restart afterwards."
	later := choice{label: "Wait for the next SteamOS update", description: "Quit. They run on the next update."}
	if !m.hook {
		now += " Lost on the next update, since the update hook is off."
		update += " Turns on the update hook."
		later = choice{label: "Quit without applying", description: "Nothing happens, since the update hook is off."}
	}
	return &question{
		title: "How do you want to apply your scripts?",
		text:  fmt.Sprintf("Scripts enabled: %d", enabled),
		choices: []choice{
			{
				label:       applyNowTitle,
				description: now,
				action:      &action{title: applyNowTitle, applies: true, run: m.mods.ApplyInPlace},
			},
			{
				label:       "Update SteamOS and apply",
				description: update,
				action: &action{title: "Update and apply now", applies: true, run: func(s mods.Streams) error {
					if !m.hook {
						// scripts would not run otherwise
						if err := m.setHook(true); err != nil {
							return err
						}
					}
					return m.mods.Apply(s)
				}},
			},
			later,
			goBack,
		},
		cursor: 2, // the one that changes nothing
	}
}

// answer handles keys while a question is shown.
func (m model) answer(key string) (tea.Model, tea.Cmd) {
	q := *m.question
	switch key {
	case "up", "k", "left", "h", "shift+tab":
		q.cursor = max(0, q.cursor-1)
	case "down", "j", "right", "l", "tab":
		q.cursor = min(q.cursor+1, len(q.choices)-1)
	case "esc":
		m.question, m.keyring = nil, false
		return m, nil
	case "enter", "space":
		return m.choose(q.choices[q.cursor])
	default:
		if len(key) == 1 && key[0] >= '1' && int(key[0]-'1') < len(q.choices) {
			return m.choose(q.choices[key[0]-'1'])
		}
	}
	m.question = &q
	return m, nil
}

func (m model) choose(c choice) (tea.Model, tea.Cmd) {
	asking := !m.keyring && !m.mods.HasKeyring() // about the keyring
	m.question = nil
	switch {
	case c.back:
		m.keyring = false
		return m, nil
	case c.action != nil:
		m.keyring = true
		m.leaving = true
		return m, start(*c.action)
	case asking:
		m.keyring = true
		return m.quit()
	}
	return m, tea.Quit
}
