package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/CathalByrneGit/corncrake-cli/tui"
	ehecs "github.com/CathalByrneGit/corncrake-sdk"
	"github.com/CathalByrneGit/corncrake-sdk/client"
	"github.com/CathalByrneGit/corncrake-sdk/mapper"
	"github.com/CathalByrneGit/corncrake-sdk/tenant"
	_ "github.com/CathalByrneGit/corncrake-sdk/tenants/all"
)

const tenantID = "cso-ehecs"

// ── MapModel tests ────────────────────────────────────────────────────────────

func TestMapModel_InitialRender(t *testing.T) {
	plan, cfg := testPlan(t)
	m := tui.NewMapModel(plan, cfg, "mapping.json")
	view := m.View()

	if !strings.Contains(view, "Column Mapper") {
		t.Error("expected title in view")
	}
	if !strings.Contains(view, "EmploymentID") {
		t.Error("expected EmploymentID field in view")
	}
	if !strings.Contains(view, "GrossEarnings") {
		t.Error("expected GrossEarnings field in view")
	}
}

func TestMapModel_NavigationDown(t *testing.T) {
	plan, cfg := testPlan(t)
	m := tui.NewMapModel(plan, cfg, "mapping.json")

	// Send down key
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = updated.(tui.MapModel)

	// Cursor should have moved — view should still render without panic
	view := m.View()
	if view == "" {
		t.Error("expected non-empty view after navigation")
	}
}

func TestMapModel_QuitWithoutSaving(t *testing.T) {
	plan, cfg := testPlan(t)
	m := tui.NewMapModel(plan, cfg, "mapping.json")

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	m = updated.(tui.MapModel)

	result := m.Result()
	if result.Saved {
		t.Error("expected Saved=false after quit")
	}
}

func TestMapModel_SaveConfirm(t *testing.T) {
	plan, cfg := testPlan(t)
	m := tui.NewMapModel(plan, cfg, "/tmp/test-mapping.json")

	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = updated.(tui.MapModel)

	result := m.Result()
	if !result.Saved {
		t.Error("expected Saved=true after 's'")
	}
	if result.OutFile != "/tmp/test-mapping.json" {
		t.Errorf("unexpected OutFile: %s", result.OutFile)
	}
}

func TestMapModel_OpenDropdown(t *testing.T) {
	plan, cfg := testPlan(t)
	m := tui.NewMapModel(plan, cfg, "mapping.json")

	// Press enter to open dropdown
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(tui.MapModel)

	view := m.View()
	if !strings.Contains(view, "Select source column") {
		t.Error("expected dropdown to open after enter")
	}
}

func TestMapModel_CloseDropdownWithEsc(t *testing.T) {
	plan, cfg := testPlan(t)
	m := tui.NewMapModel(plan, cfg, "mapping.json")

	// Open dropdown
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(tui.MapModel)

	// Close with esc
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEscape})
	m = updated.(tui.MapModel)

	view := m.View()
	if strings.Contains(view, "Select source column") {
		t.Error("expected dropdown to close after esc")
	}
}

// ── ValidateModel tests ───────────────────────────────────────────────────────

func TestValidateModel_PassView(t *testing.T) {
	result := tenant.ValidationResult{}
	m := tui.NewValidateModel(result, testValidateSub(5), "payroll.csv")

	view := m.View()
	if !strings.Contains(view, "Validation Report") {
		t.Error("expected report title")
	}
	if !strings.Contains(view, "PASSED") {
		t.Error("expected PASSED badge for clean result")
	}
}

func TestValidateModel_ErrorView(t *testing.T) {
	result := tenant.ValidationResult{
		LogicErrors: []tenant.Issue{{
			Code:    "OVERTIME_INCONSISTENCY",
			Field:   "employees[0].overtimeHours",
			Message: "OvertimePay > 0 but OvertimeHours = 0",
		}},
	}
	m := tui.NewValidateModel(result, testValidateSub(3), "payroll.csv")
	view := m.View()

	if !strings.Contains(view, "FAILED") {
		t.Error("expected FAILED badge")
	}
	if !strings.Contains(view, "OvertimePay") {
		t.Error("expected error message in view")
	}
}

func TestValidateModel_DetailPanel(t *testing.T) {
	result := tenant.ValidationResult{
		LogicErrors: []tenant.Issue{{
			Code:    "OVERTIME_INCONSISTENCY",
			Field:   "employees[0].overtimeHours",
			Message: "test error",
		}},
	}
	m := tui.NewValidateModel(result, testValidateSub(1), "payroll.csv")

	// Press enter to open detail panel
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(tui.ValidateModel)

	view := m.View()
	// Should show explanation
	if !strings.Contains(view, "overtime hours column") {
		t.Error("expected explanation in detail panel")
	}
}

func TestValidateModel_ToggleErrors(t *testing.T) {
	result := tenant.ValidationResult{
		LogicErrors: []tenant.Issue{{
			Code: "OVERTIME_INCONSISTENCY", Message: "test",
		}},
		Warnings: []tenant.Issue{{
			Code: "ZERO_EARNINGS", Message: "zero earnings",
		}},
	}
	m := tui.NewValidateModel(result, testValidateSub(1), "payroll.csv")

	// Toggle errors off with 'e'
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	m = updated.(tui.ValidateModel)

	view := m.View()
	if strings.Contains(view, "OVERTIME_INCONSISTENCY") {
		t.Error("expected errors to be hidden after toggle")
	}
}

func TestValidateModel_Quit(t *testing.T) {
	result := tenant.ValidationResult{}
	m := tui.NewValidateModel(result, testValidateSub(1), "payroll.csv")
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil {
		t.Error("expected quit command after 'q'")
	}
}

// ── SubmitModel tests ─────────────────────────────────────────────────────────

func TestSubmitModel(t *testing.T) {
	m := tui.NewSubmitModel(testGetResult().Submission, "payroll.csv", "https://returns.example.ie", nil)
	for _, want := range []string{"EN0038909", "2026-Q1", "payroll.csv", "returns.example.ie"} {
		if !strings.Contains(m.View(), want) {
			t.Errorf("expected %q on the confirmation screen", want)
		}
	}
	if _, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")}); cmd == nil {
		t.Error("q should quit")
	}
	if r, err := m.Result(); r != nil || err != nil {
		t.Error("cancelling should leave no result")
	}
	updated, _ := m.Update(tui.TestSubmitResultMsg(&client.Receipt{SubmissionID: "test-sub-id", Status: "RECEIVED"}, nil))
	m = updated.(tui.SubmitModel)
	if r, _ := m.Result(); r == nil || !strings.Contains(m.View(), "test-sub-id") {
		t.Error("expected the receipt")
	}
}

// Choosing a column for a second field must take it from the first.
func TestMapModel_ColumnIsUsedOnce(t *testing.T) {
	plan, cfg := testPlan(t)
	m := tui.NewMapModel(plan, cfg, "m.json")
	press := func(k tea.KeyMsg) {
		u, _ := m.Update(k)
		m = u.(tui.MapModel)
	}
	for i := 0; i < len(plan.Columns); i++ { // give every field its top choice
		press(tea.KeyMsg{Type: tea.KeyEnter})
		press(tea.KeyMsg{Type: tea.KeyDown})
		press(tea.KeyMsg{Type: tea.KeyEnter})
		press(tea.KeyMsg{Type: tea.KeyDown})
	}
	press(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	seen := map[string]bool{}
	for _, a := range m.Result().Plan.Assignments {
		if seen[a.SourceColumn] {
			t.Errorf("%q is used twice", a.SourceColumn)
		}
		seen[a.SourceColumn] = true
	}
}

// ── Test helpers ──────────────────────────────────────────────────────────────

func testPlan(t *testing.T) (*mapper.MappingPlan, *tenant.Config) {
	t.Helper()
	csv := `ppsn,emp_ref,occ_code,emp_type,gross_pay,basic_salary,basic_hrs,er_prsi
1234567A,EMP001,4,FULL_TIME,15250.00,14000.00,520.0,1967.25
`
	plan, err := ehecs.AutoMap(strings.NewReader(csv), tenantID)
	if err != nil {
		t.Fatal(err)
	}
	plan.SourceFile = "test.csv"
	cfg := tenant.Get(tenantID)
	return plan, cfg
}

// ── GetModel tests ────────────────────────────────────────────────────────────

func TestGetModel_SummaryTab(t *testing.T) {
	m := tui.NewGetModel(testGetResult())
	// Simulate a window size message so the viewport initialises
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = updated.(tui.GetModel)

	view := m.View()
	if !strings.Contains(view, "Submission Viewer") {
		t.Error("expected title in view")
	}
	if !strings.Contains(view, "EN0038909") {
		t.Error("expected holding number in summary tab")
	}
	if !strings.Contains(view, "RECEIVED") {
		t.Error("expected status in summary tab")
	}
}

func TestGetModel_ContentsAndFile(t *testing.T) {
	m := tui.NewGetModel(testGetResult())
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	for key, want := range map[string]string{"2": "RegWgFtCl", "3": "<EHECS"} {
		u, _ := updated.(tui.GetModel).Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
		if !strings.Contains(u.(tui.GetModel).View(), want) {
			t.Errorf("tab %s should show %q", key, want)
		}
	}
}

func TestGetModel_TabCycle(t *testing.T) {
	m := tui.NewGetModel(testGetResult())
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = updated.(tui.GetModel)

	// Tab key cycles through tabs
	for i := 0; i < 3; i++ {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
		m = updated.(tui.GetModel)
	}
	view := m.View()
	// After 3 tabs we should be back at summary (tab 0)
	if !strings.Contains(view, "EN0038909") {
		t.Error("expected to cycle back to summary tab")
	}
}

func TestGetModel_Quit(t *testing.T) {
	m := tui.NewGetModel(testGetResult())
	updated, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	m = updated.(tui.GetModel)

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("q")})
	if cmd == nil {
		t.Error("expected quit command after 'q'")
	}
}

func testGetResult() *client.Record {
	return &client.Record{
		Receipt:       client.Receipt{SubmissionID: "550e8400-e29b-41d4-a716-446655440000", RunReference: "RUN-1", Status: "RECEIVED"},
		TenantID:      tenantID,
		HoldingNumber: "EN0038909",
		Period:        tenant.Quarter(2026, 1),
		ReturnType:    "ORIGINAL",
		Submission: &tenant.Submission{TenantID: tenantID, HoldingNumber: "EN0038909", Period: tenant.Quarter(2026, 1), ReturnType: "ORIGINAL",
			Totals: map[string]float64{"RegWgFtCl": 14000}},
	}
}

func testValidateSub(n int) *tenant.Submission {
	sub := &tenant.Submission{TenantID: tenantID, HoldingNumber: "EN0038909", Period: tenant.Quarter(2026, 1), ReturnType: "ORIGINAL"}
	for i := 0; i < n; i++ {
		sub.Records = append(sub.Records, tenant.NewRecord(map[string]any{"EmploymentID": fmt.Sprintf("EMP%03d", i+1), "BasicPay": 15000}))
	}
	return sub
}

func TestValidateModel_DataTab(t *testing.T) {
	m := tui.NewValidateModel(tenant.ValidationResult{}, testValidateSub(2), "payroll.csv")
	u, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	u, _ = u.(tui.ValidateModel).Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	if v := u.(tui.ValidateModel).View(); !strings.Contains(v, "EMP002") || !strings.Contains(v, "15000") {
		t.Errorf("rows missing: %s", v)
	}
}
