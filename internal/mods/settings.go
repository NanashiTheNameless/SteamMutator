package mods

import (
	"errors"
	"io/fs"
	"os"
	"strings"
)

// Setting is a 0/1 variable that shipped scripts read.
type Setting struct {
	Key         string
	Title       string
	Description string
	Enabled     bool
}

var knownSettings = []Setting{
	{
		Key:         "GRUB_NO_COPY_CONFIG",
		Title:       "Use GRUB settings from the update",
		Description: "Used by 90-grub.sh. Keep the GRUB settings that come with the update instead of copying your current ones.",
	},
	{
		Key:         "GRUB_REMOVE_FBCON_ROTATE",
		Title:       "Remove console rotation",
		Description: "Used by 50-alien.sh. Do not rotate the text console on hardware other than the Steam Deck.",
	},
}

// Settings returns all known settings with their current values.
func (m Manager) Settings() ([]Setting, error) {
	lines, err := m.settingsLines()
	if err != nil {
		return nil, err
	}
	settings := append([]Setting{}, knownSettings...)
	for i := range settings {
		for _, line := range lines {
			if value, ok := settingValue(line, settings[i].Key); ok {
				value = strings.Trim(value, `"'`)
				settings[i].Enabled = value != "0" && value != ""
			}
		}
	}
	return settings, nil
}

// SetSetting changes a single setting and leaves everything else in the file
// untouched.
func (m Manager) SetSetting(key string, enabled bool) error {
	lines, err := m.settingsLines()
	if err != nil {
		return err
	}
	entry := key + "=0"
	if enabled {
		entry = key + "=1"
	}
	found := false
	for i, line := range lines {
		if _, ok := settingValue(line, key); ok {
			lines[i] = entry
			found = true
		}
	}
	if !found {
		lines = append(lines, entry)
	}
	return writeFile(m.path(settingsFile), []byte(strings.Join(lines, "\n")+"\n"))
}

func (m Manager) settingsLines() ([]string, error) {
	data, err := os.ReadFile(m.path(settingsFile))
	if errors.Is(err, fs.ErrNotExist) || (err == nil && len(data) == 0) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n"), nil
}

func settingValue(line, key string) (string, bool) {
	line = strings.TrimPrefix(strings.TrimSpace(line), "export ")
	value, ok := strings.CutPrefix(line, key+"=")
	value, _, _ = strings.Cut(value, " ") // trailing comment
	return value, ok
}
