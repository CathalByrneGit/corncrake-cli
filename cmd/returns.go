package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/spf13/pflag"

	corncrake "github.com/CathalByrneGit/corncrake-sdk"
	"github.com/CathalByrneGit/corncrake-sdk/client"
	"github.com/CathalByrneGit/corncrake-sdk/formatter"
	"github.com/CathalByrneGit/corncrake-sdk/tenant"

	"github.com/CathalByrneGit/corncrake-cli/tui"
)

// RunValidate implements: corncrake-cli validate <file>
func RunValidate(args []string) error {
	fs := flags("validate", "Usage: corncrake-cli validate <file> --holding <number> --period <period> [flags]\n\nChecks the file. Exit code 0 means ready, 1 means there are errors.")
	o := addSource(fs)
	interactive := fs.Bool("interactive", false, "Show the report on screen, with the rows")
	if err := fs.Parse(args); err != nil {
		return err
	}
	src, ret, res, err := o.load(fs)
	if err != nil {
		return err
	}
	if *interactive {
		if _, err := tea.NewProgram(tui.NewValidateModel(res, src, fs.Arg(0)), tea.WithAltScreen(), tea.WithMouseCellMotion()).Run(); err != nil {
			return err
		}
	} else {
		report(res)
	}
	if !res.OK() {
		return invalid(res)
	}
	if !*interactive {
		good("Ready: %d row(s) read%s", len(src.Records), totalsNote(ret))
	}
	return nil
}

func totalsNote(s *tenant.Submission) string {
	if len(s.Records) == 0 && len(s.Totals) > 0 {
		return fmt.Sprintf(", added up into %d figures", len(s.Totals))
	}
	return ""
}

// RunExport implements: corncrake-cli export <file>
func RunExport(args []string) error {
	fs := flags("export", "Usage: corncrake-cli export <file> --holding <number> --period <period> [flags]\n\nChecks the file and writes the agency's own format.")
	o := addSource(fs)
	out := fs.String("out", "", "File to write, or - for stdout (default <tenant>_<period>.<ext>)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return export(o, fs, *out)
}

func export(o source, fs *pflag.FlagSet, out string) error {
	if out == "-" {
		messages = os.Stderr
		defer func() { messages = os.Stdout }()
	}
	_, ret, res, err := o.load(fs)
	if err != nil {
		return err
	}
	report(res)
	if !res.OK() {
		return invalid(res)
	}
	if out == "" {
		out = formatter.FileName(ret)
	}
	if err := writeReturn(ret, out, os.Stdout); err != nil {
		return err
	}
	if out != "-" {
		good("Written to %s", out)
	}
	return nil
}

func server(fs *pflag.FlagSet) (url, token *string) {
	return fs.String("api-url", os.Getenv("CORNCRAKE_API_URL"), "Corncrake server, such as https://returns.example.ie/corncrake/v1 (or CORNCRAKE_API_URL)"),
		fs.String("token", "", "Access token (better: set CORNCRAKE_TOKEN, which other users cannot see)")
}

func findToken(flag string) (string, error) {
	for _, t := range []string{flag, os.Getenv("CORNCRAKE_TOKEN"), os.Getenv("EHECS_TOKEN")} {
		if t != "" {
			return t, nil
		}
	}
	return "", errors.New("no access token: set CORNCRAKE_TOKEN or use --token")
}

// RunSubmit implements: corncrake-cli submit <file>
func RunSubmit(args []string) error {
	fs := flags("submit", `Usage: corncrake-cli submit <file> --holding <number> --period <period> [flags]

Checks the file and sends the return to a Corncrake server. CSO and Revenue do
not run one: to file with them, use export and upload the file yourself.`)
	o := addSource(fs)
	url, tok := server(fs)
	dryRun := fs.Bool("dry-run", false, "Check only; send nothing")
	interactive := fs.Bool("interactive", false, "Ask for confirmation on screen")
	asFile := fs.Bool("xml", false, "Write the agency's file instead of sending (same as export)")
	fileOut := fs.String("xml-out", "", "Where --xml writes")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *asFile {
		return export(o, fs, *fileOut)
	}
	src, ret, res, err := o.load(fs)
	if err != nil {
		return err
	}
	report(res)
	if !res.OK() {
		return invalid(res)
	}
	if *dryRun {
		good("Ready: %d row(s) read%s. Nothing was sent.", len(src.Records), totalsNote(ret))
		return nil
	}
	token, err := findToken(*tok)
	if err != nil {
		return err
	}
	c, err := corncrake.NewClient(ret.TenantID, software, Version, client.WithBaseURL(*url))
	if err != nil {
		return err
	}
	send := func() (*client.Receipt, error) { return c.Submit(context.Background(), ret, token) }

	var rec *client.Receipt
	if *interactive {
		final, err := tea.NewProgram(tui.NewSubmitModel(ret, fs.Arg(0), *url, send), tea.WithAltScreen()).Run()
		if err != nil {
			return err
		}
		if rec, err = final.(tui.SubmitModel).Result(); err != nil {
			return sendFailed(ret, err)
		}
		if rec == nil {
			warn("Nothing was sent.")
			return nil
		}
	} else if rec, err = send(); err != nil {
		return sendFailed(ret, err)
	}
	if rec.Duplicate {
		good("The server already had this return, received %s", rec.ReceivedAt.Format("2 January 2006 15:04 MST"))
	} else {
		good("Received by the server")
	}
	say("    Submission ID  %s\n    Run reference  %s", rec.SubmissionID, rec.RunReference)
	return nil
}

// sendFailed tells the user how to retry without filing twice, unless the server
// gave a definite refusal.
func sendFailed(s *tenant.Submission, err error) error {
	var refused *client.Error
	if errors.As(err, &refused) && refused.Status < 500 {
		return fmt.Errorf("the server refused the return: %w", err)
	}
	return fmt.Errorf("%w\nIt is not certain whether the return arrived. To try again safely, repeat the command with\n  --submission-id %s --run %s", err, s.SubmissionID, s.RunReference)
}

// RunGet implements: corncrake-cli get
func RunGet(args []string) error {
	fs := flags("get", "Usage: corncrake-cli get --tenant <id> --holding <number> --period <period> --run <ref> --submission <id> [flags]\n\nReads a return back from the server.")
	id := fs.String("tenant", "cso-ehecs", "Return type")
	holding := fs.String("holding", "", "The employer's number (required)")
	p := addPeriod(fs)
	run := fs.String("run", "", "Run reference (required)")
	sub := fs.String("submission", "", "Submission ID (required)")
	url, tok := server(fs)
	history := fs.Bool("history", false, "List the original return and its amendments")
	interactive := fs.Bool("interactive", false, "Show the return on screen")
	asFile := fs.Bool("xml", false, "Also write the agency's file")
	out := fs.String("xml-out", "", "Where --xml writes, or - for stdout")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *holding == "" || *run == "" || *sub == "" {
		return errors.New("--holding, --run and --submission are required")
	}
	period, err := p.get()
	if err != nil {
		return err
	}
	token, err := findToken(*tok)
	if err != nil {
		return err
	}
	c, err := corncrake.NewClient(*id, software, Version, client.WithBaseURL(*url))
	if err != nil {
		return err
	}
	if *asFile && *out == "-" {
		messages = os.Stderr
		defer func() { messages = os.Stdout }()
	}

	if *history {
		list, err := c.History(context.Background(), *holding, period, *run, *sub, token)
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(messages, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "  RECEIVED\tTYPE\tSUBMISSION\tAMENDS\t")
		for _, x := range list {
			now := ""
			if x.Current {
				now = "← current"
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\t%s\n", x.ReceivedAt.Format("2006-01-02 15:04"), x.ReturnType, x.SubmissionID, x.Amends, now)
		}
		return tw.Flush()
	}

	rec, err := c.Get(context.Background(), *holding, period, *run, *sub, token)
	if err != nil {
		return err
	}
	if rec.Submission == nil {
		return errors.New("the server sent no contents for this return")
	}
	if *interactive {
		if _, err := tea.NewProgram(tui.NewGetModel(rec), tea.WithAltScreen()).Run(); err != nil {
			return err
		}
	} else {
		printRecord(rec)
	}
	if *asFile {
		dest := *out
		if dest == "" {
			dest = formatter.FileName(rec.Submission)
		}
		if err := writeReturn(rec.Submission, dest, os.Stdout); err != nil {
			return err
		}
		if dest != "-" {
			good("Written to %s", dest)
		}
	}
	return nil
}

func printRecord(r *client.Record) {
	header("%s  %s", r.TenantID, r.SubmissionID)
	tw := tabwriter.NewWriter(messages, 0, 0, 2, ' ', 0)
	for _, kv := range tui.Summary(r) {
		fmt.Fprintf(tw, "  %s\t%s\n", kv[0], kv[1])
	}
	tw.Flush()
	say("")
	for _, line := range tui.Contents(r.Submission) {
		say("  %s", strings.TrimRight(line, " "))
	}
	for _, w := range r.Warnings {
		warn("[%s] %s", w.Code, w.Message)
	}
}
