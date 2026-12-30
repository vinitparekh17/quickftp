package main

import (
	"os"
	"strings"
	"testing"
)

// The menu and the page live in different languages, so nothing else would notice
// a menu entry that does nothing or a shortcut that only the menu knows.
func TestMenuCommandsAndShortcutsExistInTheFrontend(t *testing.T) {
	raw, err := os.ReadFile("frontend/src/lib/commands.ts")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	seen := map[string]bool{}
	for _, m := range menus {
		for _, entry := range m.entries {
			if entry.command == "" || entry.command == "quit" {
				continue
			}
			if seen[entry.command] {
				t.Errorf("command %q is in the menu twice", entry.command)
			}
			seen[entry.command] = true
			if !strings.Contains(source, "'"+entry.command+"':") && !strings.Contains(source, "\n  "+entry.command+":") {
				t.Errorf("%q: command %q is not handled in commands.ts", entry.label, entry.command)
			}
			if _, keys, found := strings.Cut(entry.label, "\t"); found && !strings.Contains(source, "'"+keys+"': '"+entry.command+"'") && !strings.Contains(source, "\n  "+keys+": '"+entry.command+"'") {
				t.Errorf("shortcut %s is not mapped to %q in commands.ts", keys, entry.command)
			}
		}
	}
}
