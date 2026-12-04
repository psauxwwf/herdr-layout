#!/bin/sh
set -eu

# Keep the release tag and checksum in sync with the published GitHub asset.
version=v0.0.3
checksum=2eda000ce5fb8fb59e94ba0ab9a4f31720abce05ef88f9b19a3a978baf78d9a1
asset=herdr-layout_linux_amd64.tar.gz
url="https://github.com/psauxwwf/herdr-layout/releases/download/$version/$asset"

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
