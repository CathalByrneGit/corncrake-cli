# corncrake-cli

Turns a payroll or expenses export into a statutory return. It maps your
columns, checks every row, works out the figures, and writes the agency's file or
sends the return to a [Corncrake](https://github.com/CathalByrneGit/corncrake) server.

> Independent open-source project. Not affiliated with or endorsed by the CSO,
> Revenue or any government department. Check the output against the agency's
> own guidance before filing.

| `--tenant` | Return | Output |
|---|---|---|
| `cso-ehecs` (default) | CSO Earnings, Hours and Employment Costs Survey | XML, totals only |
| `revenue-err` | Revenue Enhanced Reporting Requirements | JSON for ROS file upload |
| `ie-gender-pay-gap` | Gender pay gap figures | JSON report, percentages only |

Input can be CSV, TSV or `.xlsx` (first visible sheet).

## Install

```bash
go install github.com/CathalByrneGit/corncrake-cli@latest
```

## Use

```bash
# 1. Match columns to fields. Check the result; fix with --set or --interactive.
corncrake-cli map payroll.xlsx --set BasicPay=salary_q1

# 2. Fill in what payroll does not hold: company, contact, vacancies.
corncrake-cli inputs

# 3. Check.
corncrake-cli validate payroll.xlsx --holding EN0038909 --period 2026-Q1 --inputs inputs.json

# 4. Write the file, to upload yourself.
corncrake-cli export payroll.xlsx --holding EN0038909 --period 2026-Q1 --inputs inputs.json
```

EHECS needs one row per employment for the quarter. Headcounts come from start and
leaving dates; without those columns, put the headcounts in `inputs.json`.

`corncrake-cli tenants --verbose` lists every field. `--help` works on each command.

### Sending to a Corncrake server

CSO and Revenue do not run one; this is for a server you or your provider runs.

```bash
export CORNCRAKE_API_URL=https://returns.example.ie/corncrake/v1
export CORNCRAKE_TOKEN=...
corncrake-cli submit payroll.xlsx --holding EN0038909 --period 2026-Q1 --inputs inputs.json

# correct it later
corncrake-cli submit fixed.xlsx ... --amends <submission ID>

# read it back, or see the original and its amendments
corncrake-cli get --holding EN0038909 --period 2026-Q1 --run <run> --submission <ID> [--history]
```

If a send is cut off, the message gives the `--submission-id` and `--run` to
repeat. Using them again cannot file the return twice.

### Good to know

- Columns are found by name, so their order does not matter.
- A cell that cannot be read (`N/A`, `15.250,00`) stops the return and names the line.
- For EHECS and gender pay gap, rows are added up on your computer and never sent.
- Exported files can be read only by you. ERR files contain PPSNs.
- Exit code 0 means success, 1 means a problem.

## Moving from version 1

`--quarter 1 --year 2026` still works; `--period 2026-Q1` is the same. Make a new
mapping file: some EHECS fields have changed, and PPSN is no longer used. `submit`
and `get` need a server address.

## Tests

```bash
go test ./...
scripts/e2e.sh ../corncrake   # the real command line against the real server
```

## Licence

MIT
