package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var testDay = time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)

const header = `"Datum","Naam / Omschrijving","Rekening","Tegenrekening","Code","Af Bij","Bedrag (EUR)","MutatieSoort","Mededelingen"` + "\n"

func read(t *testing.T, csv string, opts Options) []Transaction {
	t.Helper()
	transactions, err := ReadCSV(strings.NewReader(csv), opts)
	if err != nil {
		t.Fatalf("ReadCSV: %v", err)
	}
	return transactions
}

// TestGolden compares with testdata/sample.ofx, which the original Python
// script (run under Python 3) produced from testdata/sample.csv with -c (amounts with a decimal comma).
func TestGolden(t *testing.T) {
	want, err := os.ReadFile("testdata/sample.ofx")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cfg := config{csvFile: "testdata/sample.csv", dir: dir}
	count, outPath, err := convertFile(cfg, testDay)
	if err != nil {
		t.Fatal(err)
	}
	if count != 8 {
		t.Errorf("count = %d, want 8", count)
	}
	if outPath != filepath.Join(dir, "sample.ofx") {
		t.Errorf("outPath = %q", outPath)
	}
	got, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("output differs from testdata/sample.ofx:\n%s", got)
	}
}

func TestTrnTypeAndAmount(t *testing.T) {
	cases := []struct {
		code, direction, wantType, wantAmt string
	}{
		{"GT", "Af", "PAYMENT", "-1.50"},
		{"BA", "Af", "POS", "-1.50"},
		{"GM", "Af", "ATM", "-1.50"},
		{"IC", "Af", "DIRECTDEBIT", "-1.50"},
		{"ST", "Bij", "DIRECTDEP", "1.50"},
		{"DV", "Bij", "CREDIT", "1.50"},
		{"OV", "Af", "DEBIT", "-1.50"},
		{"VZ", "Bij", "CREDIT", "1.50"},
		{"??", "Bij", "OTHER", "1.50"},
	}
	for _, c := range cases {
		row := `"20160101","n","NL00 A","NL01B","` + c.code + `","` + c.direction + `","1,50","x","m"` + "\n"
		got := read(t, header+row, Options{})[0]
		if got.TrnType != c.wantType || got.TrnAmt != c.wantAmt {
			t.Errorf("%s/%s: got %s %s, want %s %s", c.code, c.direction, got.TrnType, got.TrnAmt, c.wantType, c.wantAmt)
		}
		if got.Account != "NL00A" {
			t.Errorf("account = %q, want NL00A", got.Account)
		}
	}
}

func TestSemicolonFormatWithDateConversion(t *testing.T) {
	csv := "\xef\xbb\xbf" + `"Datum";"Naam / Omschrijving";"Rekening";"Tegenrekening";"Code";"Af Bij";"Bedrag (EUR)";"Mutatiesoort";"Mededelingen";"Saldo na mutatie";"Tag"` + "\n" +
		`"31-12-2023";"Shop, The";"NL00INGB0001234567";"NL01B";"BA";"Af";"1.234,56";"Betaalautomaat";"om 12:34 uur";"10,00";""` + "\n"
	got := read(t, csv, Options{ConvertDate: true})[0]
	want := Transaction{
		Account: "NL00INGB0001234567", TrnType: "POS", DtPosted: "20231231", TrnAmt: "-1234.56",
		FitID: "NL01B202312311234123456", Name: "Shop, The", AccountTo: "NL01B", Memo: "om 12:34 uur",
	}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestEnglishHeaders(t *testing.T) {
	csv := `"Date","Name / Description","Account","Counterparty","Code","Debit/credit","Amount (EUR)","Transaction type","Notifications"` + "\n" +
		`"20240102","Employer","NL00INGB0001234567","NL01B","OV","Credit","100,00","Transfer","Salary"` + "\n" +
		`"20240103","Shop","NL00INGB0001234567","","BA","Debit","5,25","Payment terminal","Card 001"` + "\n"
	got := read(t, csv, Options{})
	want := []Transaction{
		{Account: "NL00INGB0001234567", TrnType: "CREDIT", DtPosted: "20240102", TrnAmt: "100.00",
			FitID: "NL01B2024010210000", Name: "Employer", AccountTo: "NL01B", Memo: "Salary"},
		{Account: "NL00INGB0001234567", TrnType: "POS", DtPosted: "20240103", TrnAmt: "-5.25",
			FitID: "20240103525", Name: "Shop", Memo: "Card 001"},
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestFitIDsAreUnique(t *testing.T) {
	row := `"20160101","n","A","B","GT","Af","1,50","x","m"` + "\n"
	transactions := read(t, header+row+row+row, Options{})
	want := []string{"B20160101150", "B201601011501", "B201601011502"}
	for i, w := range want {
		if transactions[i].FitID != w {
			t.Errorf("FitID[%d] = %q, want %q", i, transactions[i].FitID, w)
		}
	}
}

func TestCollapseSpaces(t *testing.T) {
	cases := map[string]string{
		"a   b    c":   "a b c",
		"  a  b  ":     "a b",
		" untouched ":  " untouched ",
		"single space": "single space",
		"":             "",
	}
	for in, want := range cases {
		if got := collapseSpaces(in); got != want {
			t.Errorf("collapseSpaces(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEscapingAndAccountOrder(t *testing.T) {
	csv := header +
		`"20160103","C&A <shop>","ZZ","B","GT","Af","1.00","x","a & b"` + "\n" +
		`"20160101","n","AA","B","GT","Af","2.00","x","m"` + "\n" +
		`"20160102","n","ZZ","B","GT","Af","3.00","x","m"` + "\n"
	var out bytes.Buffer
	if err := WriteOFX(&out, read(t, csv, Options{}), testDay); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{
		"<NAME>C&amp;A &lt;shop&gt;</NAME>",
		"<MEMO>a &amp; b</MEMO>",
		"<DTSERVER>20261122</DTSERVER>",
		"<DTSTART>20160101</DTSTART>",
		"<DTEND>20160103</DTEND>",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("output lacks %s", want)
		}
	}
	zz, aa := strings.Index(s, "<ACCTID>ZZ</ACCTID>"), strings.Index(s, "<ACCTID>AA</ACCTID>")
	if zz < 0 || aa < 0 || zz > aa {
		t.Errorf("accounts not in order of first appearance (ZZ at %d, AA at %d)", zz, aa)
	}
	if n := strings.Count(s, "<STMTRS>"); n != 2 {
		t.Errorf("%d statements, want 2", n)
	}
}

func TestReadErrors(t *testing.T) {
	cases := map[string]struct {
		csv, want string
	}{
		"empty":          {"", "empty"},
		"missing column": {`"Datum","Code"` + "\n", `"Naam / Omschrijving"`},
		"bad date":       {header + `"01-02-2016","n","A","B","GT","Af","1,50","x","m"` + "\n", "use -b"},
		"impossible day": {header + `"20160231","n","A","B","GT","Af","1,50","x","m"` + "\n", "line 2"},
	}
	for name, c := range cases {
		_, err := ReadCSV(strings.NewReader(c.csv), Options{})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one containing %q", name, err, c.want)
		}
	}
}

func TestParseArgs(t *testing.T) {
	cfg, err := parseArgs([]string{"-c", "in.csv", "--directory", "out", "-b", "--outfile=x.csv"})
	if err != nil {
		t.Fatal(err)
	}
	want := config{csvFile: "in.csv", outFile: "x.csv", dir: "out", opts: Options{ConvertDate: true}}
	if cfg != want {
		t.Errorf("got %+v, want %+v", cfg, want)
	}
	if cfg, _ := parseArgs([]string{"in.csv"}); cfg.dir != "ofx" {
		t.Errorf("default dir = %q, want ofx", cfg.dir)
	}
	for _, args := range [][]string{{}, {"a.csv", "b.csv"}, {"--nope", "a.csv"}} {
		if _, err := parseArgs(args); err == nil {
			t.Errorf("parseArgs(%q): no error", args)
		}
	}
}

func TestOutputName(t *testing.T) {
	cases := []struct{ csvFile, outFile, want string }{
		{"dir/test2.csv", "", "test2.ofx"},
		{"dir/TEST2.CSV", "", "TEST2.OFX"},
		{"dir/export", "", "export.ofx"},
		{"in.csv", "out.csv", "out.ofx"},
		{"in.csv", "january.ofx", "january.ofx"},
		{"in.csv", "january", "january"},
	}
	for _, c := range cases {
		if got := outputName(config{csvFile: c.csvFile, outFile: c.outFile}); got != c.want {
			t.Errorf("outputName(%q, %q) = %q, want %q", c.csvFile, c.outFile, got, c.want)
		}
	}
}

func TestRunExitCodes(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--help"}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "usage:") {
		t.Errorf("--help: code %d, stdout %q", code, stdout.String())
	}
	if code := run([]string{}, &stdout, &stderr); code != 2 {
		t.Errorf("no arguments: code %d, want 2", code)
	}
	if code := run([]string{"-d", t.TempDir(), "testdata/does-not-exist.csv"}, &stdout, &stderr); code != 1 {
		t.Errorf("missing file: code %d, want 1", code)
	}
}
