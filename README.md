# Herdr Layout

A Herdr plugin for cycling pane layouts and creating panes in the selected
layout. It preserves running pane processes when rearranging them.

## Install from GitHub

The published binary supports **Linux amd64**. Installation requires Herdr
0.9.5 or newer, Git, curl, tar, and sha256sum; Go is not needed.

```sh
herdr plugin install psauxwwf/herdr-layout
```

Herdr checks out the plugin and runs `scripts/install-release.sh`, which
downloads the pinned `v1.0.0` release, verifies its SHA-256 checksum, and
installs the binary into the plugin directory.

The existing `v1.0.0` Git tag points to an installer pinned to `v0.0.4`; install
from the default branch after the installer changes are published.

If a local copy is already linked, unlink it first with
`herdr plugin unlink herdr-layout`.

## Build and link locally

```sh
go build -o bin/herdr-layout ./cmd/herdr-layout
herdr plugin link "$PWD"
```

Building requires Go 1.23 or newer and Herdr 0.9.5 or newer. Local linking
does not run the manifest's build step; rebuild after changing the Go code.

Add bindings to `~/.config/herdr/config.toml`:

```toml
[[keys.command]]
key = "prefix+]"
type = "plugin_action"
command = "herdr-layout.next"
description = "next pane layout"

[[keys.command]]
key = "prefix+["
type = "plugin_action"
command = "herdr-layout.previous"
description = "previous pane layout"

[[keys.command]]
key = "ctrl+alt+enter"
type = "plugin_action"
command = "herdr-layout.new-pane"
description = "new pane in current layout"

[[keys.command]]
key = "ctrl+alt+w"
type = "plugin_action"
command = "herdr-layout.close-pane"
description = "close pane and preserve layout"
```

Reload with `herdr server reload-config`. To show the layout notification,
set `[ui.toast] delivery = "herdr"`.

Each tab starts with **grid** selected. The cycle is spiral, columns, rows,
grid. Switching keeps the current pane first; new panes use the selected
layout, are added after existing panes, and receive focus. Existing panes keep
their relative order, although their sizes can change to fit the layout. The
`close-pane` action also reapplies the layout while keeping the remaining pane
order, focuses the previous pane (or the next when closing the first), and asks
Auto Title to refresh tab names if it is installed. Other
ways of closing a pane do not trigger this action. The selected layout is
stored per tab and Herdr socket under `${XDG_CACHE_HOME:-~/.cache}/herdr-layout`.
Unzoom a pane before changing its layout. If a move fails, the plugin attempts
to return staged panes; any panes still in a temporary tab are identified in
the plugin log.

## Development

```sh
task check
task test
task build
HERDR_LAYOUT_INTEGRATION=1 go test -v -run '^TestIsolatedHerdrLayouts$' ./cmd/herdr-layout
```

The integration test starts a separate Herdr server in `/tmp/opencode`.

`task build-linux` produces a static Linux amd64 binary. `task release
VERSION=<tag>` packages that binary and publishes a GitHub release. After
publishing a new release, update `version` and `checksum` in
`scripts/install-release.sh` and the version in `herdr-plugin.toml`, then
commit and push those changes. Installation from a Git ref uses the installer
at that ref; the `v0.0.1` tag contains the old Go build step, `v0.0.2` pins
the `v0.0.1` binary, `v0.0.3` pins the `v0.0.2` binary, and `v0.0.4` pins
the `v0.0.3` binary. The `v1.0.0` tag pins the `v0.0.4` binary.
