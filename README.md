ReceiptEdit is a free receipt maker and invoice generator. This is its official command line tool.

# receiptedit

Make receipts in your browser at [ReceiptEdit Receipt Maker](https://receiptedit.com/receipt-maker), or make them from the terminal with `receiptedit`.

- Make receipt and invoice PDFs (or PNGs) from a JSON file.
- Work out receipt and invoice totals, with taxes, discounts, shipping and tips.
- Look up 2026 US sales tax rates by ZIP code or by state.
- List receipt and invoice layouts, document types and languages.

Sales tax, layouts and totals are free and need no key. Making documents needs a free API key (300 documents a month) from https://receiptedit.com/account/developer.

Built on the official Go client [receiptedit-go](https://github.com/receiptedit/receiptedit-go). One static binary, no other dependencies.

## Install

Arch Linux (AUR):

```sh
yay -S receiptedit-bin      # prebuilt binary
yay -S receiptedit          # or build from source
```

With Go 1.21 or newer:

```sh
go install github.com/receiptedit/receiptedit-cli/cmd/receiptedit@latest
```

Or download an archive for Linux, macOS or Windows (amd64 or arm64) from the [releases page](https://github.com/receiptedit/receiptedit-cli/releases), check it against `checksums.txt`, and put `receiptedit` on your PATH.

## Sales tax

```console
$ receiptedit tax 98101
ZIP 98101, Washington (WA)
Sales tax rate: 10.55%
  state 6.5% + city 4.05%
  Area: Washington; SEATTLE (WA location 1726)
Accuracy: zip_plus_4
Rates as of 2026-12-19
...

$ receiptedit tax WA
Washington (WA), the Evergreen State
State sales tax: 6.5% (State general rate)
Average combined rate with local taxes: 9.57%
...
```

A state can be a code (`TX`), a name (`"New York"`) or a slug (`new-york`). `receiptedit tax` with no argument lists all 50 states. Data by ReceiptEdit (https://receiptedit.com), free for any use with a visible link.

## Receipts

Write the receipt as JSON (see [examples/receipt.json](examples/receipt.json)):

```json
{
  "seller": { "name": "Corner Cafe", "address": "5 Pike Street\nSeattle, WA 98101" },
  "items": [
    { "description": "Latte", "quantity": 2, "unit_price": 4.5 },
    { "description": "Blueberry muffin", "quantity": 1, "unit_price": 3.25 }
  ],
  "tax_rate": 10.55,
  "tip": 2,
  "payment_method": "Card"
}
```

Check the totals for free:

```console
$ receiptedit totals examples/receipt.json
Receipt totals (USD)

  Latte             2 x 4.50  9.00
  Blueberry muffin  1 x 3.25  3.25

  Subtotal     12.25
  Tax 10.55%    1.29
  Tip           2.00
  Total        15.54
  Amount paid  15.54
  Balance due   0.00
```

Make the receipt:

```sh
export RECEIPTEDIT_API_KEY=your_key
receiptedit receipt examples/receipt.json -o receipt.pdf
receiptedit receipt examples/receipt.json -o receipt.png     # PNG
receiptedit receipt examples/receipt.json --link             # 24 hour download link
receiptedit receipt - -o receipt.pdf < receipt.json          # body from standard input
```

Receipt layouts are `thermal` (80 mm till roll, the default) and `simple` (full page). Set `"layout"` in the JSON. Document types: `receipt`, `donation_receipt` and `rent_receipt`.

## Invoices

```sh
receiptedit invoice examples/invoice.json -o invoice.pdf
```

Set `"document_type"` to `quote`, `estimate`, `proforma`, `credit_note`, `purchase_order` or `packing_slip` for other documents, and `"einvoice"` for an EU e-invoice (Factur-X, ZUGFeRD, XRechnung or Peppol). Prefer a form? Use the free [invoice generator](https://receiptedit.com/invoice-generator).

Every field is in the API reference: https://receiptedit.com/api/v1/openapi.json

## All commands

| Command | Key | What it does |
| --- | --- | --- |
| `receiptedit tax <zip or state>` | no | Sales tax rate for a US ZIP code or state |
| `receiptedit tax` | no | Rates for all 50 states |
| `receiptedit layouts` | no | Layouts, document types and languages |
| `receiptedit totals <file.json> [--type receipt or invoice]` | no | Totals without making a file |
| `receiptedit receipt <file.json> [-o out.pdf] [--link]` | yes | Make a receipt |
| `receiptedit invoice <file.json> [-o out.pdf] [--link]` | yes | Make an invoice, quote or e-invoice |
| `receiptedit open [maker, invoice or developers]` | no | Open the receipt maker (or another page) in your browser |

Flags for every command: `--json` prints JSON (errors go to standard error as JSON too), `--help` shows help. `receiptedit --version` prints the version.

Flags for `receipt` and `invoice`:

- `-o, --output <path>`: where to save the file. Default: the file name the API sends, in the current folder. `-o -` writes the file to standard output.
- `--link`: print a download link that works for 24 hours instead of saving a file.
- `--format pdf|png`: file format (PDF by default, PNG when `-o` ends in `.png`).
- `--idempotency-key <key>`: your own unique key, for example an order number. The same key and body return the same document for 24 hours and are not counted again. Without it, the tool makes one random key per run and reuses it on retries, so a retry never makes a second document.

`totals` picks the receipt or invoice endpoint from `document_type` in the file (invoice types go to invoices, everything else to receipts). Use `--type` to choose.

## Environment

| Variable | Meaning |
| --- | --- |
| `RECEIPTEDIT_API_KEY` | Your API key, needed for `receipt` and `invoice` only. It is sent only to the API and never printed. |
| `RECEIPTEDIT_BASE_URL` | API host, default `https://receiptedit.com`. |

Exit codes: 0 success, 1 API or network error, 2 wrong usage.

## Development

```sh
go test ./...                                   # mock server tests
RECEIPTEDIT_LIVE=1 go test -run Live -v ./...   # free live calls (tax 98101, tax WA, layouts), no key sent
scripts/build.sh 1.0.0                          # archives and checksums in dist/
goreleaser release --snapshot --clean           # same archives with GoReleaser
```

## Links

- Receipt maker: https://receiptedit.com/receipt-maker
- Invoice generator: https://receiptedit.com/invoice-generator
- API docs: https://receiptedit.com/developers
- Support: hello@receiptedit.com

## License

MIT, see [LICENSE](LICENSE).
