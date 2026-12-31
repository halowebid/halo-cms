package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/models"
)

func main() {
	id := flag.String("id", "", "plugin ID")
	language := flag.String("language", "", "source language: js or ts")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected arguments")
		os.Exit(1)
	}
	if err := generate(*id, *language); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(id, language string) error {
	if language != "js" && language != "ts" {
		return fmt.Errorf("language must be js or ts")
	}
	manifest := models.PluginManifest{
		ManifestVersion: 1,
		ID:              id,
		Name:            id,
		Version:         "1.0.0",
		SDK:             "^1.0.0",
		Entries:         models.PluginEntries{Converter: "converter.mjs"},
		Capabilities:    []string{"migration.convert"},
	}
	if err := plugins.ValidateManifest(manifest, "", nil); err != nil {
		return err
	}
	// Manifest validation trims IDs, but directory names must match exactly.
	if filepath.Base(id) != id || id != strings.TrimSpace(id) {
		return fmt.Errorf("plugin ID must not contain whitespace or paths")
	}
	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if err := os.Mkdir(id, 0755); err != nil {
		return err
	}
	complete := false
	defer func() {
		if !complete {
			os.RemoveAll(id)
		}
	}()

	sourceName := "converter.mjs"
	signature := `/** @param {{ input: Record<string, unknown> }} request */
export function convert({ input }) {`
	if language == "ts" {
		sourceName = "converter.mts"
		signature = "export function convert({ input }: { input: Record<string, unknown> }) {"
	}
	source := signature + `
  if (typeof input.text !== "string" || input.text.trim() === "") {
    return { ok: false, diagnostics: ["Text input is required."] }
  }
  return { ok: true, output: { kind: "text", value: input.text.trim() } }
}
`
	files := map[string][]byte{
		"package.json": []byte(fmt.Sprintf(`{"name":%q,"private":true,"type":"module"}`+"\n", id)),
		"plugin.json":  append(manifestJSON, '\n'),
		sourceName:     []byte(source),
		"fixture.json": []byte(`{
  "handler": "convert",
  "input": { "text": "  Hello, world!  " }
}
`),
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(id, name), data, 0644); err != nil {
			return err
		}
	}
	complete = true
	return nil
}
