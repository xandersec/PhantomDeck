package main

import (
	"fmt"
	"strings"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type screen int

const (
	screenList screen = iota
	screenConfig
)

var (
	// Ghostty "Sweet" theme palette.
	accent = lipgloss.Color("#7CB7FF") // blue
	purple = lipgloss.Color("#C74DED") // purple
	dim    = lipgloss.Color("244")     // grey
	good   = lipgloss.Color("#71F79F") // green
	warn   = lipgloss.Color("#F9DC5C") // yellow
	bg     = lipgloss.Color("236")
	dark   = lipgloss.Color("#282C34") // Sweet background, text on purple highlights

	tabSelStyle = lipgloss.NewStyle().Bold(true).Foreground(dark).Background(purple)

	titleStyle   = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Padding(0, 1)
	flagSelStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Background(bg)
	flagStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	descStyle    = lipgloss.NewStyle().Foreground(dim).Italic(true)
	onStyle      = lipgloss.NewStyle().Foreground(good).Bold(true)
	offStyle     = lipgloss.NewStyle().Foreground(dim)
	reqStyle     = lipgloss.NewStyle().Foreground(warn)
	cmdBoxStyle  = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).Padding(0, 1)
	cmdTextStyle = lipgloss.NewStyle().Foreground(warn)
	helpStyle    = lipgloss.NewStyle().Foreground(dim)
	statusStyle  = lipgloss.NewStyle().Foreground(good).Bold(true)
)

// catalogMode is one tool catalog shown as a tab on the list screen.
type catalogMode struct {
	label string
	tools func() []Tool
}

// catalogModes returns the tool catalogs in tab order. It is a function (not a
// package var) so the web catalog is read after payloads.go's init() has
// appended to it.
func catalogModes() []catalogMode {
	return []catalogMode{
		{label: "Recon", tools: func() []Tool { return footprintingCatalog }},
		{label: "Web", tools: func() []Tool { return catalog }},
		{label: "AD", tools: func() []Tool { return adCatalog }},
		{label: "Password Attacks", tools: func() []Tool { return passwordCatalog }},
		{label: "Linux", tools: func() []Tool { return linuxCatalog }},
		{label: "Reverse Shells", tools: func() []Tool { return revshellCatalog }},
		{label: "File Transfers", tools: func() []Tool { return fileTransferCatalog }},
	}
}

type model struct {
	screen screen

	list    list.Model
	modeIdx int // index into catalogModes() for the tab shown on the list screen

	tool   Tool // working copy being configured
	cursor int  // index into tool.Flags
	input  textinput.Model
	status string // transient message (e.g. "copied!")

	width, height int
	// panel geometry, recomputed on every resize.
	panelH     int
	innerLeftW int

	// finalCmd is printed to stdout when the program quits.
	finalCmd string
}

func newModel() model {
	d := list.NewDefaultDelegate()
	d.Styles.SelectedTitle = d.Styles.SelectedTitle.Foreground(accent).BorderForeground(accent)
	d.Styles.SelectedDesc = d.Styles.SelectedDesc.Foreground(lipgloss.Color("250")).BorderForeground(accent)

	l := list.New(nil, d, 0, 0)
	l.Styles.Title = titleStyle
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(true)

	ti := textinput.New()
	ti.Prompt = "› "
	ti.CharLimit = 512

	m := model{
		screen: screenList,
		list:   l,
		input:  ti,
	}
	m.setMode(0)
	return m
}

// setMode shows catalog tab i (wrapping around), replacing the list's items.
func (m *model) setMode(i int) {
	modes := catalogModes()
	n := len(modes)
	m.modeIdx = ((i % n) + n) % n
	mode := modes[m.modeIdx]

	tools := mode.tools()
	items := make([]list.Item, len(tools))
	for j, t := range tools {
		items[j] = t
	}
	m.list.SetItems(items)
	m.list.Title = mode.label + " — pick a tool"
	m.list.ResetFilter()
	m.list.Select(0)
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.panelH = msg.Height - headerH

		m.innerLeftW = maxInt(10, msg.Width-2) // minus the panel border
		toolInnerH := maxInt(3, m.panelH-2-lipgloss.Height(m.tabBar()))
		m.list.SetSize(m.innerLeftW, toolInnerH)
		m.input.Width = maxInt(8, m.innerLeftW-28)
		return m, nil
	case tea.KeyMsg:
		if m.screen == screenList {
			return m.updateList(msg)
		}
		return m.updateConfig(msg)
	}
	// Non-key messages only matter to the list on the list screen.
	if m.screen == screenList {
		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m model) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Let the list own typing while its filter is active.
	if m.list.FilterState() == list.Filtering {
		var cmd tea.Cmd
		m.list, cmd = m.list.Update(msg)
		return m, cmd
	}

	switch msg.String() {
	case "ctrl+c", "q":
		return m, tea.Quit
	case "tab":
		m.setMode(m.modeIdx + 1)
		return m, nil
	case "shift+tab":
		m.setMode(m.modeIdx - 1)
		return m, nil
	case "enter":
		if sel, ok := m.list.SelectedItem().(Tool); ok {
			m.tool = sel.clone()
			m.cursor = 0
			m.status = ""
			m.syncInput()
			m.screen = screenConfig
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

func (m model) updateConfig(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Some tools (e.g. the bare GTFOBins shell spawns) carry no flags: there is
	// nothing to configure, just a command to copy or print.
	if len(m.tool.Flags) == 0 {
		return m.updateConfigNoFlags(msg)
	}
	cur := &m.tool.Flags[m.cursor]
	isText := cur.Kind == KindString || cur.Kind == KindInt

	switch msg.String() {
	case "esc":
		m.screen = screenList
		m.status = ""
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	case "up":
		m.commitInput()
		m.move(-1)
		return m, nil
	case "down", "tab":
		m.commitInput()
		m.move(1)
		return m, nil
	case " ":
		if cur.Kind == KindBool {
			cur.Enabled = !cur.Enabled
			m.status = ""
			return m, nil
		}
	case "left":
		if cur.Kind == KindChoice {
			m.cycleChoice(cur, -1)
			return m, nil
		}
	case "right":
		if cur.Kind == KindChoice {
			m.cycleChoice(cur, 1)
			return m, nil
		}
	case "ctrl+y":
		m.commitInput()
		m.copyCommand()
		return m, nil
	case "ctrl+o":
		m.commitInput()
		m.finalCmd = m.tool.Command()
		return m, tea.Quit
	}

	// Remaining keys feed the text editor for value flags.
	if isText {
		var cmd tea.Cmd
		m.input, cmd = m.input.Update(msg)
		cur.Value = m.input.Value()
		m.status = ""
		return m, cmd
	}
	return m, nil
}

// updateConfigNoFlags handles the config screen for a flag-less tool: there is
// nothing to navigate or edit, so only the command-level actions apply.
func (m model) updateConfigNoFlags(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc":
		m.screen = screenList
		m.status = ""
		return m, nil
	case "ctrl+c":
		return m, tea.Quit
	case "ctrl+y":
		m.copyCommand()
		return m, nil
	case "ctrl+o":
		m.finalCmd = m.tool.Command()
		return m, tea.Quit
	}
	return m, nil
}

// copyCommand puts the assembled command on the clipboard and remembers it so
// it is printed when the program quits.
func (m *model) copyCommand() {
	cmd := m.tool.Command()
	m.finalCmd = cmd
	if err := clipboard.WriteAll(cmd); err != nil {
		m.status = "clipboard unavailable — command printed on exit (ctrl+o)"
	} else {
		m.status = "copied to clipboard ✓"
	}
}

func (m *model) move(delta int) {
	n := len(m.tool.Flags)
	if n == 0 {
		return
	}
	m.cursor = (m.cursor + delta + n) % n
	m.syncInput()
	m.status = ""
}

// syncInput points the textinput at the currently selected flag (if editable).
func (m *model) syncInput() {
	if len(m.tool.Flags) == 0 {
		m.input.Blur()
		return
	}
	cur := m.tool.Flags[m.cursor]
	if cur.Kind == KindString || cur.Kind == KindInt {
		m.input.SetValue(cur.Value)
		m.input.Placeholder = cur.Placeholder
		m.input.CursorEnd()
		m.input.Focus()
	} else {
		m.input.Blur()
	}
}

// commitInput writes the editor's current value back to the selected flag.
func (m *model) commitInput() {
	cur := &m.tool.Flags[m.cursor]
	if cur.Kind == KindString || cur.Kind == KindInt {
		cur.Value = m.input.Value()
	}
}

func (m *model) cycleChoice(f *Flag, delta int) {
	if len(f.Choices) == 0 {
		return
	}
	idx := 0
	for i, c := range f.Choices {
		if c == f.Value {
			idx = i
			break
		}
	}
	idx = (idx + delta + len(f.Choices)) % len(f.Choices)
	f.Value = f.Choices[idx]
	m.status = ""
}

func (m model) View() string {
	if m.width == 0 {
		return "initializing…"
	}
	return lipgloss.JoinVertical(lipgloss.Left, m.header(), m.toolPanel())
}

// tabBar lists every catalog with the active one highlighted.
func (m model) tabBar() string {
	var parts []string
	for i, mode := range catalogModes() {
		if i == m.modeIdx {
			parts = append(parts, tabSelStyle.Render(" "+mode.label+" "))
		} else {
			parts = append(parts, descStyle.Render(" "+mode.label+" "))
		}
	}
	tabs := lipgloss.NewStyle().Width(m.innerLeftW).Render(strings.Join(parts, " "))
	return tabs + "\n" + helpStyle.Render("tab / shift+tab switch catalog")
}

// toolPanel is the full-width panel: the tool list or configurator.
func (m model) toolPanel() string {
	content := m.tabBar() + "\n" + m.list.View()
	if m.screen == screenConfig {
		content = m.configView()
	}
	return gradientBox(content, m.width, m.panelH)
}

func (m model) configView() string {
	var b strings.Builder

	b.WriteString(titleStyle.Render(fmt.Sprintf(" %s — %s ", m.tool.Name, m.tool.Desc)))
	b.WriteString("\n\n")

	for i, f := range m.tool.Flags {
		selected := i == m.cursor
		cursor := "  "
		if selected {
			cursor = lipgloss.NewStyle().Foreground(accent).Render("▸ ")
		}

		label := f.label()
		if f.Required {
			label += reqStyle.Render(" *")
		}

		var val string
		switch f.Kind {
		case KindBool:
			if f.Enabled {
				val = onStyle.Render("[x] on")
			} else {
				val = offStyle.Render("[ ] off")
			}
		case KindChoice:
			val = fmt.Sprintf("‹ %s ›", f.Value)
		default:
			if selected {
				val = m.input.View()
			} else {
				val = flagStyle.Render(f.summary())
			}
		}

		line := fmt.Sprintf("%s%-26s %s", cursor, label, val)
		if selected {
			line = flagSelStyle.Render(line)
		}
		b.WriteString(line + "\n")

		if selected && f.Desc != "" {
			b.WriteString("    " + descStyle.Render(f.Desc) + "\n")
		}
	}

	b.WriteString("\n")
	b.WriteString(m.commandBox())
	b.WriteString("\n")

	if m.status != "" {
		b.WriteString(statusStyle.Render(m.status) + "\n")
	}
	b.WriteString(helpStyle.Render(
		"↑/↓ move · space toggle · ←/→ choice · ctrl+y copy · ctrl+o print & quit · esc back"))

	return b.String()
}

func (m model) commandBox() string {
	cmd := m.tool.Command()
	box := cmdBoxStyle.Width(maxInt(20, m.width-6))
	content := cmdTextStyle.Render(cmd)
	if missing := m.tool.MissingRequired(); len(missing) > 0 {
		content += "\n" + reqStyle.Render("missing required: "+strings.Join(missing, ", "))
	}
	return box.Render(content)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
