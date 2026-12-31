package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
)

type GraphQLRequest struct {
	Query         string         `json:"query"`
	OperationName string         `json:"operationName,omitempty"`
	Variables     map[string]any `json:"variables,omitempty"`
}

type GraphQLError struct {
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
}

type GraphQLResponse struct {
	Data   map[string]any `json:"data,omitempty"`
	Errors []GraphQLError `json:"errors,omitempty"`
}

type gqlField struct {
	Alias      string
	Name       string
	Args       map[string]any
	Selections []gqlField
}

type gqlOp struct {
	Kind       string // "query" or "mutation"
	Name       string
	Selections []gqlField
}

func ExecuteGraphQL(ctx context.Context, caller Caller, req GraphQLRequest) (GraphQLResponse, error) {
	settings, err := GetSettings(ctx)
	if err != nil {
		return GraphQLResponse{}, err
	}
	if !settings.GraphQLEnabled {
		return GraphQLResponse{}, models.ErrNotFound
	}
	if strings.TrimSpace(req.Query) == "" || len(req.Query) > 65536 {
		return GraphQLResponse{Errors: []GraphQLError{{Message: "Query must be a nonempty GraphQL document.", Code: "BAD_REQUEST"}}}, nil
	}
	op, err := parseGraphQL(req.Query, req.Variables)
	if err != nil {
		return GraphQLResponse{Errors: []GraphQLError{{Message: err.Error(), Code: "GRAPHQL_PARSE_FAILED"}}}, nil
	}
	depth, cost := measureSelection(op.Selections, 1)
	if depth > settings.MaxDepth {
		return GraphQLResponse{Errors: []GraphQLError{{
			Message: fmt.Sprintf("Query depth %d exceeds maximum allowed depth %d.", depth, settings.MaxDepth),
			Code:    "QUERY_DEPTH_LIMIT",
		}}}, nil
	}
	if cost > settings.MaxQueryCost {
		return GraphQLResponse{Errors: []GraphQLError{{
			Message: fmt.Sprintf("Query complexity %d exceeds maximum allowed cost %d.", cost, settings.MaxQueryCost),
			Code:    "QUERY_COST_LIMIT",
		}}}, nil
	}

	allTypes, err := posttypes.List(ctx)
	if err != nil {
		return GraphQLResponse{}, err
	}
	activeByKey := map[string]models.PostType{}
	for _, pt := range allTypes {
		if pt.ActiveID != "" {
			activeByKey[pt.Key] = pt
		}
	}

	data := map[string]any{}
	var errs []GraphQLError
	ext := activeGraphQLExtensions(ctx)

	for _, sel := range op.Selections {
		outKey := sel.Name
		if sel.Alias != "" {
			outKey = sel.Alias
		}
		if ext.IsOperationDisabled(sel.Name) {
			errs = append(errs, GraphQLError{
				Message: "GraphQL operation is disabled: " + sel.Name,
				Code:    "OPERATION_DISABLED",
			})
			continue
		}
		if customDef, hasCustom := ext.LookupResolver(op.Kind, sel.Name); hasCustom {
			val, execErr := executeCustomResolver(ctx, caller, customDef, sel)
			if execErr != nil {
				errs = append(errs, toGraphQLError(execErr))
				continue
			}
			data[outKey] = val
			continue
		}
		if op.Kind == "mutation" {
			val, execErr := execGraphQLMutation(ctx, caller, activeByKey, sel)
			if execErr != nil {
				errs = append(errs, toGraphQLError(execErr))
				continue
			}
			data[outKey] = val
			continue
		}
		if sel.Name == "__schema" {
			data[outKey] = introspectSchema(ctx, caller, activeByKey, ext)
			continue
		}
		val, execErr := execGraphQLQueryField(ctx, caller, activeByKey, sel, settings)
		if execErr != nil {
			errs = append(errs, toGraphQLError(execErr))
			continue
		}
		data[outKey] = val
	}

	resp := GraphQLResponse{Errors: errs}
	if len(errs) == 0 || len(data) > 0 {
		resp.Data = data
	}
	return resp, nil
}

func toGraphQLError(err error) GraphQLError {
	if errors.Is(err, models.ErrForbidden) {
		return GraphQLError{Message: "Forbidden.", Code: "FORBIDDEN"}
	}
	if errors.Is(err, models.ErrNotFound) {
		return GraphQLError{Message: "Resource not found.", Code: "NOT_FOUND"}
	}
	if ve, ok := IsValidationError(err); ok {
		return GraphQLError{Message: ve.Message, Code: "VALIDATION_ERROR"}
	}
	return GraphQLError{Message: "Query execution failed.", Code: "INTERNAL_ERROR"}
}

func introspectSchema(ctx context.Context, caller Caller, activeByKey map[string]models.PostType, ext *GraphQLExtensions) map[string]any {
	keys := make([]string, 0, len(activeByKey))
	for k := range activeByKey {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	typesList := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		pt := activeByKey[k]
		pol, hasPolicy, polErr := GetPolicy(ctx, pt.ID)
		if polErr != nil || (hasPolicy && !pol.GraphQLEnabled) {
			continue
		}
		policy, err := authorizeTypeAction(ctx, caller, pt, "read", "published")
		if err != nil {
			continue
		}
		fields := visibleFields(pt, policy, caller)
		fieldNames := make([]map[string]string, 0, len(fields)+3)
		fieldNames = append(fieldNames,
			map[string]string{"name": "documentId", "kind": "ID"},
			map[string]string{"name": "publishedAt", "kind": "datetime"},
			map[string]string{"name": "firstPublishedAt", "kind": "datetime"},
		)
		for _, f := range fields {
			fieldNames = append(fieldNames, map[string]string{"name": f.Key, "kind": f.Kind})
		}
		typesList = append(typesList, map[string]any{
			"name":   pascalCase(pt.Key),
			"key":    pt.Key,
			"kind":   pt.Kind,
			"fields": fieldNames,
		})
	}
	if ext != nil {
		for _, ct := range ext.CustomTypes() {
			typesList = append(typesList, map[string]any{
				"name":   ct.Name,
				"key":    strings.ToLower(ct.Name),
				"kind":   "custom",
				"fields": ct.Fields,
			})
		}
	}
	return map[string]any{"types": typesList}
}

func execGraphQLQueryField(ctx context.Context, caller Caller, activeByKey map[string]models.PostType, sel gqlField, settings models.DeliverySettings) (any, error) {
	// Support <typeKey> (collection/singleton) or <typeKey>Item (single by documentId).
	typeKey := sel.Name
	singleByID := false
	if _, ok := activeByKey[typeKey]; !ok && strings.HasSuffix(typeKey, "Item") {
		candidate := strings.TrimSuffix(typeKey, "Item")
		if _, ok := activeByKey[candidate]; ok {
			typeKey = candidate
			singleByID = true
		}
	}
	pt, ok := activeByKey[typeKey]
	if !ok {
		return nil, &models.ValidationError{Message: "Unknown GraphQL field: " + sel.Name}
	}
	if pol, hasPolicy, polErr := GetPolicy(ctx, pt.ID); polErr != nil {
		return nil, polErr
	} else if hasPolicy && !pol.GraphQLEnabled {
		return nil, models.ErrForbidden
	}

	opts := buildQueryOptionsFromArgs(sel.Args, sel.Selections, pt)
	if opts.Pagination.PageSize > settings.MaxPageSize || opts.Pagination.Limit > settings.MaxPageSize {
		return nil, &models.ValidationError{Message: "Requested page size exceeds maximum limit."}
	}

	// Single document query: singleton OR documentId argument OR *Item field.
	docID, _ := sel.Args["documentId"].(string)
	if pt.Kind == "singleton" || singleByID || docID != "" {
		if err := validateGraphQLRecordSelection(ctx, caller, pt, opts.Status, sel.Selections); err != nil {
			return nil, err
		}
		res, err := GetOne(ctx, caller, pt.Key, docID, opts)
		if err != nil {
			return nil, err
		}
		return shapeGraphQLRecord(res.Data, sel.Selections, pascalCase(pt.Key)), nil
	}

	// Check if caller requested connection shape ({ nodes { ... } pageInfo { ... } }).
	isConnection := false
	var nodeSelections []gqlField
	for _, child := range sel.Selections {
		if child.Name == "nodes" {
			isConnection = true
			nodeSelections = child.Selections
		}
	}
	if isConnection {
		for _, child := range sel.Selections {
			if child.Name != "nodes" && child.Name != "pageInfo" && child.Name != "__typename" {
				return nil, &models.ValidationError{Message: fmt.Sprintf("Cannot query field %q on connection %q.", child.Name, pascalCase(pt.Key)+"Connection")}
			}
		}
		opts = buildQueryOptionsFromArgs(sel.Args, nodeSelections, pt)
		if err := validateGraphQLRecordSelection(ctx, caller, pt, opts.Status, nodeSelections); err != nil {
			return nil, err
		}
	} else {
		if err := validateGraphQLRecordSelection(ctx, caller, pt, opts.Status, sel.Selections); err != nil {
			return nil, err
		}
	}
	listRes, err := List(ctx, caller, pt.Key, opts)
	if err != nil {
		return nil, err
	}
	if isConnection {
		nodes := make([]map[string]any, 0, len(listRes.Data))
		for _, item := range listRes.Data {
			nodes = append(nodes, shapeGraphQLRecord(item, nodeSelections, pascalCase(pt.Key)))
		}
		out := map[string]any{}
		for _, child := range sel.Selections {
			key := child.Name
			if child.Alias != "" {
				key = child.Alias
			}
			switch child.Name {
			case "nodes":
				out[key] = nodes
			case "pageInfo":
				out[key] = listRes.Pagination
			case "__typename":
				out[key] = pascalCase(pt.Key) + "Connection"
			}
		}
		return out, nil
	}
	items := make([]map[string]any, 0, len(listRes.Data))
	for _, item := range listRes.Data {
		items = append(items, shapeGraphQLRecord(item, sel.Selections, pascalCase(pt.Key)))
	}
	return items, nil
}

// validateGraphQLRecordSelection rejects nonexistent or restricted/private field selections
// so GraphQL never silently returns null for invalid or forbidden fields (A12, A14, B51).
func validateGraphQLRecordSelection(ctx context.Context, caller Caller, pt models.PostType, status string, selections []gqlField) error {
	if len(selections) == 0 {
		return nil
	}
	readStatus := strings.TrimSpace(status)
	if readStatus == "" {
		readStatus = "published"
	}
	policy, err := authorizeTypeAction(ctx, caller, pt, "read", readStatus)
	if err != nil {
		return err
	}
	allowed := map[string]models.Field{}
	for _, f := range visibleFields(pt, policy, caller) {
		allowed[f.Key] = f
	}
	for _, sel := range selections {
		switch sel.Name {
		case "documentId", "locale", "publishedAt", "firstPublishedAt", "__typename":
			continue
		}
		f, ok := allowed[sel.Name]
		if !ok {
			return &models.ValidationError{
				Message: fmt.Sprintf("Cannot query field %q on type %q.", sel.Name, pascalCase(pt.Key)),
			}
		}
		if f.Kind == "relation" && len(sel.Selections) > 0 && f.Constraints != nil && f.Constraints.TargetTypeKey != "" {
			targetPT, tErr := ResolveActiveType(ctx, f.Constraints.TargetTypeKey)
			if tErr != nil {
				return models.ErrForbidden
			}
			if err := validateGraphQLRecordSelection(ctx, caller, targetPT, readStatus, sel.Selections); err != nil {
				return err
			}
		}
	}
	return nil
}

func execGraphQLMutation(ctx context.Context, caller Caller, activeByKey map[string]models.PostType, sel gqlField) (any, error) {
	action := ""
	rest := ""
	switch {
	case strings.HasPrefix(sel.Name, "create"):
		action = "create"
		rest = strings.TrimPrefix(sel.Name, "create")
	case strings.HasPrefix(sel.Name, "update"):
		action = "update"
		rest = strings.TrimPrefix(sel.Name, "update")
	case strings.HasPrefix(sel.Name, "delete"):
		action = "delete"
		rest = strings.TrimPrefix(sel.Name, "delete")
	default:
		return nil, &models.ValidationError{Message: "Unknown GraphQL mutation: " + sel.Name}
	}
	var matched *models.PostType
	for _, pt := range activeByKey {
		if strings.EqualFold(pascalCase(pt.Key), rest) {
			copyPT := pt
			matched = &copyPT
			break
		}
	}
	if matched == nil {
		return nil, &models.ValidationError{Message: "Unknown target type for mutation: " + sel.Name}
	}
	if pol, hasPolicy, polErr := GetPolicy(ctx, matched.ID); polErr != nil {
		return nil, polErr
	} else if hasPolicy && !pol.GraphQLEnabled {
		return nil, models.ErrForbidden
	}
	docID, _ := sel.Args["documentId"].(string)
	locale, _ := sel.Args["locale"].(string)
	status, _ := sel.Args["status"].(string)
	if action == "delete" {
		if err := Delete(ctx, caller, matched.Key, docID); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "documentId": docID}, nil
	}
	dataArg, ok := sel.Args["data"].(map[string]any)
	if !ok {
		return nil, &models.ValidationError{Message: "Mutation requires a data object."}
	}
	rawData := make(map[string]json.RawMessage, len(dataArg))
	for k, v := range dataArg {
		encoded, _ := json.Marshal(v)
		rawData[k] = encoded
	}
	var res SingleResult
	var err error
	if action == "create" {
		res, err = Create(ctx, caller, matched.Key, WriteInput{Locale: locale, Status: status, Data: rawData})
	} else {
		res, err = Update(ctx, caller, matched.Key, docID, WriteInput{Locale: locale, Status: status, Data: rawData})
	}
	if err != nil {
		return nil, err
	}
	return shapeGraphQLRecord(res.Data, sel.Selections, pascalCase(matched.Key)), nil
}

func buildQueryOptionsFromArgs(args map[string]any, selections []gqlField, pt models.PostType) QueryOptions {
	opts := QueryOptions{Pagination: PaginationSpec{WithCount: true}}
	if loc, ok := args["locale"].(string); ok {
		opts.Locale = loc
	}
	if st, ok := args["status"].(string); ok {
		opts.Status = st
	}
	if pf, ok := args["publicationFilter"].(string); ok {
		opts.PublicationFilter = pf
	}
	if f, ok := args["filters"].(map[string]any); ok {
		opts.Filters = f
	}
	if sortList, ok := args["sort"].([]any); ok {
		for _, item := range sortList {
			if s, ok := item.(string); ok {
				opts.Sort = append(opts.Sort, parseSortToken(s))
			}
		}
	} else if s, ok := args["sort"].(string); ok && s != "" {
		opts.Sort = append(opts.Sort, parseSortToken(s))
	}
	if pag, ok := args["pagination"].(map[string]any); ok {
		if p, ok := asInt(pag["page"]); ok {
			opts.Pagination.HasPage = true
			opts.Pagination.Page = p
		}
		if ps, ok := asInt(pag["pageSize"]); ok {
			opts.Pagination.HasPage = true
			opts.Pagination.PageSize = ps
		}
		if st, ok := asInt(pag["start"]); ok {
			opts.Pagination.HasOffset = true
			opts.Pagination.Start = st
		}
		if lim, ok := asInt(pag["limit"]); ok {
			opts.Pagination.HasOffset = true
			opts.Pagination.Limit = lim
		}
		if wc, ok := pag["withCount"].(bool); ok {
			opts.Pagination.WithCount = wc
		} else {
			opts.Pagination.WithCount = true
		}
	}

	fieldKinds := map[string]string{}
	for _, f := range pt.Fields {
		fieldKinds[f.Key] = f.Kind
	}
	opts.Populate = map[string]PopulateSpec{}
	for _, sel := range selections {
		if sel.Name == "documentId" || sel.Name == "locale" || sel.Name == "__typename" {
			continue
		}
		if fieldKinds[sel.Name] == "relation" {
			opts.Populate[sel.Name] = buildPopulateFromSelections(sel.Selections)
			continue
		}
		opts.Fields = append(opts.Fields, sel.Name)
	}
	return opts
}

func buildPopulateFromSelections(selections []gqlField) PopulateSpec {
	spec := PopulateSpec{Nested: map[string]PopulateSpec{}}
	for _, sel := range selections {
		if sel.Name == "documentId" || sel.Name == "locale" || sel.Name == "__typename" {
			continue
		}
		if len(sel.Selections) > 0 {
			spec.Nested[sel.Name] = buildPopulateFromSelections(sel.Selections)
		} else {
			spec.Fields = append(spec.Fields, sel.Name)
		}
	}
	return spec
}

func shapeGraphQLRecord(record map[string]any, selections []gqlField, typeName string) map[string]any {
	if len(selections) == 0 {
		return record
	}
	out := map[string]any{}
	for _, sel := range selections {
		outKey := sel.Name
		if sel.Alias != "" {
			outKey = sel.Alias
		}
		if sel.Name == "__typename" {
			out[outKey] = typeName
			continue
		}
		val, exists := record[sel.Name]
		if !exists {
			out[outKey] = nil
			continue
		}
		if len(sel.Selections) > 0 {
			if m, ok := val.(map[string]any); ok {
				out[outKey] = shapeGraphQLRecord(m, sel.Selections, "")
				continue
			}
			if list, ok := val.([]map[string]any); ok {
				shaped := make([]map[string]any, 0, len(list))
				for _, item := range list {
					shaped = append(shaped, shapeGraphQLRecord(item, sel.Selections, ""))
				}
				out[outKey] = shaped
				continue
			}
		}
		out[outKey] = val
	}
	return out
}

func parseSortToken(raw string) SortSpec {
	field, dir, hasDir := strings.Cut(strings.TrimSpace(raw), ":")
	return SortSpec{
		Field: strings.TrimSpace(field),
		Desc:  hasDir && strings.EqualFold(strings.TrimSpace(dir), "desc"),
	}
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

func pascalCase(key string) string {
	parts := strings.FieldsFunc(key, func(r rune) bool { return r == '_' || r == '-' })
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		r := []rune(p)
		r[0] = unicode.ToUpper(r[0])
		b.WriteString(string(r))
	}
	return b.String()
}

func measureSelection(sels []gqlField, depth int) (int, int) {
	maxD := depth
	cost := 0
	for _, s := range sels {
		cost++
		if len(s.Selections) > 0 {
			childD, childCost := measureSelection(s.Selections, depth+1)
			if childD > maxD {
				maxD = childD
			}
			cost += childCost * 2
		}
	}
	return maxD, cost
}

// Minimal bounded recursive-descent GraphQL parser.
type gqlParser struct {
	src  string
	pos  int
	vars map[string]any
}

func parseGraphQL(src string, vars map[string]any) (gqlOp, error) {
	p := &gqlParser{src: src, vars: vars}
	p.skipWS()
	op := gqlOp{Kind: "query"}
	if p.peek() == '{' {
		sels, err := p.parseSelectionSet()
		if err != nil {
			return gqlOp{}, err
		}
		op.Selections = sels
		p.skipWS()
		if p.pos < len(p.src) {
			return gqlOp{}, fmt.Errorf("unexpected trailing token at position %d", p.pos)
		}
		return op, nil
	}
	kw, err := p.parseName()
	if err != nil {
		return gqlOp{}, err
	}
	if kw != "query" && kw != "mutation" {
		return gqlOp{}, fmt.Errorf("unsupported operation %q", kw)
	}
	op.Kind = kw
	p.skipWS()
	if p.pos < len(p.src) && isNameStart(p.peek()) {
		name, err := p.parseName()
		if err != nil {
			return gqlOp{}, err
		}
		op.Name = name
	}
	p.skipWS()
	if p.peek() == '(' {
		if err := p.skipBalanced('(', ')'); err != nil {
			return gqlOp{}, err
		}
	}
	p.skipWS()
	sels, err := p.parseSelectionSet()
	if err != nil {
		return gqlOp{}, err
	}
	op.Selections = sels
	return op, nil
}

func (p *gqlParser) skipBalanced(open, closeCh byte) error {
	if p.peek() != open {
		return fmt.Errorf("expected %c", open)
	}
	depth := 0
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		p.pos++
		if ch == '"' {
			for p.pos < len(p.src) && p.src[p.pos] != '"' {
				if p.src[p.pos] == '\\' {
					p.pos++
				}
				p.pos++
			}
			if p.pos < len(p.src) {
				p.pos++
			}
			continue
		}
		if ch == open {
			depth++
		} else if ch == closeCh {
			depth--
			if depth == 0 {
				return nil
			}
		}
	}
	return fmt.Errorf("unterminated %c", open)
}

func (p *gqlParser) skipWS() {
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' || ch == ',' {
			p.pos++
			continue
		}
		if ch == '#' {
			for p.pos < len(p.src) && p.src[p.pos] != '\n' {
				p.pos++
			}
			continue
		}
		break
	}
}

func (p *gqlParser) peek() byte {
	if p.pos >= len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

func isNameStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_' || b == '$'
}

func isNamePart(b byte) bool {
	return isNameStart(b) || (b >= '0' && b <= '9')
}

func (p *gqlParser) parseName() (string, error) {
	p.skipWS()
	start := p.pos
	if p.pos >= len(p.src) || !isNameStart(p.src[p.pos]) {
		return "", fmt.Errorf("expected identifier at position %d", p.pos)
	}
	p.pos++
	for p.pos < len(p.src) && isNamePart(p.src[p.pos]) {
		p.pos++
	}
	return p.src[start:p.pos], nil
}

func (p *gqlParser) parseSelectionSet() ([]gqlField, error) {
	p.skipWS()
	if p.peek() != '{' {
		return nil, fmt.Errorf("expected '{' at position %d", p.pos)
	}
	p.pos++
	var out []gqlField
	for {
		p.skipWS()
		if p.pos >= len(p.src) {
			return nil, fmt.Errorf("unterminated selection set")
		}
		if p.peek() == '}' {
			p.pos++
			break
		}
		name, err := p.parseName()
		if err != nil {
			return nil, err
		}
		field := gqlField{Name: name}
		p.skipWS()
		if p.peek() == ':' {
			p.pos++
			realName, err := p.parseName()
			if err != nil {
				return nil, err
			}
			field.Alias = name
			field.Name = realName
			p.skipWS()
		}
		if p.peek() == '(' {
			args, err := p.parseArguments()
			if err != nil {
				return nil, err
			}
			field.Args = args
			p.skipWS()
		}
		if p.peek() == '{' {
			sub, err := p.parseSelectionSet()
			if err != nil {
				return nil, err
			}
			field.Selections = sub
		}
		out = append(out, field)
	}
	return out, nil
}

func (p *gqlParser) parseArguments() (map[string]any, error) {
	p.skipWS()
	if p.peek() != '(' {
		return nil, fmt.Errorf("expected '('")
	}
	p.pos++
	args := map[string]any{}
	for {
		p.skipWS()
		if p.pos >= len(p.src) {
			return nil, fmt.Errorf("unterminated arguments")
		}
		if p.peek() == ')' {
			p.pos++
			break
		}
		name, err := p.parseName()
		if err != nil {
			return nil, err
		}
		p.skipWS()
		if p.peek() != ':' {
			return nil, fmt.Errorf("expected ':' after argument %q", name)
		}
		p.pos++
		val, err := p.parseValue()
		if err != nil {
			return nil, err
		}
		args[name] = val
	}
	return args, nil
}

func (p *gqlParser) parseValue() (any, error) {
	p.skipWS()
	if p.pos >= len(p.src) {
		return nil, fmt.Errorf("unexpected end of query")
	}
	ch := p.peek()
	switch {
	case ch == '"':
		return p.parseString()
	case ch == '[':
		p.pos++
		list := []any{}
		for {
			p.skipWS()
			if p.peek() == ']' {
				p.pos++
				return list, nil
			}
			if p.pos >= len(p.src) {
				return nil, fmt.Errorf("unterminated list")
			}
			v, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
	case ch == '{':
		p.pos++
		obj := map[string]any{}
		for {
			p.skipWS()
			if p.peek() == '}' {
				p.pos++
				return obj, nil
			}
			if p.pos >= len(p.src) {
				return nil, fmt.Errorf("unterminated object")
			}
			var key string
			var err error
			if p.peek() == '"' {
				key, err = p.parseString()
			} else {
				key, err = p.parseName()
			}
			if err != nil {
				return nil, err
			}
			p.skipWS()
			if p.peek() != ':' {
				return nil, fmt.Errorf("expected ':' in object for key %q", key)
			}
			p.pos++
			v, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			obj[key] = v
		}
	case ch == '$':
		p.pos++
		varName, err := p.parseName()
		if err != nil {
			return nil, err
		}
		if p.vars == nil {
			return nil, nil
		}
		return p.vars[varName], nil
	case ch == '-' || (ch >= '0' && ch <= '9'):
		start := p.pos
		if ch == '-' {
			p.pos++
		}
		isFloat := false
		for p.pos < len(p.src) {
			c := p.src[p.pos]
			if c >= '0' && c <= '9' {
				p.pos++
			} else if c == '.' || c == 'e' || c == 'E' {
				isFloat = true
				p.pos++
			} else {
				break
			}
		}
		raw := p.src[start:p.pos]
		if isFloat {
			return strconv.ParseFloat(raw, 64)
		}
		return strconv.Atoi(raw)
	default:
		ident, err := p.parseName()
		if err != nil {
			return nil, err
		}
		switch ident {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "null":
			return nil, nil
		default:
			return ident, nil
		}
	}
}

func (p *gqlParser) parseString() (string, error) {
	if p.peek() != '"' {
		return "", fmt.Errorf("expected string")
	}
	p.pos++
	var b strings.Builder
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		p.pos++
		if ch == '"' {
			return b.String(), nil
		}
		if ch == '\\' && p.pos < len(p.src) {
			esc := p.src[p.pos]
			p.pos++
			switch esc {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			default:
				b.WriteByte(esc)
			}
			continue
		}
		b.WriteByte(ch)
	}
	return "", fmt.Errorf("unterminated string")
}
