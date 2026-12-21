package menu

// Command identifies an action carried by a menu node.
type Command string

const (
	CmdBoot         Command = "boot"
	CmdColdBoot     Command = "cold-boot"
	CmdNoAudio      Command = "no-audio"
	CmdShutdown     Command = "shutdown"
	CmdCopyName     Command = "copy-name"
	CmdCopySerial   Command = "copy-serial"
	CmdDelete       Command = "delete"
	CmdRefresh      Command = "refresh"
	CmdEditConfig   Command = "edit-config"
	CmdStartAtLogin Command = "start-at-login"
	CmdDismissError Command = "dismiss-error"
	CmdQuit         Command = "quit"
)

// Node is a platform-neutral menu entry. It carries no Fyne types so it can be
// hashed and tested without a GUI.
type Node struct {
	Label     string  `json:"label,omitempty"`
	Cmd       Command `json:"cmd,omitempty"`
	Arg       string  `json:"arg,omitempty"`
	Checked   bool    `json:"checked,omitempty"`
	Disabled  bool    `json:"disabled,omitempty"`
	Separator bool    `json:"separator,omitempty"`
	Children  []Node  `json:"children,omitempty"`
}

// AVD is one device row in the menu.
type AVD struct {
	Name    string
	Serial  string
	Running bool
}

// State is the complete input to Build.
type State struct {
	SDKPath       string
	Error         string
	PendingDelete string
	AVDs          []AVD
	StartAtLogin  bool
}
