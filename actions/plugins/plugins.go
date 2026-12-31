package plugins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var (
	ErrWorkerDisabled   = errors.New("server plugin worker is disabled")
	pluginIDPattern     = regexp.MustCompile(`^[a-z][a-z0-9-]{1,47}$`)
	semverPattern       = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z0-9.-]+)?$`)
	reservedPluginIDs   = []string{"core", "halo", "admin", "system", "auth", "setup", "api", "dashboard", "content", "media"}
	reservedRoutePrefix = []string{"/dashboard", "/api/v1", "/api/v2", "/api/graphql", "/api/openapi.json", "/api/mcp", "/auth", "/setup", "/ready", "/up", "/content", "/archive", "/forms", "/contact", "/analytics"}
	allowedCapabilities = []string{
		"migration.convert",
		"editor.registerNode",
		"admin.panel",
		"media.read",
		"events.subscribe",
		"outbound.http",
		"routes.register",
	}
)

type pluginRow struct {
	ID                       string    `db:"id"`
	Name                     string    `db:"name"`
	Version                  string    `db:"version"`
	SDKRange                 string    `db:"sdk_range"`
	ManifestJSON             string    `db:"manifest_json"`
	ApprovedCapabilitiesJSON string    `db:"approved_capabilities_json"`
	PendingCapabilitiesJSON  string    `db:"pending_capabilities_json"`
	Enabled                  bool      `db:"enabled"`
	ServerWorkerEnabled      bool      `db:"server_worker_enabled"`
	Status                   string    `db:"status"`
	LastError                string    `db:"last_error"`
	InstalledBy              string    `db:"installed_by"`
	UpdatedAt                time.Time `db:"updated_at"`
}

func isAllowedCapability(cap string) bool {
	if slices.Contains(allowedCapabilities, cap) {
		return true
	}
	if strings.HasPrefix(cap, "content.read:") || strings.HasPrefix(cap, "content.write:") {
		target := cap[strings.Index(cap, ":")+1:]
		return len(target) > 0 && len(target) <= 64
	}
	return false
}

func isCompatibleSDK(sdkRange string) bool {
	sdkRange = strings.TrimSpace(sdkRange)
	return sdkRange == "^1.0.0" || sdkRange == "1.0.0" || strings.HasPrefix(sdkRange, "^1.") || strings.HasPrefix(sdkRange, "~1.")
}

func validateEntryPath(rawPath, artifactRoot string) error {
	if rawPath == "" {
		return nil
	}
	if strings.HasPrefix(rawPath, "/") || strings.Contains(rawPath, "\x00") {
		return fmt.Errorf("entry path %q must be relative to the package root", rawPath)
	}
	cleaned := filepath.Clean(rawPath)
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || filepath.IsAbs(cleaned) {
		return fmt.Errorf("entry path %q escapes the package root", rawPath)
	}
	if artifactRoot != "" {
		root, err := os.OpenRoot(artifactRoot)
		if err != nil {
			return fmt.Errorf("package directory is unavailable")
		}
		defer root.Close()
		info, err := root.Stat(cleaned)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("declared entry %q is missing from artifact", rawPath)
		}
	}
	return nil
}

func ValidateManifest(manifest models.PluginManifest, artifactRoot string, existing []models.InstalledPlugin) error {
	fields := models.FieldErrors{}
	if manifest.ManifestVersion != 1 {
		fields.Add("manifestVersion", "Manifest version must be 1.")
	}
	manifest.ID = strings.TrimSpace(manifest.ID)
	if !pluginIDPattern.MatchString(manifest.ID) || slices.Contains(reservedPluginIDs, manifest.ID) {
		fields.Add("id", "Plugin ID must be lowercase, 2-48 chars, and not a reserved host name.")
	}
	if strings.TrimSpace(manifest.Name) == "" || len(manifest.Name) > 120 {
		fields.Add("name", "Plugin name is required (max 120 characters).")
	}
	if !semverPattern.MatchString(strings.TrimSpace(manifest.Version)) {
		fields.Add("version", "Version must be valid semantic version (e.g. 1.0.0).")
	}
	if !isCompatibleSDK(manifest.SDK) {
		fields.Add("sdk", "Incompatible SDK range; host supports ^1.0.0.")
	}
	for label, p := range map[string]string{
		"entries.admin":     manifest.Entries.Admin,
		"entries.server":    manifest.Entries.Server,
		"entries.converter": manifest.Entries.Converter,
	} {
		if err := validateEntryPath(p, artifactRoot); err != nil {
			fields.Add(label, err.Error())
		}
	}

	// Verify admin bundle does not import server-only modules when artifactRoot is provided.
	if artifactRoot != "" && manifest.Entries.Admin != "" && len(fields["entries.admin"]) == 0 {
		root, err := os.OpenRoot(artifactRoot)
		if err != nil {
			return err
		}
		defer root.Close()
		data, err := root.ReadFile(filepath.Clean(manifest.Entries.Admin))
		if err != nil {
			return err
		}
		src := string(data)
		if strings.Contains(src, "node:fs") || strings.Contains(src, "node:child_process") || strings.Contains(src, "./server") {
			fields.Add("entries.admin", "Admin bundle must not import server-only modules.")
		}
	}

	for _, capName := range manifest.Capabilities {
		if !isAllowedCapability(capName) {
			fields.Add("capabilities", "Unsupported capability: "+capName)
		}
	}

	existingNodes := map[string]string{}
	for _, p := range existing {
		if p.ID == manifest.ID {
			continue
		}
		for _, n := range p.Manifest.Contributes.Nodes {
			existingNodes[n.Type] = p.ID
		}
	}

	seenNodes := map[string]bool{}
	for _, node := range manifest.Contributes.Nodes {
		if !strings.HasPrefix(node.Type, manifest.ID+":") {
			fields.Add("contributes.nodes", "Node type must be namespaced with "+manifest.ID+":")
		}
		if seenNodes[node.Type] {
			fields.Add("contributes.nodes", "Duplicate node registration: "+node.Type)
		}
		if owner, dup := existingNodes[node.Type]; dup {
			fields.Add("contributes.nodes", fmt.Sprintf("Node %q is already registered by plugin %q.", node.Type, owner))
		}
		seenNodes[node.Type] = true
		if node.SchemaVersion < 1 {
			fields.Add("contributes.nodes", "Node schemaVersion must be >= 1.")
		}
		if strings.TrimSpace(node.Renderer) == "" {
			fields.Add("contributes.nodes", "Node "+node.Type+" must declare a renderer.")
		}
		if strings.TrimSpace(node.HistoricalReader) == "" {
			fields.Add("contributes.nodes", "Node "+node.Type+" must declare a historicalReader.")
		}
	}

	for _, route := range manifest.Contributes.Routes {
		p := strings.TrimSpace(route.Path)
		if !strings.HasPrefix(p, "/plugins/"+manifest.ID+"/") {
			fields.Add("contributes.routes", "Plugin routes must be namespaced under /plugins/"+manifest.ID+"/.")
		}
		for _, reserved := range reservedRoutePrefix {
			if p == reserved || strings.HasPrefix(p, reserved+"/") {
				fields.Add("contributes.routes", "Plugin route cannot shadow core route: "+p)
			}
		}
		if !isValidPluginPermission(route.RequiredPermission) {
			fields.Add("contributes.routes", "Unsupported route permission: "+route.RequiredPermission)
		}
	}

	validateAdminExtensions(manifest, existing, fields)

	if len(fields) > 0 {
		return &models.ValidationError{
			Message: "Plugin manifest validation failed.",
			Fields:  fields,
		}
	}
	return nil
}

func List(ctx context.Context) ([]models.InstalledPlugin, error) {
	rows, err := db.Table("cms_plugins").
		Select("id", "name", "version", "sdk_range", "manifest_json", "approved_capabilities_json", "pending_capabilities_json", "enabled", "server_worker_enabled", "status", "last_error", "installed_by", "updated_at").
		OrderBy("id").
		Get[pluginRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.InstalledPlugin, 0, len(rows))
	for _, r := range rows {
		out = append(out, decodePluginRow(r))
	}
	return out, nil
}

func Get(ctx context.Context, id string) (models.InstalledPlugin, error) {
	row, err := db.Table("cms_plugins").
		Select("id", "name", "version", "sdk_range", "manifest_json", "approved_capabilities_json", "pending_capabilities_json", "enabled", "server_worker_enabled", "status", "last_error", "installed_by", "updated_at").
		WhereEq("id", id).
		First[pluginRow](ctx)
	if db.IsNotFound(err) {
		return models.InstalledPlugin{}, models.ErrNotFound
	}
	if err != nil {
		return models.InstalledPlugin{}, err
	}
	return decodePluginRow(row), nil
}

func Register(ctx context.Context, manifest models.PluginManifest, artifactRoot, actor string) (models.InstalledPlugin, error) {
	existing, err := List(ctx)
	if err != nil {
		return models.InstalledPlugin{}, err
	}
	if err := ValidateManifest(manifest, artifactRoot, existing); err != nil {
		return models.InstalledPlugin{}, err
	}
	manifestJSON, _ := json.Marshal(manifest)
	now := date.Now(ctx).UTC()

	var current *models.InstalledPlugin
	for i := range existing {
		if existing[i].ID == manifest.ID {
			current = &existing[i]
			break
		}
	}

	if current == nil {
		// Fresh registration: all capabilities require explicit approval before becoming active.
		approvedJSON, _ := json.Marshal([]string{})
		pending := slices.Clone(manifest.Capabilities)
		if pending == nil {
			pending = []string{}
		}
		pendingJSON, _ := json.Marshal(pending)
		if err := db.Table("cms_plugins").Insert(ctx, db.Values{
			"id":                         manifest.ID,
			"name":                       strings.TrimSpace(manifest.Name),
			"version":                    strings.TrimSpace(manifest.Version),
			"sdk_range":                  strings.TrimSpace(manifest.SDK),
			"manifest_json":              string(manifestJSON),
			"approved_capabilities_json": string(approvedJSON),
			"pending_capabilities_json":  string(pendingJSON),
			"enabled":                    false,
			"server_worker_enabled":      false,
			"status":                     "validated",
			"last_error":                 "",
			"installed_by":               actor,
			"created_at":                 now,
			"updated_at":                 now,
		}); err != nil {
			return models.InstalledPlugin{}, err
		}
		return Get(ctx, manifest.ID)
	}

	if info, err := os.Stat(artifactRoot); err != nil || !info.IsDir() {
		return models.InstalledPlugin{}, &models.ValidationError{Message: "The reviewed package is unavailable. Keep the installed version until the package is available."}
	}

	// Upgrade: keep previously approved capabilities that are still requested, and put NEW capabilities into pending (J08, B48).
	approved := make([]string, 0, len(current.ApprovedCapabilities))
	pending := make([]string, 0)
	for _, capName := range manifest.Capabilities {
		if slices.Contains(current.ApprovedCapabilities, capName) {
			approved = append(approved, capName)
		} else {
			pending = append(pending, capName)
		}
	}
	if err := verifyNodeFixtures(ctx, current.Manifest, manifest, artifactRoot); err != nil {
		fields := models.FieldErrors{"nodeFixtures": {err.Error()}}
		if len(pending) > 0 {
			fields["pendingCapabilities"] = pending
		}
		return models.InstalledPlugin{}, &models.ValidationError{Message: "The candidate cannot read historical nodes.", Fields: fields}
	}
	approvedJSON, _ := json.Marshal(approved)
	pendingJSON, _ := json.Marshal(pending)
	count, err := db.Table("cms_plugins").WhereEq("id", manifest.ID).WhereEq("version", current.Version).Update(ctx, db.Values{
		"name":                       strings.TrimSpace(manifest.Name),
		"version":                    strings.TrimSpace(manifest.Version),
		"sdk_range":                  strings.TrimSpace(manifest.SDK),
		"manifest_json":              string(manifestJSON),
		"approved_capabilities_json": string(approvedJSON),
		"pending_capabilities_json":  string(pendingJSON),
		"updated_at":                 now,
	})
	if err != nil {
		return models.InstalledPlugin{}, err
	}
	if count != 1 {
		return models.InstalledPlugin{}, &models.ValidationError{Message: "The installed plugin changed. Review the upgrade again."}
	}
	return Get(ctx, manifest.ID)
}

func ApproveCapabilities(ctx context.Context, pluginID string, capabilities []string) (models.InstalledPlugin, error) {
	p, err := Get(ctx, pluginID)
	if err != nil {
		return models.InstalledPlugin{}, err
	}
	approved := slices.Clone(p.ApprovedCapabilities)
	remainingPending := []string{}
	for _, reqCap := range p.PendingCapabilities {
		if slices.Contains(capabilities, reqCap) {
			if !slices.Contains(approved, reqCap) {
				approved = append(approved, reqCap)
			}
		} else {
			remainingPending = append(remainingPending, reqCap)
		}
	}
	approvedJSON, _ := json.Marshal(approved)
	pendingJSON, _ := json.Marshal(remainingPending)
	if _, err := db.Table("cms_plugins").WhereEq("id", pluginID).Update(ctx, db.Values{
		"approved_capabilities_json": string(approvedJSON),
		"pending_capabilities_json":  string(pendingJSON),
		"updated_at":                 date.Now(ctx).UTC(),
	}); err != nil {
		return models.InstalledPlugin{}, err
	}
	return Get(ctx, pluginID)
}

func SetEnabled(ctx context.Context, pluginID string, enabled, serverWorkerEnabled, emergencyDisable bool) (models.InstalledPlugin, error) {
	all, err := List(ctx)
	if err != nil {
		return models.InstalledPlugin{}, err
	}
	var target *models.InstalledPlugin
	for i := range all {
		if all[i].ID == pluginID {
			target = &all[i]
			break
		}
	}
	if target == nil {
		return models.InstalledPlugin{}, models.ErrNotFound
	}
	if enabled {
		// Verify dependency graph with this plugin enabled.
		simulated := make([]models.InstalledPlugin, 0, len(all))
		for _, p := range all {
			if p.ID == pluginID {
				p.Enabled = true
			}
			if p.Enabled {
				simulated = append(simulated, p)
			}
		}
		if _, err := ResolveStartupOrder(simulated); err != nil {
			return models.InstalledPlugin{}, err
		}
	} else {
		// Check if another enabled plugin requires this plugin.
		for _, p := range all {
			if p.ID == pluginID || !p.Enabled {
				continue
			}
			if _, needs := p.Manifest.Dependencies.Required[pluginID]; needs {
				return models.InstalledPlugin{}, &models.ValidationError{
					Message: fmt.Sprintf("Cannot disable %q because enabled plugin %q depends on it.", pluginID, p.ID),
					Fields:  map[string][]string{"dependencies": {"Disable dependent plugins first."}},
				}
			}
		}
		// J18: Check if disabling a plugin that owns custom nodes used in revisions.
		if len(target.Manifest.Contributes.Nodes) > 0 && !emergencyDisable {
			inUse, err := pluginNodesInUse(ctx, target.Manifest.Contributes.Nodes)
			if err != nil {
				return models.InstalledPlugin{}, err
			}
			if inUse {
				return models.InstalledPlugin{}, &models.ValidationError{
					Message: "Custom nodes from this plugin are referenced by saved content. Provide a safe migration or use emergency disable to withhold rendering without deleting state.",
					Fields:  map[string][]string{"nodes": {"Referenced custom nodes require historical reader or emergency disable."}},
				}
			}
		}
	}

	status := "disabled"
	if enabled {
		status = "active"
	} else if emergencyDisable {
		status = "withheld"
	}
	if _, err := db.Table("cms_plugins").WhereEq("id", pluginID).Update(ctx, db.Values{
		"enabled":               enabled,
		"server_worker_enabled": enabled && serverWorkerEnabled,
		"status":                status,
		"updated_at":            date.Now(ctx).UTC(),
	}); err != nil {
		return models.InstalledPlugin{}, err
	}
	return Get(ctx, pluginID)
}

func Uninstall(ctx context.Context, pluginID string) error {
	all, err := List(ctx)
	if err != nil {
		return err
	}
	found := false
	for _, p := range all {
		if p.ID == pluginID {
			found = true
			continue
		}
		if _, needs := p.Manifest.Dependencies.Required[pluginID]; needs {
			return &models.ValidationError{
				Message: fmt.Sprintf("Cannot uninstall %q while plugin %q depends on it.", pluginID, p.ID),
				Fields:  map[string][]string{"dependencies": {"Remove dependent plugins first."}},
			}
		}
	}
	if !found {
		return models.ErrNotFound
	}
	_, err = db.Table("cms_plugins").WhereEq("id", pluginID).Delete(ctx)
	return err
}

func pluginNodesInUse(ctx context.Context, nodes []models.PluginNodeContribution) (bool, error) {
	rows, err := db.Table("content_revisions").Select("payload").Get[struct {
		Payload string `db:"payload"`
	}](ctx)
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		for _, node := range nodes {
			if strings.Contains(r.Payload, `"`+node.Type+`"`) {
				return true, nil
			}
		}
	}
	return false, nil
}

// ResolveStartupOrder computes a deterministic topological order and rejects missing required dependencies or cycles (J03).
func ResolveStartupOrder(pluginsList []models.InstalledPlugin) ([]string, error) {
	byID := make(map[string]models.InstalledPlugin, len(pluginsList))
	ids := make([]string, 0, len(pluginsList))
	for _, p := range pluginsList {
		byID[p.ID] = p
		ids = append(ids, p.ID)
	}
	slices.Sort(ids)

	for _, id := range ids {
		p := byID[id]
		for reqID := range p.Manifest.Dependencies.Required {
			if _, ok := byID[reqID]; !ok {
				return nil, &models.ValidationError{
					Message: fmt.Sprintf("Plugin %q requires missing dependency %q.", id, reqID),
					Fields:  map[string][]string{"dependencies": {fmt.Sprintf("Missing required dependency %q.", reqID)}},
				}
			}
		}
	}

	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := map[string]int{}
	order := make([]string, 0, len(ids))

	var visit func(id string, stack []string) error
	visit = func(id string, stack []string) error {
		if state[id] == visited {
			return nil
		}
		if state[id] == visiting {
			path := append(slices.Clone(stack), id)
			return &models.ValidationError{
				Message: "Plugin dependency cycle detected: " + strings.Join(path, " -> "),
				Fields:  map[string][]string{"dependencies": {"Dependency cycle: " + strings.Join(path, " -> ")}},
			}
		}
		state[id] = visiting
		nextStack := append(slices.Clone(stack), id)

		p := byID[id]
		deps := make([]string, 0, len(p.Manifest.Dependencies.Required)+len(p.Manifest.Dependencies.Optional))
		for reqID := range p.Manifest.Dependencies.Required {
			deps = append(deps, reqID)
		}
		for optID := range p.Manifest.Dependencies.Optional {
			if _, ok := byID[optID]; ok {
				deps = append(deps, optID)
			}
		}
		slices.Sort(deps)
		for _, dep := range deps {
			if err := visit(dep, nextStack); err != nil {
				return err
			}
		}
		state[id] = visited
		order = append(order, id)
		return nil
	}

	for _, id := range ids {
		if err := visit(id, nil); err != nil {
			return nil, err
		}
	}
	return order, nil
}

func decodePluginRow(r pluginRow) models.InstalledPlugin {
	var manifest models.PluginManifest
	var approved, pending []string
	_ = json.Unmarshal([]byte(r.ManifestJSON), &manifest)
	_ = json.Unmarshal([]byte(r.ApprovedCapabilitiesJSON), &approved)
	_ = json.Unmarshal([]byte(r.PendingCapabilitiesJSON), &pending)
	if approved == nil {
		approved = []string{}
	}
	if pending == nil {
		pending = []string{}
	}
	return models.InstalledPlugin{
		ID:                   r.ID,
		Name:                 r.Name,
		Version:              r.Version,
		SDKRange:             r.SDKRange,
		Manifest:             manifest,
		ApprovedCapabilities: approved,
		PendingCapabilities:  pending,
		Enabled:              r.Enabled,
		ServerWorkerEnabled:  r.ServerWorkerEnabled,
		Status:               r.Status,
		LastError:            r.LastError,
		InstalledBy:          r.InstalledBy,
		UpdatedAt:            r.UpdatedAt.UTC().Format(time.RFC3339),
	}
}
