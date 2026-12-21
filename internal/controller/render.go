package controller

import (
	"fyne.io/fyne/v2"

	"github.com/circleous/droiddock/internal/menu"
)

// render maps the platform-neutral menu tree onto Fyne menu items.
func render(nodes []menu.Node, dispatch func(menu.Command, string)) *fyne.Menu {
	items := make([]*fyne.MenuItem, 0, len(nodes))
	for _, node := range nodes {
		items = append(items, renderNode(node, dispatch))
	}
	return fyne.NewMenu("DroidDock", items...)
}

func renderNode(node menu.Node, dispatch func(menu.Command, string)) *fyne.MenuItem {
	if node.Separator {
		return fyne.NewMenuItemSeparator()
	}

	item := &fyne.MenuItem{
		Label:    node.Label,
		Checked:  node.Checked,
		Disabled: node.Disabled,
	}

	if len(node.Children) > 0 {
		children := make([]*fyne.MenuItem, 0, len(node.Children))
		for _, child := range node.Children {
			children = append(children, renderNode(child, dispatch))
		}
		item.ChildMenu = fyne.NewMenu(node.Label, children...)
		return item
	}

	if node.Cmd != "" {
		cmd, arg := node.Cmd, node.Arg
		item.Action = func() {
			dispatch(cmd, arg)
		}
	}
	return item
}
