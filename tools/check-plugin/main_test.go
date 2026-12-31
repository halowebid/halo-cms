package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPluginPreflight(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(t.TempDir(), "check-plugin")
	if out, err := exec.Command("go", "build", "-mod=readonly", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want ...string) {
		t.Helper()
		cmd := exec.Command(binary, root)
		cmd.Dir = "../.."
		out, err := cmd.Output()
		if (err != nil) != (len(want) > 0) {
			t.Fatalf("exit: %v %s", err, out)
		}
		var report struct {
			Diagnostics []diagnostic `json:"diagnostics"`
		}
		if err := json.Unmarshal(out, &report); err != nil {
			t.Fatal(err)
		}
		if len(report.Diagnostics) != len(want) {
			t.Fatalf("want %v, got %s", want, out)
		}
		for _, field := range want {
			found := false
			for _, d := range report.Diagnostics {
				if d.Contribution == field && d.File != "" && d.Cause != "" && d.Repair != "" {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing %s: %s", field, out)
			}
		}
	}
	const manifest = `{"manifestVersion":1,"id":"sample","name":"Sample","version":"1.0.0","sdk":"^1.0.0","entries":{"server":"server.mjs"},"contributes":{"routes":[{"path":"/plugins/sample/list","method":"GET"}],"documentActions":[{"id":"save","label":"Save","handler":"save"}]}}`
	write("plugin.json", manifest)
	write("package.json", `{"peerDependencies":{"lexical":"^0.54.0"}}`)
	write("server.mjs", `throw new Error("do not run"); export function handleRoute() {} export {save} from "./save.mjs"`)
	write("save.mjs", `export function save(){}`)
	check()
	write("plugin.json", strings.Replace(manifest, `"routes":`, `"nodes":[{"type":"sample:card","schemaVersion":2,"renderer":"renderCard","historicalReader":"readCard"}],"routes":`, 1))
	check("contributes.nodes[0].historicalReader")
	write("server.mjs", `export function handleRoute() {} export function save() {} export function readCard() {}`)
	check()
	write("plugin.json", manifest)
	write("package.json", `{"dependencies":{"lexical":"^9.0.0","@lexical/list":"^9.0.0"}}`)
	write("server.mjs", `export function handleRoute() {} export function unexpected() {}`)
	check("dependencies.lexical", "dependencies.@lexical/list", "contributes.documentActions[0].handler", "entries.server")
	write("package.json", `{"peerDependencies":{"@lexical/unknown":"^0.54.0"}}`)
	write("server.mjs", `export * from "../outside.mjs"`)
	check("peerDependencies.@lexical/unknown", "entries.server")
	write("package.json", `{}`)
	write("server.mjs", `export * from "./link.mjs"`)
	if err := os.Symlink(binary, filepath.Join(root, "link.mjs")); err != nil {
		t.Fatal(err)
	}
	check("entries.server")
	write("plugin.json", strings.Replace(manifest, "server.mjs", "../outside.mjs", 1))
	check("entries.server")
	write("plugin.json", manifest)
	if err := os.Remove(filepath.Join(root, "server.mjs")); err != nil {
		t.Fatal(err)
	}
	check("entries.server")
	write("plugin.json", "{")
	check("plugin.json")
}
