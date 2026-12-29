package mods

import (
	"regexp"
	"strings"
)

// Metadata is what a script says about itself in its leading comment:
//
//	# Description: What it does. Long text continues
//	#   on indented lines.
//	# Requires: 00-pacman.sh
//	# Notes:
//	#   - Lists work as well.
type Metadata struct {
	Description string
	Category    string
	Homepage    string
	// Architectures lists where it works, named like the output of `uname -m`.
	// The hook reads them as well, both have to agree.
	Architectures []string
	// Requires and Conflicts list other scripts. They are nil if the script
	// does not have the field, and empty if it says "none".
	Requires, Conflicts []string
	// Settings lists variables that the script reads.
	Settings string
	// Network tells whether it downloads something.
	Network    string
	Tested     string
	Notes      string
	Author     string
	ModifiedBy string
	Credits    string
}

var fieldPattern = regexp.MustCompile(`^# ?([A-Za-z]+(?: [a-z]+)?):(?: +(.*))?$`)

func parseMetadata(source string) Metadata {
	var m Metadata
	fields := map[string]*string{
		"description":   &m.Description,
		"category":      &m.Category,
		"homepage":      &m.Homepage,
		"settings":      &m.Settings,
		"network":       &m.Network,
		"tested":        &m.Tested,
		"notes":         &m.Notes,
		"author":        &m.Author,
		"modified by":   &m.ModifiedBy,
		"credits":       &m.Credits,
		"architectures": new(string),
		"requires":      new(string),
		"conflicts":     new(string),
	}

	seen := map[string]bool{}
	var current *string
	var firstParagraph []string
	paragraphDone := false
	for _, line := range header(source) {
		if match := fieldPattern.FindStringSubmatch(line); match != nil {
			if field, ok := fields[strings.ToLower(match[1])]; ok {
				name := strings.ToLower(match[1])
				paragraphDone = paragraphDone || len(firstParagraph) > 0
				current, seen[name] = field, true
				appendText(field, match[2])
				continue
			}
		}
		text := strings.TrimPrefix(line, "#")
		switch {
		case strings.TrimSpace(text) == "":
			current = nil
			paragraphDone = paragraphDone || len(firstParagraph) > 0
		case current != nil && strings.HasPrefix(text, "  "):
			appendText(current, strings.TrimSpace(text))
		default:
			current = nil
			if !paragraphDone {
				firstParagraph = append(firstParagraph, strings.TrimSpace(text))
			}
		}
	}

	if !seen["description"] {
		// scripts without any fields start with a description
		m.Description = strings.Join(firstParagraph, " ")
	}
	m.Architectures = splitNames(*fields["architectures"])
	if len(m.Architectures) == 0 {
		// scripts without this were written for the Steam Deck
		m.Architectures = []string{"x86_64"}
	}
	if seen["requires"] {
		m.Requires = scriptNames(*fields["requires"])
	}
	if seen["conflicts"] {
		m.Conflicts = scriptNames(*fields["conflicts"])
	}
	return m
}

// header returns the first block of comments.
func header(source string) []string {
	var lines []string
	for i, line := range strings.Split(source, "\n") {
		line = strings.TrimRight(line, " \t\r")
		switch {
		case i == 0 && strings.HasPrefix(line, "#!"):
		case strings.HasPrefix(line, "#"):
			lines = append(lines, line)
		case line != "" || len(lines) > 0:
			return lines
		}
	}
	return lines
}

// appendText continues a field, list items stay on their own lines.
func appendText(field *string, text string) {
	switch {
	case text == "":
	case *field == "":
		*field = text
	case strings.HasPrefix(text, "- "):
		*field += "\n" + text
	default:
		*field += " " + text
	}
}

func scriptNames(text string) []string {
	names := []string{}
	for _, name := range splitNames(text) {
		if name != "none" {
			names = append(names, name)
		}
	}
	return names
}

func splitNames(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == ',' })
}

func usesPacman(source string) bool {
	for _, line := range strings.Split(source, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") && strings.Contains(line, "pacman -S") {
			return true
		}
	}
	return false
}
