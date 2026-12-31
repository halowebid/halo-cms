package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/plugins"
	"github.com/halowebid/halo-cms/models"
)

type diagnostic struct {
	File         string `json:"file"`
	Contribution string `json:"contribution"`
	Cause        string `json:"cause"`
	Repair       string `json:"repair"`
}

type packageInfo struct {
	Dependencies         map[string]string `json:"dependencies"`
	PeerDependencies     map[string]string `json:"peerDependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run ./tools/check-plugin <package-directory>")
		os.Exit(2)
	}
	diagnostics := check(os.Args[1])
	if err := json.NewEncoder(os.Stdout).Encode(map[string][]diagnostic{"diagnostics": diagnostics}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(diagnostics) > 0 {
		os.Exit(1)
	}
}

func readPackageFile[T models.PluginManifest | packageInfo](root *os.Root, name string) (T, error) {
	var result T
	data, err := root.ReadFile(name)
	if err != nil {
		return result, err
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return result, err
	}
	if strings.TrimSpace(string(data)) == "null" {
		return result, errors.New("expected a JSON object")
	}
	return result, nil
}

func check(dir string) []diagnostic {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return []diagnostic{{"plugin.json", "package", err.Error(), "Select an existing package directory."}}
	}
	defer root.Close()
	issues := checkDependencies(root)
	manifest, err := readPackageFile[models.PluginManifest](root, "plugin.json")
	if err != nil {
		return append(issues, diagnostic{"plugin.json", "plugin.json", err.Error(), "Provide a valid plugin manifest."})
	}
	if err := plugins.ValidateManifest(manifest, "", nil); err != nil {
		var invalid *models.ValidationError
		if !errors.As(err, &invalid) {
			return append(issues, diagnostic{"plugin.json", "manifest", err.Error(), "Correct the manifest."})
		}
		for field, messages := range invalid.Fields {
			for _, message := range messages {
				issues = append(issues, diagnostic{"plugin.json", field, message, "Correct the manifest field."})
			}
		}
		if len(invalid.Fields["entries.server"]) > 0 {
			return issues
		}
	}
	for field, file := range map[string]string{"entries.admin": manifest.Entries.Admin, "entries.converter": manifest.Entries.Converter} {
		if file != "" {
			if info, err := root.Stat(file); err != nil || !info.Mode().IsRegular() {
				issues = append(issues, diagnostic{"plugin.json", field, "Missing or invalid entry: " + file, "Build the entry inside the package."})
			}
		}
	}
	return append(issues, checkHandlers(dir, manifest)...)
}

func checkDependencies(root *os.Root) []diagnostic {
	pkg, err := readPackageFile[packageInfo](root, "package.json")
	if err != nil {
		return []diagnostic{{"package.json", "package.json", err.Error(), "Provide valid package metadata."}}
	}
	var host packageInfo
	raw, err := os.ReadFile("package.json")
	if err != nil || json.Unmarshal(raw, &host) != nil || host.Dependencies["lexical"] == "" {
		return []diagnostic{{"package.json", "host", "Cannot read host editor requirements.", "Run the check from the CMS root."}}
	}
	issues := []diagnostic{}
	for section, deps := range map[string]map[string]string{"dependencies": pkg.Dependencies, "peerDependencies": pkg.PeerDependencies, "optionalDependencies": pkg.OptionalDependencies} {
		for name, requirement := range deps {
			if name != "lexical" && !strings.HasPrefix(name, "@lexical/") {
				continue
			}
			supported := host.Dependencies[name]
			if supported == "" || requirement != supported {
				repair := "Use the host requirement " + supported + "."
				if supported == "" {
					repair = "Remove the unsupported editor dependency."
				}
				issues = append(issues, diagnostic{"package.json", section + "." + name, "Unsupported editor requirement: " + requirement, repair})
			}
		}
	}
	return issues
}

func checkHandlers(dir string, manifest models.PluginManifest) []diagnostic {
	declared := map[string]string{}
	for i, route := range manifest.Contributes.Routes {
		handler := strings.TrimSpace(route.Handler)
		if handler == "" {
			handler = "handleRoute"
		}
		declared[fmt.Sprintf("contributes.routes[%d].handler", i)] = handler
	}
	for i, action := range manifest.Contributes.DocumentActions {
		declared[fmt.Sprintf("contributes.documentActions[%d].handler", i)] = strings.TrimSpace(action.Handler)
	}
	for i, node := range manifest.Contributes.Nodes {
		declared[fmt.Sprintf("contributes.nodes[%d].historicalReader", i)] = node.HistoricalReader
	}
	entry := manifest.Entries.Server
	if entry == "" && len(declared) == 0 {
		return nil
	}
	exports, err := serverExports(dir, entry)
	if err != nil {
		return []diagnostic{{"plugin.json", "entries.server", err.Error(), "Build a self-contained ESM entry inside the package."}}
	}
	var issues []diagnostic
	names := map[string]bool{}
	for field, handler := range declared {
		names[handler] = true
		if handler == "" || !slices.Contains(exports, handler) {
			issues = append(issues, diagnostic{"plugin.json", field, fmt.Sprintf("Missing server handler %q.", handler), "Declare a named export from the server entry."})
		}
	}
	for _, name := range exports {
		if !names[name] {
			issues = append(issues, diagnostic{entry, "entries.server", "Undeclared export: " + name, "Remove the export or declare its route, document action or historical reader."})
		}
	}
	return issues
}

func serverExports(dir, entry string) ([]string, error) {
	if !filepath.IsLocal(entry) {
		return nil, errors.New("missing or invalid server entry")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "--experimental-vm-modules", "--input-type=module", "-e", inspectExports, "--", dir, entry)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	data, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("cannot inspect %s: %w", entry, err)
	}
	var names []string
	if err := json.Unmarshal(data, &names); err != nil {
		return nil, err
	}
	return names, nil
}

// Link the module graph to read export names. Never evaluate plugin code.
const inspectExports = `
import { readFile, realpath, stat } from 'node:fs/promises'
import path from 'node:path'
import vm from 'node:vm'
const root = await realpath(process.argv[1])
const modules = new Map()
async function load(base, name) {
  const filename = await realpath(path.resolve(base, name))
  const rel = path.relative(root, filename)
  if (rel === '..' || rel.startsWith('..' + path.sep) || path.isAbsolute(rel)) throw Error('outside package')
  if (modules.has(filename)) return modules.get(filename)
  if (!(await stat(filename)).isFile()) throw Error('not a file')
  const mod = new vm.SourceTextModule(await readFile(filename, 'utf8'), {identifier: filename})
  modules.set(filename, mod)
  return mod
}
const entry = await load(root, process.argv[2])
await entry.link((name, parent) => {
  if (!name.startsWith('./') && !name.startsWith('../')) throw Error('bundle external imports')
  return load(path.dirname(parent.identifier), name)
})
process.stdout.write(JSON.stringify(Object.getOwnPropertyNames(entry.namespace)))
`
