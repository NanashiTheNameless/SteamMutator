package internal

import (
	"slices"
	"strings"
	"testing"
)

func TestParsePartialPackages(t *testing.T) {
	got := parsePartialPackages("libxi /usr/share/doc/libXi/\nlibxi /usr/share/a file\nglibc /usr/include/x.h\nman-db /usr/share/man/de/\n")
	if want := []string{"libxi", "glibc"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := parsePartialPackages(""); len(got) != 0 {
		t.Errorf("empty output: got %v", got)
	}
}

func TestParseReadonlyStatus(t *testing.T) {
	for output, want := range map[string][2]bool{
		"enabled\n":  {true, true},
		"disabled\n": {false, true},
		"disabled, but loaded sysexts may result in some parts\n": {false, true},
		"": {false, false},
	} {
		if readonly, ok := parseReadonlyStatus(output); readonly != want[0] || ok != want[1] {
			t.Errorf("%q: got %v, %v", output, readonly, ok)
		}
	}
}

func TestFilterAvailable(t *testing.T) {
	available, skipped := filterAvailable([]string{"same", "newer", "shadowed", "gone"}, `jupiter same 1-1 [installed]
jupiter newer 2-1 [installed: 1-1]
jupiter shadowed 2-1 [installed: 1-1]
core shadowed 1-1 [installed]
core other 1-1
`)
	if got := strings.Join(available, " "); got != "same" {
		t.Errorf("available: %q", got)
	}
	if got := strings.Join(skipped, " "); got != "newer shadowed gone" {
		t.Errorf("skipped: %q", got)
	}
}

func TestWithoutUnneeded(t *testing.T) {
	got := withoutUnneeded("# comment\n[options]\nHoldPkg = pacman\n[core]\n")
	if !strings.HasPrefix(got, "# comment\n[options]\nNoExtract = usr/share/doc/* ") || !strings.HasSuffix(got, "usr/share/man/*\nHoldPkg = pacman\n[core]\n") {
		t.Errorf("got %q", got)
	}
}
