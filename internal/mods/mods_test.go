package mods

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const stockConfig = "[system]\ncompatible=steamos\n\n[handlers]\nbootloader-custom-backend=/usr/lib/rauc/bootloader-custom-backend.sh\npost-install=/usr/lib/rauc/post-install.sh\n\n[slot.rootfs.0]\ndevice=/dev/x\n"

func write(t *testing.T, m Manager, path, content string) {
	t.Helper()
	if err := writeFile(m.path(path), []byte(content)); err != nil {
		t.Fatal(err)
	}
}

func newManager(t *testing.T) Manager {
	t.Helper()
	m := Manager{Root: t.TempDir(), Arch: "x86_64"}
	write(t, m, examplesDir+"/00-pacman.sh", "#!/bin/bash\n\n#\n# Prepares pacman\n# properly.\n#\n# More.\n#\nrun true\n")
	write(t, m, examplesDir+"/50-golang.sh", "#!/bin/bash\nrun --write pacman -S go\n")
	write(t, m, hookScript, "#!/bin/bash\n")
	write(t, m, raucConfig, stockConfig)
	write(t, m, "/etc/os-release", "ID=steamos\n")
	write(t, m, "/etc/pacman.d/gnupg/pubring.gpg", "x")
	return m
}

func find(t *testing.T, m Manager, name string) Script {
	t.Helper()
	scripts, err := m.Scripts()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range scripts {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("script %s not listed", name)
	return Script{}
}

func TestExampleToggle(t *testing.T) {
	m := newManager(t)
	s := find(t, m, "00-pacman.sh")
	if s.Enabled || s.Custom || s.Description != "Prepares pacman properly." {
		t.Fatalf("unexpected initial state: %+v", s)
	}
	for range 2 { // must be idempotent
		if err := m.SetEnabled(s.Name, true); err != nil {
			t.Fatal(err)
		}
	}
	if s = find(t, m, s.Name); !s.Enabled || s.Custom || s.Broken {
		t.Fatalf("not enabled: %+v", s)
	}
	target, err := os.Readlink(m.path(configDir + "/00-pacman.sh"))
	if err != nil || target != examplesDir+"/00-pacman.sh" {
		t.Fatalf("link target %q, %v", target, err)
	}
	if err := m.SetEnabled(s.Name, false); err != nil {
		t.Fatal(err)
	}
	if find(t, m, s.Name).Enabled {
		t.Fatal("still enabled")
	}
	if err := m.SetEnabled("../evil.sh", true); err == nil {
		t.Fatal("unknown script accepted")
	}
}

func TestCustomScriptIsKeptWhenDisabled(t *testing.T) {
	m := newManager(t)
	// same name as an example, but the user's own copy
	write(t, m, configDir+"/50-golang.sh", "# Mine\n")
	for _, enabled := range []bool{false, true} {
		if err := m.SetEnabled("50-golang.sh", enabled); err != nil {
			t.Fatal(err)
		}
		s := find(t, m, "50-golang.sh")
		if s.Enabled != enabled || !s.Custom || s.Description != "Mine" {
			t.Fatalf("enabled=%v: %+v", enabled, s)
		}
	}
}

func TestArchitectures(t *testing.T) {
	m := newManager(t)
	if err := m.SetEnabled("50-golang.sh", true); err != nil {
		t.Fatal(err)
	}
	write(t, m, examplesDir+"/60-both.sh", "# Architectures: x86_64 aarch64\n")
	m.Arch = "aarch64"
	if !find(t, m, "00-pacman.sh").Unsupported || find(t, m, "60-both.sh").Unsupported {
		t.Error("wrong scripts are supported")
	}
	if err := m.SetEnabled("00-pacman.sh", true); err == nil {
		t.Error("enabled an unsupported script")
	}
	if err := m.SetEnabled("60-both.sh", true); err != nil {
		t.Error(err)
	}
	reported := false
	for _, c := range m.Checks() {
		reported = reported || !c.OK && c.Message == "50-golang.sh does not support aarch64 and gets skipped"
	}
	if !reported {
		t.Error("enabled unsupported script not reported")
	}
	if err := m.SetEnabled("50-golang.sh", false); err != nil {
		t.Errorf("unsupported scripts can not be disabled: %v", err)
	}
}

func TestHookRoundTrip(t *testing.T) {
	m := newManager(t)
	for range 2 {
		if err := m.SetHook(true); err != nil {
			t.Fatal(err)
		}
	}
	if on, err := m.HookEnabled(); err != nil || !on {
		t.Fatalf("enabled=%v, %v", on, err)
	}
	data, _ := os.ReadFile(m.path(raucConfig))
	if n := strings.Count(string(data), "post-install="); n != 2 {
		t.Fatalf("%d hook lines:\n%s", n, data)
	}
	if err := m.SetHook(false); err != nil {
		t.Fatal(err)
	}
	if data, _ = os.ReadFile(m.path(raucConfig)); string(data) != stockConfig {
		t.Fatalf("not restored:\n%s", data)
	}
}

func TestRewriteHook(t *testing.T) {
	// leftovers of older versions that ran more than once
	messy := "[handlers]\n##post-install=/orig.sh\n#post-install=" + hookScript + "\npost-install=" + hookScript + "\n"
	out, err := rewriteHook(messy, false)
	if err != nil || out != "[handlers]\npost-install=/orig.sh\n" {
		t.Errorf("got %q, %v", out, err)
	}
	// replaces the official version
	official := "[handlers]\n#post-install=/orig.sh\npost-install=/usr/local/lib/steamos-permanent-mods/post-install.sh\n"
	out, err = rewriteHook(official, true)
	if err != nil || out != "[handlers]\n#post-install=/orig.sh\npost-install="+hookScript+"\n" {
		t.Errorf("got %q, %v", out, err)
	}
	if _, err := rewriteHook("[system]\n", true); err == nil {
		t.Error("missing section accepted")
	}
}

func TestHookNeedsScript(t *testing.T) {
	m := newManager(t)
	if err := os.Remove(m.HookScript()); err != nil {
		t.Fatal(err)
	}
	if err := m.SetHook(true); err == nil {
		t.Fatal("enabled a hook that does not exist")
	}
}

func TestSettings(t *testing.T) {
	m := newManager(t)
	write(t, m, settingsFile, "# keep me\nFOO=bar\nGRUB_NO_COPY_CONFIG=\"1\" # note\n")
	settings, err := m.Settings()
	if err != nil || !settings[0].Enabled || settings[1].Enabled {
		t.Fatalf("%+v, %v", settings, err)
	}
	if err := m.SetSetting("GRUB_NO_COPY_CONFIG", false); err != nil {
		t.Fatal(err)
	}
	if err := m.SetSetting("GRUB_REMOVE_FBCON_ROTATE", true); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(m.path(settingsFile))
	if want := "# keep me\nFOO=bar\nGRUB_NO_COPY_CONFIG=0\nGRUB_REMOVE_FBCON_ROTATE=1\n"; string(data) != want {
		t.Fatalf("got %q", data)
	}
}

func TestChecks(t *testing.T) {
	m := newManager(t)
	failures := func() string {
		var out []string
		for _, c := range m.Checks() {
			if !c.OK {
				out = append(out, c.Message)
			}
		}
		return strings.Join(out, "\n")
	}
	if err := m.SetHook(true); err != nil {
		t.Fatal(err)
	}
	if err := m.SetEnabled("50-golang.sh", true); err != nil {
		t.Fatal(err)
	}
	if got := failures(); !strings.Contains(got, "50-golang.sh needs 00-pacman.sh") {
		t.Errorf("missing dependency not reported: %q", got)
	}
	if err := m.SetEnabled("00-pacman.sh", true); err != nil {
		t.Fatal(err)
	}
	if got := failures(); got != "" {
		t.Errorf("unexpected failures: %s", got)
	}
	write(t, m, configDir+"/55-needy.sh", "# Requires: 00-pacman.sh 20-other.sh\n")
	if got := failures(); got != "55-needy.sh needs 20-other.sh, which is not enabled" {
		t.Errorf("wrong requirements reported: %q", got)
	}
	write(t, m, configDir+"/55-needy.sh", "# Conflicts: 56-rival.sh\n")
	write(t, m, configDir+"/56-rival.sh", "true\n")
	if got := failures(); got != "55-needy.sh conflicts with 56-rival.sh, only enable one of them" {
		t.Errorf("wrong conflicts reported: %q", got)
	}
	scripts, err := m.Scripts()
	if err != nil {
		t.Fatal(err)
	}
	if got := Warning(scripts, "56-rival.sh"); got != "56-rival.sh conflicts with 55-needy.sh, only enable one of them" {
		t.Errorf("the other side has to know about conflicts too: %q", got)
	}
	write(t, m, configDir+"/60-bad.sh", "if true; then\n")
	if err := os.Symlink("/nowhere.sh", filepath.Join(m.path(configDir), "70-gone.sh")); err != nil {
		t.Fatal(err)
	}
	got := failures()
	for _, want := range []string{"60-bad.sh will make", "70-gone.sh is a broken link"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q not in %q", want, got)
		}
	}
}
