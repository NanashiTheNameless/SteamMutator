package mods

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Check is the result of a single health check.
type Check struct {
	OK      bool
	Message string
}

// HasKeyring reports whether pacman has its package signing keys.
func (m Manager) HasKeyring() bool {
	for _, name := range []string{"pubring.gpg", "pubring.kbx"} {
		info, err := os.Stat(m.path("/etc/pacman.d/gnupg/" + name))
		if err == nil && info.Size() > 0 {
			return true
		}
	}
	return false
}

// Checks looks for problems that would make modifications not apply, or make
// an update fail.
func (m Manager) Checks() []Check {
	var checks []Check
	add := func(ok bool, pass, fail string) {
		if ok {
			checks = append(checks, Check{true, pass})
		} else {
			checks = append(checks, Check{false, fail})
		}
	}

	osRelease, _ := os.ReadFile(m.path("/etc/os-release"))
	isSteamOS := false
	for _, line := range strings.Split(string(osRelease), "\n") {
		if value, ok := strings.CutPrefix(line, "ID="); ok {
			isSteamOS = strings.Trim(value, `"'`) == "steamos"
		}
	}
	add(isSteamOS, "Running on SteamOS", "This system is not SteamOS")

	_, err := os.Stat(m.HookScript())
	add(err == nil, "Hook script installed", "Hook script missing. Reinstall the toolkit")

	enabled, err := m.HookEnabled()
	if err != nil {
		add(false, "", fmt.Sprintf("Cannot read RAUC configuration: %v", err))
	} else {
		add(enabled, "Update hook enabled", "Update hook disabled. Modifications will be lost on the next update")
	}

	add(m.HasKeyring(), "Pacman keyring present", "Pacman keyring missing. Repair it under Actions, and enable "+pacmanScript+" since SteamOS deletes it on every update")

	scripts, err := m.Scripts()
	if err != nil {
		add(false, "", fmt.Sprintf("Cannot list scripts: %v", err))
		return checks
	}
	count, broken := 0, 0
	for _, s := range scripts {
		if !s.Enabled {
			continue
		}
		count++
		if s.Broken {
			broken++
			add(false, "", s.Name+" is a broken link and will make updates fail")
			continue
		}
		if s.Unsupported {
			add(false, "", s.Name+" does not support "+m.Architecture()+" and gets skipped")
			continue
		}
		if out, err := exec.Command("bash", "-n", s.Path).CombinedOutput(); err != nil {
			broken++
			detail, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
			if detail == "" {
				detail = err.Error()
			}
			add(false, "", s.Name+" will make updates fail: "+detail)
		}
		for _, name := range s.Clashing {
			if name > s.Name { // only report it once
				add(false, "", s.Name+" conflicts with "+name+", only enable one of them")
			}
		}
		for _, name := range s.Missing {
			add(false, "", s.Name+" needs "+name+", which is not enabled")
		}
	}
	if broken == 0 {
		add(count > 0, fmt.Sprintf("Scripts enabled: %d, no errors found", count), "No scripts enabled")
	}
	return checks
}
