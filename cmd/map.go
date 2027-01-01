package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	corncrake "github.com/CathalByrneGit/corncrake-sdk"
	"github.com/CathalByrneGit/corncrake-sdk/tenant"

	"github.com/CathalByrneGit/corncrake-cli/tui"
)

// RunMap implements: corncrake-cli map <file>
func RunMap(args []string) error {
	fs := flags("map", `Usage: corncrake-cli map <file> --tenant <id> [flags]

Matches the file's headings to the return's fields and saves the result. Check
it: a heading with no convincing match is left for you to set.

  corncrake-cli map payroll.csv --set BasicPay=salary_q1`)
	id := fs.String("tenant", "cso-ehecs", "Return to prepare (see 'corncrake-cli tenants')")
	out := fs.String("out", "mapping.json", "Where to save the mapping")
	set := fs.StringArray("set", nil, "Set a field by hand: Field=Column (repeatable)")
	interactive := fs.Bool("interactive", false, "Edit the mapping on screen")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New("give one input file")
	}
	cfg, err := tenant.Find(*id)
	if err != nil {
		return err
	}
	f, err := os.Open(fs.Arg(0))
	if err != nil {
		return err
	}
	defer f.Close()
	plan, err := corncrake.AutoMap(f, *id)
	if err != nil {
		return err
	}
	plan.SourceFile = fs.Arg(0)
	overrides := map[string]string{}
	for _, s := range *set {
		field, col, ok := strings.Cut(s, "=")
		if !ok {
			return fmt.Errorf("--set %q should look like Field=Column", s)
		}
		overrides[strings.TrimSpace(field)] = strings.TrimSpace(col)
	}
	if err := corncrake.ApplyOverrides(plan, overrides); err != nil {
		return err
	}

	if *interactive {
		final, err := tea.NewProgram(tui.NewMapModel(plan, cfg, *out), tea.WithAltScreen()).Run()
		if err != nil {
			return err
		}
		r := final.(tui.MapModel).Result()
		if !r.Saved {
			warn("Nothing saved.")
			return nil
		}
		plan = r.Plan
	}

	header("%s", cfg.Name)
	used, missing := map[string]bool{}, 0
	for _, field := range cfg.Fields {
		line := ""
		for _, a := range plan.Assignments {
			if a.TargetField == field.ID {
				used[a.SourceColumn] = true
				how := "set by you"
				if a.AutoMatched {
					how = fmt.Sprintf("%.0f%% match", a.Score*100)
				}
				line = fmt.Sprintf("%-18s ← %s (%s)", field.ID, a.SourceColumn, how)
			}
		}
		switch {
		case line != "":
			good("%s", line)
		case field.Required:
			missing++
			bad("%-18s ← no column (required): %s", field.ID, field.Label)
		default:
			say("    %-18s ← no column (optional)", field.ID)
		}
	}
	var unused []string
	for _, c := range plan.Columns {
		if !used[c] && c != "" {
			unused = append(unused, c)
		}
	}
	if len(unused) > 0 {
		say("\n  Columns not used: %s", strings.Join(unused, ", "))
	}
	if err := saveMapping(plan, *out); err != nil {
		return err
	}
	say("")
	good("Mapping saved to %s", *out)
	if missing > 0 {
		warn("%d required field(s) have no column. Use --set or --interactive.", missing)
	}
	return nil
}

// RunTenants implements: corncrake-cli tenants
func RunTenants(args []string) error {
	fs := flags("tenants", "Usage: corncrake-cli tenants [flags]\n\nLists the returns this program can prepare.")
	verbose := fs.Bool("verbose", false, "Also list each return's fields")
	if err := fs.Parse(args); err != nil {
		return err
	}
	for _, id := range tenant.List() {
		c := tenant.Get(id)
		header("%s", id)
		reports := "individual rows"
		if c.ReportsTotals() {
			reports = "totals only; rows stay on this computer"
		}
		say("  %s\n  Based on: %s\n  Period:   %s\n  Reports:  %s\n  File:     .%s\n", c.Name, c.Version, c.PeriodKind, reports, c.FileExtension)
		if *verbose {
			for _, f := range c.Fields {
				req := ""
				if f.Required {
					req = " (required)"
				}
				say("    %-28s %s%s", f.ID, f.Label, req)
			}
			say("")
		}
	}
	return nil
}

// RunInputs implements: corncrake-cli inputs
func RunInputs(args []string) error {
	fs := flags("inputs", `Usage: corncrake-cli inputs --tenant <id> [flags]

Writes a file for details that are not in payroll, such as the company name or
job vacancies. Fill it in and pass it to validate, export and submit with
--inputs. Figures go under "totals", and replace any worked out from the rows.`)
	id := fs.String("tenant", "cso-ehecs", "Return to prepare")
	out := fs.String("out", "inputs.json", "File to write")
	force := fs.Bool("force", false, "Replace the file if it exists")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := tenant.Find(*id)
	if err != nil {
		return err
	}
	if _, err := os.Stat(*out); err == nil && !*force {
		return fmt.Errorf("%s exists: use --force to replace it", *out)
	}
	in := inputsFile{TenantID: cfg.ID, Info: map[string]string{}, Totals: map[string]float64{}}
	header("Details for %s", cfg.ID)
	for _, d := range cfg.Info {
		in.Info[d.ID] = ""
		say("    %-20s %s", d.ID, d.Label)
	}
	if len(cfg.Totals) > 0 {
		say("\n  Figures you can give under \"totals\":\n    %s", strings.Join(cfg.Totals, " "))
	}
	if err := writeJSON(*out, in); err != nil {
		return err
	}
	say("")
	good("Saved to %s", *out)
	return nil
}
