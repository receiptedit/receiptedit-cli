#!/usr/bin/env python3
"""Puts the sha256 sums of a real GitHub release into the AUR and conda files.

Run after the v<version> release of receiptedit/receiptedit-cli exists:

    python3 scripts/update-package-sums.py 1.0.0

It reads checksums.txt from the release, downloads the tag source archive
and sums it, then updates in place:

    listings/aur/receiptedit-bin/PKGBUILD and .SRCINFO
    listings/aur/receiptedit/PKGBUILD and .SRCINFO
    listings/conda/receiptedit-cli/recipe.yaml

--release-base and --tag-archive change where the files come from (for a
test against local files, use file:// URLs). Standard library only.
"""

import argparse
import hashlib
import os
import re
import sys
import urllib.request

HERE = os.path.dirname(os.path.abspath(__file__))
LISTINGS = os.path.normpath(os.path.join(HERE, "..", "..", "..", "listings"))
REPO = "https://github.com/receiptedit/receiptedit-cli"
SHA = re.compile(r"^[0-9a-f]{64}$")


def fetch(url):
    req = urllib.request.Request(url, headers={"User-Agent": "receiptedit-cli-packaging"})
    with urllib.request.urlopen(req, timeout=120) as res:
        return res.read()


def replace_line(text, pattern, value, path):
    new, n = re.subn(pattern, lambda m: m.group(1) + value + m.group(2), text, flags=re.M)
    if n != 1:
        sys.exit(f"{path}: expected one match for {pattern!r}, found {n}")
    return new


def update(path, edits):
    with open(path, encoding="utf-8") as f:
        text = f.read()
    for pattern, value in edits:
        text = replace_line(text, pattern, value, path)
    with open(path, "w", encoding="utf-8") as f:
        f.write(text)
    print("updated", path)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("version", nargs="?", default="1.0.0")
    ap.add_argument("--release-base", help="default: %s/releases/download/v<version>" % REPO)
    ap.add_argument("--tag-archive", help="default: %s/archive/refs/tags/v<version>.tar.gz" % REPO)
    ap.add_argument("--listings", default=LISTINGS, help="listings folder (default: %(default)s)")
    args = ap.parse_args()
    v = args.version
    base = args.release_base or f"{REPO}/releases/download/v{v}"
    tag = args.tag_archive or f"{REPO}/archive/refs/tags/v{v}.tar.gz"

    sums = {}
    for line in fetch(base.rstrip("/") + "/checksums.txt").decode().splitlines():
        parts = line.split()
        if len(parts) == 2 and SHA.match(parts[0]):
            sums[parts[1].lstrip("*")] = parts[0]
    targets = {
        "linux_amd64": f"receiptedit_{v}_linux_amd64.tar.gz",
        "linux_arm64": f"receiptedit_{v}_linux_arm64.tar.gz",
        "darwin_amd64": f"receiptedit_{v}_darwin_amd64.tar.gz",
        "darwin_arm64": f"receiptedit_{v}_darwin_arm64.tar.gz",
        "windows_amd64": f"receiptedit_{v}_windows_amd64.zip",
        "windows_arm64": f"receiptedit_{v}_windows_arm64.zip",
    }
    missing = [name for name in targets.values() if name not in sums]
    if missing:
        sys.exit("checksums.txt lacks: " + ", ".join(missing))
    s = {k: sums[name] for k, name in targets.items()}
    tag_sum = hashlib.sha256(fetch(tag)).hexdigest()
    for k, name in targets.items():
        print(f"{s[k]}  {name}")
    print(f"{tag_sum}  v{v}.tar.gz (tag source archive)")

    L = args.listings
    sum_value = r"[0-9A-Za-z_.]+"
    update(os.path.join(L, "aur", "receiptedit-bin", "PKGBUILD"), [
        (r"^(sha256sums_x86_64=\(')" + sum_value + r"('\))$", s["linux_amd64"]),
        (r"^(sha256sums_aarch64=\(')" + sum_value + r"('\))$", s["linux_arm64"]),
    ])
    update(os.path.join(L, "aur", "receiptedit-bin", ".SRCINFO"), [
        (r"^(\tsha256sums_x86_64 = )" + sum_value + r"()$", s["linux_amd64"]),
        (r"^(\tsha256sums_aarch64 = )" + sum_value + r"()$", s["linux_arm64"]),
    ])
    update(os.path.join(L, "aur", "receiptedit", "PKGBUILD"), [
        (r"^(sha256sums=\(')" + sum_value + r"('\))$", tag_sum),
    ])
    update(os.path.join(L, "aur", "receiptedit", ".SRCINFO"), [
        (r"^(\tsha256sums = )" + sum_value + r"()$", tag_sum),
    ])
    recipe = os.path.join(L, "conda", "receiptedit-cli", "recipe.yaml")
    edits = []
    for k, name in targets.items():
        suffix = name.replace(f"receiptedit_{v}_", "")
        edits.append((r"(_" + re.escape(suffix) + r"\n\s+sha256: )" + sum_value + r"()$", s[k]))
    update(recipe, edits)
    print("Now check with: git diff, makepkg --printsrcinfo (must match .SRCINFO), then follow PUBLISH.md.")


if __name__ == "__main__":
    main()
