package main

import (
	"github.com/wailsapp/wails/v2/pkg/menu"
	wailsRuntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

type menuEntry struct {
	label   string // the text after a tab is shown as the shortcut
	command string // handled in frontend/src/lib/commands.ts; empty for a separator
}

// The page handles the keys itself, because Wails passes every key to it as well.
// Registering them here too would run a command twice, so the menu only shows them.
var menus = []struct {
	title   string
	entries []menuEntry
}{
	{"&File", []menuEntry{
		{"&Import all data…", "import-all"},
		{"&Export all data…", "export-all"},
		{},
		{"E&xit", "quit"},
	}},
	{"&Project", []menuEntry{
		{"&Add project…\tCtrl+N", "project-add"},
		{"&Edit project…", "project-edit"},
		{"&Import project…", "project-import"},
		{"E&xport project…", "project-export"},
		{},
		{"&Delete project…", "project-delete"},
	}},
	{"&Connection", []menuEntry{
		{"&Add connection…\tCtrl+Shift+N", "connection-add"},
		{"&Edit connection…", "connection-edit"},
		{"&Test login", "connection-test"},
		{"&Browse server files\tCtrl+B", "server-files"},
		{"&Import connection…", "connection-import"},
		{"E&xport connection…", "connection-export"},
		{},
		{"&Delete connection…", "connection-delete"},
	}},
	{"&Deploy", []menuEntry{
		{"&Review deployment…\tCtrl+Shift+D", "review"},
		{"&Show running deployment", "show-live"},
		{"&Cancel deployment", "cancel-deploy"},
		{},
		{"Roll &back selected run…", "rollback"},
		{"&Open backup folder", "open-backup"},
	}},
	{"&View", []menuEntry{
		{"Choose &project…\tCtrl+1", "choose-project"},
		{"Choose &connection…\tCtrl+2", "choose-connection"},
		{"&History\tCtrl+3", "focus-history"},
		{"&Detail\tCtrl+4", "focus-detail"},
		{},
		{"&Find in pane\tCtrl+F", "find"},
		{"&Refresh\tF5", "refresh"},
		{"Show or hide h&istory\tCtrl+Shift+H", "toggle-history"},
		{"Show or hide &output\tCtrl+J", "toggle-dock"},
		{"Reset &layout", "reset-layout"},
	}},
	{"&Tools", []menuEntry{
		{"&Options…\tCtrl+,", "options"},
		{},
		{"&Delete all deployment logs…", "delete-logs"},
	}},
	{"&Help", []menuEntry{
		{"&Keyboard shortcuts\tF1", "shortcuts"},
		{"&About QuickFTP", "about"},
	}},
}

func (a *App) menu() *menu.Menu {
	bar := menu.NewMenu()
	for _, m := range menus {
		sub := bar.AddSubmenu(m.title)
		for _, entry := range m.entries {
			if entry.command == "" {
				sub.AddSeparator()
				continue
			}
			command := entry.command
			sub.AddText(entry.label, nil, func(*menu.CallbackData) { a.runMenuCommand(command) })
		}
	}
	return bar
}

func (a *App) runMenuCommand(command string) {
	if a.ctx == nil {
		return
	}
	if command == "quit" {
		wailsRuntime.Quit(a.ctx)
		return
	}
	wailsRuntime.EventsEmit(a.ctx, "menu:command", command)
}
