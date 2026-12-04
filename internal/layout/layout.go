package layout

import (
	"errors"
	"fmt"
	"sort"
)

type Mode string

const (
	Spiral  Mode = "spiral"
	Columns Mode = "columns"
	Rows    Mode = "rows"
	Grid    Mode = "grid"
)

var modes = []Mode{Spiral, Columns, Rows, Grid}

func Next(mode Mode, step int) Mode {
	index := 0
	for i, m := range modes {
		if m == mode {
			index = i
			break
		}
	}
	return modes[(index+step%len(modes)+len(modes))%len(modes)]
}

type Pane struct {
	ID   string `json:"pane_id"`
	Rect struct {
		X      int `json:"x"`
		Y      int `json:"y"`
		Width  int `json:"width"`
		Height int `json:"height"`
	} `json:"rect"`
}

type Snapshot struct {
	TabID       string `json:"tab_id"`
	WorkspaceID string `json:"workspace_id"`
	Focused     string `json:"focused_pane_id"`
	Zoomed      bool   `json:"zoomed"`
	Panes       []Pane `json:"panes"`
}

type Context struct {
	PaneID      string `json:"focused_pane_id"`
	TabID       string `json:"tab_id"`
	WorkspaceID string `json:"workspace_id"`
	CWD         string `json:"focused_pane_cwd"`
}

type API interface {
	Layout(pane string) (Snapshot, error)
	Split(pane, direction, cwd string) (string, error)
	MoveNewTab(pane string) (string, string, error)
	Move(pane, tab, target, direction string, ratio float64) (string, error)
	Focus(pane string) error
	Notify(title string) error
}

type Move struct {
	Pane      string
	Target    string
	Direction string
	Ratio     float64
}

// Order returns the visual order before the layout is changed.
func Order(mode Mode, panes []Pane) []Pane {
	ordered := append([]Pane(nil), panes...)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i].Rect, ordered[j].Rect
		if mode == Columns && a.X != b.X {
			return a.X < b.X
		}
		if a.Y != b.Y {
			return a.Y < b.Y
		}
		return a.X < b.X
	})
	return ordered
}

// Plan starts with the invoking pane when explicitly switching layouts.
func Plan(mode Mode, anchor string, panes []Pane) ([]Move, error) {
	if len(panes) == 0 || anchor == "" {
		return nil, errors.New("missing panes or anchor")
	}
	ordered := Order(mode, panes)
	ids := []string{anchor}
	found := false
	for _, pane := range ordered {
		if pane.ID == anchor {
			found = true
		} else {
			ids = append(ids, pane.ID)
		}
	}
	if !found {
		return nil, errors.New("invoking pane is no longer in the tab")
	}
	return planOrdered(mode, ids)
}

func planOrdered(mode Mode, ids []string) ([]Move, error) {
	if len(ids) == 0 {
		return nil, errors.New("missing panes")
	}
	var result []Move
	add := func(pane, target, direction string, ratio float64) {
		result = append(result, Move{pane, target, direction, ratio})
	}
	switch mode {
	case Spiral:
		for i := 1; i < len(ids); i++ {
			direction := "right"
			if i%2 == 0 {
				direction = "down"
			}
			add(ids[i], ids[i-1], direction, .5)
		}
	case Columns, Rows:
		direction := "right"
		if mode == Rows {
			direction = "down"
		}
		for i := 1; i < len(ids); i++ {
			add(ids[i], ids[i-1], direction, 1/float64(len(ids)-i+1))
		}
	case Grid:
		top := len(ids)
		if top == 4 {
			top = 2
		} else if top > 4 {
			top = 3
		}
		if top < len(ids) {
			add(ids[top], ids[0], "down", .5)
		}
		for i := 1; i < top; i++ {
			add(ids[i], ids[i-1], "right", 1/float64(top-i+1))
		}
		for i := top + 1; i < len(ids); i++ {
			add(ids[i], ids[i-1], "right", 1/float64(len(ids)-i+1))
		}
	default:
		return nil, fmt.Errorf("unknown layout %q", mode)
	}
	return result, nil
}

func SnapshotFor(api API, ctx Context) (Snapshot, error) {
	return snapshotFor(api, ctx, false)
}

// Closing a zoomed pane must remain possible.
func SnapshotForClose(api API, ctx Context) (Snapshot, error) {
	return snapshotFor(api, ctx, true)
}

func snapshotFor(api API, ctx Context, allowZoom bool) (Snapshot, error) {
	if ctx.PaneID == "" || ctx.TabID == "" || ctx.WorkspaceID == "" {
		return Snapshot{}, errors.New("incomplete action context")
	}
	snapshot, err := api.Layout(ctx.PaneID)
	if err != nil {
		return snapshot, err
	}
	if snapshot.TabID != ctx.TabID || snapshot.WorkspaceID != ctx.WorkspaceID {
		return snapshot, errors.New("pane changed since action was invoked")
	}
	if snapshot.Zoomed && !allowZoom {
		return snapshot, errors.New("unzoom the pane before changing layouts")
	}
	return snapshot, nil
}

// Apply stages existing panes in a temporary tab, then moves them back.
// No pane is ever closed, including on errors.
func Apply(api API, snapshot Snapshot, anchor string, mode Mode) error {
	plan, err := Plan(mode, anchor, snapshot.Panes)
	if err != nil {
		return err
	}
	return applyPlan(api, snapshot, anchor, mode, plan)
}

// ApplyOrdered preserves the caller-provided order, including the new pane.
func ApplyOrdered(api API, snapshot Snapshot, ids []string, mode Mode) error {
	plan, err := planOrdered(mode, ids)
	if err != nil {
		return err
	}
	return applyPlan(api, snapshot, ids[0], mode, plan)
}

func applyPlan(api API, snapshot Snapshot, anchor string, mode Mode, plan []Move) error {
	if len(plan) == 0 {
		return nil
	}
	stage, _, err := api.MoveNewTab(plan[0].Pane)
	if err != nil {
		return fmt.Errorf("stage pane %s: %w", plan[0].Pane, err)
	}
	staged := []string{plan[0].Pane}
	recoverStaged := func(cause error) error {
		var left []string
		for _, pane := range staged {
			if _, moveErr := api.Move(pane, snapshot.TabID, anchor, "right", .5); moveErr != nil {
				left = append(left, pane)
			}
		}
		if len(left) > 0 {
			return fmt.Errorf("%w; panes %v remain in temporary tab %s", cause, left, stage)
		}
		return cause
	}
	for _, move := range plan[1:] {
		id, err := api.Move(move.Pane, stage, staged[len(staged)-1], "right", .5)
		if err != nil {
			return recoverStaged(fmt.Errorf("stage pane %s: %w", move.Pane, err))
		}
		staged = append(staged, id)
	}
	for _, move := range plan {
		_, err := api.Move(move.Pane, snapshot.TabID, move.Target, move.Direction, move.Ratio)
		if err != nil {
			return recoverStaged(fmt.Errorf("apply %s layout: %w", mode, err))
		}
		for i, pane := range staged {
			if pane == move.Pane {
				staged = append(staged[:i], staged[i+1:]...)
				break
			}
		}
	}
	return nil
}
