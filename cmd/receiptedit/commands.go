package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"

	receiptedit "github.com/receiptedit/receiptedit-go"
)

// stdin is read when a body file is "-". Tests replace it.
var stdin io.Reader = os.Stdin

const taxHelp = `ReceiptEdit: free receipt maker and invoice generator. Make receipts at https://receiptedit.com/receipt-maker

Usage:
  receiptedit tax <zip>      Combined state and local rate for a US ZIP code (98101 or 98101-2034)
  receiptedit tax <state>    State rate and guide, by code (WA), name ("New York") or slug (new-york)
  receiptedit tax            All 50 states with base and average combined rates

No key needed. Data by ReceiptEdit (https://receiptedit.com).

Flags:
  --json    Print the API answer as JSON
`

const layoutsHelp = `ReceiptEdit: free receipt maker and invoice generator. Make receipts at https://receiptedit.com/receipt-maker

Usage:
  receiptedit layouts

Lists the receipt and invoice layouts, document types and languages. No key needed.

Flags:
  --json    Print the API answer as JSON
`

const totalsHelp = `ReceiptEdit: free receipt maker and invoice generator. Make receipts at https://receiptedit.com/receipt-maker

Usage:
  receiptedit totals <file.json> [--type receipt|invoice]

Works out the subtotal, discounts, taxes and total of a receipt or invoice
body without making a file. It runs the same input checks as making the
document, so it is a free way to test a body. No key needed. Use - to read
the body from standard input.

Flags:
  --type    receipt or invoice. By default the document_type in the file
            decides (invoice, quote, estimate, proforma, credit_note,
            purchase_order and packing_slip are invoices); otherwise receipt.
  --json    Print the API answer as JSON

Body fields: https://receiptedit.com/api/v1/openapi.json
`

const documentHelp = `ReceiptEdit: free receipt maker and invoice generator. Make receipts at https://receiptedit.com/receipt-maker

Usage:
  receiptedit %[1]s <file.json> [-o out.pdf] [--link] [flags]

Makes a %[1]s from a JSON body. Needs RECEIPTEDIT_API_KEY (get a free key at
https://receiptedit.com/account/developer). Use - to read the body from
standard input.%[2]s

Flags:
  -o, --output <path>        Where to save the file (default: the file name the API
                             sends). Use - to write the file to standard output.
  --link                     Print a download link (works for 24 hours) instead of
                             saving a file
  --format pdf|png           File format (default pdf, or png when -o ends in .png)
  --idempotency-key <key>    Your own unique key, for example an order number. The
                             same key and body return the same document for 24 hours.
  --json                     Print the result as JSON

Example body (%[3]s):
%[4]s
Body fields: https://receiptedit.com/api/v1/openapi.json
Make one in your browser instead: %[5]s
`

const receiptExample = `  {
    "seller": {"name": "Corner Cafe", "address": "5 Pike Street\nSeattle, WA 98101"},
    "items": [{"description": "Latte", "quantity": 2, "unit_price": 4.5}],
    "tax_rate": 10.55,
    "payment_method": "Card"
  }
`

const invoiceExample = `  {
    "number": "INV-1001",
    "seller": {"name": "Northwind Studio", "email": "billing@northwind.example"},
    "buyer": {"name": "Contoso Ltd"},
    "items": [{"description": "Website design", "quantity": 1, "unit_price": 1200}],
    "tax_rate": 8.25,
    "due_date": "2027-01-31"
  }
`

const openHelp = `ReceiptEdit: free receipt maker and invoice generator. Make receipts at https://receiptedit.com/receipt-maker

Usage:
  receiptedit open [maker|invoice|developers] [--print]

Opens a ReceiptEdit page in your default browser:
  maker        https://receiptedit.com/receipt-maker (default)
  invoice      https://receiptedit.com/invoice-generator
  developers   https://receiptedit.com/developers

Flags:
  --print   Print the link only, do not open a browser
  --json    Print the link as JSON
`

// newFlags makes a flag set for one command with the shared --json flag.
func (c *cli) newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&c.json, "json", c.json, "print JSON")
	return fs
}

// parse parses flags that can come before, between or after the
// positional arguments. It returns the positional arguments, or a status
// code when the command should stop (help or a usage error).
func (c *cli) parse(fs *flag.FlagSet, args []string, help string) ([]string, int, bool) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				fmt.Fprint(c.stdout, help)
				return nil, exitOK, false
			}
			return nil, c.usageError(fs.Name(), "%s", err), false
		}
		args = fs.Args()
		if len(args) == 0 {
			return positional, 0, true
		}
		positional = append(positional, args[0])
		args = args[1:]
	}
}

func writeJSON(w io.Writer, v any) {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func pct(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) + "%" }

func (c *cli) tax(args []string) int {
	fs := c.newFlags("tax")
	pos, code, ok := c.parse(fs, args, taxHelp)
	if !ok {
		return code
	}
	client := c.client()
	query := strings.TrimSpace(strings.Join(pos, " "))
	switch {
	case query == "":
		index, err := client.SalesTax.List(c.ctx)
		if err != nil {
			return c.fail(err)
		}
		if c.json {
			writeJSON(c.stdout, index)
			return exitOK
		}
		fmt.Fprintf(c.stdout, "US sales tax rates, %d states (as of %s)\n\n", index.TotalStates, index.RatesAsOf)
		tw := tabwriter.NewWriter(c.stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "CODE\tSTATE\tSTATE RATE\tAVG COMBINED")
		for _, s := range index.States {
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", s.Code, s.Name, pct(s.StateSalesTaxPct), pct(s.AvgCombinedSalesTaxPct))
		}
		tw.Flush()
		fmt.Fprintf(c.stdout, "\n%s\nFor a ZIP code rate: receiptedit tax 98101\n", index.Attribution)
		return exitOK
	case query[0] >= '0' && query[0] <= '9':
		z, err := client.SalesTax.Zip(c.ctx, query)
		if err != nil {
			return c.fail(err)
		}
		if c.json {
			writeJSON(c.stdout, z)
			return exitOK
		}
		c.printZip(z)
		return exitOK
	default:
		s, err := client.SalesTax.Get(c.ctx, query)
		if err != nil {
			return c.fail(err)
		}
		if c.json {
			writeJSON(c.stdout, s)
			return exitOK
		}
		c.printState(s)
		return exitOK
	}
}

func ratePartsLine(r receiptedit.ZipSalesTaxRate) string {
	parts := []string{"state " + pct(r.StateRatePct)}
	add := func(label string, v *float64) {
		if v != nil && *v != 0 {
			parts = append(parts, label+" "+pct(*v))
		}
	}
	add("county", r.CountyRatePct)
	add("city", r.CityRatePct)
	add("special", r.SpecialRatePct)
	add("local", r.LocalRatePct)
	return strings.Join(parts, " + ")
}

func (c *cli) printZip(z *receiptedit.ZipSalesTax) {
	w := c.stdout
	fmt.Fprintf(w, "ZIP %s, %s (%s)\n", z.Zip, z.State, z.StateCode)
	fmt.Fprintf(w, "Sales tax rate: %s\n", pct(z.RatePct))
	if z.Mixed {
		fmt.Fprintln(w, "Parts of this ZIP have different rates:")
		for _, r := range z.Rates {
			share := ""
			if r.Share != nil {
				share = fmt.Sprintf(" (%s of the ZIP)", pct(round2(*r.Share*100)))
			}
			fmt.Fprintf(w, "  %s  %s%s\n    %s\n", pct(r.CombinedRatePct), r.Jurisdiction, share, ratePartsLine(r))
		}
	} else if len(z.Rates) > 0 {
		r := z.Rates[0]
		fmt.Fprintf(w, "  %s\n", ratePartsLine(r))
		if r.Jurisdiction != "" {
			fmt.Fprintf(w, "  Area: %s\n", r.Jurisdiction)
		}
	}
	if !z.LocalTaxesIncluded && z.AvgCombinedSalesTaxPct != nil {
		fmt.Fprintf(w, "Local taxes not included. State average combined rate: %s\n", pct(*z.AvgCombinedSalesTaxPct))
	}
	if z.Accuracy != "" {
		fmt.Fprintf(w, "Accuracy: %s\n", z.Accuracy)
	}
	if z.RatesAsOf != "" {
		fmt.Fprintf(w, "Rates as of %s\n", z.RatesAsOf)
	}
	if z.Note != "" {
		fmt.Fprintf(w, "Note: %s\n", z.Note)
	}
	if z.Attribution != "" {
		fmt.Fprintln(w, z.Attribution)
	}
	fmt.Fprintf(w, "Make a receipt with this rate: %s\n", receiptMakerURL)
}

func (c *cli) printState(s *receiptedit.SalesTaxState) {
	w := c.stdout
	name := fmt.Sprintf("%s (%s)", s.State, s.StateCode)
	if s.Nickname != "" {
		name += ", the " + s.Nickname
	}
	fmt.Fprintln(w, name)
	label := ""
	if s.RateLabel != "" {
		label = " (" + s.RateLabel + ")"
	}
	fmt.Fprintf(w, "State sales tax: %s%s\n", pct(s.StateSalesTaxPct), label)
	fmt.Fprintf(w, "Average combined rate with local taxes: %s\n", pct(s.AvgCombinedSalesTaxPct))
	if s.GroceryTaxStatus != "" {
		fmt.Fprintf(w, "Groceries: %s\n", strings.ReplaceAll(s.GroceryTaxStatus, "_", " "))
	}
	if s.RatesAsOf != "" {
		fmt.Fprintf(w, "Rates as of %s\n", s.RatesAsOf)
	}
	if s.Source != "" {
		fmt.Fprintf(w, "Guide: %s\n", s.Source)
	}
	if s.Attribution != "" {
		fmt.Fprintln(w, s.Attribution)
	}
	fmt.Fprintf(w, "For a ZIP code rate: receiptedit tax 98101\n")
}

func round2(v float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(v, 'f', 2, 64), 64)
	return r
}

func (c *cli) layouts(args []string) int {
	fs := c.newFlags("layouts")
	pos, code, ok := c.parse(fs, args, layoutsHelp)
	if !ok {
		return code
	}
	if len(pos) > 0 {
		return c.usageError("layouts", "unexpected argument %q", pos[0])
	}
	l, err := c.client().Layouts(c.ctx)
	if err != nil {
		return c.fail(err)
	}
	if c.json {
		writeJSON(c.stdout, l)
		return exitOK
	}
	w := c.stdout
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "Receipt layouts:")
	for _, x := range l.Receipt {
		fmt.Fprintf(tw, "  %s\t%s: %s\n", x.ID, x.Name, x.Description)
	}
	fmt.Fprintln(tw, "Invoice layouts:")
	for _, x := range l.Invoice {
		fmt.Fprintf(tw, "  %s\t%s: %s\n", x.ID, x.Name, x.Description)
	}
	tw.Flush()
	fmt.Fprintf(w, "Receipt document types: %s\n", strings.Join(l.DocumentTypes.Receipt, ", "))
	fmt.Fprintf(w, "Invoice document types: %s\n", strings.Join(l.DocumentTypes.Invoice, ", "))
	langs := make([]string, 0, len(l.Languages))
	for _, x := range l.Languages {
		langs = append(langs, x.Code+" "+x.Name)
	}
	fmt.Fprintf(w, "Languages: %s\n", strings.Join(langs, ", "))
	fmt.Fprintf(w, "Docs: %s\n", developersURL)
	return exitOK
}

// readBody reads a JSON object from a file, or standard input for "-".
func readBody(path string) (map[string]json.RawMessage, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	var body map[string]json.RawMessage
	if err := json.Unmarshal(data, &body); err != nil || body == nil {
		name := path
		if path == "-" {
			name = "standard input"
		}
		if err == nil {
			err = errors.New("not a JSON object")
		}
		return nil, fmt.Errorf("%s is not a JSON object: %v", name, err)
	}
	return body, nil
}

var invoiceTypes = map[string]bool{
	"invoice": true, "quote": true, "estimate": true, "proforma": true,
	"credit_note": true, "purchase_order": true, "packing_slip": true,
}

// kindOf returns "invoice" when the body's document_type is an invoice
// type, otherwise "receipt".
func kindOf(body map[string]json.RawMessage) string {
	var t string
	if raw, ok := body["document_type"]; ok && json.Unmarshal(raw, &t) == nil && invoiceTypes[strings.ToLower(t)] {
		return "invoice"
	}
	return "receipt"
}

func (c *cli) service(kind string) *receiptedit.DocumentService {
	client := c.client()
	if kind == "invoice" {
		return client.Invoices
	}
	return client.Receipts
}

var zeroDecimal = map[string]bool{
	"JPY": true, "KRW": true, "VND": true, "CLP": true, "ISK": true, "UGX": true,
	"XAF": true, "XOF": true, "PYG": true, "RWF": true, "KMF": true, "GNF": true, "VUV": true, "XPF": true, "DJF": true, "BIF": true,
}

func money(v float64, currency string) string {
	if zeroDecimal[strings.ToUpper(currency)] {
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func (c *cli) totals(args []string) int {
	fs := c.newFlags("totals")
	kind := fs.String("type", "", "receipt or invoice")
	pos, code, ok := c.parse(fs, args, totalsHelp)
	if !ok {
		return code
	}
	if len(pos) != 1 {
		return c.usageError("totals", "give one JSON file, for example receiptedit totals receipt.json")
	}
	switch *kind {
	case "", "receipt", "invoice":
	default:
		return c.usageError("totals", "--type must be receipt or invoice, not %q", *kind)
	}
	body, err := readBody(pos[0])
	if err != nil {
		return c.usageError("totals", "%s", err)
	}
	if *kind == "" {
		*kind = kindOf(body)
	}
	t, err := c.service(*kind).Totals(c.ctx, body)
	if err != nil {
		return c.fail(err)
	}
	if c.json {
		writeJSON(c.stdout, t)
		return exitOK
	}
	cur := t.Currency
	if cur == "" {
		cur = t.Totals.Currency
	}
	docType := t.DocumentType
	if docType == "" {
		docType = *kind
	}
	w := c.stdout
	title := strings.ReplaceAll(docType, "_", " ")
	if title != "" {
		title = strings.ToUpper(title[:1]) + title[1:]
	}
	fmt.Fprintf(w, "%s totals (%s)\n\n", title, cur)
	lines := make([][]string, 0, len(t.Lines))
	for _, l := range t.Lines {
		lines = append(lines, []string{l.Description, strconv.FormatFloat(l.Quantity, 'f', -1, 64) + " x " + money(l.UnitPrice, cur), money(l.Amount, cur)})
	}
	printTable(w, lines)
	fmt.Fprintln(w)
	s := t.Totals
	var rows [][]string
	row := func(label string, v float64) { rows = append(rows, []string{label, money(v, cur)}) }
	row("Subtotal", s.Subtotal)
	if s.Discount != 0 {
		row("Discount", -s.Discount)
	}
	for _, x := range s.Taxes {
		label := x.Label
		if label == "" {
			label = "Tax"
		}
		if s.PricesIncludeTax {
			label += " (included)"
		}
		row(fmt.Sprintf("%s %s", label, pct(x.Rate)), x.Amount)
	}
	if len(s.Taxes) == 0 && s.Tax != 0 {
		row("Tax", s.Tax)
	}
	if s.Shipping != 0 {
		row("Shipping", s.Shipping)
	}
	if s.Tip != 0 {
		row("Tip", s.Tip)
	}
	row("Total", s.Total)
	if s.AmountPaid != 0 || s.BalanceDue != 0 {
		row("Amount paid", s.AmountPaid)
		row("Balance due", s.BalanceDue)
	}
	printTable(w, rows)
	return exitOK
}

// printTable prints rows with the first column left aligned and the others
// right aligned.
func printTable(w io.Writer, rows [][]string) {
	var widths []int
	for _, r := range rows {
		for i, cell := range r {
			n := len([]rune(cell))
			if i >= len(widths) {
				widths = append(widths, n)
			} else if n > widths[i] {
				widths[i] = n
			}
		}
	}
	for _, r := range rows {
		var b strings.Builder
		b.WriteString("  ")
		for i, cell := range r {
			pad := strings.Repeat(" ", widths[i]-len([]rune(cell)))
			if i == 0 {
				b.WriteString(cell + pad)
			} else {
				b.WriteString("  " + pad + cell)
			}
		}
		fmt.Fprintln(w, strings.TrimRight(b.String(), " "))
	}
}

func (c *cli) document(kind string, args []string) int {
	fs := c.newFlags(kind)
	var output string
	fs.StringVar(&output, "o", "", "output file")
	fs.StringVar(&output, "output", "", "output file")
	link := fs.Bool("link", false, "print a download link")
	format := fs.String("format", "", "pdf or png")
	idemKey := fs.String("idempotency-key", "", "idempotency key")
	example, page, extra := receiptExample, receiptMakerURL, ""
	if kind == "invoice" {
		example, page = invoiceExample, invoiceGeneratorURL
		extra = "\n\nSet document_type in the body for a quote, estimate, proforma,\ncredit_note, purchase_order or packing_slip, and einvoice for an EU\ne-invoice (Factur-X, ZUGFeRD, XRechnung, Peppol)."
	}
	help := fmt.Sprintf(documentHelp, kind, extra, kind, example, page)
	pos, code, ok := c.parse(fs, args, help)
	if !ok {
		return code
	}
	if len(pos) != 1 {
		return c.usageError(kind, "give one JSON file, for example receiptedit %s %s.json", kind, kind)
	}
	if *link && output != "" {
		return c.usageError(kind, "use either --link or -o, not both")
	}
	switch *format {
	case "", "pdf", "png":
	default:
		return c.usageError(kind, "--format must be pdf or png, not %q", *format)
	}
	body, err := readBody(pos[0])
	if err != nil {
		return c.usageError(kind, "%s", err)
	}
	if *format == "" && output != "" && output != "-" && strings.EqualFold(filepath.Ext(output), ".png") {
		if _, set := body["format"]; !set {
			*format = "png"
		}
	}
	if *format != "" {
		body["format"] = json.RawMessage(strconv.Quote(*format))
	}
	svc := c.service(kind)
	opts := &receiptedit.CreateOptions{IdempotencyKey: *idemKey}

	if *link {
		l, err := svc.CreateLink(c.ctx, body, opts)
		if err != nil {
			return c.fail(err)
		}
		if c.json {
			var v any
			if json.Unmarshal(l.Raw, &v) == nil {
				writeJSON(c.stdout, v)
			} else {
				c.stdout.Write(l.Raw)
			}
			return exitOK
		}
		w := c.stdout
		fmt.Fprintf(w, "Download (works for 24 hours): %s\n", l.DownloadURL)
		if l.PDFDownloadURL != "" {
			fmt.Fprintf(w, "Readable PDF copy: %s\n", l.PDFDownloadURL)
		}
		c.printMeta(l.FileName, l.DocumentID, l.Total, l.Remaining, l.Replayed)
		if l.ExpiresAt != "" {
			fmt.Fprintf(w, "Expires: %s\n", l.ExpiresAt)
		}
		return exitOK
	}

	doc, err := svc.Create(c.ctx, body, opts)
	if err != nil {
		return c.fail(err)
	}
	if output == "-" {
		if _, err := c.stdout.Write(doc.Data); err != nil {
			return c.fail(err)
		}
		return exitOK
	}
	path := output
	if path == "" {
		path = defaultFileName(kind, doc)
	}
	if err := os.WriteFile(path, doc.Data, 0o644); err != nil {
		return c.fail(err)
	}
	if c.json {
		out := map[string]any{
			"file":            path,
			"bytes":           len(doc.Data),
			"content_type":    doc.ContentType,
			"document_id":     doc.DocumentID,
			"total":           doc.Total,
			"replayed":        doc.Replayed,
			"idempotency_key": doc.IdempotencyKey,
		}
		if doc.RemainingMonth != nil {
			out["remaining_month"] = *doc.RemainingMonth
		}
		writeJSON(c.stdout, out)
		return exitOK
	}
	fmt.Fprintf(c.stdout, "Saved %s (%d bytes, %s)\n", path, len(doc.Data), doc.ContentType)
	c.printMeta("", doc.DocumentID, doc.Total, doc.RemainingMonth, doc.Replayed)
	return exitOK
}

func (c *cli) printMeta(fileName, id, total string, remaining *int, replayed bool) {
	w := c.stdout
	if fileName != "" {
		fmt.Fprintf(w, "File name: %s\n", fileName)
	}
	if id != "" {
		fmt.Fprintf(w, "Document ID: %s\n", id)
	}
	if total != "" {
		fmt.Fprintf(w, "Total: %s\n", total)
	}
	if remaining != nil {
		fmt.Fprintf(w, "Documents left this month: %d\n", *remaining)
	}
	if replayed {
		fmt.Fprintln(w, "Same Idempotency-Key as before: this is the stored copy, not a new document.")
	}
}

// defaultFileName is the API's file name (without any folder part), or a
// name made from the kind, document ID and content type.
func defaultFileName(kind string, doc *receiptedit.Document) string {
	if name := filepath.Base(filepath.Clean("/" + strings.ReplaceAll(doc.FileName, "\\", "/"))); name != "/" && name != "." && name != "" {
		return name
	}
	ext := ".pdf"
	switch {
	case strings.Contains(doc.ContentType, "png"):
		ext = ".png"
	case strings.Contains(doc.ContentType, "xml"):
		ext = ".xml"
	}
	if doc.DocumentID != "" {
		return kind + "-" + filepath.Base(doc.DocumentID) + ext
	}
	return kind + ext
}

func (c *cli) open(args []string) int {
	fs := c.newFlags("open")
	printOnly := fs.Bool("print", false, "print the link only")
	pos, code, ok := c.parse(fs, args, openHelp)
	if !ok {
		return code
	}
	if len(pos) > 1 {
		return c.usageError("open", "give at most one page: maker, invoice or developers")
	}
	link := receiptMakerURL
	if len(pos) == 1 {
		switch strings.ToLower(pos[0]) {
		case "maker", "receipt", "receipt-maker", "receipts":
			link = receiptMakerURL
		case "invoice", "invoice-generator", "invoices":
			link = invoiceGeneratorURL
		case "developers", "docs", "api":
			link = developersURL
		default:
			return c.usageError("open", "unknown page %q: use maker, invoice or developers", pos[0])
		}
	}
	if c.json {
		writeJSON(c.stdout, map[string]any{"url": link, "opened": !*printOnly})
	}
	if *printOnly {
		if !c.json {
			fmt.Fprintln(c.stdout, link)
		}
		return exitOK
	}
	if !c.json {
		fmt.Fprintf(c.stdout, "Opening %s\n", link)
	}
	if err := openURL(link); err != nil {
		fmt.Fprintf(c.stderr, "receiptedit: could not open a browser (%s). Open this link: %s\n", err, link)
		return exitError
	}
	return exitOK
}
