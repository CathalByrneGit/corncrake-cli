package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/CathalByrneGit/corncrake-sdk/tenants/all"
)

// Columns are out of field order, with one extra, which used to shift figures.
const payroll = `employee_name,basic_pay,emp_ref,hire_date,end_date,occ_code,contract_type,ot_pay,hours_worked,ot_hours,employer_prsi
Aoife Murphy,14000,E1,2019-04-01,,4,FT,1250,480,25,1967.25
`

func setup(t *testing.T, content string) {
	t.Helper()
	dir, old := t.TempDir(), ""
	old, _ = os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
	write(t, "p.csv", content)
	if err := RunMap([]string{"p.csv"}); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Clean(name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

var who = []string{"p.csv", "--holding", "EN0038909"}

func TestExportPutsFiguresInTheRightPlace(t *testing.T) {
	setup(t, payroll)
	write(t, "in.json", `{"tenantId":"cso-ehecs","info":{"CompanyName":"Test Ltd","Email":""},"totals":{"VacCl":3}}`)
	for _, period := range [][]string{{"--period", "2026-Q1"}, {"--quarter", "1", "--year", "2026"}} {
		if err := RunExport(append(append(append([]string{}, who...), period...), "--inputs", "in.json")); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile("cso-ehecs_2026-Q1.xml")
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"<RegWgFtCl>14000<", "<OvrtFtCl>1250<", "<CHrsFtCl>480<", "<OTHrFtCl>25<", "<PRSICl>1967<", "<FstFtCl>1<", "<VacCl>3<", "<Name>Test Ltd<"} {
			if !strings.Contains(string(b), want) {
				t.Errorf("missing %s", want)
			}
		}
		if strings.Contains(string(b), "Aoife") {
			t.Error("the file names an employee")
		}
		if fi, _ := os.Stat("cso-ehecs_2026-Q1.xml"); fi.Mode().Perm() != 0o600 {
			t.Errorf("the file can be read by others: %v", fi.Mode())
		}
		os.Remove("cso-ehecs_2026-Q1.xml")
	}
}

func TestProblemsStopTheReturn(t *testing.T) {
	setup(t, strings.Replace(payroll, "14000", "N/A", 1))
	q1 := append(append([]string{}, who...), "--period", "2026-Q1")
	for name, err := range map[string]error{
		"validate": RunValidate(q1), "export": RunExport(q1), "dry run": RunSubmit(append(q1, "--dry-run")),
		"no period": RunValidate(who), "wrong period": RunValidate(append(append([]string{}, who...), "--period", "2026")),
		"both periods": RunValidate(append(append([]string{}, q1...), "--year", "2026")), "bad --set": RunMap([]string{"p.csv", "--set", "x"}),
		"unknown tenant": RunMap([]string{"p.csv", "--tenant", "x"}),
	} {
		if err == nil {
			t.Errorf("%s should fail", name)
		}
	}
	if files, _ := filepath.Glob("*.xml"); len(files) > 0 {
		t.Error("a file was written for a return with errors")
	}
}

func TestSubmitNeedsAServerAndToken(t *testing.T) {
	setup(t, payroll)
	t.Setenv("CORNCRAKE_API_URL", "")
	t.Setenv("CORNCRAKE_TOKEN", "")
	t.Setenv("EHECS_TOKEN", "")
	q1 := append(append([]string{}, who...), "--period", "2026-Q1")
	if err := RunSubmit(append(q1, "--dry-run")); err != nil {
		t.Errorf("a dry run needs neither: %v", err)
	}
	if err := RunSubmit(append(q1, "--api-url", "https://x.example")); err == nil || !strings.Contains(err.Error(), "token") {
		t.Errorf("%v", err)
	}
	if err := RunSubmit(append(q1, "--token", "t")); err == nil || !strings.Contains(err.Error(), "address") {
		t.Errorf("%v", err)
	}
}

func TestInputsIsNotOverwritten(t *testing.T) {
	setup(t, payroll)
	if err := RunInputs(nil); err != nil {
		t.Fatal(err)
	}
	if RunInputs(nil) == nil {
		t.Error("an existing inputs file should be kept")
	}
	if err := RunValidate(append(append([]string{}, who...), "--period", "2026-Q1", "--inputs", "inputs.json")); err != nil {
		t.Errorf("an unfilled inputs file should be accepted: %v", err)
	}
}
