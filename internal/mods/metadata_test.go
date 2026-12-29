package mods

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestParseMetadata(t *testing.T) {
	got := parseMetadata(`#!/bin/bash

#
# Description: First line
#   and second one: with a colon.
# Architectures: x86_64,
#   aarch64
# Requires: 00-pacman.sh, 10-other.sh
# Conflicts: none
# Notes:
#   - One
#     item.
#   - Two
# Modified by: Someone <https://example.com>
#

# Author: not part of the header
`)
	want := Metadata{
		Description:   "First line and second one: with a colon.",
		Architectures: []string{"x86_64", "aarch64"},
		Requires:      []string{"00-pacman.sh", "10-other.sh"},
		Conflicts:     []string{},
		Notes:         "- One item.\n- Two",
		ModifiedBy:    "Someone <https://example.com>",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %#v\nwant %#v", got, want)
	}

	got = parseMetadata("#!/bin/sh\n# Just a\n# comment.\n#\n# More.\n# Author: Me\ntrue\n")
	if got.Description != "Just a comment." || got.Author != "Me" || got.Requires != nil || !reflect.DeepEqual(got.Architectures, []string{"x86_64"}) {
		t.Errorf("script without fields: %#v", got)
	}
}

func TestShippedMetadata(t *testing.T) {
	paths, _ := filepath.Glob("../../config/examples/*.sh")
	if len(paths) == 0 {
		t.Fatal("no scripts found")
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		m := parseMetadata(string(data))
		if m.Description == "" || m.Category == "" || m.Network == "" || m.Author == "" || m.Requires == nil || m.Conflicts == nil {
			t.Errorf("%s: missing fields in %#v", path, m)
		}
		if !strings.Contains(string(data), "\n# Architectures: ") {
			t.Errorf("%s: does not say which architectures it supports", path)
		}
		if usesPacman(string(data)) && filepath.Base(path) != pacmanScript && !strings.Contains(strings.Join(m.Requires, " "), pacmanScript) {
			t.Errorf("%s: installs packages without requiring %s", path, pacmanScript)
		}
		for _, name := range append(m.Requires, m.Conflicts...) {
			if _, err := os.Stat(filepath.Join(filepath.Dir(path), name)); err != nil {
				t.Errorf("%s refers to an unknown script: %v", path, err)
			}
		}
	}
}
