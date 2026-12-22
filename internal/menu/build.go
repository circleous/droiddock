package menu

import (
	"encoding/json"
)

// Build turns controller state into the tray menu tree.
func Build(state State) []Node {
	nodes := make([]Node, 0, len(state.AVDs)+6)

	if state.Error != "" {
		nodes = append(nodes, Node{Label: "⚠ " + state.Error, Cmd: CmdDismissError})
		nodes = append(nodes, separator())
	}

	if len(state.AVDs) == 0 {
		nodes = append(nodes, Node{Label: "No AVDs found", Disabled: true})
	} else {
		for _, device := range state.AVDs {
			nodes = append(nodes, avdNode(device, state.PendingDelete))
		}
	}

	nodes = append(nodes, separator())
	nodes = append(nodes, settingsNode(state.SDKPath, state.StartAtLogin))
	nodes = append(nodes, separator())
	nodes = append(nodes, Node{Label: "Quit", Cmd: CmdQuit})
	return nodes
}

// Hash returns a fingerprint of a node tree that is equal for equal trees. The
// controller compares fingerprints to skip updating the tray when the menu has
// not changed.
func Hash(nodes []Node) string {
	data, err := json.Marshal(nodes)
	if err != nil {
		return ""
	}
	return string(data)
}

func avdNode(device AVD, pendingDelete string) Node {
	marker := "○ "
	if device.Running {
		marker = "● "
	}

	deleteLabel := "Delete…"
	if pendingDelete == device.Name {
		deleteLabel = "Confirm delete " + device.Name
	}

	node := Node{Label: marker + device.Name}
	if device.Running {
		node.Children = []Node{
			{Label: "Shutdown", Cmd: CmdShutdown, Arg: device.Serial},
			separator(),
			{Label: "Copy name", Cmd: CmdCopyName, Arg: device.Name},
			{Label: "Copy serial", Cmd: CmdCopySerial, Arg: device.Serial},
			separator(),
			{Label: deleteLabel, Cmd: CmdDelete, Arg: device.Name},
		}
		return node
	}

	node.Children = []Node{
		{Label: "Boot", Cmd: CmdBoot, Arg: device.Name},
		{Label: "Cold boot", Cmd: CmdColdBoot, Arg: device.Name},
		{Label: "Run without audio", Cmd: CmdNoAudio, Arg: device.Name},
		separator(),
		{Label: "Copy name", Cmd: CmdCopyName, Arg: device.Name},
		separator(),
		{Label: deleteLabel, Cmd: CmdDelete, Arg: device.Name},
	}
	return node
}

func settingsNode(sdkPath string, startAtLogin bool) Node {
	label := "Android SDK: not found"
	if sdkPath != "" {
		label = "Android SDK: " + sdkPath
	}
	return Node{
		Label: "Settings",
		Children: []Node{
			{Label: label, Disabled: true},
			{Label: "Edit config file…", Cmd: CmdEditConfig},
			{Label: "Refresh now", Cmd: CmdRefresh},
			separator(),
			{Label: "Start at login", Cmd: CmdStartAtLogin, Checked: startAtLogin},
		},
	}
}

func separator() Node {
	return Node{Separator: true}
}
