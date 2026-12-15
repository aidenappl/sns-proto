#!/usr/bin/env bash
# Proves the breaking check still bites: renumbers one Content field and
# deletes another in a scratch copy of the contract, then expects
# `buf breaking` against the working tree to fail. CI runs it so a loosened
# buf.yaml can't quietly stop guarding the wire.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cp "$root/buf.yaml" "$tmp/"
cp -R "$root/proto" "$tmp/"
f="$tmp/proto/sns/v1/content.proto"

# The unchanged copy must pass, so a failure below means the mutation.
buf breaking "$tmp" --against "$root"

sed -i.bak -e 's/^  string title = 1;$/  string title = 99;/' -e '/^  string subtitle = 2;$/d' "$f"
if ! grep -q '^  string title = 99;$' "$f" || grep -q '^  string subtitle = 2;$' "$f"; then
  echo "breaking-selftest: the mutation didn't apply; update this script" >&2
  exit 1
fi

if buf breaking "$tmp" --against "$root" >/dev/null 2>&1; then
  echo "breaking-selftest: buf breaking accepted a renumbered and a deleted field" >&2
  exit 1
fi
echo "breaking-selftest: ok, buf breaking rejects wire breaks"
