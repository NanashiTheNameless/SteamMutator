package tui

import (
	"fmt"
	"image/color"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/NanashiTheNameless/SteamMutator/internal/mods"
)

const (
	// From this width on details are shown next to the list instead of below.
	wideLayout = 84
	// From these sizes on there is room for decoration.
	logoHeight    = 28
	bigTabsHeight = 20
	detailsHeight = 16

	cardHeight  = 4
	switchWidth = 3
)

// contactPattern matches addresses after names, which only are in the source.
var contactPattern = regexp.MustCompile(` *<[^>]*>`)

var logo = []string{
	"╔═╗╔╦╗╔═╗╔═╗╔╦╗  ╔╦╗╦ ╦╔╦╗╔═╗╔╦╗╔═╗╦═╗",
	"╚═╗ ║ ║╣ ╠═╣║║║  ║║║║ ║ ║ ╠═╣ ║ ║ ║╠╦╝",
	"╚═╝ ╩ ╚═╝╩ ╩╩ ╩  ╩ ╩╚═╝ ╩ ╩ ╩ ╩ ╚═╝╩╚═",
}

var (
	// These have enough contrast on light and dark backgrounds, everything else
	// follows the theme of the terminal.
	accent  = lipgloss.Color("#1A7FD4")
	accent2 = lipgloss.Color("#9B5DE5")
	good    = lipgloss.Color("#2E9E5B")
	bad     = lipgloss.Color("#D1495B")
	muted   = lipgloss.BrightBlack

	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.BrightWhite).Background(accent)
	headingStyle  = lipgloss.NewStyle().Bold(true).Foreground(accent)
	mutedStyle    = lipgloss.NewStyle().Foreground(muted)
	okStyle       = lipgloss.NewStyle().Foreground(good)
	warnStyle     = lipgloss.NewStyle().Foreground(lipgloss.Yellow)
	errStyle      = lipgloss.NewStyle().Foreground(bad)
	panelStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	pillStyle     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.BrightWhite).Padding(0, 1)
)

// zone is an area that reacts to the mouse by acting like a key, or by
// selecting a tab or row.
type zone struct {
	x, y, width, height int
	key                 string
	tab, row            int // -1 if unused
	activate            bool
}

func (z zone) contains(x, y int) bool {
	return x >= z.x && x < z.x+z.width && y >= z.y && y < z.y+z.height
}

// canvas collects lines from top to bottom together with their mouse zones.
type canvas struct {
	lines   []string
	zones   []zone
	details zone // where the details are, if visible
}

func (c *canvas) add(block string, zones []zone) {
	for _, z := range zones {
		z.y += len(c.lines)
		c.zones = append(c.zones, z)
	}
	c.lines = append(c.lines, strings.Split(block, "\n")...)
}

func (m model) render() string {
	return strings.Join(m.layout().lines, "\n")
}

func (m model) layout() canvas {
	var c canvas
	c.add(m.header(), nil)
	if m.viewing == "" {
		c.add(m.tabs())
	}
	bodyHeight := max(3, m.height-len(c.lines)-2) // message and footer
	switch {
	case m.viewing != "":
		c.add(m.viewer(bodyHeight), nil)
	case m.question != nil:
		c.add(m.questionDialog(bodyHeight))
	case m.pending != nil:
		c.add(m.dialog(bodyHeight))
	case m.tab == tabActions && len(m.actions())*cardHeight <= bodyHeight:
		c.add(m.cards(bodyHeight))
	case m.width >= wideLayout:
		width := m.width * 55 / 100
		list, zones := m.list(width, bodyHeight)
		c.details = zone{x: width, y: len(c.lines), width: m.width - width, height: bodyHeight}
		c.add(lipgloss.JoinHorizontal(lipgloss.Top, list, m.detailsPanel(m.width-width, bodyHeight)), zones)
	case m.height >= detailsHeight && bodyHeight >= 11:
		list, zones := m.list(m.width, bodyHeight-7)
		c.add(list, zones)
		c.details = zone{y: len(c.lines), width: m.width, height: 7}
		c.add(m.detailsPanel(m.width, 7), nil)
	default:
		c.add(m.list(m.width, bodyHeight))
	}
	c.add(m.notice(), nil)
	footer, zones := m.footer()

	// cut off whatever is outside of the window, but never the footer
	if limit := max(0, m.height-1); len(c.lines) > limit {
		c.lines = c.lines[:limit]
	}
	c.add(footer, zones)
	for i, line := range c.lines {
		c.lines[i] = ansi.Truncate(line, m.width, "…")
	}
	return c
}

func (m model) header() string {
	hook := pillStyle.Background(bad).Render("○ update hook off")
	if m.hook {
		hook = pillStyle.Background(good).Render("● update hook on")
	}
	fork := mutedStyle.Hyperlink(mods.Website).Render(mods.Brand)
	version := mutedStyle.Render(m.version)

	if m.height < logoHeight || m.width < lipgloss.Width(logo[0])+24 {
		left := pillStyle.Background(accent).Render("◆ Steam Mutator") + " " + fork
		return spread(left, hook, m.width)
	}
	var lines []string
	for i, line := range logo {
		lines = append(lines, spread(" "+gradient(line, accent, accent2), []string{hook, fork, version}[i], m.width-1))
	}
	return strings.Join(lines, "\n")
}

func (m model) tabs() (string, []zone) {
	big := m.height >= bigTabsHeight
	var top, middle, bottom strings.Builder
	zones := make([]zone, len(tabNames))
	x := 0
	for i, name := range tabNames {
		label := " " + []string{"≡", "◈", "►", "✚"}[i] + " " + name + m.badge(i) + " "
		if m.width < 60 {
			label = " " + name + " "
		}
		width := lipgloss.Width(label)
		zones[i] = zone{x: x, width: width, height: 1, tab: i, row: -1}
		if !big {
			if i == m.tab {
				label = selectedStyle.Render(ansi.Strip(label))
			} else {
				label = mutedStyle.Render(label)
			}
			middle.WriteString(label)
			x += width
			continue
		}
		line := lipgloss.NewStyle().Foreground(muted)
		under := "┴" + strings.Repeat("─", width) + "┴"
		if i == m.tab {
			line = lipgloss.NewStyle().Foreground(accent)
			label = headingStyle.Render(ansi.Strip(label))
			under = "┘" + strings.Repeat(" ", width) + "└"
		}
		top.WriteString(line.Render("╭" + strings.Repeat("─", width) + "╮"))
		middle.WriteString(line.Render("│") + label + line.Render("│"))
		bottom.WriteString(lipgloss.NewStyle().Foreground(accent).Render(under))
		x += width + 2
		zones[i].width, zones[i].height = width+2, 3
	}
	block := middle.String()
	if big {
		rest := lipgloss.NewStyle().Foreground(accent).Render(strings.Repeat("─", max(0, m.width-x)))
		block = top.String() + "\n" + block + "\n" + bottom.String() + rest
	}
	return block, zones
}

func (m model) badge(tab int) string {
	switch enabled, healthy := m.counts(); {
	case tab == tabScripts && enabled > 0:
		return okStyle.Render(fmt.Sprintf(" %d", enabled))
	case tab == tabStatus && healthy < len(m.checks):
		return warnStyle.Render(fmt.Sprintf(" ! %d", len(m.checks)-healthy))
	case tab == tabStatus:
		return okStyle.Render(" ✓")
	}
	return ""
}

func (m model) counts() (enabled, healthy int) {
	for _, s := range m.scripts {
		if s.Enabled {
			enabled++
		}
	}
	for _, c := range m.checks {
		if c.OK {
			healthy++
		}
	}
	return enabled, healthy
}

// list renders the rows of the current tab, scrolled to show the cursor.
func (m model) list(width, height int) (string, []zone) {
	inner, visible := width-4, max(1, height-2)
	var lines []string
	if visible >= 10 {
		if meter := m.meter(inner); meter != "" {
			lines = append(lines, meter, "")
			visible -= 2
		}
	}
	rows := m.listRows()
	if len(rows) == 0 {
		text := "Nothing here. Is the toolkit installed?"
		if m.tab == tabScripts && m.hidden > 0 {
			text = "No script supports " + m.mods.Architecture() + " yet."
		}
		lines = append(lines, mutedStyle.Render(ansi.Truncate(text, inner, "…")))
	}
	var zones []zone
	first := max(0, m.cursor-visible+1)
	bar := scrollbar(visible, len(rows), first)
	for i := first; i < min(len(rows), first+visible); i++ {
		rowWidth := inner
		if bar != nil {
			rowWidth -= 2
		}
		row := ansi.Truncate(" "+rows[i], rowWidth, "…")
		if i == m.cursor {
			// colors inside of the row would interrupt the background
			row = selectedStyle.Width(rowWidth).Render(ansi.Strip(row))
		}
		y := len(lines) + 1
		zones = append(zones,
			// first match counts, so the switch goes before the rest of the row
			zone{x: 2, y: y, width: switchWidth + 2, height: 1, tab: -1, row: i, activate: m.tab != tabStatus},
			zone{x: 1, y: y, width: width - 2, height: 1, tab: -1, row: i, activate: i == m.cursor})
		if bar != nil {
			row += strings.Repeat(" ", max(0, inner-1-lipgloss.Width(row))) + bar[i-first]
		}
		lines = append(lines, row)
	}
	return panel(strings.Join(lines, "\n"), width, height, accent), zones
}

func (m model) listRows() (rows []string) {
	switch m.tab {
	case tabScripts:
		for _, s := range m.scripts {
			row := toggle(s.Enabled) + "  " + s.Name
			switch {
			case s.Broken:
				row += errStyle.Render(" ✗ broken link")
			case s.Unsupported:
				row += errStyle.Render(" ! does not support " + m.mods.Architecture())
			case s.Enabled && len(s.Clashing) > 0:
				row += errStyle.Render(" ! conflicts with " + strings.Join(s.Clashing, ", "))
			case s.Enabled && len(s.Missing) > 0:
				row += warnStyle.Render(" ! needs " + strings.Join(s.Missing, ", "))
			case s.Custom:
				row += mutedStyle.Render(" custom")
			}
			rows = append(rows, row)
		}
	case tabSettings:
		for _, s := range m.settings {
			rows = append(rows, toggle(s.Enabled)+"  "+s.Title)
		}
	case tabActions:
		for _, a := range m.actions() {
			rows = append(rows, headingStyle.Render(a.icon)+"  "+a.title)
		}
	case tabStatus:
		for _, c := range m.checks {
			rows = append(rows, mark(c.OK)+"  "+c.Message)
		}
	}
	return rows
}

// meter summarizes the current tab as a bar.
func (m model) meter(width int) string {
	enabled, healthy := m.counts()
	switch m.tab {
	case tabScripts:
		return bar("Enabled", enabled, len(m.scripts), width, accent, accent2)
	case tabStatus:
		return bar("Health", healthy, len(m.checks), width, bad, lipgloss.Color("#E0A030"), good)
	}
	return ""
}

// detailLines wraps the details, with space for a scrollbar.
func (m model) detailLines(width int) []string {
	return strings.Split(ansi.Wrap(m.details(), max(1, width-6), ""), "\n")
}

func (m model) detailsPanel(width, height int) string {
	lines, visible := m.detailLines(width), height-2
	bar := scrollbar(visible, len(lines), m.scroll)
	if bar == nil {
		return panel(strings.Join(lines, "\n"), width, height, muted)
	}
	first := max(0, min(m.scroll, len(lines)-visible))
	lines = lines[first : first+visible]
	for i := range lines {
		lines[i] += strings.Repeat(" ", max(0, width-5-lipgloss.Width(lines[i]))) + bar[i]
	}
	return panel(strings.Join(lines, "\n"), width, height, muted)
}

// details describes the selected row.
func (m model) details() string {
	if m.cursor >= m.rows() {
		return ""
	}
	var title, state, text string
	switch m.tab {
	case tabScripts:
		s := m.scripts[m.cursor]
		title, state, text = s.Name, stateLabel(s.Enabled), s.Description+m.requirements(s)+metadata(s)
		if s.Custom {
			state += mutedStyle.Render(" custom")
		}
	case tabSettings:
		s := m.settings[m.cursor]
		title, state, text = s.Title, stateLabel(s.Enabled), s.Description+"\n\n"+mutedStyle.Render(s.Key)
	case tabActions:
		a := m.actions()[m.cursor]
		title, text = a.title, a.description
	case tabStatus:
		c := m.checks[m.cursor]
		title, state, text = "Good", pillStyle.Background(good).Render("✓"), c.Message
		if !c.OK {
			title, state = "Needs attention", pillStyle.Background(bad).Render("!")
		}
	}
	title = headingStyle.Render(title)
	if state != "" {
		title += "  " + state
	}
	if m.width >= wideLayout {
		title += "\n"
	}
	return title + "\n" + text
}

func (m model) requirements(s mods.Script) string {
	if len(s.Requires) == 0 {
		return ""
	}
	missing := map[string]bool{}
	for _, name := range s.Missing {
		missing[name] = true
	}
	var items []string
	for _, name := range s.Requires {
		items = append(items, mark(!missing[name])+" "+name)
	}
	return "\n\n" + headingStyle.Render("Needs") + "  " + strings.Join(items, "  ")
}

// metadata shows everything else a script says about itself.
func metadata(s mods.Script) string {
	text := ""
	if len(s.Conflicts) > 0 {
		text += "\n\n" + headingStyle.Render("Conflicts") + "  " + strings.Join(s.Conflicts, "  ")
	}
	if s.Notes != "" {
		text += "\n\n" + headingStyle.Render("Notes") + "\n" + strings.ReplaceAll("\n"+s.Notes, "\n- ", "\n• ")[1:]
	}
	network := s.Network
	switch network {
	case "yes":
		network = "needed during updates"
	case "no":
		network = "not needed"
	}
	none := func(names []string) string {
		if names != nil && len(names) == 0 {
			return "none"
		}
		return ""
	}
	var fields []string
	for _, field := range [][2]string{
		{"Needs", none(s.Requires)}, {"Conflicts", none(s.Conflicts)},
		{"Category", s.Category}, {"Homepage", s.Homepage}, {"Settings", s.Settings},
		{"Architectures", strings.Join(s.Architectures, ", ")},
		{"Network", network}, {"Tested on", s.Tested}, {"Author", contactPattern.ReplaceAllString(s.Author, "")},
		{"Modified by", contactPattern.ReplaceAllString(s.ModifiedBy, "")}, {"Credits", s.Credits},
	} {
		if field[1] != "" {
			fields = append(fields, mutedStyle.Render(field[0]+": ")+field[1])
		}
	}
	if len(fields) > 0 {
		text += "\n\n" + strings.Join(fields, "\n")
	}
	return text
}

// cards shows actions as big buttons.
func (m model) cards(height int) (string, []zone) {
	var lines []string
	var zones []zone
	for i, a := range m.actions() {
		border, button := color.Color(muted), mutedStyle.Render("  run  ")
		if i == m.cursor {
			border, button = accent, pillStyle.Background(accent).Render("► run")
		}
		title := headingStyle.Render(a.icon+"  "+a.title) + " "
		description := ansi.Truncate(a.description, max(0, m.width-7), "…")
		card := panel(spread(title, button, m.width-4)+"\n   "+description, m.width, cardHeight, border)
		zones = append(zones, zone{x: 0, y: len(lines), width: m.width, height: cardHeight, tab: -1, row: i, activate: true})
		lines = append(lines, strings.Split(card, "\n")...)
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n"), zones
}

func (m model) dialog(height int) (string, []zone) {
	width := max(5, min(60, m.width))
	yes, no := "  Continue  ", "  Cancel  "
	idle := lipgloss.NewStyle().Foreground(muted).Reverse(true)
	yesStyle, noStyle := idle, selectedStyle
	if m.confirmed {
		yesStyle, noStyle = selectedStyle, idle
	}
	lines := strings.Split(ansi.Wrap(m.pending.confirm, max(1, width-6), ""), "\n")
	if room := max(1, height-6); len(lines) > room {
		lines = lines[:room]
	}
	text := " " + headingStyle.Render(m.pending.icon+"  "+m.pending.title) + "\n\n " +
		strings.Join(lines, "\n ") + "\n\n " + yesStyle.Render(yes) + "  " + noStyle.Render(no)
	box := panelStyle.BorderForeground(lipgloss.Yellow).Width(width).Render(text)

	placed, x, y := m.center(box, width, height)
	buttons := y + lipgloss.Height(box) - 2
	return placed, []zone{
		{x: x + 3, y: buttons, width: len(yes), height: 1, key: "y", tab: -1, row: -1},
		{x: x + 5 + len(yes), y: buttons, width: len(no), height: 1, key: "n", tab: -1, row: -1},
	}
}

// center places a box in the middle of the body and returns its position.
func (m model) center(box string, width, height int) (placed string, x, y int) {
	boxHeight := lipgloss.Height(box)
	x, y = max(0, m.width-width)/2, max(0, height-boxHeight)/2
	placed = strings.Repeat("\n", y) + lipgloss.NewStyle().MarginLeft(x).Render(box) +
		strings.Repeat("\n", max(0, height-boxHeight-y))
	return placed, x, y
}

// questionDialog lists choices below each other and describes the selected one.
func (m model) questionDialog(height int) (string, []zone) {
	q := m.question
	width := max(5, min(68, m.width))
	inner := max(1, width-4)
	wrap := func(text string) []string {
		return strings.Split(ansi.Wrap(text, inner, ""), "\n")
	}

	// the box must not change its size with the selection
	description, descriptionHeight := wrap(q.choices[q.cursor].description), 0
	for _, c := range q.choices {
		descriptionHeight = max(descriptionHeight, len(wrap(c.description)))
	}
	for len(description) < descriptionHeight {
		description = append(description, "")
	}

	// leave out what does not fit, choices matter most
	room := height - 2 - len(q.choices)
	var lines []string
	if room >= 2 {
		lines = append(lines, headingStyle.Render(ansi.Truncate(q.title, inner, "…")), "")
		room -= 2
	}
	showDescription := room >= descriptionHeight+1
	if showDescription {
		room -= descriptionHeight + 1
	}
	if text := wrap(q.text); len(lines) > 0 && room >= len(text)+1 {
		lines = append(append(lines[:1], text...), "")
	}
	first := len(lines)
	for i, c := range q.choices {
		label := ansi.Truncate(fmt.Sprintf(" %d  %s", i+1, c.label), inner, "…")
		if i == q.cursor {
			label = selectedStyle.Width(inner).Render(label)
		}
		lines = append(lines, label)
	}
	if showDescription {
		lines = append(append(lines, ""), description...)
	}

	box := panelStyle.BorderForeground(accent).Width(width).Render(strings.Join(lines, "\n"))
	placed, x, y := m.center(box, width, height)
	var zones []zone
	for i := range q.choices {
		zones = append(zones, zone{x: x + 1, y: y + 1 + first + i, width: width - 2, height: 1, key: fmt.Sprint(i + 1), tab: -1, row: -1})
	}
	return placed, zones
}

func (m model) viewer(height int) string {
	lines := strings.Split(m.viewport.View(), "\n")
	bar := scrollbar(len(lines), m.viewport.TotalLineCount(), m.viewport.YOffset())
	for i := range lines {
		if bar != nil {
			// the viewport fills lines with spaces, which are no text to cut off
			lines[i] = ansi.Truncate(strings.TrimRight(lines[i], " "), max(0, m.width-6), "…")
			lines[i] += strings.Repeat(" ", max(0, m.width-5-lipgloss.Width(lines[i]))) + bar[i]
		}
	}
	return panel(strings.Join(lines, "\n"), m.width, height, accent)
}

func (m model) notice() string {
	message := strings.ReplaceAll(m.message, "\n", "; ")
	switch {
	case m.viewing != "":
		return " " + headingStyle.Render(m.viewing)
	case message == "":
		return " " + mutedStyle.Hyperlink(mods.Website).Render(mods.Website)
	case m.failed:
		return " " + pillStyle.Background(bad).Render("✗") + " " + errStyle.Render(message)
	case m.warning:
		return " " + warnStyle.Render("! "+message)
	default:
		return " " + pillStyle.Background(good).Render("✓") + " " + okStyle.Render(message)
	}
}

func (m model) footer() (string, []zone) {
	type hint struct{ label, text, key string }
	hints := []hint{{"←→", "tab", "right"}, {"↑↓", "move", "down"}}
	switch {
	case m.question != nil:
		hints = []hint{{"↑↓", "choose", "down"}, {"enter", "confirm", "enter"}, {"esc", "go back", "esc"}}
	case m.pending != nil:
		hints = []hint{{"←→", "choose", "right"}, {"enter", "confirm", "enter"}, {"esc", "cancel", "esc"}}
	case m.viewing != "":
		hints = []hint{{"↑↓", "scroll", "down"}, {"esc", "back", "esc"}}
	case m.tab == tabScripts:
		hints = append(hints, hint{"enter", "toggle", "enter"}, hint{"v", "view source", "v"}, hint{"pgdn", "details", "pgdown"}, hint{"q", "quit", "q"})
	case m.tab == tabSettings:
		hints = append(hints, hint{"enter", "toggle", "enter"}, hint{"q", "quit", "q"})
	case m.tab == tabActions:
		hints = append(hints, hint{"enter", "run", "enter"}, hint{"q", "quit", "q"})
	default:
		hints = append(hints, hint{"r", "refresh", "r"}, hint{"q", "quit", "q"})
	}
	var b strings.Builder
	var zones []zone
	x := 1
	b.WriteString(" ")
	for _, h := range hints {
		item := lipgloss.NewStyle().Reverse(true).Render(" "+h.label+" ") + mutedStyle.Render(" "+h.text)
		zones = append(zones, zone{x: x, width: lipgloss.Width(item), height: 1, key: h.key, tab: -1, row: -1})
		x += lipgloss.Width(item) + 2
		b.WriteString(item + "  ")
	}
	return strings.TrimRight(b.String(), " "), zones
}

// panel draws a border around content and cuts off what does not fit.
func panel(content string, width, height int, border color.Color) string {
	width, height = max(5, width), max(3, height)
	lines := strings.Split(ansi.Wrap(content, width-4, ""), "\n")
	if len(lines) > height-2 {
		lines = lines[:height-2]
	}
	return panelStyle.BorderForeground(border).Width(width).Height(height).Render(strings.Join(lines, "\n"))
}

// spread puts text on both ends of a line. The left one is cut off if needed.
func spread(left, right string, width int) string {
	left = ansi.Truncate(left, max(0, width-lipgloss.Width(right)-1), "…")
	return left + strings.Repeat(" ", max(1, width-lipgloss.Width(left)-lipgloss.Width(right))) + right
}

// gradient colors every column of a single line.
func gradient(text string, stops ...color.Color) string {
	runes := []rune(text)
	colors := lipgloss.Blend1D(max(2, len(runes)), stops...)
	var b strings.Builder
	for i, r := range runes {
		b.WriteString(lipgloss.NewStyle().Foreground(colors[i]).Render(string(r)))
	}
	return b.String()
}

// bar draws a labelled meter.
func bar(label string, value, total, width int, stops ...color.Color) string {
	count := fmt.Sprintf(" %d/%d", value, total)
	size := width - len(label) - len(count) - 2
	if size < 5 || total == 0 {
		return ""
	}
	filled := size * value / total
	colors := lipgloss.Blend1D(max(2, size), stops...)
	var b strings.Builder
	for i := range size {
		if i < filled {
			b.WriteString(lipgloss.NewStyle().Foreground(colors[i]).Render("█"))
		} else {
			b.WriteString(mutedStyle.Render("░"))
		}
	}
	return " " + headingStyle.Render(label) + " " + b.String() + count
}

// scrollbar returns one character per line, or nothing if everything is visible.
func scrollbar(visible, total, first int) []string {
	if total <= visible || visible < 1 {
		return nil
	}
	size := max(1, visible*visible/total)
	start := (visible - size) * first / (total - visible)
	lines := make([]string, visible)
	for i := range lines {
		lines[i] = mutedStyle.Render("│")
		if i >= start && i < start+size {
			lines[i] = headingStyle.Render("█")
		}
	}
	return lines
}

func toggle(on bool) string {
	if on {
		return okStyle.Render("━━●")
	}
	return mutedStyle.Render("○──")
}

func stateLabel(on bool) string {
	if on {
		return pillStyle.Background(good).Render("ON")
	}
	return lipgloss.NewStyle().Foreground(muted).Reverse(true).Render(" OFF ")
}

func mark(ok bool) string {
	if ok {
		return okStyle.Render("✓")
	}
	return errStyle.Render("✗")
}

// highlight makes comments of a script stand out from its commands.
func highlight(source string) string {
	lines := strings.Split(strings.ReplaceAll(ansi.Strip(source), "\t", "    "), "\n")
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			lines[i] = mutedStyle.Render(line)
		}
	}
	return strings.Join(lines, "\n")
}
