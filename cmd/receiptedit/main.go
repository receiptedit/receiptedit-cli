// Command receiptedit is the official command line tool for ReceiptEdit, the
// free receipt maker and invoice generator (https://receiptedit.com/receipt-maker).
//
// It looks up US sales tax rates, lists layouts, works out totals and makes
// receipt and invoice PDFs with the free ReceiptEdit API.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"

	receiptedit "github.com/receiptedit/receiptedit-go"
)

// version is set at build time with -ldflags "-X main.version=1.0.0".
var version = "dev"

const (
	receiptMakerURL     = "https://receiptedit.com/receipt-maker"
	invoiceGeneratorURL = "https://receiptedit.com/invoice-generator"
	developersURL       = "https://receiptedit.com/developers"
	keyURL              = "https://receiptedit.com/account/developer"
)

// openURL opens a link in the default browser. Tests replace it.
var openURL = func(link string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", link)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", link)
	default:
		cmd = exec.Command("xdg-open", link)
	}
	return cmd.Start()
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr, os.Getenv)
	stop()
	os.Exit(code)
}

// cliVersion returns the build version, or the module version when the
// binary was made with go install.
func cliVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return version
}

// Exit codes.
const (
	exitOK    = 0
	exitError = 1
	exitUsage = 2
)

const mainHelp = `ReceiptEdit: free receipt maker and invoice generator. Make receipts at https://receiptedit.com/receipt-maker

This is the official ReceiptEdit command line tool. It makes receipt and
invoice PDFs, works out totals and looks up US sales tax rates with the free
ReceiptEdit API (https://receiptedit.com/developers).

Usage:
  receiptedit <command> [arguments] [flags]

Commands (no key needed):
  tax <zip|state>        Sales tax rate for a US ZIP code (98101) or a state (WA, Texas, new-york)
  tax                    Sales tax rates for all 50 states
  layouts                Receipt and invoice layouts, document types and languages
  totals <file.json>     Work out subtotal, tax and total for a receipt or invoice body
  open [maker|invoice|developers]
                         Open the ReceiptEdit receipt maker (default) in your browser

Commands (need RECEIPTEDIT_API_KEY):
  receipt <file.json>    Make a receipt PDF or PNG
  invoice <file.json>    Make an invoice, quote, estimate or e-invoice

Flags:
  --json                 Print JSON instead of text
  --version              Print the version
  -h, --help             Show help (also: receiptedit <command> --help)

Environment:
  RECEIPTEDIT_API_KEY    Your API key. Get a free key (300 documents a month) at
                         https://receiptedit.com/account/developer
  RECEIPTEDIT_BASE_URL   API host (default https://receiptedit.com)

Examples:
  receiptedit tax 98101
  receiptedit tax WA
  receiptedit totals receipt.json
  receiptedit receipt receipt.json -o receipt.pdf
  receiptedit invoice invoice.json --link

Body fields: https://receiptedit.com/api/v1/openapi.json
`

func run(ctx context.Context, args []string, stdout, stderr io.Writer, getenv func(string) string) int {
	asJSON := false
	var rest []string
	for i, a := range args {
		if a == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		switch a {
		case "--json", "-json":
			asJSON = true
			continue
		case "--version", "-version", "-v":
			if len(rest) == 0 {
				fmt.Fprintf(stdout, "receiptedit %s\n", cliVersion())
				return exitOK
			}
		case "-h", "--help", "-help", "help":
			if len(rest) == 0 {
				if a == "help" && i+1 < len(args) {
					// "receiptedit help tax" shows the help of one command.
					return run(ctx, []string{args[i+1], "--help"}, stdout, stderr, getenv)
				}
				fmt.Fprint(stdout, mainHelp)
				return exitOK
			}
		}
		rest = append(rest, a)
	}
	if len(rest) == 0 {
		fmt.Fprint(stderr, mainHelp)
		return exitUsage
	}

	c := &cli{ctx: ctx, stdout: stdout, stderr: stderr, getenv: getenv, json: asJSON}
	name, cmdArgs := rest[0], rest[1:]
	switch name {
	case "tax", "sales-tax":
		return c.tax(cmdArgs)
	case "layouts":
		return c.layouts(cmdArgs)
	case "totals":
		return c.totals(cmdArgs)
	case "receipt", "receipts":
		return c.document("receipt", cmdArgs)
	case "invoice", "invoices":
		return c.document("invoice", cmdArgs)
	case "open":
		return c.open(cmdArgs)
	case "version":
		fmt.Fprintf(stdout, "receiptedit %s\n", cliVersion())
		return exitOK
	default:
		fmt.Fprintf(stderr, "receiptedit: unknown command %q. Run receiptedit --help for the list of commands.\n", name)
		return exitUsage
	}
}

type cli struct {
	ctx    context.Context
	stdout io.Writer
	stderr io.Writer
	getenv func(string) string
	json   bool
}

// client makes an SDK client from the environment.
func (c *cli) client() *receiptedit.Client {
	opts := []receiptedit.Option{
		receiptedit.WithAPIKey(strings.TrimSpace(c.getenv("RECEIPTEDIT_API_KEY"))),
		receiptedit.WithUserAgent("receiptedit-cli/" + cliVersion()),
	}
	if base := strings.TrimSpace(c.getenv("RECEIPTEDIT_BASE_URL")); base != "" {
		opts = append(opts, receiptedit.WithBaseURL(base))
	}
	return receiptedit.New(opts...)
}

// usageError prints a usage problem and returns exitUsage.
func (c *cli) usageError(command, format string, a ...any) int {
	fmt.Fprintf(c.stderr, "receiptedit %s: %s\nRun receiptedit %s --help for help.\n", command, fmt.Sprintf(format, a...), command)
	return exitUsage
}

// fail prints an error from the API or the client and returns exitError.
func (c *cli) fail(err error) int {
	var apiErr *receiptedit.Error
	if !errors.As(err, &apiErr) {
		if c.json {
			writeJSON(c.stderr, map[string]any{"error": map[string]any{"code": "ERROR", "message": err.Error()}})
		} else {
			fmt.Fprintf(c.stderr, "receiptedit: %s\n", err)
		}
		return exitError
	}
	if c.json {
		e := map[string]any{"code": apiErr.Code, "message": apiErr.Message}
		if apiErr.Status != 0 {
			e["status"] = apiErr.Status
		}
		if apiErr.Field != "" {
			e["field"] = apiErr.Field
		}
		if len(apiErr.Details) > 0 {
			e["details"] = apiErr.Details
		}
		writeJSON(c.stderr, map[string]any{"error": e})
		return exitError
	}
	fmt.Fprintln(c.stderr, apiErr.Error())
	for _, d := range apiErr.Details {
		line := d.Message
		if d.Rule != "" {
			line = d.Rule + ": " + line
		}
		fmt.Fprintf(c.stderr, "  - %s\n", line)
	}
	switch apiErr.Code {
	case receiptedit.CodeKeyRequired:
		fmt.Fprintln(c.stderr, "Set RECEIPTEDIT_API_KEY to your key.")
		fmt.Fprintf(c.stderr, "No key? Make a receipt in your browser at %s\n", receiptMakerURL)
	case receiptedit.CodeInvalidKey:
		fmt.Fprintf(c.stderr, "Check RECEIPTEDIT_API_KEY. Get a free key at %s\n", keyURL)
		fmt.Fprintf(c.stderr, "No key? Make a receipt in your browser at %s\n", receiptMakerURL)
	case receiptedit.CodeStateNotFound:
		fmt.Fprintln(c.stderr, "Use a state name, slug or two-letter code, for example WA, Texas or new-york.")
	case receiptedit.CodeMonthlyLimit:
		fmt.Fprintf(c.stderr, "You can still make receipts in your browser at %s\n", receiptMakerURL)
	}
	return exitError
}
