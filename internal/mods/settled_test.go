package mods

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestSettled(t *testing.T) {
	m := Manager{Root: t.TempDir(), Arch: "x86_64"}
	write(t, m, examplesDir+"/00-pacman.sh", "run true\n")
	write(t, m, examplesDir+"/90-ssh.sh", "run ssh\n")
	write(t, m, configDir+"/50-Own.sh", "run own")
	write(t, m, configDir+"/50-a.sh", "run a\n")
	if err := m.SetEnabled("00-pacman.sh", true); err != nil {
		t.Fatal(err)
	}
	if m.Settled() {
		t.Error("settled before anything was applied")
	}
	if err := m.Settle(); err != nil {
		t.Fatal(err)
	}
	if !m.Settled() {
		t.Error("not settled")
	}

	for name, change := range map[string]func(enabled bool) error{
		"script":  func(on bool) error { return m.SetEnabled("90-ssh.sh", on) },
		"setting": func(on bool) error { return m.SetSetting("GRUB_NO_COPY_CONFIG", on) },
	} {
		if err := change(true); err != nil {
			t.Fatal(err)
		}
		if m.Settled() {
			t.Errorf("still settled after changing a %s", name)
		}
		if err := m.Settle(); err != nil {
			t.Fatal(err)
		}
	}
	write(t, m, configDir+"/50-Own.sh", "run something-else")
	if m.Settled() {
		t.Error("still settled after editing a script")
	}
}

// The hook writes the fingerprint that the interface compares.
func TestFingerprintMatchesHook(t *testing.T) {
	source, err := os.ReadFile("../../scripts/post-install.sh.in")
	if err != nil {
		t.Fatal(err)
	}
	_, function, ok := strings.Cut(string(source), "\nfingerprint() {\n")
	if !ok {
		t.Fatal("function not found")
	}
	function, _, _ = strings.Cut(function, "\n}\n")

	m := Manager{Root: t.TempDir(), Arch: "x86_64"}
	write(t, m, configDir+"/50-Own.sh", "no newline at the end")
	write(t, m, configDir+"/50-a.sh", "run a\n")
	write(t, m, configDir+"/60-off.sh.disabled", "run off\n")
	for _, settings := range []string{"", "GRUB_NO_COPY_CONFIG=1\n"} {
		if settings != "" {
			write(t, m, settingsFile, settings)
		}
		script := strings.NewReplacer("@sysconfsubdir@", m.path(configDir),
			"@sysconfdir@", m.path("/etc"), "@PACKAGE@", packageName).Replace("set -eu\n" + function)
		out, err := exec.Command("bash", "-c", script).Output()
		if err != nil {
			t.Fatal(err)
		}
		want, err := m.fingerprint()
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(string(out)); got != want {
			t.Errorf("hook says %s, interface says %s", got, want)
		}
	}
}
