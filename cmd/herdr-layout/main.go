package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"herdr-layout/internal/herdr"
	"herdr-layout/internal/layout"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "herdr-layout:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 || (args[0] != "next" && args[0] != "previous" && args[0] != "new-pane" && args[0] != "close-pane") {
		return errors.New("usage: herdr-layout next|previous|new-pane|close-pane")
	}
	socket := os.Getenv("HERDR_SOCKET_PATH")
	if socket == "" {
		return errors.New("HERDR_SOCKET_PATH is required")
	}
	var ctx layout.Context
	if err := json.Unmarshal([]byte(os.Getenv("HERDR_PLUGIN_CONTEXT_JSON")), &ctx); err != nil {
		return errors.New("invalid plugin action context")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	hash := sha256.Sum256([]byte(socket))
	dir := filepath.Join(cache, "herdr-layout", hex.EncodeToString(hash[:16]))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	path := filepath.Join(dir, "state.json")
	states := map[string]layout.Mode{}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := json.Unmarshal(data, &states); err != nil || states == nil {
			return errors.New("invalid layout state")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	client := herdr.Client{Socket: socket}
	var snapshot layout.Snapshot
	if args[0] == "close-pane" {
		snapshot, err = layout.SnapshotForClose(client, ctx)
	} else {
		snapshot, err = layout.SnapshotFor(client, ctx)
	}
	if err != nil {
		return err
	}
	mode := selectedMode(states, ctx.TabID)
	if args[0] == "close-pane" {
		ordered := layout.Order(mode, snapshot.Panes)
		ids := make([]string, 0, len(ordered))
		closedIndex := -1
		for _, existing := range ordered {
			if existing.ID == ctx.PaneID {
				closedIndex = len(ids)
			} else {
				ids = append(ids, existing.ID)
			}
		}
		if closedIndex < 0 {
			return errors.New("invoking pane is no longer in the tab")
		}
		if err := client.Close(ctx.PaneID); err != nil {
			return err
		}
		defer client.RefreshTitles()
		if len(ids) == 0 {
			return nil
		}
		focus := ids[0]
		if closedIndex > 0 {
			focus = ids[closedIndex-1]
		}
		if len(ids) == 1 {
			return client.Focus(focus)
		}
		remaining, err := client.Layout(ids[0])
		if err != nil {
			return fmt.Errorf("pane closed; cannot inspect remaining layout: %w", err)
		}
		if remaining.TabID != ctx.TabID || remaining.WorkspaceID != ctx.WorkspaceID {
			return errors.New("pane closed; remaining panes changed tabs")
		}
		if remaining.Zoomed {
			return errors.New("pane closed; unzoom to restore the layout")
		}
		if err := layout.ApplyOrdered(client, remaining, ids, mode); err != nil {
			return fmt.Errorf("pane closed; cannot restore layout: %w", err)
		}
		if err := client.Focus(focus); err != nil {
			return fmt.Errorf("pane closed; cannot focus previous pane: %w", err)
		}
		return nil
	}
	if args[0] == "new-pane" {
		ordered := layout.Order(mode, snapshot.Panes)
		ids := make([]string, 0, len(ordered)+1)
		for _, existing := range ordered {
			ids = append(ids, existing.ID)
		}
		direction := "right"
		if mode == layout.Rows || (mode == layout.Spiral && len(snapshot.Panes)%2 == 0) {
			direction = "down"
		}
		pane, err := client.Split(ctx.PaneID, direction, ctx.CWD)
		if err != nil {
			return err
		}
		ids = append(ids, pane)
		snapshot, err = layout.SnapshotFor(client, ctx)
		if err != nil {
			return fmt.Errorf("created pane %s; cannot inspect layout: %w", pane, err)
		}
		if err := layout.ApplyOrdered(client, snapshot, ids, mode); err != nil {
			return fmt.Errorf("created pane %s; %w", pane, err)
		}
		return client.Focus(pane)
	}
	step := 1
	if args[0] == "previous" {
		step = -1
	}
	mode = layout.Next(mode, step)
	if err := layout.Apply(client, snapshot, ctx.PaneID, mode); err != nil {
		return err
	}
	states[ctx.TabID] = mode
	data, err = json.Marshal(states)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, "state.tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	// Layout succeeds even when no UI client is connected to receive the toast.
	return client.Notify("Layout: " + string(mode))
}

func selectedMode(states map[string]layout.Mode, tabID string) layout.Mode {
	if mode := states[tabID]; mode != "" {
		return mode
	}
	return layout.Grid
}
