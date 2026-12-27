package internal

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// SteamOS runs maintenance commands against the currently booted system.
type SteamOS struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// New returns a SteamOS attached to the standard streams of this process.
func New() *SteamOS {
	return &SteamOS{Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
}

func (steamos *SteamOS) passthroughCommand(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(name, args...)
	cmd.Stdin = steamos.Stdin
	cmd.Stdout = steamos.Stdout
	cmd.Stderr = steamos.Stderr
	return cmd
}

/*
Readonly enables or disables file system immutability through the
steamos-readonly command.
*/
func (steamos *SteamOS) Readonly(action SteamOSReadonlyCommand) error {
	return steamos.passthroughCommand("steamos-readonly", string(action)).Run()
}

// isReadonly reports whether file system immutability is currently enabled.
func (steamos *SteamOS) isReadonly() (bool, error) {
	// The exit code differs between states, so only the output is relevant.
	out, err := exec.Command("steamos-readonly", "status").Output()
	if readonly, ok := parseReadonlyStatus(string(out)); ok {
		return readonly, nil
	}
	if err != nil {
		return false, fmt.Errorf("steamos-readonly status: %w", err)
	}
	return false, fmt.Errorf("unexpected steamos-readonly status %q", out)
}

/*
Prepare sets up the pacman keyrings and reinstalls all packages that had files
stripped. File system immutability is lifted while this runs and restored
afterwards if it was enabled.
*/
func (steamos *SteamOS) Prepare() (packageNames []string, err error) {
	readonly, err := steamos.isReadonly()
	if err != nil {
		return nil, err
	}
	if readonly {
		if err = steamos.Readonly(ReadonlyDisable); err != nil {
			return nil, err
		}
		defer func() {
			err = errors.Join(err, steamos.Readonly(ReadonlyEnable))
		}()
	}
	if err = steamos.PreparePacmanKeys(); err != nil {
		return nil, err
	}
	return steamos.ReinstallPartialPackages()
}

/*
PreparePacmanKeys initializes the Pacman keyrings needed to install packages.
*/
func (steamos *SteamOS) PreparePacmanKeys() error {
	if err := steamos.passthroughCommand("pacman-key", "--init").Run(); err != nil {
		return err
	}
	return steamos.passthroughCommand("pacman-key", "--populate").Run()
}

/*
ReinstallPartialPackages scans the system for packages that are missing some of
the files that are needed to compile software and reinstalls them.
*/
func (steamos *SteamOS) ReinstallPartialPackages() ([]string, error) {
	out := new(bytes.Buffer)
	cmd := steamos.passthroughCommand("pacman", "-Qqk", "--color", "never")
	cmd.Stdout = out
	if err := cmd.Run(); err != nil {
		// exit code 1 is expected if any files are missing
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			return nil, err
		}
	}

	// The repositories can already have newer versions than this system. Mixing
	// them in breaks dependencies, so only use the exact same versions.
	list := exec.Command("pacman", "-Sl", "--color", "never")
	list.Env = append(os.Environ(), "LC_ALL=C")
	list.Stderr = steamos.Stderr
	available, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("pacman -Sl: %w", err)
	}
	packageNames, skipped := filterAvailable(parsePartialPackages(out.String()), string(available))
	if len(skipped) > 0 {
		fmt.Fprintln(steamos.Stderr, "Leaving out packages that are only available in other versions:", strings.Join(skipped, " "))
	}
	if len(packageNames) == 0 {
		return nil, nil
	}
	config, err := os.ReadFile("/etc/pacman.conf")
	if err != nil {
		return nil, err
	}
	configFile, err := os.CreateTemp("", "pacman-*.conf")
	if err != nil {
		return nil, err
	}
	defer os.Remove(configFile.Name())
	_, err = configFile.WriteString(withoutUnneeded(string(config)))
	if err = errors.Join(err, configFile.Close()); err != nil {
		return nil, err
	}
	args := append([]string{"--config", configFile.Name(), "--noconfirm", "-S"}, packageNames...)
	if err := steamos.passthroughCommand("pacman", args...).Run(); err != nil {
		return nil, err
	}
	return packageNames, nil
}

// unneededDirs are not needed to compile software, and there is not enough space
// on the root file system to restore them as well.
var unneededDirs = []string{
	"usr/share/doc/", "usr/share/gtk-doc/", "usr/share/help/",
	"usr/share/info/", "usr/share/locale/", "usr/share/man/",
}

// withoutUnneeded adds an option to a pacman configuration that prevents it from
// extracting unneeded files.
func withoutUnneeded(config string) string {
	const section = "[options]\n"
	return strings.Replace(config, section, section+"NoExtract = "+strings.Join(unneededDirs, "* ")+"*\n", 1)
}

/*
parsePartialPackages extracts unique package names from `pacman -Qqk` output,
apart from ones that only miss unneeded files:

	libxi /usr/lib/pkgconfig/
	libxi /usr/lib/pkgconfig/xi.pc
*/
func parsePartialPackages(output string) []string {
	var names []string
	for _, line := range strings.Split(output, "\n") {
		name, path, ok := strings.Cut(line, " ")
		if slices.ContainsFunc(unneededDirs, func(dir string) bool { return strings.HasPrefix(path, "/"+dir) }) {
			continue
		}
		if ok && name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

/*
filterAvailable splits names by whether `pacman -Sl` lists them in exactly the
installed version. Only the first repository counts, like for pacman itself.
*/
func filterAvailable(names []string, list string) (available, skipped []string) {
	matches := map[string]bool{}
	for _, line := range strings.Split(list, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		if _, seen := matches[fields[1]]; !seen {
			matches[fields[1]] = len(fields) == 4 && fields[3] == "[installed]"
		}
	}
	for _, name := range names {
		if matches[name] {
			available = append(available, name)
		} else {
			skipped = append(skipped, name)
		}
	}
	return available, skipped
}

// parseReadonlyStatus understands the output of `steamos-readonly status`,
// which can have an explanation after the actual state.
func parseReadonlyStatus(output string) (readonly, ok bool) {
	switch {
	case strings.HasPrefix(output, "enabled"):
		return true, true
	case strings.HasPrefix(output, "disabled"):
		return false, true
	}
	return false, false
}
