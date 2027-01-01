package tui

import (
	"fmt"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/CathalByrneGit/corncrake-sdk/mapper"
	"github.com/CathalByrneGit/corncrake-sdk/tenant"
)

// MapResult is returned when the mapper TUI exits.
type MapResult struct {
	Plan    *mapper.MappingPlan
	Saved   bool   // true if user confirmed with 's'
	OutFile string // path where mapping was saved
}

// MapModel is the bubbletea model for the interactive column mapper.
type MapModel struct {
	// Input
	plan    *mapper.MappingPlan
	cfg     *tenant.Config
	outFile string

	// Layout
	width  int
	height int

	// Navigation
	cursor  int  // which field row is selected
	inDrop  bool // dropdown is open
	dropIdx int  // selected item in dropdown

	// Dropdown candidates for the current row — sorted by score desc
	dropItems []dropItem

	// Result
	done   bool
	result MapResult
}

type dropItem struct {
	col   string
	score float64
}

// NewMapModel creates the mapper TUI model.
func NewMapModel(plan *mapper.MappingPlan, cfg *tenant.Config, outFile string) MapModel {
	return MapModel{
		plan:    plan,
		cfg:     cfg,
		outFile: outFile,
		cursor:  0,
	}
}

func (m MapModel) Init() tea.Cmd { return nil }

func (m MapModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case tea.KeyMsg:
		if m.inDrop {
			return m.updateDropdown(msg)
		}
		return m.updateTable(msg)
	}
	return m, nil
}

func (m MapModel) updateTable(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	fields := m.cfg.Fields
	switch msg.String() {
	case "q", "ctrl+c":
		m.done = true
		m.result = MapResult{Plan: m.plan, Saved: false}
		return m, tea.Quit

	case "s":
		m.done = true
		m.result = MapResult{Plan: m.plan, Saved: true, OutFile: m.outFile}
		return m, tea.Quit

	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}

	case "down", "j":
		if m.cursor < len(fields)-1 {
			m.cursor++
		}

	case "enter", " ":
		// Open dropdown for this field
		m.inDrop = true
		m.dropIdx = 0
		m.dropItems = m.candidatesFor(fields[m.cursor].ID)

	case "d":
		// Clear assignment for current field
		m.removeAssignment(fields[m.cursor].ID)
	}
	return m, nil
}

func (m MapModel) updateDropdown(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.inDrop = false

	case "up", "k":
		if m.dropIdx > 0 {
			m.dropIdx--
		}

	case "down", "j":
		if m.dropIdx < len(m.dropItems) {
			m.dropIdx++
		}

	case "enter", " ":
		field := m.cfg.Fields[m.cursor].ID
		if m.dropIdx == 0 {
			// Index 0 = unmapped — clear the assignment
			m.removeAssignment(field)
		} else if m.dropIdx <= len(m.dropItems) {
			// Index 1..N maps to dropItems[0..N-1]
			chosen := m.dropItems[m.dropIdx-1]
			m.setAssignment(field, chosen.col, chosen.score)
		}
		m.inDrop = false
	}
	return m, nil
}

func (m MapModel) View() string {
	if m.done {
		return ""
	}

	var b strings.Builder

	// Title bar
	title := StyleTitle.Render("  Column Mapper")
	subtitle := StyleSubtitle.Render(fmt.Sprintf("  %s  ·  %s", m.cfg.Name, m.outFile))
	b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, title, subtitle))
	b.WriteString("\n\n")

	if m.inDrop {
		b.WriteString(m.renderDropdown())
	} else {
		b.WriteString(m.renderTable())
	}

	// Status bar
	b.WriteString("\n")
	b.WriteString(m.renderStatusBar())

	return b.String()
}

func (m MapModel) renderTable() string {
	var b strings.Builder

	// Header
	header := lipgloss.NewStyle().Foreground(colTeal).Bold(true).Render(
		fmt.Sprintf("  %-22s  %-28s  %s  %s",
			"FIELD", "SOURCE COLUMN", "MATCH", "REQ"),
	)
	b.WriteString(header)
	b.WriteString("\n")
	b.WriteString(StyleRowDim.Render("  " + strings.Repeat("─", 72)))
	b.WriteString("\n")

	for i, field := range m.cfg.Fields {
		assignment := m.assignmentFor(field.ID)

		// Field label
		label := field.ID
		req := "   "
		if field.Required {
			req = StyleFieldRequired.Render("req")
		}

		// Source column
		srcCol := StyleRowDim.Render("(unmapped)")
		scoreBar := "         "
		if assignment != nil {
			srcCol = lipgloss.NewStyle().Foreground(colLight).Render(
				fmt.Sprintf("%-28s", truncate(assignment.SourceColumn, 26)))
			scoreBar = ScoreBar(assignment.Score, 8) + fmt.Sprintf(" %2.0f%%", assignment.Score*100)
		}

		row := fmt.Sprintf("  %-22s  %s  %s  %s",
			truncate(label, 20), srcCol, scoreBar, req)

		if i == m.cursor {
			b.WriteString(StyleRowSelected.Render(row))
		} else if assignment == nil && field.Required {
			b.WriteString(StyleScoreLow.Render(row))
		} else {
			b.WriteString(StyleRowNormal.Render(row))
		}
		b.WriteString("\n")
	}

	return b.String()
}

func (m MapModel) renderDropdown() string {
	field := m.cfg.Fields[m.cursor]
	var b strings.Builder

	b.WriteString(lipgloss.NewStyle().
		Foreground(colTeal).Bold(true).
		Render(fmt.Sprintf("  Select source column for: %s", field.Label)))
	b.WriteString("\n")
	b.WriteString(StyleRowDim.Render("  " + strings.Repeat("─", 50)))
	b.WriteString("\n")

	// Show (unmapped) as first option
	unmapRow := "  (unmapped — clear assignment)"
	if m.dropIdx == 0 {
		b.WriteString(StyleDropItemSelected.Render(unmapRow))
	} else {
		b.WriteString(StyleDropItem.Render(unmapRow))
	}
	b.WriteString("\n")

	for i, item := range m.dropItems {
		idx := i + 1 // offset for unmapped option
		bar := ScoreBar(item.score, 8)
		row := fmt.Sprintf("  %-30s %s %2.0f%%", truncate(item.col, 28), bar, item.score*100)
		if idx == m.dropIdx {
			b.WriteString(StyleDropItemSelected.Render(row))
		} else {
			b.WriteString(StyleDropItem.Render(row))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (m MapModel) renderStatusBar() string {
	if m.inDrop {
		return StyleStatusBar.Width(m.width).Render(
			KeyHint("↑↓", "navigate") +
				KeyHint("enter", "select") +
				KeyHint("esc", "cancel"),
		)
	}
	return StyleStatusBar.Width(m.width).Render(
		KeyHint("↑↓", "navigate") +
			KeyHint("enter", "edit") +
			KeyHint("d", "clear") +
			KeyHint("s", "save & exit") +
			KeyHint("q", "quit without saving"),
	)
}

// ── Helpers ───────────────────────────────────────────────────────────────────

func (m MapModel) assignmentFor(fieldID string) *mapper.ColumnMapping {
	for i := range m.plan.Assignments {
		if m.plan.Assignments[i].TargetField == fieldID {
			return &m.plan.Assignments[i]
		}
	}
	return nil
}

// setAssignment gives the column to this field and takes it from any other: one
// column feeding two fields would count its figures twice.
func (m *MapModel) setAssignment(fieldID, col string, score float64) {
	kept := make([]mapper.ColumnMapping, 0, len(m.plan.Assignments)+1)
	for _, a := range m.plan.Assignments {
		if a.TargetField != fieldID && a.SourceColumn != col {
			kept = append(kept, a)
		}
	}
	m.plan.Assignments = append(kept, mapper.ColumnMapping{TargetField: fieldID, SourceColumn: col, Score: score})
}

func (m *MapModel) removeAssignment(fieldID string) {
	result := m.plan.Assignments[:0]
	for _, a := range m.plan.Assignments {
		if a.TargetField != fieldID {
			result = append(result, a)
		}
	}
	m.plan.Assignments = result
}

// candidatesFor ranks the file's columns against a field, as the mapper does.
func (m MapModel) candidatesFor(fieldID string) []dropItem {
	items := make([]dropItem, 0, len(m.plan.Columns))
	for _, col := range m.plan.Columns {
		if col != "" {
			items = append(items, dropItem{col: col, score: mapper.Score(*m.cfg.Field(fieldID), col)})
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].score > items[j].score })
	return items
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// Result is the outcome, read from the model that tea.Program.Run returns.
func (m MapModel) Result() MapResult { return m.result }
