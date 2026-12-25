package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	receiptedit "github.com/receiptedit/receiptedit-go"
)

const zipAnswer = `{"zip":"98101","state":"Washington","state_code":"WA","rate_pct":10.55,"zip5_rate_pct":10.55,
"rates":[{"combined_rate_pct":10.55,"state_rate_pct":6.5,"county_rate_pct":null,"city_rate_pct":4.05,"special_rate_pct":null,"jurisdiction":"Washington; SEATTLE","share":1}],
"mixed":false,"local_taxes_included":true,"accuracy":"zip_plus_4","accuracy_note":"x","rates_as_of":"2026-12-19","note":"General rate.","sources":[],
"attribution":"Data by ReceiptEdit (https://receiptedit.com). Attribution required."}`

const mixedZipAnswer = `{"zip":"10001","state":"New York","state_code":"NY","rate_pct":8.875,"rates":[
{"combined_rate_pct":8.875,"state_rate_pct":4,"county_rate_pct":4.5,"city_rate_pct":null,"special_rate_pct":0.375,"jurisdiction":"New York City","share":0.8},
{"combined_rate_pct":8,"state_rate_pct":4,"county_rate_pct":4,"city_rate_pct":null,"special_rate_pct":null,"jurisdiction":"Other","share":0.2}],
"mixed":true,"local_taxes_included":true,"accuracy":"zip","rates_as_of":"2026-12-19","attribution":"Data by ReceiptEdit (https://receiptedit.com). Attribution required."}`

const stateAnswer = `{"state":"Washington","state_code":"WA","slug":"washington","nickname":"Evergreen State","state_sales_tax_pct":6.5,"avg_combined_sales_tax_pct":9.57,
"rate_label":"State general rate","rates_as_of":"2026-07-01","grocery_tax_status":"exempt","lodging_taxes":[],"top_cities":["Seattle"],
"source":"https://receiptedit.com/sales-tax/washington","attribution":"Data by ReceiptEdit (https://receiptedit.com). Attribution required."}`

const listAnswer = `{"api":"sales-tax","version":"1","rates_as_of":"2026-07-01","total_states":2,"attribution":"Data by ReceiptEdit (https://receiptedit.com). Attribution required.",
"states":[{"name":"Texas","code":"TX","slug":"texas","state_sales_tax_pct":6.25,"avg_combined_sales_tax_pct":8.2},
{"name":"Washington","code":"WA","slug":"washington","state_sales_tax_pct":6.5,"avg_combined_sales_tax_pct":9.57}]}`

const layoutsAnswer = `{"invoice":[{"id":"classic","name":"Classic invoice","description":"Clean invoice."},{"id":"modern","name":"Modern invoice","description":"Minimal invoice."}],
"receipt":[{"id":"thermal","name":"Thermal receipt","description":"Narrow 80 mm receipt."},{"id":"simple","name":"Simple receipt","description":"Full page."}],
"document_types":{"invoice":["invoice","quote"],"receipt":["receipt","donation_receipt"]},
"languages":[{"code":"en","name":"English"},{"code":"es","name":"Spanish"}],"docs":"https://receiptedit.com/developers"}`

const totalsAnswer = `{"document_type":"receipt","currency":"USD","totals":{"document_type":"receipt","currency":"USD","subtotal":12.25,"discount":0,"tax":1.29,
"taxes":[{"label":"Tax","rate":10.55,"amount":1.29,"taxable_amount":12.25}],"prices_include_tax":false,"shipping":0,"tip":2,"total":15.54,"amount_paid":15.54,"balance_due":0},
"lines":[{"description":"Latte","quantity":2,"unit_price":4.5,"discount":0,"amount":9,"taxes":[]},{"description":"Bagel","quantity":1,"unit_price":3.25,"discount":0,"amount":3.25,"taxes":[]}]}`

const linkAnswer = `{"document_id":"RE-ABC123","download_url":"https://receiptedit.com/api/v1/files/abc.pdf","expires_at":"2026-12-26T10:00:00Z",
"file_name":"receipt-RE-ABC123.pdf","format":"pdf","totals":{"total":15.54,"currency":"USD"},"remaining":299}`

var fakePDF = []byte("%PDF-1.7\nfake receipt\n%%EOF\n")

const testKey = "test-key-not-real"

// call is one request the mock server saw.
type call struct {
	Method string
	Path   string
	Header http.Header
	Body   map[string]any
}

type mock struct {
	t     *testing.T
	mu    sync.Mutex
	calls []call
	srv   *httptest.Server
}

func newMock(t *testing.T) *mock {
	t.Helper()
	m := &mock{t: t}
	m.srv = httptest.NewServer(http.HandlerFunc(m.serve))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *mock) serve(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(r.Body)
	c := call{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone()}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &c.Body); err != nil {
			m.t.Errorf("request body is not JSON: %s", raw)
		}
	}
	m.mu.Lock()
	m.calls = append(m.calls, c)
	m.mu.Unlock()

	jsonAnswer := func(status int, body string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, body)
	}
	switch {
	case r.URL.Path == "/api/v1/sales-tax/zip/98101":
		jsonAnswer(200, zipAnswer)
	case r.URL.Path == "/api/v1/sales-tax/zip/10001":
		jsonAnswer(200, mixedZipAnswer)
	case r.URL.Path == "/api/v1/sales-tax/zip/00000":
		jsonAnswer(404, `{"error":"zip_not_found","message":"No sales tax data for ZIP 00000."}`)
	case r.URL.Path == "/api/v1/sales-tax/wa", r.URL.Path == "/api/v1/sales-tax/new-york":
		jsonAnswer(200, stateAnswer)
	case r.URL.Path == "/api/v1/sales-tax/narnia":
		jsonAnswer(404, `{"error":"state_not_found","message":"Unknown state slug 'narnia'."}`)
	case r.URL.Path == "/api/v1/sales-tax":
		jsonAnswer(200, listAnswer)
	case r.URL.Path == "/api/v1/layouts":
		jsonAnswer(200, layoutsAnswer)
	case strings.HasSuffix(r.URL.Path, "/totals"):
		if c.Body["items"] == nil {
			jsonAnswer(400, `{"error":{"code":"INVALID_INPUT","message":"items is required.","field":"items"}}`)
			return
		}
		jsonAnswer(200, totalsAnswer)
	case r.URL.Path == "/api/v1/receipts", r.URL.Path == "/api/v1/invoices":
		if r.Header.Get("Authorization") != "Bearer "+testKey {
			jsonAnswer(401, `{"error":{"code":"INVALID_KEY","message":"The API key is not valid."}}`)
			return
		}
		if seller, _ := c.Body["seller"].(map[string]any); seller != nil && seller["name"] == "Walmart" {
			jsonAnswer(400, `{"error":{"code":"BRAND_NOT_ALLOWED","message":"Brand names are not allowed.","field":"seller.name"}}`)
			return
		}
		w.Header().Set("X-ReceiptEdit-Document-Id", "RE-ABC123")
		w.Header().Set("X-ReceiptEdit-Total", "15.54 USD")
		w.Header().Set("X-RateLimit-Remaining-Month", "299")
		if c.Body["output"] == "link" {
			jsonAnswer(200, linkAnswer)
			return
		}
		name := "receipt-RE-ABC123.pdf"
		if c.Body["file_name_test"] == "evil" {
			name = "../../evil.pdf"
		}
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		if c.Body["format"] == "png" {
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("\x89PNG fake"))
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Write(fakePDF)
	default:
		jsonAnswer(404, `{"error":{"code":"NOT_FOUND","message":"no route"}}`)
	}
}

func (m *mock) all() []call {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]call(nil), m.calls...)
}

type result struct {
	code   int
	stdout string
	stderr string
}

// runCLI runs the command against the mock server with the given environment.
func runCLI(t *testing.T, m *mock, env map[string]string, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	getenv := func(k string) string {
		if k == "RECEIPTEDIT_BASE_URL" && m != nil && env[k] == "" {
			return m.srv.URL
		}
		return env[k]
	}
	code := run(context.Background(), args, &out, &errOut, getenv)
	return result{code: code, stdout: out.String(), stderr: errOut.String()}
}

var withKey = map[string]string{"RECEIPTEDIT_API_KEY": testKey}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

const receiptBody = `{"seller":{"name":"Corner Cafe"},"items":[{"description":"Latte","quantity":2,"unit_price":4.5}],"tax_rate":10.55}`
const invoiceBody = `{"document_type":"quote","number":"Q-1","seller":{"name":"Northwind Studio"},"items":[{"description":"Design","unit_price":1200}]}`

const helpFirstLine = "ReceiptEdit: free receipt maker and invoice generator. Make receipts at https://receiptedit.com/receipt-maker"

func TestHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}} {
		r := runCLI(t, nil, nil, args...)
		if r.code != 0 || !strings.HasPrefix(r.stdout, helpFirstLine+"\n") {
			t.Fatalf("%v: code %d, stdout %q", args, r.code, r.stdout)
		}
		for _, want := range []string{"tax <zip|state>", "layouts", "totals <file.json>", "receipt <file.json>", "invoice <file.json>", "open", "RECEIPTEDIT_API_KEY", "--json", "--version"} {
			if !strings.Contains(r.stdout, want) {
				t.Errorf("help lacks %q", want)
			}
		}
	}
	r := runCLI(t, nil, nil)
	if r.code != exitUsage || !strings.HasPrefix(r.stderr, helpFirstLine) {
		t.Fatalf("no args: %+v", r)
	}
	for _, cmd := range []string{"tax", "layouts", "totals", "receipt", "invoice", "open"} {
		r := runCLI(t, nil, nil, cmd, "--help")
		if r.code != 0 || !strings.HasPrefix(r.stdout, helpFirstLine+"\n") {
			t.Errorf("%s --help: %+v", cmd, r)
		}
		r = runCLI(t, nil, nil, "help", cmd)
		if r.code != 0 || !strings.Contains(r.stdout, "receiptedit "+cmd) {
			t.Errorf("help %s: %+v", cmd, r)
		}
	}
}

func TestHelpHasNoDashes(t *testing.T) {
	texts := []string{mainHelp, taxHelp, layoutsHelp, totalsHelp, documentHelp, openHelp, receiptExample, invoiceExample}
	for _, s := range texts {
		if strings.ContainsAny(s, "\u2014\u2013") {
			t.Errorf("help text has an em or en dash: %q", s)
		}
	}
}

func TestVersion(t *testing.T) {
	old := version
	version = "1.0.0"
	defer func() { version = old }()
	for _, args := range [][]string{{"--version"}, {"-v"}, {"version"}} {
		r := runCLI(t, nil, nil, args...)
		if r.code != 0 || r.stdout != "receiptedit 1.0.0\n" {
			t.Fatalf("%v: %+v", args, r)
		}
	}
}

func TestUnknownCommand(t *testing.T) {
	r := runCLI(t, nil, nil, "frobnicate")
	if r.code != exitUsage || !strings.Contains(r.stderr, `unknown command "frobnicate"`) {
		t.Fatalf("%+v", r)
	}
}

func TestTaxZip(t *testing.T) {
	m := newMock(t)
	r := runCLI(t, m, withKey, "tax", "98101")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"ZIP 98101, Washington (WA)", "Sales tax rate: 10.55%", "state 6.5% + city 4.05%", "Data by ReceiptEdit", "https://receiptedit.com/receipt-maker"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	calls := m.all()
	if len(calls) != 1 || calls[0].Path != "/api/v1/sales-tax/zip/98101" {
		t.Fatalf("calls %+v", calls)
	}
	if calls[0].Header.Get("Authorization") != "" {
		t.Error("sales tax lookups must not send the key")
	}
	if ua := calls[0].Header.Get("User-Agent"); !strings.Contains(ua, "receiptedit-cli/") || !strings.Contains(ua, "receiptedit-go/") {
		t.Errorf("User-Agent %q", ua)
	}

	r = runCLI(t, m, nil, "--json", "tax", "98101")
	var z map[string]any
	if r.code != 0 || json.Unmarshal([]byte(r.stdout), &z) != nil || z["rate_pct"] != 10.55 {
		t.Fatalf("json: %+v", r)
	}
	// --json after the argument works too.
	r = runCLI(t, m, nil, "tax", "98101", "--json")
	if r.code != 0 || !json.Valid([]byte(r.stdout)) {
		t.Fatalf("json after arg: %+v", r)
	}
}

func TestTaxMixedZip(t *testing.T) {
	m := newMock(t)
	r := runCLI(t, m, nil, "tax", "10001")
	if r.code != 0 || !strings.Contains(r.stdout, "Parts of this ZIP have different rates") || !strings.Contains(r.stdout, "New York City (80% of the ZIP)") || !strings.Contains(r.stdout, "state 4% + county 4.5% + special 0.375%") {
		t.Fatalf("%+v", r)
	}
}

func TestTaxZipErrors(t *testing.T) {
	m := newMock(t)
	r := runCLI(t, m, nil, "tax", "00000")
	if r.code != exitError || !strings.Contains(r.stderr, "ZIP_NOT_FOUND") {
		t.Fatalf("%+v", r)
	}
	// A badly formed ZIP is refused before any request.
	before := len(m.all())
	r = runCLI(t, m, nil, "tax", "9810")
	if r.code != exitError || !strings.Contains(r.stderr, "INVALID_INPUT") || len(m.all()) != before {
		t.Fatalf("%+v", r)
	}
}

func TestTaxState(t *testing.T) {
	m := newMock(t)
	r := runCLI(t, m, nil, "tax", "WA")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Washington (WA), the Evergreen State", "State sales tax: 6.5%", "Average combined rate with local taxes: 9.57%", "Groceries: exempt", "https://receiptedit.com/sales-tax/washington"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	// Unquoted state names with a space are joined.
	r = runCLI(t, m, nil, "tax", "New", "York")
	calls := m.all()
	if r.code != 0 || calls[len(calls)-1].Path != "/api/v1/sales-tax/new-york" {
		t.Fatalf("%+v %+v", r, calls)
	}
}

func TestTaxStateNotFound(t *testing.T) {
	m := newMock(t)
	r := runCLI(t, m, nil, "tax", "Narnia")
	if r.code != exitError || !strings.Contains(r.stderr, "STATE_NOT_FOUND") || !strings.Contains(r.stderr, "WA, Texas or new-york") {
		t.Fatalf("%+v", r)
	}
	r = runCLI(t, m, nil, "tax", "Narnia", "--json")
	var e struct {
		Error struct {
			Code   string `json:"code"`
			Status int    `json:"status"`
		} `json:"error"`
	}
	if r.code != exitError || json.Unmarshal([]byte(r.stderr), &e) != nil || e.Error.Code != "STATE_NOT_FOUND" || e.Error.Status != 404 {
		t.Fatalf("%+v", r)
	}
}

func TestTaxList(t *testing.T) {
	m := newMock(t)
	r := runCLI(t, m, nil, "tax")
	if r.code != 0 || !strings.Contains(r.stdout, "US sales tax rates, 2 states") || !strings.Contains(r.stdout, "WA") || !strings.Contains(r.stdout, "9.57%") {
		t.Fatalf("%+v", r)
	}
}

func TestLayouts(t *testing.T) {
	m := newMock(t)
	r := runCLI(t, m, nil, "layouts")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if strings.Index(r.stdout, "Receipt layouts") > strings.Index(r.stdout, "Invoice layouts") {
		t.Error("receipt layouts should come first")
	}
	for _, want := range []string{"thermal", "classic", "Receipt document types: receipt, donation_receipt", "Languages: en English, es Spanish"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	r = runCLI(t, m, nil, "layouts", "--json")
	var l map[string]any
	if r.code != 0 || json.Unmarshal([]byte(r.stdout), &l) != nil || l["receipt"] == nil {
		t.Fatalf("%+v", r)
	}
	r = runCLI(t, m, nil, "layouts", "extra")
	if r.code != exitUsage {
		t.Fatalf("%+v", r)
	}
}

func TestTotals(t *testing.T) {
	m := newMock(t)
	rf := writeFile(t, "receipt.json", receiptBody)
	r := runCLI(t, m, nil, "totals", rf)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Receipt totals (USD)", "Latte  2 x 4.50", "Subtotal", "12.25", "Tax 10.55%", "Tip", "15.54"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	calls := m.all()
	if calls[0].Path != "/api/v1/receipts/totals" || calls[0].Header.Get("Authorization") != "" {
		t.Fatalf("calls %+v", calls)
	}

	inv := writeFile(t, "quote.json", invoiceBody)
	if r := runCLI(t, m, nil, "totals", inv); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := m.all()[1].Path; got != "/api/v1/invoices/totals" {
		t.Fatalf("quote went to %s", got)
	}
	if r := runCLI(t, m, nil, "totals", "--type", "invoice", rf); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := m.all()[2].Path; got != "/api/v1/invoices/totals" {
		t.Fatalf("--type invoice went to %s", got)
	}

	r = runCLI(t, m, nil, "totals", rf, "--json")
	if r.code != 0 || !json.Valid([]byte(r.stdout)) || !strings.Contains(r.stdout, `"total": 15.54`) {
		t.Fatalf("%+v", r)
	}
}

func TestTotalsFromStdin(t *testing.T) {
	m := newMock(t)
	old := stdin
	stdin = strings.NewReader("\xef\xbb\xbf" + receiptBody)
	defer func() { stdin = old }()
	r := runCLI(t, m, nil, "totals", "-")
	if r.code != 0 || m.all()[0].Body["tax_rate"] != 10.55 {
		t.Fatalf("%+v", r)
	}
}

func TestTotalsInputErrors(t *testing.T) {
	m := newMock(t)
	if r := runCLI(t, m, nil, "totals"); r.code != exitUsage {
		t.Fatalf("no file: %+v", r)
	}
	if r := runCLI(t, m, nil, "totals", filepath.Join(t.TempDir(), "missing.json")); r.code != exitUsage {
		t.Fatalf("missing file: %+v", r)
	}
	if r := runCLI(t, m, nil, "totals", writeFile(t, "bad.json", "[1,2]")); r.code != exitUsage || !strings.Contains(r.stderr, "not a JSON object") {
		t.Fatalf("array: %+v", r)
	}
	if r := runCLI(t, m, nil, "totals", "--type", "bill", writeFile(t, "a.json", receiptBody)); r.code != exitUsage {
		t.Fatalf("bad type: %+v", r)
	}
	r := runCLI(t, m, nil, "totals", writeFile(t, "noitems.json", `{"seller":{"name":"A"}}`))
	if r.code != exitError || !strings.Contains(r.stderr, "INVALID_INPUT") || !strings.Contains(r.stderr, "[field items]") {
		t.Fatalf("api error: %+v", r)
	}
	if len(m.all()) != 1 {
		t.Fatalf("only the last call should reach the API, got %d", len(m.all()))
	}
}

func TestReceiptNeedsKey(t *testing.T) {
	m := newMock(t)
	r := runCLI(t, m, nil, "receipt", writeFile(t, "r.json", receiptBody))
	if r.code != exitError || !strings.Contains(r.stderr, "KEY_REQUIRED") || !strings.Contains(r.stderr, "https://receiptedit.com/account/developer") || !strings.Contains(r.stderr, "https://receiptedit.com/receipt-maker") {
		t.Fatalf("%+v", r)
	}
	if len(m.all()) != 0 {
		t.Fatal("no request should be sent without a key")
	}
}

func TestReceiptFile(t *testing.T) {
	m := newMock(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "out.pdf")
	// Flags after the file name work.
	r := runCLI(t, m, withKey, "receipt", writeFile(t, "r.json", receiptBody), "-o", out)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	data, err := os.ReadFile(out)
	if err != nil || !bytes.Equal(data, fakePDF) {
		t.Fatalf("saved file %q %v", data, err)
	}
	for _, want := range []string{"Saved " + out, "application/pdf", "Document ID: RE-ABC123", "Total: 15.54 USD", "Documents left this month: 299"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	c := m.all()[0]
	if c.Path != "/api/v1/receipts" || c.Header.Get("Authorization") != "Bearer "+testKey || c.Body["output"] != "file" || c.Header.Get("Idempotency-Key") == "" {
		t.Fatalf("call %+v", c)
	}
	if strings.Contains(r.stdout+r.stderr, testKey) {
		t.Fatal("the key must never be printed")
	}
}

func TestReceiptPNGAndStdout(t *testing.T) {
	m := newMock(t)
	body := writeFile(t, "r.json", receiptBody)
	out := filepath.Join(t.TempDir(), "r.png")
	if r := runCLI(t, m, withKey, "receipt", "-o", out, body); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if m.all()[0].Body["format"] != "png" {
		t.Fatalf("-o x.png should ask for png: %+v", m.all()[0].Body)
	}
	r := runCLI(t, m, withKey, "receipt", body, "-o", "-")
	if r.code != 0 || r.stdout != string(fakePDF) {
		t.Fatalf("stdout: %+v", r)
	}
	r = runCLI(t, m, withKey, "receipt", body, "--format", "gif")
	if r.code != exitUsage {
		t.Fatalf("bad format: %+v", r)
	}
	r = runCLI(t, m, withKey, "receipt", body, "--link", "-o", "x.pdf")
	if r.code != exitUsage {
		t.Fatalf("link and -o: %+v", r)
	}
}

func TestReceiptDefaultFileName(t *testing.T) {
	m := newMock(t)
	dir := t.TempDir()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	body := writeFile(t, "r.json", `{"seller":{"name":"Cafe"},"items":[{"description":"Tea","unit_price":2}],"file_name_test":"evil"}`)
	r := runCLI(t, m, withKey, "receipt", body)
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	// The API's file name never escapes the current folder.
	if _, err := os.Stat(filepath.Join(dir, "evil.pdf")); err != nil {
		t.Fatalf("expected evil.pdf in the current folder: %v\n%s", err, r.stdout)
	}
}

func TestDefaultFileName(t *testing.T) {
	cases := []struct {
		name, ctype, id, want string
	}{
		{"receipt-1.pdf", "application/pdf", "", "receipt-1.pdf"},
		{"../../x.pdf", "application/pdf", "", "x.pdf"},
		{`..\..\y.pdf`, "application/pdf", "", "y.pdf"},
		{"", "image/png", "RE-1", "receipt-RE-1.png"},
		{"", "application/xml", "", "receipt.xml"},
		{"", "application/pdf", "../RE-2", "receipt-RE-2.pdf"},
	}
	for _, tc := range cases {
		got := defaultFileName("receipt", &receiptedit.Document{FileName: tc.name, ContentType: tc.ctype, DocumentID: tc.id})
		if got != tc.want {
			t.Errorf("%+v: got %q", tc, got)
		}
	}
}

func TestInvoiceLinkAndIdempotencyKey(t *testing.T) {
	m := newMock(t)
	body := writeFile(t, "q.json", invoiceBody)
	r := runCLI(t, m, withKey, "invoice", body, "--link", "--idempotency-key", "order-42")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Download (works for 24 hours): https://receiptedit.com/api/v1/files/abc.pdf", "Document ID: RE-ABC123", "Documents left this month: 299", "Expires: 2026-12-26T10:00:00Z"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("output lacks %q:\n%s", want, r.stdout)
		}
	}
	c := m.all()[0]
	if c.Path != "/api/v1/invoices" || c.Body["output"] != "link" || c.Header.Get("Idempotency-Key") != "order-42" || c.Body["document_type"] != "quote" {
		t.Fatalf("call %+v", c)
	}
	r = runCLI(t, m, withKey, "--json", "invoice", body, "--link")
	var l map[string]any
	if r.code != 0 || json.Unmarshal([]byte(r.stdout), &l) != nil || l["download_url"] == nil {
		t.Fatalf("%+v", r)
	}
}

func TestInvoiceFileJSON(t *testing.T) {
	m := newMock(t)
	out := filepath.Join(t.TempDir(), "inv.pdf")
	r := runCLI(t, m, withKey, "invoice", writeFile(t, "q.json", invoiceBody), "--output", out, "--json")
	var v map[string]any
	if r.code != 0 || json.Unmarshal([]byte(r.stdout), &v) != nil || v["file"] != out || v["remaining_month"] != float64(299) || v["bytes"] != float64(len(fakePDF)) {
		t.Fatalf("%+v", r)
	}
}

func TestDocumentAPIErrors(t *testing.T) {
	m := newMock(t)
	r := runCLI(t, m, map[string]string{"RECEIPTEDIT_API_KEY": "wrong"}, "receipt", writeFile(t, "r.json", receiptBody))
	if r.code != exitError || !strings.Contains(r.stderr, "INVALID_KEY") || !strings.Contains(r.stderr, "Check RECEIPTEDIT_API_KEY") {
		t.Fatalf("%+v", r)
	}
	r = runCLI(t, m, withKey, "receipt", writeFile(t, "w.json", `{"seller":{"name":"Walmart"},"items":[{"description":"x","unit_price":1}]}`))
	if r.code != exitError || !strings.Contains(r.stderr, "BRAND_NOT_ALLOWED") || !strings.Contains(r.stderr, "[field seller.name]") {
		t.Fatalf("%+v", r)
	}
}

func TestOpen(t *testing.T) {
	var opened []string
	old := openURL
	openURL = func(link string) error { opened = append(opened, link); return nil }
	defer func() { openURL = old }()

	r := runCLI(t, nil, nil, "open")
	if r.code != 0 || len(opened) != 1 || opened[0] != "https://receiptedit.com/receipt-maker" {
		t.Fatalf("%+v %v", r, opened)
	}
	runCLI(t, nil, nil, "open", "invoice")
	runCLI(t, nil, nil, "open", "developers")
	if opened[1] != "https://receiptedit.com/invoice-generator" || opened[2] != "https://receiptedit.com/developers" {
		t.Fatalf("%v", opened)
	}
	r = runCLI(t, nil, nil, "open", "--print")
	if r.code != 0 || r.stdout != "https://receiptedit.com/receipt-maker\n" || len(opened) != 3 {
		t.Fatalf("--print opened a browser: %+v", r)
	}
	if r := runCLI(t, nil, nil, "open", "nowhere"); r.code != exitUsage {
		t.Fatalf("%+v", r)
	}
}
