// corncrake-cli maps, checks, exports and submits statutory returns.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/pflag"

	_ "github.com/CathalByrneGit/corncrake-sdk/tenants/all"

	"github.com/CathalByrneGit/corncrake-cli/cmd"
)

const usage = `corncrake-cli — map, check, export and submit statutory returns

USAGE
  corncrake-cli <command> [flags]

COMMANDS
  tenants   List the returns it can prepare, and the columns each one needs
  map       Match a file's columns to a return's fields; save the mapping
  inputs    Write a file to fill in with details payroll does not hold
  validate  Check a file and report every problem
  export    Write the agency's own file, to upload yourself
  submit    Send the return to a Corncrake server
  get       Read a return back from the server

Files can be CSV, TSV or .xlsx. Add --help to any command for its flags.

EXAMPLE
  corncrake-cli map payroll.xlsx --tenant cso-ehecs
  corncrake-cli inputs --tenant cso-ehecs
  corncrake-cli validate payroll.xlsx --holding EN0038909 --period 2026-Q1 --inputs inputs.json
  corncrake-cli export   payroll.xlsx --holding EN0038909 --period 2026-Q1 --inputs inputs.json
`

func main() {
	if len(os.Args) < 2 {
		fmt.Print(usage)
		os.Exit(1)
	}
	commands := map[string]func([]string) error{
		"tenants": cmd.RunTenants, "map": cmd.RunMap, "inputs": cmd.RunInputs, "validate": cmd.RunValidate,
		"export": cmd.RunExport, "submit": cmd.RunSubmit, "get": cmd.RunGet,
	}
	name, args := os.Args[1], os.Args[2:]
	switch name {
	case "version", "--version", "-v":
		fmt.Println("corncrake-cli", cmd.Version)
		return
	case "help", "--help", "-h":
		fmt.Print(usage)
		return
	}
	run, ok := commands[name]
	if !ok {
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", name, usage)
		os.Exit(1)
	}
	if err := run(args); err != nil && !errors.Is(err, pflag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
