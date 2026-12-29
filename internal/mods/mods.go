// Package mods manages the user scripts, settings and RAUC hook that make
// modifications survive SteamOS updates.
package mods

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
)

const (
	// Brand and Website identify this fork wherever it presents itself.
	Brand   = "Unofficial NamelessNanashi Fork"
	Website = "https://github.com/NanashiTheNameless/SteamMutator"

	packageName = "steammutator"

	examplesDir  = "/usr/local/share/" + packageName + "/examples"
	hookScript   = "/usr/local/lib/" + packageName + "/post-install.sh"
	launcher     = "/usr/local/bin/" + packageName
	installer    = "/usr/local/lib/" + packageName + "/install.sh"
	configDir    = "/etc/" + packageName
	settingsFile = "/etc/default/" + packageName
	raucConfig   = "/etc/rauc/system.conf"
)

// Manager operates on an installation below Root, which is "/" outside tests.
type Manager struct {
	Root string
	// Arch replaces the detected architecture in tests.
	Arch string
}

// Architecture returns what to run scripts for, named like the output of
// `uname -m`.
func (m Manager) Architecture() string {
	if m.Arch != "" {
		return m.Arch
	}
	switch runtime.GOARCH {
	case "amd64":
		return "x86_64"
	case "arm64":
		return "aarch64"
	}
	return runtime.GOARCH
}

func (m Manager) path(p string) string {
	return filepath.Join(m.Root, p)
}

// IsLive reports whether this manages the running system.
func (m Manager) IsLive() bool {
	return filepath.Clean(m.Root) == "/"
}

// HookScript returns the path of the installed RAUC post-install hook.
func (m Manager) HookScript() string {
	return m.path(hookScript)
}

// Launcher returns the path of the command that starts the installed version.
func (m Manager) Launcher() string {
	return m.path(launcher)
}

// Installer returns the path of the installed copy of the installer.
func (m Manager) Installer() string {
	return m.path(installer)
}

// writeFile atomically replaces a file, keeping the mode of an existing one.
func writeFile(path string, data []byte) (err error) {
	mode := fs.FileMode(0o644)
	if info, statErr := os.Stat(path); statErr == nil {
		mode = info.Mode().Perm()
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return statErr
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after successful rename
	_, err = tmp.Write(data)
	err = errors.Join(err, tmp.Chmod(mode), tmp.Sync(), tmp.Close())
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
