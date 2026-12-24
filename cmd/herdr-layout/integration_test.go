package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"herdr-layout/internal/herdr"
	"herdr-layout/internal/layout"
)

func TestIsolatedHerdrLayouts(t *testing.T) {
	if os.Getenv("HERDR_LAYOUT_INTEGRATION") != "1" {
		t.Skip("set HERDR_LAYOUT_INTEGRATION=1")
	}
	base, err := os.MkdirTemp("/tmp/opencode", "herdr-layout-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(base)
	home := filepath.Join(base, "home")
	config := filepath.Join(base, "config")
	cache := filepath.Join(base, "cache")
	for _, dir := range []string{home, config, cache} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	configFile := filepath.Join(config, "config.toml")
	if err := os.WriteFile(configFile, []byte("onboarding = false\n[update]\nversion_check = false\n[terminal]\ndefault_shell = \"/bin/sh\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		if key == "HOME" || key == "ZDOTDIR" || strings.HasPrefix(key, "XDG_") || strings.HasPrefix(key, "HERDR_") {
			continue
		}
		env = append(env, value)
	}
	env = append(env, "HOME="+home, "XDG_CONFIG_HOME="+config, "XDG_CACHE_HOME="+cache, "HERDR_CONFIG_PATH="+configFile)
	binary := os.Getenv("HERDR_LAYOUT_TEST_BINARY")
	if binary == "" {
		binary = filepath.Join(base, "herdr-layout")
		build := exec.Command("go", "build", "-o", binary, ".")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build: %v: %s", err, out)
		}
	}
	cli := func(args ...string) ([]byte, error) {
		cmd := exec.Command("herdr", append([]string{"--session", "test"}, args...)...)
		cmd.Env = env
		return cmd.CombinedOutput()
	}
	server := exec.Command("herdr", "--session", "test", "server")
	server.Env = env
	logFile, err := os.Create(filepath.Join(base, "server.log"))
	if err != nil {
		t.Fatal(err)
	}
	server.Stdout, server.Stderr = logFile, logFile
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	logFile.Close()
	defer func() {
		if _, err := cli("server", "stop"); err != nil {
			_ = server.Process.Kill()
		}
		_ = server.Wait()
	}()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := cli("workspace", "list"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("test server did not start")
		}
		time.Sleep(50 * time.Millisecond)
	}
	out, err := cli("workspace", "create", "--cwd", home, "--label", "layout-test", "--focus")
	if err != nil {
		t.Fatalf("create: %v: %s", err, out)
	}
	var created struct {
		Result struct {
			Workspace struct {
				ID string `json:"workspace_id"`
			} `json:"workspace"`
			Tab struct {
				ID string `json:"tab_id"`
			} `json:"tab"`
			Pane struct {
				ID string `json:"pane_id"`
			} `json:"root_pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &created); err != nil {
		t.Fatal(err)
	}
	ctx := layout.Context{PaneID: created.Result.Pane.ID, TabID: created.Result.Tab.ID, WorkspaceID: created.Result.Workspace.ID, CWD: home}
	if ctx.PaneID == "" || ctx.TabID == "" || ctx.WorkspaceID == "" {
		t.Fatalf("invalid workspace response: %s", out)
	}
	socket := filepath.Join(config, "herdr", "sessions", "test", "herdr.sock")
	client := herdr.Client{Socket: socket}
	contextJSON, _ := json.Marshal(ctx)
	run := func(action string) {
		t.Helper()
		cmd := exec.Command(binary, action)
		cmd.Env = append(env, "HERDR_SOCKET_PATH="+socket, "HERDR_PLUGIN_CONTEXT_JSON="+string(contextJSON))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", action, err, out)
		}
	}
	for i := 0; i < 3; i++ {
		before, err := client.Layout(ctx.PaneID)
		if err != nil {
			t.Fatal(err)
		}
		previous := paneOrder("grid", before)
		run("new-pane")
		snapshot, err := client.Layout(ctx.PaneID)
		if err != nil {
			t.Fatal(err)
		}
		want := append(previous, snapshot.Focused)
		if got := paneOrder("grid", snapshot); !reflect.DeepEqual(got, want) {
			t.Fatalf("grid creation %d moved existing panes: before %v, after %v, want %v", i+1, previous, got, want)
		}
		ctx.PaneID = snapshot.Focused
		contextJSON, _ = json.Marshal(ctx)
	}
	t.Log("successive grid splits preserve pane order while focusing each new pane")
	initial, err := client.Layout(ctx.PaneID)
	if err != nil || len(initial.Panes) != 4 {
		t.Fatalf("initial layout: %+v: %v", initial, err)
	}
	ids := map[string]bool{}
	for _, pane := range initial.Panes {
		ids[pane.ID] = true
	}
	for _, entry := range []struct{ action, mode string }{
		{"next", "spiral"}, {"next", "columns"}, {"next", "rows"}, {"next", "grid"},
		{"next", "spiral"}, {"previous", "grid"},
	} {
		run(entry.action)
		mode := entry.mode
		snapshot, err := client.Layout(ctx.PaneID)
		if err != nil || len(snapshot.Panes) != len(ids) {
			t.Fatalf("%s: panes changed: %+v %v", mode, snapshot, err)
		}
		for _, pane := range snapshot.Panes {
			if !ids[pane.ID] {
				t.Fatalf("%s: unexpected pane %s", mode, pane.ID)
			}
		}
		checkGeometry(t, mode, snapshot)
		t.Logf("%s: preserved %d pane IDs", mode, len(snapshot.Panes))
		beforeOrder := paneOrder(mode, snapshot)
		focusedContext := ctx
		focusedContext.PaneID = beforeOrder[len(beforeOrder)-1]
		contextJSON, _ = json.Marshal(focusedContext)
		run("new-pane")
		added, err := client.Layout(ctx.PaneID)
		if err != nil || len(added.Panes) != 5 {
			t.Fatalf("%s new pane: %+v %v", mode, added, err)
		}
		checkGeometry(t, mode, added)
		if ids[added.Focused] || added.Focused == "" {
			t.Fatalf("%s: new pane was not focused: %s", mode, added.Focused)
		}
		wantOrder := append(beforeOrder, added.Focused)
		if got := paneOrder(mode, added); !reflect.DeepEqual(got, wantOrder) {
			t.Fatalf("%s: pane order changed: before %v, after %v, want %v", mode, beforeOrder, got, wantOrder)
		}
		closeContext := ctx
		closeContext.PaneID = added.Focused
		contextJSON, _ = json.Marshal(closeContext)
		run("close-pane")
		contextJSON, _ = json.Marshal(ctx)
		after, err := client.Layout(ctx.PaneID)
		if err != nil || len(after.Panes) != len(ids) {
			t.Fatalf("%s after close: %+v %v", mode, after, err)
		}
		checkGeometry(t, mode, after)
		if got := paneOrder(mode, after); !reflect.DeepEqual(got, beforeOrder) {
			t.Fatalf("%s: remaining pane order changed: got %v, want %v", mode, got, beforeOrder)
		}
		t.Logf("%s: creation and close preserved layout and pane order", mode)
	}
	// Exercise the plugin host and its injected context, not just the binary.
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	pluginRoot := filepath.Join(base, "plugin")
	if err := os.MkdirAll(filepath.Join(pluginRoot, "bin"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct{ source, destination string }{
		{binary, filepath.Join(pluginRoot, "bin", "herdr-layout")},
		{filepath.Join(root, "herdr-plugin.toml"), filepath.Join(pluginRoot, "herdr-plugin.toml")},
	} {
		data, err := os.ReadFile(item.source)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(item.destination, data, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := cli("plugin", "link", pluginRoot); err != nil {
		t.Fatalf("plugin link: %v: %s", err, out)
	}
	titleRoot := filepath.Join(base, "title-plugin")
	if err := os.MkdirAll(titleRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	titleManifest := `id = "herdr-auto-title"
name = "Test Auto Title"
version = "0.0.1"
min_herdr_version = "0.9.5"
[[actions]]
id = "refresh"
title = "Refresh"
contexts = ["workspace"]
command = ["sh", "-c", "touch $HOME/title-refreshed"]
`
	if err := os.WriteFile(filepath.Join(titleRoot, "herdr-plugin.toml"), []byte(titleManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := cli("plugin", "link", titleRoot); err != nil {
		t.Fatalf("title plugin link: %v: %s", err, out)
	}
	if err := client.Focus(ctx.PaneID); err != nil {
		t.Fatal(err)
	}
	if out, err := cli("plugin", "action", "invoke", "herdr-layout.next"); err != nil {
		t.Fatalf("plugin invoke: %v: %s", err, out)
	}
	deadline = time.Now().Add(10 * time.Second)
	for {
		out, err := cli("plugin", "log", "list", "--plugin", "herdr-layout")
		if err == nil && strings.Contains(string(out), `"status":"succeeded"`) {
			t.Log("plugin action completed successfully")
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("plugin action did not succeed: %s (%v)", out, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	afterAction, err := client.Layout(ctx.PaneID)
	if err != nil {
		t.Fatal(err)
	}
	checkGeometry(t, "spiral", afterAction)
	out, err = cli("tab", "create", "--workspace", ctx.WorkspaceID, "--no-focus")
	if err != nil {
		t.Fatalf("create second tab: %v: %s", err, out)
	}
	var second struct {
		Result struct {
			Tab struct {
				ID string `json:"tab_id"`
			} `json:"tab"`
			Pane struct {
				ID string `json:"pane_id"`
			} `json:"root_pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &second); err != nil {
		t.Fatal(err)
	}
	secondCtx := layout.Context{PaneID: second.Result.Pane.ID, TabID: second.Result.Tab.ID, WorkspaceID: ctx.WorkspaceID, CWD: home}
	contextJSON, _ = json.Marshal(secondCtx)
	for i := 0; i < 3; i++ {
		run("new-pane")
	}
	secondSnapshot, err := client.Layout(secondCtx.PaneID)
	if err != nil || len(secondSnapshot.Panes) != 4 {
		t.Fatalf("second tab: %+v %v", secondSnapshot, err)
	}
	checkGeometry(t, "grid", secondSnapshot)
	run("previous")
	secondSnapshot, err = client.Layout(secondCtx.PaneID)
	if err != nil {
		t.Fatal(err)
	}
	checkGeometry(t, "rows", secondSnapshot)
	afterAction, err = client.Layout(ctx.PaneID)
	if err != nil {
		t.Fatal(err)
	}
	checkGeometry(t, "spiral", afterAction)
	t.Log("new tab defaults to grid; switching it leaves first tab unchanged")
	run("next")
	for modeIndex, mode := range []string{"grid", "spiral", "columns", "rows"} {
		for _, index := range []int{0, 1, 2, 3, 4} {
			out, err := cli("tab", "create", "--workspace", ctx.WorkspaceID, "--no-focus")
			if err != nil {
				t.Fatalf("create close-test tab: %v: %s", err, out)
			}
			var tab struct {
				Result struct {
					Tab struct {
						ID string `json:"tab_id"`
					} `json:"tab"`
					Pane struct {
						ID string `json:"pane_id"`
					} `json:"root_pane"`
				} `json:"result"`
			}
			if err := json.Unmarshal(out, &tab); err != nil {
				t.Fatal(err)
			}
			testCtx := layout.Context{PaneID: tab.Result.Pane.ID, TabID: tab.Result.Tab.ID, WorkspaceID: ctx.WorkspaceID, CWD: home}
			contextJSON, _ = json.Marshal(testCtx)
			for i := 0; i < 4; i++ {
				run("new-pane")
			}
			for i := 0; i < modeIndex; i++ {
				run("next")
			}
			before, err := client.Layout(testCtx.PaneID)
			if err != nil {
				t.Fatal(err)
			}
			beforeOrder := paneOrder(mode, before)
			closing := beforeOrder[index]
			want := append(append([]string{}, beforeOrder[:index]...), beforeOrder[index+1:]...)
			wantFocus := beforeOrder[0]
			if index > 0 {
				wantFocus = beforeOrder[index-1]
			} else {
				wantFocus = beforeOrder[1]
			}
			if err := client.Focus(closing); err != nil {
				t.Fatal(err)
			}
			testCtx.PaneID = closing
			contextJSON, _ = json.Marshal(testCtx)
			run("close-pane")
			after, err := client.Layout(want[0])
			if err != nil {
				t.Fatal(err)
			}
			checkGeometry(t, mode, after)
			if got := paneOrder(mode, after); !reflect.DeepEqual(got, want) {
				t.Fatalf("%s close index %d: got %v, want %v", mode, index, got, want)
			}
			if after.Focused != wantFocus {
				t.Fatalf("%s close index %d: focused %s, want %s", mode, index, after.Focused, wantFocus)
			}
		}
		t.Logf("%s: closing each pane preserves layout and focuses its predecessor", mode)
	}
	for _, index := range []int{0, 1} {
		out, err := cli("tab", "create", "--workspace", ctx.WorkspaceID, "--focus")
		if err != nil {
			t.Fatalf("create two-pane test tab: %v: %s", err, out)
		}
		var tab struct {
			Result struct {
				Tab struct {
					ID string `json:"tab_id"`
				} `json:"tab"`
				Pane struct {
					ID string `json:"pane_id"`
				} `json:"root_pane"`
			} `json:"result"`
		}
		if err := json.Unmarshal(out, &tab); err != nil {
			t.Fatal(err)
		}
		testCtx := layout.Context{PaneID: tab.Result.Pane.ID, TabID: tab.Result.Tab.ID, WorkspaceID: ctx.WorkspaceID, CWD: home}
		contextJSON, _ = json.Marshal(testCtx)
		run("new-pane")
		before, err := client.Layout(testCtx.PaneID)
		if err != nil {
			t.Fatal(err)
		}
		order := paneOrder("grid", before)
		if err := client.Focus(order[index]); err != nil {
			t.Fatal(err)
		}
		testCtx.PaneID = order[index]
		contextJSON, _ = json.Marshal(testCtx)
		run("close-pane")
		after, err := client.Layout(order[1-index])
		if err != nil || after.Focused != order[1-index] {
			t.Fatalf("two-pane close index %d: snapshot %+v, error %v", index, after, err)
		}
	}
	deadline = time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(home, "title-refreshed")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("closing a pane did not invoke Auto Title refresh")
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Log("close invokes Auto Title refresh")
	secondSnapshot, err = client.Layout(secondCtx.PaneID)
	if err != nil {
		t.Fatal(err)
	}
	zoomOrder := paneOrder("grid", secondSnapshot)
	zoomPane := zoomOrder[1]
	if out, err := cli("pane", "zoom", zoomPane, "--on"); err != nil {
		t.Fatalf("zoom test pane: %v: %s", err, out)
	}
	testZoomCtx := secondCtx
	testZoomCtx.PaneID = zoomPane
	contextJSON, _ = json.Marshal(testZoomCtx)
	run("close-pane")
	afterZoom, err := client.Layout(zoomOrder[0])
	if err != nil {
		t.Fatal(err)
	}
	wantZoom := append(append([]string{}, zoomOrder[:1]...), zoomOrder[2:]...)
	if got := paneOrder("grid", afterZoom); !reflect.DeepEqual(got, wantZoom) {
		t.Fatalf("closing zoomed pane changed order: got %v, want %v", got, wantZoom)
	}
	if afterZoom.Zoomed || len(paneRows(afterZoom)) != 1 {
		t.Fatalf("closing zoomed pane did not restore three-pane grid: %+v", afterZoom)
	}
	if afterZoom.Focused != zoomOrder[0] {
		t.Fatalf("closing zoomed pane focused %s, want %s", afterZoom.Focused, zoomOrder[0])
	}
	t.Log("closing a zoomed pane restored the grid")
	out, err = cli("tab", "create", "--workspace", ctx.WorkspaceID, "--focus")
	if err != nil {
		t.Fatalf("create last-pane test tab: %v: %s", err, out)
	}
	var single struct {
		Result struct {
			Pane struct {
				ID string `json:"pane_id"`
			} `json:"root_pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &single); err != nil {
		t.Fatal(err)
	}
	if out, err := cli("plugin", "action", "invoke", "herdr-layout.close-pane"); err != nil {
		t.Fatalf("invoke close action: %v: %s", err, out)
	}
	deadline = time.Now().Add(10 * time.Second)
	for {
		if _, err := client.Layout(single.Result.Pane.ID); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("plugin close action did not close last pane")
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Log("plugin host close action closed the last pane")
	t.Log(fmt.Sprintf("cycle and creation succeeded in isolated %s", ctx.TabID))
}

func paneRows(snapshot layout.Snapshot) map[int]bool {
	rows := map[int]bool{}
	for _, pane := range snapshot.Panes {
		rows[pane.Rect.Y] = true
	}
	return rows
}

func paneOrder(mode string, snapshot layout.Snapshot) []string {
	panes := append([]layout.Pane(nil), snapshot.Panes...)
	sort.Slice(panes, func(i, j int) bool {
		a, b := panes[i].Rect, panes[j].Rect
		if mode == "columns" && a.X != b.X {
			return a.X < b.X
		}
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		return a.X < b.X
	})
	var result []string
	for _, pane := range panes {
		result = append(result, pane.ID)
	}
	return result
}

func checkGeometry(t *testing.T, mode string, snapshot layout.Snapshot) {
	t.Helper()
	xs, ys := map[int]bool{}, map[int]bool{}
	for _, pane := range snapshot.Panes {
		xs[pane.Rect.X] = true
		ys[pane.Rect.Y] = true
	}
	switch mode {
	case "columns":
		if len(xs) != len(snapshot.Panes) || len(ys) != 1 {
			t.Fatalf("columns geometry: %+v", snapshot.Panes)
		}
	case "rows":
		if len(ys) != len(snapshot.Panes) || len(xs) != 1 {
			t.Fatalf("rows geometry: %+v", snapshot.Panes)
		}
	case "grid":
		if len(ys) != 2 || len(xs) < 2 {
			t.Fatalf("grid geometry: %+v", snapshot.Panes)
		}
	case "spiral":
		if len(ys) < 2 || len(xs) < 2 {
			t.Fatalf("spiral geometry: %+v", snapshot.Panes)
		}
	}
}
