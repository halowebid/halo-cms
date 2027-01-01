package plugins

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/halowebid/halo-cms/actions/observability"
	"github.com/halowebid/halo-cms/models"
)

var allowedPluginPermissions = []string{
	"",
	"manage_content",
	"publish_content",
	"design_types",
	"admin",
}

func isValidPluginPermission(perm string) bool {
	return slices.Contains(allowedPluginPermissions, strings.TrimSpace(perm))
}

// ScopeSatisfiesPermission checks whether a staff AccessScope satisfies a plugin extension's
// required permission. Never rely solely on hiding UI controls (X02 / X03).
func ScopeSatisfiesPermission(scope models.AccessScope, requiredPermission string) bool {
	if scope.FullAdmin {
		return true
	}
	switch strings.TrimSpace(requiredPermission) {
	case "":
		return scope.CanManageContent || scope.CanPublishContent || scope.CanDesignTypes || scope.CanActivateTypes
	case "manage_content":
		return scope.CanManageContent
	case "publish_content":
		return scope.CanPublishContent
	case "design_types":
		return scope.CanDesignTypes
	case "admin":
		return false
	default:
		return false
	}
}

func validateAdminExtensions(manifest models.PluginManifest, existing []models.InstalledPlugin, fields models.FieldErrors) {
	existingMenu := map[string]string{}
	existingWidgets := map[string]string{}
	existingActions := map[string]string{}
	existingFields := map[string]string{}

	for _, p := range existing {
		if p.ID == manifest.ID {
			continue
		}
		for _, item := range p.Manifest.Contributes.AdminMenuItems {
			existingMenu[item.ID] = p.ID
		}
		for _, w := range p.Manifest.Contributes.DashboardWidgets {
			existingWidgets[w.ID] = p.ID
		}
		for _, a := range p.Manifest.Contributes.DocumentActions {
			existingActions[a.ID] = p.ID
		}
		for _, f := range p.Manifest.Contributes.CustomFields {
			existingFields[f.Key] = p.ID
		}
	}

	seenMenu := map[string]bool{}
	for _, item := range manifest.Contributes.AdminMenuItems {
		id := strings.TrimSpace(item.ID)
		if id == "" || strings.TrimSpace(item.Label) == "" {
			fields.Add("contributes.adminMenuItems", "Admin menu item requires id and label.")
			continue
		}
		if seenMenu[id] {
			fields.Add("contributes.adminMenuItems", "Duplicate menu item registration: "+id)
		}
		if owner, dup := existingMenu[id]; dup {
			fields.Add("contributes.adminMenuItems", fmt.Sprintf("Menu item %q is already registered by plugin %q.", id, owner))
		}
		if !isValidPluginPermission(item.RequiredPermission) {
			fields.Add("contributes.adminMenuItems", "Unsupported permission on menu item: "+item.RequiredPermission)
		}
		seenMenu[id] = true
	}

	seenWidgets := map[string]bool{}
	for _, w := range manifest.Contributes.DashboardWidgets {
		id := strings.TrimSpace(w.ID)
		if id == "" || strings.TrimSpace(w.Title) == "" {
			fields.Add("contributes.dashboardWidgets", "Dashboard widget requires id and title.")
			continue
		}
		if seenWidgets[id] {
			fields.Add("contributes.dashboardWidgets", "Duplicate widget registration: "+id)
		}
		if owner, dup := existingWidgets[id]; dup {
			fields.Add("contributes.dashboardWidgets", fmt.Sprintf("Widget %q is already registered by plugin %q.", id, owner))
		}
		if !isValidPluginPermission(w.RequiredPermission) {
			fields.Add("contributes.dashboardWidgets", "Unsupported permission on widget: "+w.RequiredPermission)
		}
		seenWidgets[id] = true
	}

	seenActions := map[string]bool{}
	for _, a := range manifest.Contributes.DocumentActions {
		id := strings.TrimSpace(a.ID)
		if id == "" || strings.TrimSpace(a.Label) == "" {
			fields.Add("contributes.documentActions", "Document action requires id and label.")
			continue
		}
		if seenActions[id] {
			fields.Add("contributes.documentActions", "Duplicate document action registration: "+id)
		}
		if owner, dup := existingActions[id]; dup {
			fields.Add("contributes.documentActions", fmt.Sprintf("Document action %q is already registered by plugin %q.", id, owner))
		}
		if !isValidPluginPermission(a.RequiredPermission) {
			fields.Add("contributes.documentActions", "Unsupported permission on document action: "+a.RequiredPermission)
		}
		seenActions[id] = true
	}

	seenFields := map[string]bool{}
	for _, cf := range manifest.Contributes.CustomFields {
		key := strings.TrimSpace(cf.Key)
		if key == "" || strings.TrimSpace(cf.Label) == "" {
			fields.Add("contributes.customFields", "Custom field requires key and label.")
			continue
		}
		if CustomFieldKind(cf.ValueType) == "" || key != cf.Key {
			fields.Add("contributes.customFields", "Use a trimmed key and a string, number, integer or boolean value type.")
		}
		if seenFields[key] {
			fields.Add("contributes.customFields", "Duplicate custom field registration: "+key)
		}
		if owner, dup := existingFields[key]; dup {
			fields.Add("contributes.customFields", fmt.Sprintf("Custom field %q is already registered by plugin %q.", key, owner))
		}
		seenFields[key] = true
	}
}

// ResolveTranslation resolves an extension's label/title for locale with base-tag and English fallback (X03).
func ResolveTranslation(defaultLabel string, translations map[string]string, locale string) string {
	loc := strings.TrimSpace(locale)
	if loc != "" && len(translations) > 0 {
		if val, ok := translations[loc]; ok && strings.TrimSpace(val) != "" {
			return val
		}
		if base, _, hasRegion := strings.Cut(loc, "-"); hasRegion {
			if val, ok := translations[base]; ok && strings.TrimSpace(val) != "" {
				return val
			}
		}
	}
	if len(translations) > 0 {
		if enVal, ok := translations["en"]; ok && strings.TrimSpace(enVal) != "" {
			return enVal
		}
	}
	return defaultLabel
}

type ResolvedMenuItem struct {
	PluginID string `json:"pluginId"`
	ID       string `json:"id"`
	Label    string `json:"label"`
	Path     string `json:"path"`
}

type ResolvedWidget struct {
	PluginID string `json:"pluginId"`
	ID       string `json:"id"`
	Title    string `json:"title"`
}

type ResolvedDocumentAction struct {
	PluginID string `json:"pluginId"`
	ID       string `json:"id"`
	Label    string `json:"label"`
	Handler  string `json:"handler,omitempty"`
}

func CustomFieldKind(valueType string) string {
	switch valueType {
	case "string":
		return "text"
	case "number":
		return "float"
	case "integer", "boolean":
		return valueType
	default:
		return ""
	}
}

type ResolvedCustomField struct {
	PluginID  string `json:"pluginId"`
	Key       string `json:"key"`
	Label     string `json:"label"`
	ValueType string `json:"valueType,omitempty"`
}

type ActiveExtensions struct {
	MenuItems       []ResolvedMenuItem       `json:"menuItems"`
	Widgets         []ResolvedWidget         `json:"widgets"`
	DocumentActions []ResolvedDocumentAction `json:"documentActions"`
	CustomFields    []ResolvedCustomField    `json:"customFields"`
}

// ActiveAdminExtensions returns permission-filtered, localized extension points from currently enabled plugins (X03).
func ActiveAdminExtensions(ctx context.Context, scope models.AccessScope, locale string) (ActiveExtensions, error) {
	all, err := List(ctx)
	if err != nil {
		return ActiveExtensions{}, err
	}
	out := ActiveExtensions{
		MenuItems:       []ResolvedMenuItem{},
		Widgets:         []ResolvedWidget{},
		DocumentActions: []ResolvedDocumentAction{},
		CustomFields:    []ResolvedCustomField{},
	}
	for _, p := range all {
		if !p.Enabled {
			continue
		}
		for _, item := range p.Manifest.Contributes.AdminMenuItems {
			if !ScopeSatisfiesPermission(scope, item.RequiredPermission) {
				continue
			}
			out.MenuItems = append(out.MenuItems, ResolvedMenuItem{
				PluginID: p.ID,
				ID:       item.ID,
				Label:    ResolveTranslation(item.Label, item.Translations, locale),
				Path:     item.Path,
			})
		}
		for _, w := range p.Manifest.Contributes.DashboardWidgets {
			if !ScopeSatisfiesPermission(scope, w.RequiredPermission) {
				continue
			}
			out.Widgets = append(out.Widgets, ResolvedWidget{
				PluginID: p.ID,
				ID:       w.ID,
				Title:    ResolveTranslation(w.Title, w.Translations, locale),
			})
		}
		for _, a := range p.Manifest.Contributes.DocumentActions {
			if !ScopeSatisfiesPermission(scope, a.RequiredPermission) {
				continue
			}
			out.DocumentActions = append(out.DocumentActions, ResolvedDocumentAction{
				PluginID: p.ID,
				ID:       a.ID,
				Label:    ResolveTranslation(a.Label, a.Translations, locale),
				Handler:  a.Handler,
			})
		}
		for _, cf := range p.Manifest.Contributes.CustomFields {
			out.CustomFields = append(out.CustomFields, ResolvedCustomField{
				PluginID:  p.ID,
				Key:       cf.Key,
				Label:     ResolveTranslation(cf.Label, cf.Translations, locale),
				ValueType: cf.ValueType,
			})
		}
	}
	return out, nil
}

// AuthorizeDocumentAction verifies that an enabled plugin declares the action AND the caller's
// AccessScope satisfies its RequiredPermission on the server (X03).
func AuthorizeDocumentAction(ctx context.Context, pluginID, actionID string, scope models.AccessScope) (models.InstalledPlugin, models.PluginDocumentAction, error) {
	plugin, err := Get(ctx, pluginID)
	if err != nil {
		return models.InstalledPlugin{}, models.PluginDocumentAction{}, err
	}
	if !plugin.Enabled {
		return models.InstalledPlugin{}, models.PluginDocumentAction{}, models.ErrNotFound
	}
	for _, a := range plugin.Manifest.Contributes.DocumentActions {
		if a.ID == actionID {
			if !ScopeSatisfiesPermission(scope, a.RequiredPermission) {
				return models.InstalledPlugin{}, models.PluginDocumentAction{}, models.ErrForbidden
			}
			return plugin, a, nil
		}
	}
	return models.InstalledPlugin{}, models.PluginDocumentAction{}, models.ErrNotFound
}

// RoutePolicyFunc is an optional server policy check evaluated before invoking a plugin route (X02).
type RoutePolicyFunc func(ctx context.Context, scope models.AccessScope, input map[string]any) error

// InvokePluginRoute enforces plugin enablement, route declaration, AccessScope permission, and custom
// policy checks BEFORE executing the isolated Node worker (X02).
func InvokePluginRoute(
	ctx context.Context,
	pluginID, method, routePath string,
	scope models.AccessScope,
	input map[string]any,
	artifactRoot string,
	policy RoutePolicyFunc,
) (WorkerResult, error) {
	plugin, err := Get(ctx, pluginID)
	if err != nil {
		return WorkerResult{}, err
	}
	if !plugin.Enabled {
		return WorkerResult{}, models.ErrNotFound
	}
	var matched *models.PluginRouteContribution
	for _, rt := range plugin.Manifest.Contributes.Routes {
		if strings.EqualFold(rt.Method, method) && rt.Path == routePath {
			copyRT := rt
			matched = &copyRT
			break
		}
	}
	if matched == nil {
		return WorkerResult{}, models.ErrNotFound
	}
	if !ScopeSatisfiesPermission(scope, matched.RequiredPermission) {
		return WorkerResult{}, models.ErrForbidden
	}
	if policy != nil {
		if err := policy(ctx, scope, input); err != nil {
			return WorkerResult{}, err
		}
	}
	handlerName := strings.TrimSpace(matched.Handler)
	if handlerName == "" {
		handlerName = "handleRoute"
	}
	return InvokeWorker(ctx, plugin, artifactRoot, plugin.Manifest.Entries.Server, "routes.register", WorkerInvocation{
		RequestID:   observability.RequestID(ctx),
		Handler:     handlerName,
		Destination: routePath,
		Input:       input,
	}, 3*time.Second)
}

// PluginLifecycleHooks registers per-plugin register/bootstrap/shutdown callbacks for X01 lifecycle checks.
type PluginLifecycleHooks struct {
	ValidateConfig func() error
	Bootstrap      func(ctx context.Context) error
	Shutdown       func(ctx context.Context) error
}

// LifecycleManager enforces ordered, run-once startup and clean resource shutdown across enabled plugins (X01).
type LifecycleManager struct {
	mu           sync.Mutex
	hooks        map[string]PluginLifecycleHooks
	bootstrapped map[string]bool
	startedOrder []string
}

func NewLifecycleManager() *LifecycleManager {
	return &LifecycleManager{
		hooks:        map[string]PluginLifecycleHooks{},
		bootstrapped: map[string]bool{},
	}
}

func (m *LifecycleManager) Register(pluginID string, hooks PluginLifecycleHooks) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hooks[pluginID] = hooks
}

// Bootstrap validates config and executes each enabled plugin's startup hook at most once in dependency order.
func (m *LifecycleManager) Bootstrap(ctx context.Context, installed []models.InstalledPlugin) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	enabled := make([]models.InstalledPlugin, 0, len(installed))
	for _, p := range installed {
		if p.Enabled {
			enabled = append(enabled, p)
		}
	}
	order, err := ResolveStartupOrder(enabled)
	if err != nil {
		return nil, err
	}

	// Validate all plugin configurations before executing any startup hook or serving traffic (X01).
	for _, id := range order {
		if h, ok := m.hooks[id]; ok && h.ValidateConfig != nil {
			if err := h.ValidateConfig(); err != nil {
				return nil, fmt.Errorf("plugin %q invalid config: %w", id, err)
			}
		}
	}

	for _, id := range order {
		if m.bootstrapped[id] {
			continue
		}
		if h, ok := m.hooks[id]; ok && h.Bootstrap != nil {
			if err := h.Bootstrap(ctx); err != nil {
				return nil, fmt.Errorf("plugin %q bootstrap failed: %w", id, err)
			}
		}
		m.bootstrapped[id] = true
		m.startedOrder = append(m.startedOrder, id)
	}
	return slices.Clone(m.startedOrder), nil
}

// Shutdown releases resources for bootstrapped plugins in reverse startup order.
func (m *LifecycleManager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	var firstErr error
	for i := len(m.startedOrder) - 1; i >= 0; i-- {
		id := m.startedOrder[i]
		if !m.bootstrapped[id] {
			continue
		}
		if h, ok := m.hooks[id]; ok && h.Shutdown != nil {
			if err := h.Shutdown(ctx); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		delete(m.bootstrapped, id)
	}
	m.startedOrder = nil
	return firstErr
}

// AuthorizePluginOperation enforces J06 destination isolation and J07 strict permission intersection:
// neither caller nor plugin can elevate the other's effective grants.
func AuthorizePluginOperation(
	plugin models.InstalledPlugin,
	expectedDestination, requestedDestination string,
	callerScope models.AccessScope,
	typeKey, fieldKey, requiredCapability string,
) error {
	if !plugin.Enabled {
		return models.ErrForbidden
	}
	if strings.TrimSpace(expectedDestination) == "" || strings.TrimSpace(requestedDestination) != strings.TrimSpace(expectedDestination) {
		return models.ErrForbidden
	}
	if requiredCapability != "" && !slices.Contains(plugin.ApprovedCapabilities, requiredCapability) {
		return models.ErrForbidden
	}
	if typeKey != "" {
		if !callerScope.CanAccessType(typeKey) {
			return models.ErrForbidden
		}
		if fieldKey != "" && !callerScope.CanAccessField(typeKey, fieldKey) {
			return models.ErrForbidden
		}
	}
	return nil
}

// PluginEventDelivery records the isolated outcome of one post-commit event delivery to a plugin (J12).
type PluginEventDelivery struct {
	PluginID    string `json:"pluginId"`
	Event       string `json:"event"`
	DeliveryKey string `json:"deliveryKey"`
	Status      string `json:"status"` // delivered | deduplicated | blocked_recursion | failed
	Error       string `json:"error,omitempty"`
}

// PluginEventBus dispatches post-commit events to subscribed plugins with delivery-key deduplication,
// recursion-depth bounding, and per-plugin failure isolation (J12).
type PluginEventBus struct {
	mu       sync.Mutex
	maxDepth int
	seen     map[string]bool
	history  []PluginEventDelivery
}

func NewPluginEventBus(maxDepth int) *PluginEventBus {
	if maxDepth <= 0 {
		maxDepth = 3
	}
	return &PluginEventBus{
		maxDepth: maxDepth,
		seen:     map[string]bool{},
		history:  []PluginEventDelivery{},
	}
}

func (b *PluginEventBus) Deliver(
	ctx context.Context,
	plugin models.InstalledPlugin,
	eventName, deliveryKey string,
	depth int,
	fn func(ctx context.Context) error,
) PluginEventDelivery {
	outcome := PluginEventDelivery{
		PluginID:    plugin.ID,
		Event:       eventName,
		DeliveryKey: deliveryKey,
	}
	if !plugin.Enabled || !slices.Contains(plugin.ApprovedCapabilities, "events.subscribe") {
		outcome.Status = "failed"
		outcome.Error = "plugin lacks active events.subscribe capability"
		b.record(outcome)
		return outcome
	}

	b.mu.Lock()
	if depth > b.maxDepth {
		b.mu.Unlock()
		outcome.Status = "blocked_recursion"
		outcome.Error = fmt.Sprintf("event recursion depth %d exceeded max %d", depth, b.maxDepth)
		b.record(outcome)
		return outcome
	}
	dedupKey := plugin.ID + ":" + deliveryKey
	if deliveryKey != "" && b.seen[dedupKey] {
		b.mu.Unlock()
		outcome.Status = "deduplicated"
		b.record(outcome)
		return outcome
	}
	if deliveryKey != "" {
		b.seen[dedupKey] = true
	}
	b.mu.Unlock()

	if err := fn(ctx); err != nil {
		outcome.Status = "failed"
		outcome.Error = err.Error()
		b.record(outcome)
		return outcome
	}
	outcome.Status = "delivered"
	b.record(outcome)
	return outcome
}

func (b *PluginEventBus) record(d PluginEventDelivery) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.history = append(b.history, d)
}

func (b *PluginEventBus) History() []PluginEventDelivery {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.history)
}
