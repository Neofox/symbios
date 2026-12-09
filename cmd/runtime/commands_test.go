package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadCommandsValidatesWholeScriptInOrder(t *testing.T) {
	const a = `{"commandId":"cmd_00000001","worldId":"wld_island","creatureId":"ent_000001","issuer":"test_script","observedTick":0,"expiresAtTick":100,"issuedAtUnixMillis":1796637600000,"action":{"kind":"move_to","position":{"x":1.5,"y":1,"z":2.5}}}`
	b := strings.Replace(a, "cmd_00000001", "cmd_00000002", 1)
	if commands, err := loadCommands(""); err != nil || len(commands) != 0 {
		t.Fatalf("optional command file: %v, %v", commands, err)
	}
	path := filepath.Join(t.TempDir(), "commands.json")
	for _, tc := range []struct {
		name, raw string
		valid     bool
	}{
		{"empty", "[]", true},
		{"ordered", "[" + b + "," + a + "]", true},
		{"null", "null", false},
		{"object", a, false},
		{"trailing value", "[] []", false},
		{"bad command after valid", "[" + a + ",{}]", false},
		{"unknown field", "[" + strings.Replace(a, `"observedTick":0`, `"observedTick":0,"extra":true`, 1) + "]", false},
		{"duplicate field", "[" + strings.Replace(a, `"observedTick":0`, `"observedTick":0,"observedTick":1`, 1) + "]", false},
		{"mixed issuers", "[" + a + "," + strings.Replace(b, "test_script", "admin", 1) + "]", false},
		{"window ends before observation", "[" + a + "," + strings.Replace(b, `"observedTick":0`, `"observedTick":101`, 1) + "]", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.raw), 0600); err != nil {
				t.Fatal(err)
			}
			commands, err := loadCommands(path)
			if (err == nil) != tc.valid || err != nil && len(commands) != 0 {
				t.Fatalf("loaded %v, err %v", commands, err)
			}
			if tc.name == "ordered" && (len(commands) != 2 || commands[0].CommandID != "cmd_00000002" || commands[1].CommandID != "cmd_00000001") {
				t.Fatalf("wrong command order: %+v", commands)
			}
		})
	}
}
