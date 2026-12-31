package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/models"
)

func TestConverterCLI(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "converter")
	build := exec.Command("go", "build", "-mod=readonly", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, output)
	}

	for _, language := range []string{"js", "ts"} {
		t.Run(language, func(t *testing.T) {
			work := t.TempDir()
			id := "example-" + language
			command := exec.Command(binary, "-id", id, "-language", language)
			command.Dir = work
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("generate: %v\n%s", err, output)
			}
			dir := filepath.Join(work, id)
			var pkg struct {
				Name string `json:"name"`
			}
			readJSON(t, filepath.Join(dir, "package.json"), &pkg)
			if pkg.Name != id {
				t.Fatalf("unexpected package name %q", pkg.Name)
			}
			var manifest models.PluginManifest
			readJSON(t, filepath.Join(dir, "plugin.json"), &manifest)
			if manifest.ID != id || manifest.Entries.Converter != "converter.mjs" {
				t.Fatalf("unexpected manifest: %+v", manifest)
			}
			if language == "ts" {
				command := exec.Command("pnpm", "exec", "tsc", "--ignoreConfig", "--strict", "--target", "ES2022", "--module", "NodeNext", "--moduleResolution", "NodeNext", "--outDir", dir, filepath.Join(dir, "converter.mts"))
				command.Dir = root
				if output, err := command.CombinedOutput(); err != nil {
					t.Fatalf("compile TypeScript: %v\n%s", err, output)
				}
			}
			if err := plugins.ValidateManifest(manifest, dir, nil); err != nil {
				t.Fatalf("validate manifest: %v", err)
			}
			var fixture plugins.WorkerInvocation
			readJSON(t, filepath.Join(dir, "fixture.json"), &fixture)
			plugin := models.InstalledPlugin{ID: id, Enabled: true, ServerWorkerEnabled: true, ApprovedCapabilities: manifest.Capabilities}
			invoke := func(input map[string]interface{}) plugins.WorkerResult {
				t.Helper()
				fixture.Input = input
				result, err := plugins.InvokeWorker(context.Background(), plugin, dir, manifest.Entries.Converter, "migration.convert", fixture, 0)
				if err != nil {
					t.Fatal(err)
				}
				return result
			}
			result := invoke(fixture.Input)
			if !result.OK || !reflect.DeepEqual(result.Output, map[string]interface{}{"kind": "text", "value": "Hello, world!"}) || len(result.Diagnostics) != 0 {
				t.Fatalf("fixture result: %+v", result)
			}
			result = invoke(map[string]interface{}{"text": "  example  "})
			if !result.OK || !reflect.DeepEqual(result.Output, map[string]interface{}{"kind": "text", "value": "example"}) {
				t.Fatalf("trimmed result: %+v", result)
			}
			for _, input := range []map[string]interface{}{{}, {"text": 42}, {"text": "  "}} {
				result := invoke(input)
				if result.OK || result.Output != nil || !slices.Equal(result.Diagnostics, []string{"Text input is required."}) {
					t.Fatalf("missing input result: %+v", result)
				}
			}
			command = exec.Command(binary, "-id", id, "-language", language)
			command.Dir = work
			if output, err := command.CombinedOutput(); err == nil {
				t.Fatalf("existing directory accepted: %s", output)
			}
			if err := plugins.ValidateManifest(manifest, dir, nil); err != nil {
				t.Fatalf("existing files changed: %v", err)
			}
		})
	}

	for _, args := range [][]string{{"-id", "../escape", "-language", "js"}, {"-id", " valid-id ", "-language", "js"}, {"-id", "core", "-language", "js"}, {"-id", "valid-id", "-language", "other"}, {"-id", "valid-id"}} {
		work := t.TempDir()
		command := exec.Command(binary, args...)
		command.Dir = work
		if output, err := command.CombinedOutput(); err == nil {
			t.Fatalf("invalid arguments %v accepted: %s", args, output)
		}
		entries, err := os.ReadDir(work)
		if err != nil || len(entries) != 0 {
			t.Fatalf("invalid arguments %v created files: %v %v", args, entries, err)
		}
	}
}

func readJSON(t *testing.T, path string, target interface{}) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, target); err != nil {
		t.Fatal(err)
	}
}
