# Herdr Layout

A Herdr plugin for cycling pane layouts and creating panes in the selected
layout. It preserves running pane processes when rearranging them.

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
```

Reload with `herdr server reload-config`. To show the layout notification,
set `[ui.toast] delivery = "herdr"`.

Each tab starts with **spiral** selected. The cycle is spiral, columns, rows,
grid. Switching keeps the current pane first; new panes use the selected
layout and receive focus. The selected layout is stored per tab and Herdr
socket under `${XDG_CACHE_HOME:-~/.cache}/herdr-layout`. Unzoom a pane before
changing its layout. If a move fails, the plugin attempts to return staged
panes; any panes still in a temporary tab are identified in the plugin log.

## Development

```sh
task check
task test
task build
HERDR_LAYOUT_INTEGRATION=1 go test -v -run '^TestIsolatedHerdrLayouts$' ./cmd/herdr-layout
```

The integration test starts a separate Herdr server in `/tmp/opencode`.

`task build-linux` produces a static Linux amd64 binary. After committing and
pushing the source, `task release VERSION=v0.0.1` packages that binary and
publishes the first GitHub release. Then set the published tag and SHA-256 in
`scripts/install-release.sh` and switch `[[build]]` in `herdr-plugin.toml` to
`["sh", "scripts/install-release.sh"]`, as in `herdr-auto-title`. Until then,
GitHub installation builds from source and requires Go.
