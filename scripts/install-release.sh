#!/bin/sh
set -eu

# Fill in the published release tag and its SHA-256 before enabling this installer.
version=v0.0.1
checksum=
asset=herdr-layout_linux_amd64.tar.gz
url="https://github.com/psauxwwf/herdr-layout/releases/download/$version/$asset"

if [ -z "$checksum" ]; then
	echo "herdr-layout: release checksum is not configured" >&2
	exit 1
fi
if [ "$(uname -s)" != Linux ]; then
	echo "herdr-layout: release installation supports Linux only" >&2
	exit 1
fi
case "$(uname -m)" in
x86_64 | amd64) ;;
*)
	echo "herdr-layout: no release binary for this architecture (requires amd64)" >&2
	exit 1
	;;
esac

tmpdir=$(mktemp -d "${TMPDIR:-/tmp}/herdr-layout.XXXXXXXX")
trap 'rm -rf "$tmpdir"' EXIT
trap 'exit 1' HUP INT TERM
archive=$tmpdir/$asset
binary=$tmpdir/herdr-layout

curl --fail --silent --show-error --location --proto '=https' --proto-redir '=https' --tlsv1.2 \
	--output "$archive" "$url"
printf '%s  %s\n' "$checksum" "$archive" | sha256sum --check --status || {
	echo "herdr-layout: release checksum mismatch" >&2
	exit 1
}
tar -xOf "$archive" herdr-layout >"$binary"
chmod 755 "$binary"
mkdir -p bin
mv "$binary" bin/herdr-layout
echo "Installed herdr-layout $version (linux/amd64)"
