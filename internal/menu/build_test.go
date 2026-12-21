package menu

import (
	"reflect"
	"testing"
)

func TestBuildStoppedAVD(t *testing.T) {
	nodes := Build(State{SDKPath: "/sdk", AVDs: []AVD{{Name: "Pixel_4"}}})

	device := requireNode(t, nodes, "○ Pixel_4")
	labels := leafLabels(device.Children)
	want := []string{"Boot", "Cold boot", "Run without audio", "Copy name", "Delete…"}
	if !reflect.DeepEqual(labels, want) {
		t.Fatalf("stopped children = %v, want %v", labels, want)
	}

	assertCommand(t, device.Children, "Boot", CmdBoot, "Pixel_4")
	assertCommand(t, device.Children, "Cold boot", CmdColdBoot, "Pixel_4")
	assertCommand(t, device.Children, "Run without audio", CmdNoAudio, "Pixel_4")
	assertCommand(t, device.Children, "Copy name", CmdCopyName, "Pixel_4")
	assertCommand(t, device.Children, "Delete…", CmdDelete, "Pixel_4")
}

func TestBuildRunningAVD(t *testing.T) {
	nodes := Build(State{
		SDKPath: "/sdk",
		AVDs:    []AVD{{Name: "Pixel_4", Serial: "emulator-5554", Running: true}},
	})

	device := requireNode(t, nodes, "● Pixel_4")
	labels := leafLabels(device.Children)
	want := []string{"Shutdown", "Copy name", "Copy serial", "Delete…"}
	if !reflect.DeepEqual(labels, want) {
		t.Fatalf("running children = %v, want %v", labels, want)
	}

	assertCommand(t, device.Children, "Shutdown", CmdShutdown, "emulator-5554")
	assertCommand(t, device.Children, "Copy name", CmdCopyName, "Pixel_4")
	assertCommand(t, device.Children, "Copy serial", CmdCopySerial, "emulator-5554")
}

func TestBuildPendingDelete(t *testing.T) {
	nodes := Build(State{
		AVDs:          []AVD{{Name: "Pixel_4"}},
		PendingDelete: "Pixel_4",
	})
	device := requireNode(t, nodes, "○ Pixel_4")
	assertCommand(t, device.Children, "Confirm delete Pixel_4", CmdDelete, "Pixel_4")
}

func TestBuildErrorRow(t *testing.T) {
	nodes := Build(State{Error: "boom"})
	if nodes[0].Label != "⚠ boom" || nodes[0].Cmd != CmdDismissError || nodes[0].Disabled {
		t.Fatalf("error node = %+v", nodes[0])
	}
	if !nodes[1].Separator {
		t.Fatalf("expected separator after error row")
	}
}

func TestBuildNoAVDs(t *testing.T) {
	nodes := Build(State{})
	noAVDs := requireNode(t, nodes, "No AVDs found")
	if !noAVDs.Disabled {
		t.Fatalf("No AVDs found should be disabled")
	}
}

func TestBuildSettings(t *testing.T) {
	nodes := Build(State{SDKPath: "/sdk"})
	settings := requireNode(t, nodes, "Settings")
	labels := leafLabels(settings.Children)
	want := []string{"Android SDK: /sdk", "Edit config file…", "Refresh now", "Start at login"}
	if !reflect.DeepEqual(labels, want) {
		t.Fatalf("settings children = %v, want %v", labels, want)
	}
	if !settings.Children[0].Disabled {
		t.Fatalf("SDK info should be disabled")
	}
	assertCommand(t, settings.Children, "Edit config file…", CmdEditConfig, "")
	assertCommand(t, settings.Children, "Refresh now", CmdRefresh, "")
	assertCommand(t, settings.Children, "Start at login", CmdStartAtLogin, "")
	if requireNode(t, settings.Children, "Start at login").Checked {
		t.Fatal("start at login is checked while off")
	}
	on := Build(State{SDKPath: "/sdk", StartAtLogin: true})
	if !requireNode(t, requireNode(t, on, "Settings").Children, "Start at login").Checked {
		t.Fatal("start at login is not checked while on")
	}

	empty := Build(State{})
	if got := requireNode(t, empty, "Settings").Children[0].Label; got != "Android SDK: not found" {
		t.Fatalf("empty SDK label = %q", got)
	}
}

func TestBuildQuit(t *testing.T) {
	nodes := Build(State{})
	quit := requireNode(t, nodes, "Quit")
	if quit.Cmd != CmdQuit {
		t.Fatalf("Quit cmd = %q", quit.Cmd)
	}
}

func TestHashStableAndSensitive(t *testing.T) {
	a := Build(State{SDKPath: "/sdk", AVDs: []AVD{{Name: "Pixel_4"}}})
	b := Build(State{SDKPath: "/sdk", AVDs: []AVD{{Name: "Pixel_4"}}})
	if Hash(a) != Hash(b) {
		t.Fatalf("equal states produced different hashes")
	}

	c := Build(State{SDKPath: "/sdk", AVDs: []AVD{{Name: "Pixel_4", Running: true, Serial: "emulator-5554"}}})
	if Hash(a) == Hash(c) {
		t.Fatalf("different states produced the same hash")
	}
}

func requireNode(t *testing.T, nodes []Node, label string) Node {
	t.Helper()
	for _, node := range nodes {
		if node.Label == label {
			return node
		}
	}
	t.Fatalf("node %q not found in %+v", label, nodes)
	return Node{}
}

func leafLabels(nodes []Node) []string {
	labels := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if node.Separator {
			continue
		}
		labels = append(labels, node.Label)
	}
	return labels
}

func assertCommand(t *testing.T, nodes []Node, label string, cmd Command, arg string) {
	t.Helper()
	for _, node := range nodes {
		if node.Label != label {
			continue
		}
		if node.Cmd != cmd || node.Arg != arg {
			t.Fatalf("%q = (%q, %q), want (%q, %q)", label, node.Cmd, node.Arg, cmd, arg)
		}
		return
	}
	t.Fatalf("node %q not found", label)
}
