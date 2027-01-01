// Package cmd implements the corncrake-cli commands.
package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/pflag"

	corncrake "github.com/CathalByrneGit/corncrake-sdk"
	"github.com/CathalByrneGit/corncrake-sdk/client"
	"github.com/CathalByrneGit/corncrake-sdk/mapper"
	"github.com/CathalByrneGit/corncrake-sdk/tenant"
)

// Version is the program version, sent to the server with each return.
const Version = "2.0.0"

const software = "corncrake-cli"

func flags(name, usage string) *pflag.FlagSet {
	fs := pflag.NewFlagSet(name, pflag.ContinueOnError)
	fs.Usage = func() {
		fmt.Printf("%s\n\nFLAGS\n", usage)
		fs.SetOutput(os.Stdout)
		fs.PrintDefaults()
	}
	return fs
}

// ── Choosing the period ───────────────────────────────────────────────────────

type periodFlags struct {
	period        *string
	quarter, year *int
}

func addPeriod(fs *pflag.FlagSet) periodFlags {
	return periodFlags{
		fs.String("period", "", "Reporting period: 2026-Q1, 2026-M03 or 2026 (required)"),
		fs.Int("quarter", 0, "Same as --period, together with --year"),
		fs.Int("year", 0, "Same as --period, for a yearly return or with --quarter"),
	}
}

func (p periodFlags) get() (tenant.Period, error) {
	s := *p.period
	switch {
	case s != "" && (*p.year != 0 || *p.quarter != 0):
		return tenant.Period{}, errors.New("use --period, or --year with --quarter, not both")
	case s != "":
	case *p.year != 0 && *p.quarter != 0:
		s = fmt.Sprintf("%d-Q%d", *p.year, *p.quarter)
	case *p.year != 0:
		s = fmt.Sprint(*p.year)
	default:
		return tenant.Period{}, errors.New("--period is required, such as --period 2026-Q1")
	}
	return tenant.ParsePeriod(s)
}

// ── Preparing a return ────────────────────────────────────────────────────────

// source holds the flags shared by validate, export and submit.
type source struct {
	mapping, holding, returnType, amends, inputs, run, id *string
	period                                                periodFlags
}

func addSource(fs *pflag.FlagSet) source {
	return source{
		mapping:    fs.String("mapping", "mapping.json", "Mapping file made by 'corncrake-cli map'"),
		holding:    fs.String("holding", "", "The employer's number with the agency (required)"),
		returnType: fs.String("return-type", "", "ORIGINAL or AMENDED (default ORIGINAL, or AMENDED with --amends)"),
		amends:     fs.String("amends", "", "Submission ID that this return corrects"),
		inputs:     fs.String("inputs", "", "File made by 'corncrake-cli inputs'"),
		run:        fs.String("run", "", "Run reference (default: made up for you)"),
		id:         fs.String("submission-id", "", "Submission ID (default: made up). To retry a send, repeat the ID it used"),
		period:     addPeriod(fs),
	}
}

type inputsFile struct {
	TenantID string             `json:"tenantId"`
	Info     map[string]string  `json:"info"`
	Totals   map[string]float64 `json:"totals"`
}

// load reads the file named in args and prepares the return. ret is nil if the
// result has errors in the rows. src holds the rows as read.
func (o source) load(fs *pflag.FlagSet) (src, ret *tenant.Submission, res tenant.ValidationResult, err error) {
	if fs.NArg() != 1 {
		return nil, nil, res, errors.New("give one input file")
	}
	if *o.holding == "" {
		return nil, nil, res, errors.New("--holding is required")
	}
	period, err := o.period.get()
	if err != nil {
		return nil, nil, res, err
	}
	plan, err := loadMapping(*o.mapping)
	if err != nil {
		return nil, nil, res, err
	}
	f, err := os.Open(fs.Arg(0))
	if err != nil {
		return nil, nil, res, err
	}
	defer f.Close()
	typ := strings.ToUpper(*o.returnType)
	if typ == "" && *o.amends != "" {
		typ = tenant.Amended
	}
	src, err = corncrake.ReadSubmission(f, plan, mapper.Target{HoldingNumber: *o.holding, Period: period, ReturnType: typ, Amends: *o.amends})
	if err != nil {
		return nil, nil, res, fmt.Errorf("reading %s: %w", fs.Arg(0), err)
	}
	src.SoftwareUsed, src.SoftwareVer, src.RunReference, src.SubmissionID = software, Version, *o.run, *o.id
	if *o.inputs != "" {
		var in inputsFile
		if err := readJSON(*o.inputs, &in); err != nil {
			return nil, nil, res, err
		}
		if in.TenantID != "" && in.TenantID != plan.TenantID {
			return nil, nil, res, fmt.Errorf("%s is for %s, but the mapping is for %s", *o.inputs, in.TenantID, plan.TenantID)
		}
		for k, v := range in.Info {
			if strings.TrimSpace(v) == "" {
				delete(in.Info, k)
			}
		}
		src.Info, src.Totals = in.Info, in.Totals
	}
	ret, res, err = corncrake.Prepare(src)
	if ret != nil {
		client.AssignIDs(ret)
	}
	return src, ret, res, err
}

// ── Files ─────────────────────────────────────────────────────────────────────

func readJSON(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	d := json.NewDecoder(f)
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

type mappingFile struct {
	TenantID    string       `json:"tenantId"`
	SourceFile  string       `json:"sourceFile"`
	Assignments []assignment `json:"assignments"`
}

type assignment struct {
	SourceColumn string  `json:"sourceColumn"`
	TargetField  string  `json:"targetField"`
	Score        float64 `json:"score"`
	AutoMatched  bool    `json:"autoMatched"`
}

func saveMapping(p *mapper.MappingPlan, path string) error {
	m := mappingFile{TenantID: p.TenantID, SourceFile: p.SourceFile}
	for _, a := range p.Assignments {
		m.Assignments = append(m.Assignments, assignment(a))
	}
	return writeJSON(path, m)
}

func loadMapping(path string) (*mapper.MappingPlan, error) {
	var m mappingFile
	if err := readJSON(path, &m); err != nil {
		return nil, fmt.Errorf("mapping: %w", err)
	}
	p := &mapper.MappingPlan{TenantID: m.TenantID, SourceFile: m.SourceFile}
	for _, a := range m.Assignments {
		p.Assignments = append(p.Assignments, mapper.ColumnMapping(a))
	}
	return p, nil
}

// writeReturn formats a return and writes it to dest, or to out if dest is "-".
// Returns can hold personal data, so only the user can read the file.
func writeReturn(s *tenant.Submission, dest string, out io.Writer) error {
	b, err := corncrake.Format(s)
	if err != nil {
		return err
	}
	if dest == "-" {
		_, err = out.Write(b)
		return err
	}
	if err := os.WriteFile(dest, b, 0o600); err != nil {
		return err
	}
	return os.Chmod(dest, 0o600) // WriteFile keeps the mode of a file that exists
}

// ── Printing ──────────────────────────────────────────────────────────────────

// Messages go to stderr when the return itself goes to stdout.
var messages io.Writer = os.Stdout

const (
	red, yellow, green, cyan = "\033[31m", "\033[33m", "\033[32m", "\033[1;36m"
)

func colour(c, s string) string {
	f, ok := messages.(*os.File)
	if !ok || os.Getenv("NO_COLOR") != "" {
		return s
	}
	if fi, err := f.Stat(); err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return s
	}
	return c + s + "\033[0m"
}

func say(format string, a ...any)    { fmt.Fprintf(messages, format+"\n", a...) }
func header(format string, a ...any) { say("%s", colour(cyan, fmt.Sprintf(format, a...))) }
func good(format string, a ...any)   { say("%s", colour(green, "  ✓ "+fmt.Sprintf(format, a...))) }
func warn(format string, a ...any)   { say("%s", colour(yellow, "  ⚠ "+fmt.Sprintf(format, a...))) }
func bad(format string, a ...any)    { say("%s", colour(red, "  ✗ "+fmt.Sprintf(format, a...))) }

func report(res tenant.ValidationResult) {
	if errs := res.Errors(); len(errs) > 0 {
		header("Errors (%d)", len(errs))
		for _, e := range errs {
			bad("[%s] %s", e.Code, e.Message)
		}
	}
	if len(res.Warnings) > 0 {
		header("Warnings (%d)", len(res.Warnings))
		for _, w := range res.Warnings {
			warn("[%s] %s", w.Code, w.Message)
		}
	}
}

func invalid(res tenant.ValidationResult) error {
	return fmt.Errorf("the return is not ready: %d error(s)", len(res.Errors()))
}
