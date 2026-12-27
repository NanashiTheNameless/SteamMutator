package mods

import (
	"fmt"
	"io"
	"os/exec"

	"github.com/NanashiTheNameless/SteamMutator/internal"
)

// Streams are the standard streams that commands are attached to.
type Streams struct {
	In       io.Reader
	Out, Err io.Writer
}

func (s Streams) run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = s.In, s.Out, s.Err
	return cmd.Run()
}

// RestartRauc makes RAUC reload its configuration.
func (m Manager) RestartRauc() error {
	if !m.IsLive() {
		return nil
	}
	return exec.Command("systemctl", "restart", "rauc").Run()
}

// DryRun prints what the hook would do to the other partition set.
func (m Manager) DryRun(s Streams) error {
	return s.run(m.HookScript(), "--dry-run")
}

// Apply forces a SteamOS update, which runs all enabled scripts. It enables the
// hook if necessary, since they would not run otherwise.
func (m Manager) Apply(s Streams) error {
	enabled, err := m.HookEnabled()
	if err != nil {
		return err
	}
	if !enabled {
		fmt.Fprintln(s.Err, "Enabling the update hook, scripts do not run without it.")
		if err := m.SetHook(true); err != nil {
			return err
		}
		if err := m.RestartRauc(); err != nil {
			return fmt.Errorf("restarting RAUC: %w", err)
		}
	}
	return s.run("/usr/sbin/steamos-atomupd-client",
		"--manifest", "/etc/steamos-atomupd/manifest.json", "-d")
}

// DryRunInPlace prints what ApplyInPlace would do.
func (m Manager) DryRunInPlace(s Streams) error {
	return s.run(m.HookScript(), "--in-place", "--dry-run")
}

// ApplyInPlace runs all enabled scripts on the running system, without an update.
func (m Manager) ApplyInPlace(s Streams) error {
	return s.run(m.HookScript(), "--in-place")
}

// RepairKeyring sets up the pacman keyring on the running system.
func (m Manager) RepairKeyring(s Streams) error {
	steamos := &internal.SteamOS{Stdin: s.In, Stdout: s.Out, Stderr: s.Err}
	return steamos.PreparePacmanKeys()
}

// Prepare sets up pacman and restores development files on the running system.
func (m Manager) Prepare(s Streams) error {
	steamos := &internal.SteamOS{Stdin: s.In, Stdout: s.Out, Stderr: s.Err}
	_, err := steamos.Prepare()
	return err
}
