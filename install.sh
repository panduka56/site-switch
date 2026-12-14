#!/bin/bash
# Register one local host for the selected unpacked Chrome extension. No sudo.
set -euo pipefail
umask 077
cd "$(dirname "$0")"
[[ "$(uname -s)" == Darwin && "$(id -u)" != 0 ]] || {
  echo 'Run this as your normal macOS user.' >&2
  exit 1
}
for tool in node go codesign clang; do
  command -v "$tool" >/dev/null || { echo "Missing $tool. Check the prerequisites in README.md." >&2; exit 1; }
done
[[ -f extension/manifest.json && -f native/go.mod ]] || { echo 'Incomplete checkout.' >&2; exit 1; }
root="$(cd extension && pwd -P)"
# Chrome derives an unpacked ID from the absolute path when no manifest key is set.
id="${1:-$(node -e "process.stdout.write(require('node:crypto').createHash('sha256').update(process.argv[1]).digest('hex').slice(0,32).replace(/./g,x=>String.fromCharCode(97+parseInt(x,16))))" "$root")}"
[[ "$id" =~ ^[a-p]{32}$ && "$#" -le 1 ]] || { echo 'Usage: ./install.sh [extension-id]' >&2; exit 1; }

dir="$HOME/Library/Application Support/Site Switch"
hosts="$HOME/Library/Application Support/Google/Chrome/NativeMessagingHosts"
manifest="$hosts/local.siteswitch.native.json"
binary="$dir/site-switch"
mkdir -p "$dir" "$hosts"
work="$(mktemp -d "$dir/build.XXXXXXXX")"
trap 'rm -f "$work/site-switch" "$work/host.json"; rmdir "$work"' EXIT

# Refuse to replace another installation or broaden its allowlist silently.
node - "$manifest" "$binary" "$id" "$work/host.json" <<'JS'
const fs = require('node:fs');
const [file, bin, id, output] = process.argv.slice(2);
const host = {
  name: 'local.siteswitch.native',
  description: 'Site Switch',
  path: bin,
  type: 'stdio',
  allowed_origins: ['chrome-extension://' + id + '/']
};
if (fs.existsSync(file)) {
  const old = JSON.parse(fs.readFileSync(file, 'utf8'));
  if (old.name !== host.name || old.path !== host.path ||
      JSON.stringify(old.allowed_origins) !== JSON.stringify(host.allowed_origins)) {
    throw Error('Different registration found. See the relocation instructions in README.md.');
  }
} else if (fs.existsSync(bin)) {
  throw Error('A helper already exists without its registration. Move it aside before retrying.');
}
fs.writeFileSync(output, JSON.stringify(host, null, 2) + '\n', {flag:'wx', mode:0o600});
JS

(
  cd native
  go mod verify
  go test -mod=readonly ./...
  go build -mod=readonly -trimpath -buildvcs=false -ldflags="-X main.extensionID=$id" -o "$work/site-switch" .
)
codesign --verify "$work/site-switch"
mv "$work/site-switch" "$binary"
mv "$work/host.json" "$manifest"
echo "Registered Site Switch for $id"
echo "In Chrome, load the unpacked folder $root"
