package mods

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
)

// settledFile has the fingerprint of the scripts and settings that need no more
// questions. The hook writes it after it applied them.
const settledFile = configDir + "/.settled"

// fingerprint changes with the enabled scripts, their contents and the settings.
// The function of the same name in the hook has to return the same.
func (m Manager) fingerprint() (string, error) {
	scripts, err := m.Scripts()
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	for _, s := range scripts {
		if !s.Enabled {
			continue
		}
		data, err := os.ReadFile(s.Path)
		if err != nil {
			return "", err
		}
		fmt.Fprintln(hash, s.Name)
		hash.Write(data)
	}
	settings, err := os.ReadFile(m.path(settingsFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	hash.Write(settings)
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

// Settled reports whether nothing changed since the scripts were applied, or
// since Settle was called.
func (m Manager) Settled() bool {
	current, err := m.fingerprint()
	if err != nil {
		return false
	}
	settled, err := os.ReadFile(m.path(settledFile))
	return err == nil && strings.TrimSpace(string(settled)) == current
}

// Settle remembers that the user decided what to do with the current scripts.
func (m Manager) Settle() error {
	current, err := m.fingerprint()
	if err != nil {
		return err
	}
	return writeFile(m.path(settledFile), []byte(current+"\n"))
}
