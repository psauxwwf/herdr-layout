package layout

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func panes(n int) []Pane {
	result := make([]Pane, n)
	for i := range result {
		result[i].ID = string(rune('a' + i))
		result[i].Rect.X = i * 10
	}
	return result
}

func TestCycle(t *testing.T) {
	mode := Spiral
	for _, want := range []Mode{Columns, Rows, Grid, Spiral} {
		mode = Next(mode, 1)
		if mode != want {
			t.Fatalf("got %q, want %q", mode, want)
		}
	}
	if got := Next(Spiral, -1); got != Grid {
		t.Fatalf("previous: %q", got)
	}
}

func TestPlans(t *testing.T) {
	tests := []struct {
		mode Mode
		want []Move
	}{
		{Spiral, []Move{{"b", "a", "right", .5}, {"c", "b", "down", .5}, {"d", "c", "right", .5}}},
		{Columns, []Move{{"b", "a", "right", .25}, {"c", "b", "right", 1.0 / 3}, {"d", "c", "right", .5}}},
		{Rows, []Move{{"b", "a", "down", .25}, {"c", "b", "down", 1.0 / 3}, {"d", "c", "down", .5}}},
		{Grid, []Move{{"c", "a", "down", .5}, {"b", "a", "right", .5}, {"d", "c", "right", .5}}},
	}
	for _, tt := range tests {
		got, err := Plan(tt.mode, "a", panes(4))
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %#v (%v), want %#v", tt.mode, got, err, tt.want)
		}
	}
}

type fakeAPI struct {
	where    map[string]string
	failPane string
}

func (f *fakeAPI) Layout(string) (Snapshot, error) { return Snapshot{}, nil }
func (f *fakeAPI) Split(string, string, string) (string, error) {
	return "", nil
}
func (f *fakeAPI) MoveNewTab(pane string) (string, string, error) {
	f.where[pane] = "stage"
	return "stage", pane, nil
}
func (f *fakeAPI) Move(pane, tab, target, direction string, ratio float64) (string, error) {
	if f.failPane == pane {
		f.failPane = ""
		return "", errors.New("injected failure")
	}
	f.where[pane] = tab
	return pane, nil
}
func (f *fakeAPI) Focus(string) error  { return nil }
func (f *fakeAPI) Notify(string) error { return nil }

func TestApplyFailureRecoversStagedPanes(t *testing.T) {
	api := &fakeAPI{where: map[string]string{"a": "original", "b": "original", "c": "original"}, failPane: "c"}
	err := Apply(api, Snapshot{TabID: "original", Panes: panes(3)}, "a", Columns)
	if err == nil || !strings.Contains(err.Error(), "injected failure") {
		t.Fatalf("unexpected error: %v", err)
	}
	for pane, tab := range api.where {
		if tab != "original" {
			t.Errorf("pane %s left in %s", pane, tab)
		}
	}
}
