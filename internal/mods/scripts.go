package mods

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

const (
	disabledSuffix = ".disabled"
	pacmanScript   = "00-pacman.sh"
)

// Script is a user script, either shipped as an example or added by the user.
type Script struct {
	Metadata
	Name    string
	Enabled bool
	// Custom is set for anything in the config directory that is not a link to
	// the shipped example of the same name.
	Custom bool
	// Broken is set if the script is a link to a missing file.
	Broken bool
	// Unsupported is set if the script does not work on this architecture. The
	// hook skips it even if it is enabled.
	Unsupported bool
	// Missing lists the ones of Requires that are not enabled.
	Missing []string
	// Clashing lists enabled scripts that this one conflicts with, no matter
	// which of both declares it.
	Clashing []string
	// Path is where the script can be read from.
	Path string
}

// Scripts lists all known scripts in execution order.
func (m Manager) Scripts() ([]Script, error) {
	byName := map[string]Script{}

	examples, err := os.ReadDir(m.path(examplesDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range examples {
		if strings.HasSuffix(e.Name(), ".sh") {
			byName[e.Name()] = Script{
				Name: e.Name(),
				Path: filepath.Join(m.path(examplesDir), e.Name()),
			}
		}
	}

	entries, err := os.ReadDir(m.path(configDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range entries {
		name, disabled := strings.CutSuffix(e.Name(), disabledSuffix)
		isLink := e.Type()&fs.ModeSymlink != 0
		if !strings.HasSuffix(name, ".sh") || !(isLink || e.Type().IsRegular()) {
			continue
		}
		if disabled && byName[name].Enabled {
			continue // the active variant takes precedence
		}
		path := filepath.Join(m.path(configDir), e.Name())
		if isLink && !disabled && m.linksToExample(path, name) {
			if s, ok := byName[name]; ok {
				s.Enabled = true
				byName[name] = s
				continue
			}
		}
		s := Script{Name: name, Path: path, Enabled: !disabled, Custom: true}
		if isLink {
			// resolve absolute targets relative to our root
			target, err := os.Readlink(path)
			if err != nil {
				return nil, err
			}
			if filepath.IsAbs(target) {
				s.Path = m.path(target)
			}
		}
		if _, err := os.Stat(s.Path); err != nil {
			s.Broken = true
		}
		byName[name] = s
	}

	scripts := make([]Script, 0, len(byName))
	for _, s := range byName {
		if s.Broken {
			s.Description = "This link is broken. Updates will fail while it is enabled."
		} else if data, err := os.ReadFile(s.Path); err == nil {
			s.Metadata = parseMetadata(string(data))
			s.Unsupported = !slices.Contains(s.Architectures, m.Architecture())
			if s.Requires == nil && s.Name != pacmanScript && usesPacman(string(data)) {
				s.Requires = []string{pacmanScript}
			}
		}
		for _, required := range s.Requires {
			if !byName[required].Enabled {
				s.Missing = append(s.Missing, required)
			}
		}
		scripts = append(scripts, s)
	}
	sort.Slice(scripts, func(i, j int) bool { return scripts[i].Name < scripts[j].Name })
	for i := range scripts {
		for _, other := range scripts {
			if other.Enabled && other.Name != scripts[i].Name &&
				(slices.Contains(scripts[i].Conflicts, other.Name) || slices.Contains(other.Conflicts, scripts[i].Name)) {
				scripts[i].Clashing = append(scripts[i].Clashing, other.Name)
			}
		}
	}
	return scripts, nil
}

func (m Manager) linksToExample(link, name string) bool {
	target, err := os.Readlink(link)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(configDir, target)
	}
	return filepath.Clean(target) == filepath.Join(examplesDir, name)
}

// SetEnabled enables or disables the named script. Examples are linked into
// the config directory, custom scripts are renamed and never deleted.
func (m Manager) SetEnabled(name string, enabled bool) error {
	scripts, err := m.Scripts()
	if err != nil {
		return err
	}
	for _, s := range scripts {
		if s.Name != name {
			continue
		}
		if s.Enabled == enabled {
			return nil
		}
		if enabled && s.Unsupported {
			return fmt.Errorf("%s does not support %s", name, m.Architecture())
		}
		active := filepath.Join(m.path(configDir), name)
		switch {
		case s.Custom:
			from, to := active, active+disabledSuffix
			if enabled {
				from, to = to, from
			}
			if _, err := os.Lstat(to); err == nil {
				return fmt.Errorf("%s already exists", to)
			}
			return os.Rename(from, to)
		case enabled:
			if err := os.MkdirAll(m.path(configDir), 0o755); err != nil {
				return err
			}
			return os.Symlink(filepath.Join(examplesDir, name), active)
		default:
			return os.Remove(active)
		}
	}
	return fmt.Errorf("unknown script %q", name)
}

// Warning explains which requirements are not met, or which scripts conflict,
// after the named script was enabled or disabled. It is empty if there is no
// problem.
func Warning(scripts []Script, name string) string {
	var neededBy []string
	for _, s := range scripts {
		if s.Name == name && s.Enabled && len(s.Clashing) > 0 {
			return name + " conflicts with " + strings.Join(s.Clashing, ", ") + ", only enable one of them"
		}
		if s.Name == name && s.Enabled && len(s.Missing) > 0 {
			return name + " needs " + strings.Join(s.Missing, ", ") + ", which is not enabled"
		}
		if s.Enabled && slices.Contains(s.Missing, name) {
			neededBy = append(neededBy, s.Name)
		}
	}
	if len(neededBy) > 0 {
		return name + " is still needed by " + strings.Join(neededBy, ", ")
	}
	return ""
}
