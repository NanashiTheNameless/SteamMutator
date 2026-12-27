package mods

import (
	"errors"
	"fmt"
	"os"
	"strings"
)

const (
	hookKey             = "post-install="
	defaultRaucHook     = "/usr/lib/rauc/post-install.sh"
	raucHandlersSection = "[handlers]"

	// The official version. Its scripts would run twice if we called it.
	officialHookSuffix = "/lib/steamos-permanent-mods/post-install.sh"
)

// HookEnabled reports whether RAUC is configured to run our hook.
func (m Manager) HookEnabled() (bool, error) {
	data, err := os.ReadFile(m.path(raucConfig))
	if err != nil {
		return false, err
	}
	enabled := false
	for _, line := range strings.Split(string(data), "\n") {
		if value, ok := strings.CutPrefix(line, hookKey); ok {
			enabled = strings.TrimSpace(value) == hookScript // last one wins
		}
	}
	return enabled, nil
}

// SetHook points RAUC at our hook, or back at the original one. RAUC has to be
// restarted to pick up the change.
func (m Manager) SetHook(enabled bool) error {
	if enabled {
		if _, err := os.Stat(m.HookScript()); err != nil {
			return fmt.Errorf("hook script is not installed: %w", err)
		}
	}
	data, err := os.ReadFile(m.path(raucConfig))
	if err != nil {
		return err
	}
	out, err := rewriteHook(string(data), enabled)
	if err != nil {
		return err
	}
	if out == string(data) {
		return nil
	}
	return writeFile(m.path(raucConfig), []byte(out))
}

// rewriteHook drops all hook lines, commented or not, and writes a fresh one.
// While enabled, the original is kept as a comment right above ours.
func rewriteHook(config string, enabled bool) (string, error) {
	original := defaultRaucHook
	var lines []string
	pos, section := -1, -1
	for _, line := range strings.Split(config, "\n") {
		if value, ok := strings.CutPrefix(strings.TrimLeft(line, "#"), hookKey); ok {
			if value = strings.TrimSpace(value); value != "" && value != hookScript && !strings.HasSuffix(value, officialHookSuffix) {
				original = value
			}
			if pos < 0 {
				pos = len(lines)
			}
			continue
		}
		lines = append(lines, line)
		if strings.TrimSpace(line) == raucHandlersSection {
			section = len(lines)
		}
	}
	if pos < 0 {
		pos = section
	}
	if pos < 0 {
		return "", errors.New("RAUC configuration has no " + raucHandlersSection + " section")
	}

	hook := []string{hookKey + original}
	if enabled {
		hook = []string{"#" + hookKey + original, hookKey + hookScript}
	}
	result := append([]string{}, lines[:pos]...)
	result = append(result, hook...)
	result = append(result, lines[pos:]...)
	return strings.Join(result, "\n"), nil
}
