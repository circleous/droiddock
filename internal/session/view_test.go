package session

import (
	"reflect"
	"testing"

	"github.com/circleous/droiddock/internal/menu"
)

func nodeByLabel(nodes []menu.Node, label string) (menu.Node, bool) {
	for _, node := range nodes {
		if node.Label == label {
			return node, true
		}
	}
	return menu.Node{}, false
}

func childLabels(node menu.Node) []string {
	labels := make([]string, 0, len(node.Children))
	for _, child := range node.Children {
		if child.Separator {
			continue
		}
		labels = append(labels, child.Label)
	}
	return labels
}

func TestViewRunningAndStoppedRows(t *testing.T) {
	s := baseState()
	s.Running = running{
		states: map[string]string{"emulator-5556": "device", "emulator-5554": "device"},
		names:  map[string]string{"emulator-5556": "Pixel_4", "emulator-5554": "Pixel_4"},
	}

	nodes := View(s)

	runningNode, ok := nodeByLabel(nodes, "● Pixel_4")
	if !ok {
		t.Fatalf("running AVD row missing: %+v", nodes)
	}
	wantRunning := []string{"Shutdown", "Copy name", "Copy serial", "Delete…"}
	if got := childLabels(runningNode); !reflect.DeepEqual(got, wantRunning) {
		t.Fatalf("running children = %v, want %v", got, wantRunning)
	}
	for _, child := range runningNode.Children {
		if child.Label == "Shutdown" && (child.Cmd != menu.CmdShutdown || child.Arg != "emulator-5554") {
			t.Fatalf("shutdown command = %+v, want lowest serial emulator-5554", child)
		}
		if child.Label == "Copy serial" && child.Arg != "emulator-5554" {
			t.Fatalf("copy serial arg = %q, want emulator-5554", child.Arg)
		}
	}

	stoppedNode, ok := nodeByLabel(nodes, "○ A16_Playstore")
	if !ok {
		t.Fatalf("stopped AVD row missing: %+v", nodes)
	}
	wantStopped := []string{"Boot", "Cold boot", "Run without audio", "Copy name", "Delete…"}
	if got := childLabels(stoppedNode); !reflect.DeepEqual(got, wantStopped) {
		t.Fatalf("stopped children = %v, want %v", got, wantStopped)
	}
}

func TestViewPendingDeleteLabel(t *testing.T) {
	s := baseState()
	s.pendingDelete = pendingDelete{name: "Pixel_4", gen: 1}
	nodes := View(s)
	device, ok := nodeByLabel(nodes, "○ Pixel_4")
	if !ok {
		t.Fatalf("Pixel_4 row missing: %+v", nodes)
	}
	if _, ok := nodeByLabel(device.Children, "Confirm delete Pixel_4"); !ok {
		t.Fatalf("pending delete confirmation label missing: %+v", device.Children)
	}
}

func TestViewNoticePrecedence(t *testing.T) {
	s := baseState()
	s.ErrorText = "launch Pixel_4: boom"
	s.TrackerStatus = "adb server unreachable - Running state unavailable"
	nodes := View(s)
	if _, ok := nodeByLabel(nodes, "⚠ launch Pixel_4: boom"); !ok {
		t.Fatalf("action notice should win: %+v", nodes)
	}
	if _, ok := nodeByLabel(nodes, "⚠ adb server unreachable - Running state unavailable"); ok {
		t.Fatalf("tracker notice should be hidden while action notice exists")
	}

	s.ErrorText = ""
	nodes = View(s)
	if _, ok := nodeByLabel(nodes, "⚠ adb server unreachable - Running state unavailable"); !ok {
		t.Fatalf("tracker notice should show when action notice empty: %+v", nodes)
	}

	s.TrackerStatus = ""
	nodes = View(s)
	for _, node := range nodes {
		if node.Cmd == menu.CmdDismissError {
			t.Fatalf("no notice should render no error row: %+v", nodes)
		}
	}
}

func TestViewEmptyAndSettings(t *testing.T) {
	s := baseState()
	s.Entries = nil
	nodes := View(s)
	if _, ok := nodeByLabel(nodes, "No AVDs found"); !ok {
		t.Fatalf("empty session should show No AVDs found: %+v", nodes)
	}
	settings, ok := nodeByLabel(nodes, "Settings")
	if !ok {
		t.Fatalf("settings row missing: %+v", nodes)
	}
	if got := childLabels(settings); !reflect.DeepEqual(got, []string{"Android SDK: /sdk", "Edit config file…", "Refresh now", "Start at login"}) {
		t.Fatalf("settings children = %v", got)
	}
}
