# Publishing the ReceiptEdit CLI (receiptedit-cli 1.0.0)

Built and tested locally on 2026-12-25. Nothing has been pushed, tagged or released.

## Status

- Module `github.com/receiptedit/receiptedit-cli`, main package `./cmd/receiptedit`, binary `receiptedit`.
- Depends on the published Go SDK `github.com/receiptedit/receiptedit-go v1.0.0`. On 2026-12-25 `https://proxy.golang.org/github.com/receiptedit/receiptedit-go/@v/list` listed `v1.0.0` (tag commit 839e126), and the downloaded module is byte for byte the same as `developer-sdks/go`. So `go.mod` has a plain `require` and `go.sum` has the proxy sums: no `replace` directive is needed.
- Standard library plus the SDK only. Go 1.21 or newer.
- Tests: `go test ./...` (23 mock server tests, also with `-race`; the 3 live tests skip) passed; `RECEIPTEDIT_LIVE=1 go test -run Live -v ./...` passed against https://receiptedit.com (tax 98101, tax WA, layouts; no key sent).
- `scripts/build.sh 1.0.0` made `dist/` (6 archives and `checksums.txt`); `goreleaser check` passed on `.goreleaser.yaml`. GoReleaser's snapshot build was not run (it needs a git repository with a commit, and this folder is not one).

## 1. GitHub repository (receiptedit account)

Use the official `receiptedit` GitHub account only (token from the keyring, passed as `GH_TOKEN` per command, never a personal account). Git author: `ReceiptEdit Team <hello@receiptedit.com>`.

```sh
cd developer-sdks/cli
export GH_TOKEN="$(gh auth token --user receiptedit)"
gh repo create receiptedit/receiptedit-cli --public \
  --description "ReceiptEdit: free receipt maker and invoice generator. Official command line tool." \
  --homepage "https://receiptedit.com/receipt-maker"
gh repo edit receiptedit/receiptedit-cli --add-topic receipt-maker,invoice-generator,receipt,invoice,sales-tax,cli,go

git init -b main
git -c user.name="ReceiptEdit Team" -c user.email="hello@receiptedit.com" add .
git -c user.name="ReceiptEdit Team" -c user.email="hello@receiptedit.com" commit -m "receiptedit 1.0.0"
git remote add origin https://github.com/receiptedit/receiptedit-cli.git
git push -u origin main
```

`.gitignore` keeps `dist/` out of the repository.

## 2. Release v1.0.0

Recommended: let GitHub Actions run GoReleaser (`.github/workflows/release.yml`, needs no secrets beyond the built-in `GITHUB_TOKEN`).

```sh
git tag -a v1.0.0 -m "receiptedit 1.0.0"
git push origin v1.0.0
gh run watch --repo receiptedit/receiptedit-cli
gh release view v1.0.0 --repo receiptedit/receiptedit-cli
```

The release gets `receiptedit_1.0.0_{linux,darwin}_{amd64,arm64}.tar.gz`, `receiptedit_1.0.0_windows_{amd64,arm64}.zip` and `checksums.txt`, the same names that `scripts/build.sh` makes.

Alternative without Actions: `goreleaser release --clean` on a machine with `GITHUB_TOKEN` set to the receiptedit token.

## 3. Put the real sums into the AUR and conda files

GoReleaser builds new archives, so their sha256 values differ from the local `dist/` ones now in the AUR PKGBUILD and the conda CLI recipe. The source PKGBUILD has a placeholder for the tag archive sum.

```sh
python3 scripts/update-package-sums.py 1.0.0
```

This reads the release `checksums.txt`, downloads and sums the tag archive, and updates `listings/aur/receiptedit-bin/{PKGBUILD,.SRCINFO}`, `listings/aur/receiptedit/{PKGBUILD,.SRCINFO}` and `listings/conda/receiptedit-cli/recipe.yaml`. It was tested against the local `dist/` files with file:// URLs.

## 4. Check the Go install path

A few minutes after the tag is public:

```sh
curl -s https://proxy.golang.org/github.com/receiptedit/receiptedit-cli/@v/list     # shows v1.0.0
GOBIN="$(mktemp -d)" go install github.com/receiptedit/receiptedit-cli/cmd/receiptedit@v1.0.0
```

pkg.go.dev picks the module up on its own after the first fetch.

## 5. Package registries

- Arch Linux AUR: `listings/aur/PUBLISH.md`
- anaconda.org: `listings/conda/PUBLISH.md`

## Later releases

1. Update `CHANGELOG.md`, commit, tag `vX.Y.Z` and push the tag (GoReleaser makes the release).
2. Set `pkgver=X.Y.Z` and `pkgrel=1` in both PKGBUILDs and `version: "X.Y.Z"` in both conda recipes as needed.
3. Run `scripts/update-package-sums.py X.Y.Z`.
4. On Arch: `makepkg --printsrcinfo > .SRCINFO` in each AUR folder, test with `makepkg -f`, then push both AUR repositories and upload the rebuilt conda packages.
