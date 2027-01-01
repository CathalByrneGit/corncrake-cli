package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/table"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/CathalByrneGit/corncrake-sdk/tenant"
)

// ValidateModel is the bubbletea model for the interactive validation report.
// Tab 1: validation results. Tab 2: data table preview.
type ValidateModel struct {
	result        tenant.ValidationResult
	submission    *tenant.Submission
	employeeCount int
	filename      string

	// Tab navigation: 0 = validation, 1 = data table
	activeTab int

	// Validation tab state
	items        []valItem
	cursor       int
	showErrors   bool
	showWarnings bool
	showPassing  bool
	detailOpen   bool

	// Data table tab state
	dataTable  table.Model
	tableReady bool

	width  int
	height int
	done   bool
}

type valItemKind int

const (
	kindError valItemKind = iota
	kindWarn
	kindPass
)

type valItem struct {
	kind    valItemKind
	code    string
	field   string
	message string
	detail  string
}

// What to look at for each code. These are suggestions, not the rules themselves.
var explanations = map[string]string{
	"UNREADABLE":             "The cell was not understood, and it was not guessed at. Correct it in the file, or check that the right column is mapped.",
	"REQUIRED":               "A value is needed here. If the whole column is missing, map it with 'corncrake-cli map --set'.",
	"MISSING_TOTAL":          "Headcounts come from start and leaving dates. Map those columns, or put the counts in the inputs file.",
	"DUPLICATE_RECORD":       "The file should have one row per employment for the whole period. Add up weekly or monthly rows first.",
	"OVERTIME_INCONSISTENCY": "Usually the overtime hours column is not mapped, or the pay is not really overtime and belongs under allowances.",
	"HOURS_EXCEEDED":         "There are not that many hours in the period. The source may hold minutes, or hours for the year to date.",
	"GROSS_MISMATCH":         "Gross pay is only a cross-check. A difference usually means a pay column is not mapped, or two are swapped.",
	"ZERO_EARNINGS":          "This is right for someone on unpaid leave. Otherwise check the pay columns.",
	"ZERO_PRSI_FULL_TIME":    "This can be right, for example for some company directors. Otherwise check the PRSI column.",
	"ASSUMED_ZERO":           "These figures are reported as zero because nothing supplied them. If they are not zero, add a column or use the inputs file.",
	"DECLARATION_INCOMPLETE": "Run 'corncrake-cli inputs', fill in the contact details and pass the file with --inputs.",
	"SMALL_GROUP":            "With so few people, a published figure could let someone work out a colleague's pay.",
}

func explanationFor(code string) string {
	if e, ok := explanations[code]; ok {
		return e
	}
	return "No additional detail available for this check."
}

// NewValidateModel creates the validator TUI model.
// Pass the full Submission so the data table tab can render employee rows.
func NewValidateModel(result tenant.ValidationResult, sub *tenant.Submission, filename string) ValidateModel {
	m := ValidateModel{
		result:        result,
		submission:    sub,
		employeeCount: len(sub.Records),
		filename:      filename,
		showErrors:    true,
		showWarnings:  true,
		showPassing:   true,
	}
	m.rebuildItems()
	return m
}

func (m *ValidateModel) rebuildItems() {
	m.items = nil
	if m.showErrors {
		for _, e := range m.result.SchemaErrors {
			m.items = append(m.items, valItem{kind: kindError, code: e.Code, field: e.Field, message: e.Message, detail: explanationFor(e.Code)})
		}
		for _, e := range m.result.LogicErrors {
			m.items = append(m.items, valItem{kind: kindError, code: e.Code, field: e.Field, message: e.Message, detail: explanationFor(e.Code)})
		}
	}
	if m.showWarnings {
		for _, w := range m.result.Warnings {
			m.items = append(m.items, valItem{kind: kindWarn, code: w.Code, field: w.Field, message: w.Message, detail: explanationFor(w.Code)})
		}
	}
	if m.showPassing && m.result.OK() {
		m.items = append(m.items, valItem{
			kind:    kindPass,
			code:    "ALL_CHECKS_PASSED",
			message: fmt.Sprintf("All checks passed — %d row(s) ready", m.employeeCount),
		})
	}
}

// buildDataTable constructs the bubbles table from the submission employees.
func (m *ValidateModel) buildDataTable() {
	if m.submission == nil || len(m.submission.Records) == 0 {
		return
	}

	cols, rows := recordTable(m.submission)

	t := table.New(
		table.WithColumns(cols),
		table.WithRows(rows),
		table.WithFocused(true),
		table.WithHeight(max(5, m.height-8)),
	)

	s := table.DefaultStyles()
	s.Header = s.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(colNavy).
		BorderBottom(true).
		Bold(true).
		Foreground(colTeal)
	s.Selected = s.Selected.
		Foreground(colWhite).
		Background(lipgloss.Color("#1e3a5f")).
		Bold(false)
	t.SetStyles(s)

	m.dataTable = t
	m.tableReady = true
}

func (m ValidateModel) Init() tea.Cmd { return nil }

func (m ValidateModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		// Always invalidate so the table rebuilds at the new size
		m.tableReady = false
		if m.activeTab == 1 {
			m.buildDataTable()
		}

	case tea.KeyMsg:
		// Global keys
		switch msg.String() {
		case "q", "ctrl+c":
			m.done = true
			return m, tea.Quit
		case "tab":
			m.activeTab = (m.activeTab + 1) % 2
			if m.activeTab == 1 {
				if !m.tableReady {
					m.buildDataTable()
				}
				m.dataTable.Focus()
			} else {
				m.dataTable.Blur()
			}
			return m, nil
		case "1":
			m.activeTab = 0
			if m.tableReady {
				m.dataTable.Blur()
			}
			return m, nil
		case "2":
			m.activeTab = 1
			if !m.tableReady {
				m.buildDataTable()
			}
			m.dataTable.Focus()
			return m, nil
		}

		// Tab-specific keys
		if m.activeTab == 1 {
			var cmd tea.Cmd
			m.dataTable, cmd = m.dataTable.Update(msg)
			return m, cmd
		}

		// Validation tab keys
		switch msg.String() {
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
				m.detailOpen = false
			}
		case "down", "j":
			if m.cursor < len(m.items)-1 {
				m.cursor++
				m.detailOpen = false
			}
		case "enter", " ":
			if len(m.items) > 0 {
				m.detailOpen = !m.detailOpen
			}
		case "e":
			m.showErrors = !m.showErrors
			m.rebuildItems()
			if m.cursor >= len(m.items) {
				m.cursor = max(0, len(m.items)-1)
			}
		case "w":
			m.showWarnings = !m.showWarnings
			m.rebuildItems()
			if m.cursor >= len(m.items) {
				m.cursor = max(0, len(m.items)-1)
			}
		case "esc":
			m.detailOpen = false
		}
	}
	return m, nil
}

func (m ValidateModel) View() string {
	if m.done {
		return ""
	}
	if m.width > 0 && m.width < 60 {
		return "\n  Terminal too narrow — widen the window.\n"
	}
	var b strings.Builder

	// Title bar
	status := "PASSED"
	statusStyle := StyleBadgeOK
	if !m.result.OK() {
		status = "FAILED"
		statusStyle = StyleBadgeError
	} else if len(m.result.Warnings) > 0 {
		status = "WARNINGS"
		statusStyle = StyleBadgeWarn
	}

	b.WriteString(StyleTitle.Render("  Validation Report  "))
	b.WriteString(statusStyle.Render(" " + status + " "))
	b.WriteString(StyleSubtitle.Render(fmt.Sprintf("  %s  ·  %d rows", m.filename, m.employeeCount)))
	b.WriteString("\n")

	// Tab bar
	tabs := []string{"1 Validation", "2 Data preview"}
	for i, tab := range tabs {
		if i == m.activeTab {
			b.WriteString(lipgloss.NewStyle().
				Background(colTeal).Foreground(colWhite).
				Bold(true).Padding(0, 2).Render(tab))
		} else {
			b.WriteString(lipgloss.NewStyle().
				Foreground(colDim).Padding(0, 2).Render(tab))
		}
		b.WriteString(" ")
	}
	b.WriteString("\n")
	b.WriteString(StyleRowDim.Render(strings.Repeat("─", m.width)))
	b.WriteString("\n")

	if m.activeTab == 1 {
		b.WriteString(m.renderDataTable())
	} else {
		b.WriteString(m.renderValidation())
	}

	b.WriteString("\n")
	b.WriteString(m.renderStatusBar())
	return b.String()
}

func (m ValidateModel) renderValidation() string {
	var b strings.Builder

	errs := len(m.result.SchemaErrors) + len(m.result.LogicErrors)
	warns := len(m.result.Warnings)
	summary := fmt.Sprintf("  %s  %s  %s",
		StyleBadgeError.Render(fmt.Sprintf(" %d error(s) ", errs)),
		StyleBadgeWarn.Render(fmt.Sprintf(" %d warning(s) ", warns)),
		StyleBadgeOK.Render(fmt.Sprintf(" %d row(s) ", m.employeeCount)),
	)
	b.WriteString(summary)
	b.WriteString("\n\n")

	if m.detailOpen && len(m.items) > 0 {
		b.WriteString(m.renderDetail())
	} else {
		b.WriteString(m.renderList())
	}
	return b.String()
}

func (m ValidateModel) renderDataTable() string {
	if m.submission == nil || len(m.submission.Records) == 0 {
		return StyleRowDim.Render("\n  No rows to show.\n")
	}
	if !m.tableReady || m.activeTab != 1 {
		return ""
	}

	var b strings.Builder
	b.WriteString("\n")
	b.WriteString(m.dataTable.View())
	return b.String()
}

func (m ValidateModel) renderList() string {
	var b strings.Builder
	if len(m.items) == 0 {
		b.WriteString(StyleRowDim.Render("  No items match current filter."))
		return b.String()
	}
	for i, item := range m.items {
		badge, msg := "", ""
		switch item.kind {
		case kindError:
			badge = StyleBadgeError.Render(" FAIL ")
			msg = StyleScoreLow.Render(truncate(item.message, 70))
		case kindWarn:
			badge = StyleBadgeWarn.Render(" WARN ")
			msg = StyleScoreMid.Render(truncate(item.message, 70))
		case kindPass:
			badge = StyleBadgeOK.Render(" PASS ")
			msg = StyleScoreHigh.Render(item.message)
		}
		row := fmt.Sprintf("  %s  %s", badge, msg)
		if i == m.cursor {
			b.WriteString(StyleRowSelected.Render(row))
		} else {
			b.WriteString(row)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func (m ValidateModel) renderDetail() string {
	if m.cursor >= len(m.items) {
		return ""
	}
	item := m.items[m.cursor]
	var b strings.Builder
	w := m.width - 6
	if w < 40 {
		w = 40
	}
	badge := StyleBadgeError.Render(" FAIL ")
	if item.kind == kindWarn {
		badge = StyleBadgeWarn.Render(" WARN ")
	} else if item.kind == kindPass {
		badge = StyleBadgeOK.Render(" PASS ")
	}
	title := fmt.Sprintf("%s  %s", badge,
		lipgloss.NewStyle().Bold(true).Foreground(colLight).Render(item.code))
	content := strings.Builder{}
	content.WriteString(lipgloss.NewStyle().Foreground(colDim).Render("Field: "+item.field) + "\n\n")
	content.WriteString(lipgloss.NewStyle().Foreground(colLight).Render(item.message) + "\n\n")
	if item.detail != "" {
		content.WriteString(lipgloss.NewStyle().Foreground(colDim).Render(item.detail))
	}
	panel := StyleDetail.Width(w).Render(title + "\n\n" + content.String())
	b.WriteString(panel)
	return b.String()
}

func (m ValidateModel) renderStatusBar() string {
	if m.activeTab == 1 {
		return StyleStatusBar.Width(m.width).Render(
			KeyHint("↑↓", "navigate") +
				KeyHint("tab/1/2", "switch tabs") +
				KeyHint("q", "quit"),
		)
	}

	errToggle := "e:errors"
	if !m.showErrors {
		errToggle = "e:errors(off)"
	}
	warnToggle := "w:warnings"
	if !m.showWarnings {
		warnToggle = "w:warnings(off)"
	}
	if m.detailOpen {
		return StyleStatusBar.Width(m.width).Render(
			KeyHint("↑↓", "navigate") +
				KeyHint("enter/esc", "close detail") +
				KeyHint("tab/2", "data preview") +
				KeyHint("q", "quit"),
		)
	}
	return StyleStatusBar.Width(m.width).Render(
		KeyHint("↑↓", "navigate") +
			KeyHint("enter", "expand detail") +
			KeyHint(errToggle, "toggle") +
			KeyHint(warnToggle, "toggle") +
			KeyHint("tab/2", "data preview") +
			KeyHint("q", "quit"),
	)
}

// recordTable lays out the fields that hold any value, in the tenant's order.
func recordTable(sub *tenant.Submission) ([]table.Column, []table.Row) {
	cols := []table.Column{{Title: "Line", Width: 5}}
	var fields []tenant.FieldDef
	if cfg := tenant.Get(sub.TenantID); cfg != nil {
		for _, f := range cfg.Fields {
			for _, r := range sub.Records {
				if r.Has(f.ID) {
					fields = append(fields, f)
					cols = append(cols, table.Column{Title: f.ID, Width: max(len(f.ID), 10)})
					break
				}
			}
		}
	}
	rows := make([]table.Row, len(sub.Records))
	for i, r := range sub.Records {
		rows[i] = table.Row{fmt.Sprint(r.Line)}
		for _, f := range fields {
			rows[i] = append(rows[i], cell(r, f))
		}
		for c, v := range rows[i] { // wide enough for the longest value, within reason
			cols[c].Width = min(32, max(cols[c].Width, len([]rune(v))))
		}
	}
	return cols, rows
}

func cell(r tenant.Record, f tenant.FieldDef) string {
	if v, ok := r.Num[f.ID]; ok {
		return number(v)
	}
	return r.Text[f.ID]
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
