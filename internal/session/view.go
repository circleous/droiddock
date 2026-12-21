package session

import "github.com/circleous/droiddock/internal/menu"

// View is the only state-to-menu projection: it maps session state onto the
// menu model.
func View(s State) []menu.Node {
	notice := s.ErrorText
	if notice == "" {
		notice = s.TrackerStatus
	}

	devices := make([]menu.AVD, 0, len(s.Entries))
	for _, entry := range s.Entries {
		serial := s.Running.serialFor(entry.Name)
		devices = append(devices, menu.AVD{
			Name:    entry.Name,
			Serial:  serial,
			Running: serial != "",
		})
	}

	return menu.Build(menu.State{
		SDKPath:       s.Env.SDKRoot,
		Error:         notice,
		PendingDelete: s.pendingDelete.name,
		AVDs:          devices,
		StartAtLogin:  s.StartAtLogin,
	})
}
