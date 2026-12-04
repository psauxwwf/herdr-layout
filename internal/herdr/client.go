package herdr

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"

	"herdr-layout/internal/layout"
)

type Client struct{ Socket string }

func (c Client) call(method string, params any, result any) error {
	if c.Socket == "" {
		return errors.New("HERDR_SOCKET_PATH is required")
	}
	conn, err := net.DialTimeout("unix", c.Socket, time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	req := struct {
		ID     string `json:"id"`
		Method string `json:"method"`
		Params any    `json:"params"`
	}{"herdr-layout", method, params}
	if err := json.NewEncoder(conn).Encode(req); err != nil {
		return err
	}
	var resp struct {
		ID     string          `json:"id"`
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(conn).Decode(&resp); err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	if resp.ID != req.ID {
		return fmt.Errorf("%s: unexpected response id", method)
	}
	if resp.Error != nil {
		return fmt.Errorf("%s: %s: %s", method, resp.Error.Code, resp.Error.Message)
	}
	if len(resp.Result) == 0 || string(resp.Result) == "null" {
		return fmt.Errorf("%s: missing result", method)
	}
	if result != nil {
		return json.Unmarshal(resp.Result, result)
	}
	return nil
}

func (c Client) Layout(pane string) (layout.Snapshot, error) {
	var out struct {
		Layout layout.Snapshot `json:"layout"`
	}
	err := c.call("pane.layout", map[string]any{"pane_id": pane}, &out)
	return out.Layout, err
}

func (c Client) Split(pane, direction, cwd string) (string, error) {
	params := map[string]any{"target_pane_id": pane, "direction": direction, "focus": false}
	if cwd != "" {
		params["cwd"] = cwd
	}
	var out struct {
		Pane struct {
			ID string `json:"pane_id"`
		} `json:"pane"`
	}
	err := c.call("pane.split", params, &out)
	if err == nil && out.Pane.ID == "" {
		err = errors.New("split returned no pane ID")
	}
	return out.Pane.ID, err
}

func (c Client) move(pane string, destination map[string]any) (string, string, error) {
	var out struct {
		Move struct {
			Changed bool `json:"changed"`
			Pane    struct {
				ID    string `json:"pane_id"`
				TabID string `json:"tab_id"`
			} `json:"pane"`
			Reason string `json:"reason"`
		} `json:"move_result"`
	}
	err := c.call("pane.move", map[string]any{"pane_id": pane, "destination": destination, "focus": false}, &out)
	if err == nil && (!out.Move.Changed || out.Move.Pane.ID == "" || out.Move.Pane.TabID == "") {
		err = fmt.Errorf("pane move did not succeed: %s", out.Move.Reason)
	}
	if err == nil && out.Move.Pane.ID != pane {
		err = fmt.Errorf("pane ID changed from %s to %s in tab %s", pane, out.Move.Pane.ID, out.Move.Pane.TabID)
	}
	return out.Move.Pane.TabID, out.Move.Pane.ID, err
}

func (c Client) MoveNewTab(pane string) (string, string, error) {
	return c.move(pane, map[string]any{"type": "new_tab"})
}

func (c Client) Move(pane, tab, target, direction string, ratio float64) (string, error) {
	_, id, err := c.move(pane, map[string]any{
		"type": "tab", "tab_id": tab, "target_pane_id": target,
		"split": direction, "ratio": ratio,
	})
	return id, err
}

func (c Client) Focus(pane string) error {
	return c.call("pane.focus", map[string]any{"pane_id": pane}, nil)
}

func (c Client) Close(pane string) error {
	return c.call("pane.close", map[string]any{"pane_id": pane}, nil)
}

// Auto Title is optional; it handles tab numbering independently.
func (c Client) RefreshTitles() error {
	return c.call("plugin.action.invoke", map[string]any{
		"plugin_id": "herdr-auto-title", "action_id": "refresh",
	}, nil)
}

func (c Client) Notify(title string) error {
	return c.call("notification.show", map[string]any{"title": title, "sound": "none"}, nil)
}
