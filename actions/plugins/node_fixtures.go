package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"time"

	"github.com/halowebid/halo-cms/models"
)

func verifyNodeFixtures(ctx context.Context, installed, candidate models.PluginManifest, directory string) error {
	if len(installed.Contributes.Nodes) == 0 {
		return nil
	}
	if candidate.Entries.Server == "" {
		return errors.New("Supply a server entry for historical readers.")
	}
	if err := validateEntryPath("node-fixtures.json", directory); err != nil {
		return err
	}
	file, err := os.OpenInRoot(directory, "node-fixtures.json")
	if err != nil {
		return errors.New("Supply node-fixtures.json with the reviewed package.")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxWorkerInputBytes+1))
	var fixtures []struct {
		WorkerInvocation
		WorkerResult
	}
	if err != nil || len(data) > maxWorkerInputBytes || json.Unmarshal(data, &fixtures) != nil || len(fixtures) == 0 || len(fixtures) > 64 {
		return errors.New("Supply 1 to 64 node fixtures in at most 512 KiB.")
	}
	readers := make(map[string]models.PluginNodeContribution)
	for _, node := range candidate.Contributes.Nodes {
		readers[node.Type] = node
	}
	type version struct {
		node   string
		schema int
	}
	checked := make(map[version]bool)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	// The candidate can read fixtures but receives no installed or requested grants.
	worker := models.InstalledPlugin{ID: candidate.ID, Enabled: true, ServerWorkerEnabled: true}
	for i, fixture := range fixtures {
		name, _ := fixture.Input["type"].(string)
		schema, _ := fixture.Input["schemaVersion"].(float64)
		node, found := readers[name]
		if !found || schema < 1 || schema > float64(node.SchemaVersion) || schema != float64(int(schema)) || fixture.Output == nil {
			return fmt.Errorf("Check the node type, version and expected output in fixture %d.", i+1)
		}
		inv := WorkerInvocation{Handler: node.HistoricalReader, Destination: "compatibility", Input: fixture.Input, requireNamedHandler: true}
		result, err := InvokeWorker(ctx, worker, directory, candidate.Entries.Server, "", inv, defaultWorkerTimeout)
		if err != nil || !result.OK || !reflect.DeepEqual(result.Output, fixture.Output) {
			return fmt.Errorf("Historical reader for %s failed fixture %d.", name, i+1)
		}
		checked[version{name, int(schema)}] = true
	}
	for _, node := range installed.Contributes.Nodes {
		if !checked[version{node.Type, node.SchemaVersion}] {
			return fmt.Errorf("Supply a fixture for %s version %d.", node.Type, node.SchemaVersion)
		}
	}
	return nil
}
