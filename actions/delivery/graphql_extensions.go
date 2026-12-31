package delivery

import (
	"context"
	"slices"
	"sync"
)

type gqlExtCtxKey string

const gqlExtensionsKey gqlExtCtxKey = "halo_graphql_extensions"

// GraphQLResolverFunc executes a custom GraphQL field resolver.
type GraphQLResolverFunc func(ctx context.Context, caller Caller, args map[string]any) (any, error)

// GraphQLMiddleware wraps a GraphQL resolver for cross-cutting concerns (logging, tracing, response shaping).
type GraphQLMiddleware func(next GraphQLResolverFunc) GraphQLResolverFunc

// GraphQLResolverDef defines a custom GraphQL query or mutation resolver with auth, policy, and middleware (A13).
type GraphQLResolverDef struct {
	Authorize  func(ctx context.Context, caller Caller) error
	Policy     func(ctx context.Context, caller Caller, args map[string]any) error
	Middleware []GraphQLMiddleware
	Resolve    GraphQLResolverFunc
}

// GraphQLCustomType declares an extension type exposed via GraphQL __schema introspection.
type GraphQLCustomType struct {
	Name   string              `json:"name"`
	Fields []map[string]string `json:"fields"`
}

// GraphQLExtensions registers disabled generated operations, custom types, and custom resolvers (A13).
type GraphQLExtensions struct {
	mu           sync.RWMutex
	disabledOps  map[string]bool
	customTypes  map[string]GraphQLCustomType
	queryFields  map[string]GraphQLResolverDef
	mutationFlds map[string]GraphQLResolverDef
}

func NewGraphQLExtensions() *GraphQLExtensions {
	return &GraphQLExtensions{
		disabledOps:  map[string]bool{},
		customTypes:  map[string]GraphQLCustomType{},
		queryFields:  map[string]GraphQLResolverDef{},
		mutationFlds: map[string]GraphQLResolverDef{},
	}
}

var defaultGQLExtensions = NewGraphQLExtensions()

// DefaultGraphQLExtensions returns the process-wide GraphQL extension registry.
func DefaultGraphQLExtensions() *GraphQLExtensions {
	return defaultGQLExtensions
}

// ResetDefaultGraphQLExtensions clears all custom registrations and disabled operations.
func ResetDefaultGraphQLExtensions() {
	defaultGQLExtensions.Reset()
}

func WithGraphQLExtensions(ctx context.Context, ext *GraphQLExtensions) context.Context {
	if ext == nil {
		return ctx
	}
	return context.WithValue(ctx, gqlExtensionsKey, ext)
}

func activeGraphQLExtensions(ctx context.Context) *GraphQLExtensions {
	if ctx != nil {
		if ext, ok := ctx.Value(gqlExtensionsKey).(*GraphQLExtensions); ok && ext != nil {
			return ext
		}
	}
	return defaultGQLExtensions
}

func (e *GraphQLExtensions) Reset() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.disabledOps = map[string]bool{}
	e.customTypes = map[string]GraphQLCustomType{}
	e.queryFields = map[string]GraphQLResolverDef{}
	e.mutationFlds = map[string]GraphQLResolverDef{}
}

func (e *GraphQLExtensions) DisableOperation(name string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.disabledOps[name] = true
}

func (e *GraphQLExtensions) EnableOperation(name string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.disabledOps, name)
}

func (e *GraphQLExtensions) IsOperationDisabled(name string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.disabledOps[name]
}

func (e *GraphQLExtensions) RegisterType(t GraphQLCustomType) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.customTypes[t.Name] = t
}

func (e *GraphQLExtensions) CustomTypes() []GraphQLCustomType {
	e.mu.RLock()
	defer e.mu.RUnlock()
	names := make([]string, 0, len(e.customTypes))
	for name := range e.customTypes {
		names = append(names, name)
	}
	slices.Sort(names)
	out := make([]GraphQLCustomType, 0, len(names))
	for _, name := range names {
		out = append(out, e.customTypes[name])
	}
	return out
}

func (e *GraphQLExtensions) RegisterResolver(opKind, fieldName string, def GraphQLResolverDef) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if opKind == "mutation" {
		e.mutationFlds[fieldName] = def
		return
	}
	e.queryFields[fieldName] = def
}

func (e *GraphQLExtensions) LookupResolver(opKind, fieldName string) (GraphQLResolverDef, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if opKind == "mutation" {
		def, ok := e.mutationFlds[fieldName]
		return def, ok
	}
	def, ok := e.queryFields[fieldName]
	return def, ok
}

func executeCustomResolver(ctx context.Context, caller Caller, def GraphQLResolverDef, sel gqlField) (any, error) {
	if def.Authorize != nil {
		if err := def.Authorize(ctx, caller); err != nil {
			return nil, err
		}
	}
	if def.Policy != nil {
		if err := def.Policy(ctx, caller, sel.Args); err != nil {
			return nil, err
		}
	}
	fn := def.Resolve
	for i := len(def.Middleware) - 1; i >= 0; i-- {
		if def.Middleware[i] != nil {
			fn = def.Middleware[i](fn)
		}
	}
	val, err := fn(ctx, caller, sel.Args)
	if err != nil {
		return nil, err
	}
	if m, ok := val.(map[string]any); ok && len(sel.Selections) > 0 {
		return shapeGraphQLRecord(m, sel.Selections, ""), nil
	}
	return val, nil
}
