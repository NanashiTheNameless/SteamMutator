package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/NanashiTheNameless/SteamMutator/internal/mods"
	"github.com/NanashiTheNameless/SteamMutator/internal/tui"
	"github.com/NanashiTheNameless/SteamMutator/internal/update"
	"github.com/alecthomas/kingpin/v2"
)

// These are set at build time. Only builds published by CI have a repository,
// all others never update themselves.
var (
	version = "dev"
	commit  string
	repo    string
)

// updatedEnv is set after an update to not end up in a loop.
const updatedEnv = "STEAMMUTATOR_UPDATED"

var (
	cli  = kingpin.New("steammutator", "Toolkit to keep system modifications across SteamOS updates.\n\n"+mods.Brand+", not supported by the original developer.\n"+mods.Website)
	root = cli.Flag("root", "Manage an installation below this directory instead of the running system").Default("/").ExistingDir()

	noUpdate = cli.Flag("no-update", "Do not update to the latest version first").Bool()

	cmdTUI     = cli.Command("tui", "Open the interactive interface (default)").Default()
	cmdStatus  = cli.Command("status", "Check the installation for problems")
	cmdList    = cli.Command("list", "List available scripts")
	cmdEnable  = cli.Command("enable", "Enable scripts")
	enableArg  = cmdEnable.Arg("script", "Script names").Required().Strings()
	cmdDisable = cli.Command("disable", "Disable scripts")
	disableArg = cmdDisable.Arg("script", "Script names").Required().Strings()
	cmdHook    = cli.Command("hook", "Enable or disable running scripts on SteamOS updates")
	hookArg    = cmdHook.Arg("state", "on or off").Required().Enum("on", "off")
	cmdDryRun  = cli.Command("dry-run", "Show what the enabled scripts would do during an update")
	dryRunNow  = cmdDryRun.Flag("now", "Show what they would do to the running system instead").Bool()
	cmdApply   = cli.Command("apply", "Force a SteamOS update now to apply enabled scripts")
	applyNow   = cmdApply.Flag("now", "Apply them to the running system instead, without an update").Bool()
	cmdKeyring = cli.Command("repair-keyring", "Set up the pacman keyring of the running system again")
	cmdPrepare = cli.Command("prepare", "Set up pacman and restore development files on the running system")
)

func main() {
	cli.Version(version)
	cli.HelpFlag.Short('h')
	if err := run(kingpin.MustParse(cli.Parse(os.Args[1:]))); err != nil {
		fmt.Fprintln(os.Stderr, "steammutator:", err)
		os.Exit(1)
	}
}

func run(cmd string) error {
	m := mods.Manager{Root: *root}
	streams := mods.Streams{In: os.Stdin, Out: os.Stdout, Err: os.Stderr}

	// these work without any special permissions
	switch cmd {
	case cmdStatus.FullCommand():
		failed := false
		for _, c := range m.Checks() {
			mark := "ok  "
			if !c.OK {
				mark, failed = "FAIL", true
			}
			fmt.Println(mark, c.Message)
		}
		if failed {
			return errors.New("problems found")
		}
		return nil
	case cmdList.FullCommand():
		scripts, err := m.Scripts()
		for _, s := range scripts {
			mark := " "
			if s.Enabled {
				mark = "x"
			}
			note := ""
			if s.Unsupported {
				note = "(does not support " + m.Architecture() + ") "
			}
			fmt.Printf("[%s] %-32s %s%s\n", mark, s.Name, note, s.Description)
		}
		return err
	}

	if m.IsLive() {
		if err := elevate(); err != nil {
			return err
		}
	} else {
		switch cmd {
		case cmdDryRun.FullCommand(), cmdApply.FullCommand(), cmdKeyring.FullCommand(), cmdPrepare.FullCommand():
			return fmt.Errorf("%s only works on the running system", cmd)
		}
	}

	if !*noUpdate {
		// being offline must not prevent anything else from working
		if err := selfUpdate(m); err != nil {
			fmt.Fprintln(os.Stderr, "Could not update, continuing with the installed version:", err)
		}
	}

	switch cmd {
	case cmdTUI.FullCommand():
		return tui.Run(m, version)
	case cmdEnable.FullCommand():
		return setEnabled(m, *enableArg, true)
	case cmdDisable.FullCommand():
		return setEnabled(m, *disableArg, false)
	case cmdHook.FullCommand():
		if err := m.SetHook(*hookArg == "on"); err != nil {
			return err
		}
		return m.RestartRauc()
	case cmdDryRun.FullCommand():
		if *dryRunNow {
			return m.DryRunInPlace(streams)
		}
		return m.DryRun(streams)
	case cmdApply.FullCommand():
		if *applyNow {
			return applyInPlace(m, streams)
		}
		return m.Apply(streams)
	case cmdKeyring.FullCommand():
		return m.RepairKeyring(streams)
	case cmdPrepare.FullCommand():
		return m.Prepare(streams)
	}
	return fmt.Errorf("unknown command: %s", cmd)
}

func applyInPlace(m mods.Manager, streams mods.Streams) error {
	if !ask("This modifies the running system, and there is no previous version to go back to if a script breaks something. Continue?", true) {
		return errors.New("cancelled")
	}
	if !m.HasKeyring() && ask("The pacman keyring is missing, which is needed to install packages. Repair it now?", false) {
		if err := m.RepairKeyring(streams); err != nil {
			return fmt.Errorf("repairing the keyring: %w", err)
		}
	}
	return m.ApplyInPlace(streams)
}

// ask wants a yes or no from the user. Without a terminal nobody can answer, so
// that returns the fallback.
func ask(question string, fallback bool) bool {
	if info, err := os.Stdin.Stat(); err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return fallback
	}
	fmt.Fprint(os.Stderr, question, " [y/N] ")
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true
	}
	return false
}

func setEnabled(m mods.Manager, names []string, enabled bool) error {
	for _, name := range names {
		if err := m.SetEnabled(name, enabled); err != nil {
			return err
		}
	}
	// only after changing all of them, the order they are given in is irrelevant
	scripts, err := m.Scripts()
	if err != nil {
		return err
	}
	for _, name := range names {
		if warning := mods.Warning(scripts, name); warning != "" {
			fmt.Fprintln(os.Stderr, "Warning:", warning)
		}
	}
	return nil
}

// elevate replaces this process with a root one through sudo if necessary.
func elevate() error {
	if os.Geteuid() == 0 {
		return nil
	}
	sudo, err := exec.LookPath("sudo")
	if err != nil {
		return errors.New("this needs to run as root")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Root permissions are required. If you never set a password, run `passwd` first.")
	return syscall.Exec(sudo, append([]string{"sudo", "--", exe}, os.Args[1:]...), os.Environ())
}

// selfUpdate installs the latest build if there is a different one, and
// replaces this process with it.
func selfUpdate(m mods.Manager) error {
	if repo == "" || os.Getenv(updatedEnv) != "" {
		return nil
	}
	url := os.Getenv("STEAMMUTATOR_URL")
	if url == "" {
		url = update.URL(repo)
	}
	latest, err := update.Latest(url)
	if err != nil || latest == commit {
		return err
	}
	cmd := exec.Command("bash", m.Installer(), "--update", "--root", m.Root)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stderr, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("installer: %w", err)
	}
	// not the current file, the new version can have it somewhere else
	exe := m.Launcher()
	return syscall.Exec(exe, append([]string{exe}, os.Args[1:]...), append(os.Environ(), updatedEnv+"=1"))
}
