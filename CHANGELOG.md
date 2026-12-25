# Changelog

## 1.0.0 - 2026-12-25

First release.

- `receiptedit tax <zip|state>`: 2026 US sales tax by ZIP code or by state (code, name or slug); `receiptedit tax` lists all 50 states. No key needed.
- `receiptedit layouts`: receipt and invoice layouts, document types and languages. No key needed.
- `receiptedit totals <file.json>`: receipt or invoice totals without making a file. No key needed.
- `receiptedit receipt <file.json>` and `receiptedit invoice <file.json>`: make a PDF or PNG (`-o`), a 24 hour download link (`--link`), or write the file to standard output (`-o -`). Needs `RECEIPTEDIT_API_KEY`.
- `receiptedit open`: opens the ReceiptEdit receipt maker (or the invoice generator or developer docs) in the default browser.
- `--json` output for every command, `--version`, `--help` for every command.
- Built on receiptedit-go 1.0.0: retries on busy and per-minute limits, one Idempotency-Key per document.
