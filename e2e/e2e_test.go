// Package e2e runs the real command line against the real server.
//
// Set CORNCRAKE_CLI and CORNCRAKE_API to the two built programs. Without them
// the test is skipped. scripts/e2e.sh builds both and runs it.
package e2e

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const secret = "an-end-to-end-test-secret-of-good-length"

func token(holding string, tenants string) string {
	enc := base64.RawURLEncoding.EncodeToString
	msg := enc([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." +
		enc([]byte(fmt.Sprintf(`{"holdingNumber":%q,"tenants":[%s],"exp":%d}`, holding, tenants, time.Now().Add(time.Hour).Unix())))
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(msg))
	return msg + "." + enc(m.Sum(nil))
}

func TestCommandLineToServerAndBack(t *testing.T) {
	cli, api := os.Getenv("CORNCRAKE_CLI"), os.Getenv("CORNCRAKE_API")
	if cli == "" || api == "" {
		t.Skip("set CORNCRAKE_CLI and CORNCRAKE_API, or run scripts/e2e.sh")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := fmt.Sprint(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	srv := exec.Command(api)
	srv.Env = []string{"APP_ENV=development", "PORT=" + port, "JWT_SECRET=" + secret}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Process.Kill()
	url := "http://127.0.0.1:" + port + "/corncrake/v1"
	for i := 0; ; i++ {
		if r, err := http.Get(url + "/health"); err == nil {
			r.Body.Close()
			break
		} else if i > 50 {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}

	dir := t.TempDir()
	write := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(ok bool, tok string, args ...string) string {
		t.Helper()
		c := exec.Command(cli, args...)
		c.Dir = dir
		c.Env = append(os.Environ(), "CORNCRAKE_API_URL="+url, "CORNCRAKE_TOKEN="+tok, "NO_PROXY=127.0.0.1")
		out, err := c.CombinedOutput()
		if (err == nil) != ok {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	ids := func(out string) (id, ref string) {
		t.Helper()
		m := regexp.MustCompile(`Submission ID\s+(\S+)\s+Run reference\s+(\S+)`).FindStringSubmatch(out)
		if m == nil {
			t.Fatalf("no receipt in:\n%s", out)
		}
		return m[1], m[2]
	}
	has := func(out string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(out, w) {
				t.Errorf("missing %q in:\n%s", w, out)
			}
		}
	}

	// EHECS: map, send, retry, amend, read back.
	const head = "name,basic_pay,emp_ref,hire_date,end_date,occ_code,contract_type,hours_worked,employer_prsi\n"
	write("q1.csv", head+"Aoife,14000,E1,2019-04-01,,4,FT,480,1967.25\n")
	write("q1b.csv", head+"Aoife,15000,E1,2019-04-01,,4,FT,480,1967.25\n")
	tok := token("EN0038909", `"cso-ehecs"`)
	who := []string{"--holding", "EN0038909", "--period", "2026-Q1"}
	with := func(a ...string) []string { return append(a, who...) }
	run(true, tok, "map", "q1.csv")
	id, ref := ids(run(true, tok, with("submit", "q1.csv")...))
	has(run(true, tok, with("submit", "q1.csv", "--submission-id", id, "--run", ref)...), "already had this return")
	has(run(false, tok, with("submit", "q1b.csv", "--submission-id", id, "--run", ref)...), "SUBMISSION_ID_REUSED")
	id2, ref2 := ids(run(true, tok, with("submit", "q1b.csv", "--amends", id)...))
	has(run(true, tok, with("get", "--run", ref2, "--submission", id2, "--history")...), id, id2, "← current")
	has(run(true, tok, with("get", "--run", ref, "--submission", id, "--xml", "--xml-out", "back.xml")...), "RegWgFtCl", "14000")
	// What the server gives back is what export writes.
	run(true, tok, with("export", "q1.csv", "--out", "local.xml")...)
	back, _ := os.ReadFile(filepath.Join(dir, "back.xml"))
	local, _ := os.ReadFile(filepath.Join(dir, "local.xml"))
	if len(local) == 0 || string(back) != string(local) {
		t.Errorf("files differ:\n%s\n%s", back, local)
	}

	// Another employer, and a token for another tenant, get nothing.
	has(run(false, token("EN9999999", `"cso-ehecs"`), with("get", "--run", ref, "--submission", id)...), "FORBIDDEN")
	has(run(false, token("EN0038909", `"revenue-err"`), with("get", "--run", ref, "--submission", id)...), "TENANT_NOT_ALLOWED")

	// ERR: individual payments.
	write("err.csv", "line_id,ppsn,employment_id,first_name,surname,category,expense_type,pay_date,amount\nL1,1234567X,1,Alpha,Bloggs,Travel and Subsistence,Travel vouched,13/01/2026,100.70\n")
	tok = token("1234567T", `"revenue-err","ie-gender-pay-gap"`)
	run(true, tok, "map", "err.csv", "--tenant", "revenue-err", "--out", "err.json")
	id, ref = ids(run(true, tok, "submit", "err.csv", "--mapping", "err.json", "--holding", "1234567T", "--period", "2026"))
	has(run(true, tok, "get", "--tenant", "revenue-err", "--holding", "1234567T", "--period", "2026", "--run", ref, "--submission", id), "TRAVEL_VOUCHED", "100.7")

	// Gender pay gap: percentages only.
	var b strings.Builder
	b.WriteString("employee_ref,gender,ordinary_pay,bonus,working_hours,part_time,temporary,bik\n")
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&b, "P%d,%s,%d,%d,1950,no,no,no\n", i, []string{"M", "F"}[i%2], 40000+i*100, i%3*500)
	}
	write("gpg.csv", b.String())
	write("gpg-in.json", `{"info":{"SnapshotDate":"2026-06-15"}}`)
	run(true, tok, "map", "gpg.csv", "--tenant", "ie-gender-pay-gap", "--out", "gpg.json")
	gpg := []string{"--mapping", "gpg.json", "--holding", "1234567T", "--period", "2026", "--inputs", "gpg-in.json"}
	id, ref = ids(run(true, tok, append([]string{"submit", "gpg.csv"}, gpg...)...))
	out := run(true, tok, "get", "--tenant", "ie-gender-pay-gap", "--holding", "1234567T", "--period", "2026", "--run", ref, "--submission", id)
	has(out, "MeanHourlyGap", "QuartileUpperMalePct")
	if strings.Contains(out, "P59") {
		t.Error("an employee reference reached the server")
	}
}
