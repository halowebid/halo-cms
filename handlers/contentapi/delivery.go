package contentapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/halowebid/halo-cms/actions/delivery"
	"github.com/halowebid/halo-cms/actions/integrations"
	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/web"
)

func apiError(status int, name, message string, details any) *web.Response {
	errObj := map[string]any{
		"status":  status,
		"name":    name,
		"message": message,
	}
	if details != nil {
		errObj["details"] = details
	}
	return web.JSON(map[string]any{"error": errObj}).
		WithStatus(status).
		WithHeader("Cache-Control", "no-store")
}

func resolveDeliveryCaller(r *web.Request) (delivery.Caller, *web.Response) {
	authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
	if authHeader == "" {
		return delivery.Caller{Anonymous: true}, nil
	}
	if !strings.HasPrefix(authHeader, "Bearer ") {
		return delivery.Caller{}, apiError(http.StatusUnauthorized, "UnauthorizedError", "Invalid Authorization header.", nil)
	}
	rawToken := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
	tok, err := integrations.AuthenticateTokenForAudience(r, rawToken, models.TokenAudienceContent, "")
	if errors.Is(err, models.ErrForbidden) {
		return delivery.Caller{}, apiError(http.StatusForbidden, "ForbiddenError", "Token is not authorized for the Content Delivery API.", nil)
	}
	if err != nil {
		return delivery.Caller{}, apiError(http.StatusUnauthorized, "UnauthorizedError", "Invalid, expired, or revoked API token.", nil)
	}
	return delivery.Caller{Token: &tok}, nil
}

func DeliveryList(r *web.Request) *web.Response {
	caller, denied := resolveDeliveryCaller(r)
	if denied != nil {
		return denied
	}
	typeKey := r.PathValue("type")
	opts, parseErr := parseDeliveryQuery(r.URL.Query())
	if parseErr != nil {
		return deliveryFailure(parseErr)
	}
	pt, err := delivery.ResolveActiveType(r, typeKey)
	if err != nil {
		return deliveryFailure(err)
	}
	if pt.Kind == "singleton" {
		res, err := delivery.GetOne(r, caller, typeKey, "", opts)
		if err != nil {
			return deliveryFailure(err)
		}
		return web.JSON(map[string]any{
			"data": res.Data,
			"meta": map[string]any{"apiVersion": res.APIVersion},
		}).WithHeader("Cache-Control", "no-store")
	}
	res, err := delivery.List(r, caller, typeKey, opts)
	if err != nil {
		return deliveryFailure(err)
	}
	return web.JSON(map[string]any{
		"data": res.Data,
		"meta": map[string]any{
			"pagination": res.Pagination,
			"apiVersion": res.APIVersion,
		},
	}).WithHeader("Cache-Control", "no-store")
}

func DeliveryShow(r *web.Request) *web.Response {
	caller, denied := resolveDeliveryCaller(r)
	if denied != nil {
		return denied
	}
	opts, parseErr := parseDeliveryQuery(r.URL.Query())
	if parseErr != nil {
		return deliveryFailure(parseErr)
	}
	res, err := delivery.GetOne(r, caller, r.PathValue("type"), r.PathValue("documentId"), opts)
	if err != nil {
		return deliveryFailure(err)
	}
	return web.JSON(map[string]any{
		"data": res.Data,
		"meta": map[string]any{"apiVersion": res.APIVersion},
	}).WithHeader("Cache-Control", "no-store")
}

type deliveryWriteEnvelope struct {
	Data map[string]json.RawMessage `json:"data"`
}

func parseWriteEnvelope(r *web.Request) (map[string]json.RawMessage, *web.Response) {
	body, err := r.JSON[deliveryWriteEnvelope]()
	if err != nil || body.Data == nil {
		return nil, apiError(http.StatusBadRequest, "ValidationError", "Request body must include a JSON data object.", map[string]any{"field": "data"})
	}
	return body.Data, nil
}

func DeliveryStore(r *web.Request) *web.Response {
	caller, denied := resolveDeliveryCaller(r)
	if denied != nil {
		return denied
	}
	data, bad := parseWriteEnvelope(r)
	if bad != nil {
		return bad
	}
	q := r.URL.Query()
	res, err := delivery.Create(r, caller, r.PathValue("type"), delivery.WriteInput{
		Locale: strings.TrimSpace(q.Get("locale")),
		Status: strings.TrimSpace(q.Get("status")),
		Data:   data,
	})
	if err != nil {
		return deliveryFailure(err)
	}
	return web.JSON(map[string]any{
		"data": res.Data,
		"meta": map[string]any{"apiVersion": res.APIVersion},
	}).WithStatus(http.StatusCreated).WithHeader("Cache-Control", "no-store")
}

func DeliveryUpdate(r *web.Request) *web.Response {
	caller, denied := resolveDeliveryCaller(r)
	if denied != nil {
		return denied
	}
	data, bad := parseWriteEnvelope(r)
	if bad != nil {
		return bad
	}
	q := r.URL.Query()
	res, err := delivery.Update(r, caller, r.PathValue("type"), r.PathValue("documentId"), delivery.WriteInput{
		Locale: strings.TrimSpace(q.Get("locale")),
		Status: strings.TrimSpace(q.Get("status")),
		Data:   data,
	})
	if err != nil {
		return deliveryFailure(err)
	}
	return web.JSON(map[string]any{
		"data": res.Data,
		"meta": map[string]any{"apiVersion": res.APIVersion},
	}).WithHeader("Cache-Control", "no-store")
}

func DeliveryDestroy(r *web.Request) *web.Response {
	caller, denied := resolveDeliveryCaller(r)
	if denied != nil {
		return denied
	}
	if err := delivery.Delete(r, caller, r.PathValue("type"), r.PathValue("documentId")); err != nil {
		return deliveryFailure(err)
	}
	return web.NoContent().WithHeader("Cache-Control", "no-store")
}

func GraphQL(r *web.Request) *web.Response {
	caller, denied := resolveDeliveryCaller(r)
	if denied != nil {
		return denied
	}
	reqBody, err := r.JSON[delivery.GraphQLRequest]()
	if err != nil {
		return apiError(http.StatusBadRequest, "BadRequestError", "Submit a valid GraphQL JSON request body.", nil)
	}
	resp, err := delivery.ExecuteGraphQL(r, caller, reqBody)
	if errors.Is(err, models.ErrNotFound) {
		return apiError(http.StatusNotFound, "NotFoundError", "GraphQL endpoint is disabled.", nil)
	}
	if err != nil {
		return deliveryFailure(err)
	}
	return web.JSON(resp).WithHeader("Cache-Control", "no-store")
}

func OpenAPI(r *web.Request) *web.Response {
	settings, err := delivery.GetSettings(r)
	if err != nil {
		return apiError(http.StatusInternalServerError, "InternalServerError", "Failed to load delivery settings.", nil)
	}
	caller, denied := resolveDeliveryCaller(r)
	if denied != nil {
		return denied
	}
	if caller.Anonymous && !settings.OpenAPIPublic {
		return apiError(http.StatusUnauthorized, "UnauthorizedError", "OpenAPI documentation requires authentication.", nil)
	}
	raw, err := delivery.GenerateOpenAPI(r, caller.Anonymous)
	if err != nil {
		return apiError(http.StatusInternalServerError, "InternalServerError", "Failed to generate OpenAPI specification.", nil)
	}
	return web.JSON(json.RawMessage(raw)).
		WithHeader("Cache-Control", "no-store")
}

func deliveryFailure(err error) *web.Response {
	if errors.Is(err, models.ErrForbidden) {
		return apiError(http.StatusForbidden, "ForbiddenError", "You do not have permission to perform this action.", nil)
	}
	if errors.Is(err, models.ErrNotFound) {
		return apiError(http.StatusNotFound, "NotFoundError", "Resource not found.", nil)
	}
	if ve, ok := delivery.IsValidationError(err); ok {
		return apiError(http.StatusBadRequest, "ValidationError", ve.Message, ve.Fields)
	}
	if errors.Is(err, models.ErrConflict) {
		return apiError(http.StatusConflict, "ConflictError", "The resource changed concurrently.", nil)
	}
	if errors.Is(err, models.ErrInvalid) {
		return apiError(http.StatusBadRequest, "ValidationError", "Invalid request.", nil)
	}
	return apiError(http.StatusInternalServerError, "InternalServerError", "An unexpected error occurred.", nil)
}

func parseDeliveryQuery(q url.Values) (delivery.QueryOptions, error) {
	opts := delivery.QueryOptions{
		Locale:            strings.TrimSpace(q.Get("locale")),
		Status:            strings.TrimSpace(q.Get("status")),
		PublicationFilter: strings.TrimSpace(q.Get("publicationFilter")),
		Populate:          map[string]delivery.PopulateSpec{},
		Filters:           map[string]any{},
		Pagination:        delivery.PaginationSpec{WithCount: true},
	}

	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	slices.Sort(keys)

	indexedFields := map[int]string{}
	indexedSort := map[int]string{}
	rawFilterTree := map[string]any{}

	for _, key := range keys {
		vals := q[key]
		if len(vals) == 0 {
			continue
		}
		val := vals[0]
		switch {
		case key == "fields":
			for _, part := range strings.Split(val, ",") {
				if p := strings.TrimSpace(part); p != "" {
					opts.Fields = append(opts.Fields, p)
				}
			}
		case strings.HasPrefix(key, "fields["):
			idxStr := strings.TrimSuffix(strings.TrimPrefix(key, "fields["), "]")
			if idx, err := strconv.Atoi(idxStr); err == nil {
				indexedFields[idx] = strings.TrimSpace(val)
			}
		case key == "sort":
			for _, part := range strings.Split(val, ",") {
				if p := strings.TrimSpace(part); p != "" {
					spec, err := parseSortParam(p)
					if err != nil {
						return delivery.QueryOptions{}, err
					}
					opts.Sort = append(opts.Sort, spec)
				}
			}
		case strings.HasPrefix(key, "sort["):
			idxStr := strings.TrimSuffix(strings.TrimPrefix(key, "sort["), "]")
			if idx, err := strconv.Atoi(idxStr); err == nil {
				indexedSort[idx] = strings.TrimSpace(val)
			}
		case key == "populate":
			if strings.TrimSpace(val) == "*" {
				opts.Populate["*"] = delivery.PopulateSpec{All: true}
			} else {
				for _, part := range strings.Split(val, ",") {
					if p := strings.TrimSpace(part); p != "" {
						opts.Populate[p] = delivery.PopulateSpec{Nested: map[string]delivery.PopulateSpec{}}
					}
				}
			}
		case strings.HasPrefix(key, "populate["):
			segs := parseBracketSegments(key)
			if len(segs) >= 2 {
				insertPopulatePath(opts.Populate, segs[1:], strings.TrimSpace(val))
			}
		case strings.HasPrefix(key, "pagination["):
			segs := parseBracketSegments(key)
			if len(segs) != 2 {
				continue
			}
			switch segs[1] {
			case "page":
				n, err := strconv.Atoi(val)
				if err != nil || n < 1 {
					return delivery.QueryOptions{}, &models.ValidationError{Message: "Invalid pagination[page]."}
				}
				opts.Pagination.HasPage = true
				opts.Pagination.Page = n
			case "pageSize":
				n, err := strconv.Atoi(val)
				if err != nil || n < 1 {
					return delivery.QueryOptions{}, &models.ValidationError{Message: "Invalid pagination[pageSize]."}
				}
				opts.Pagination.HasPage = true
				opts.Pagination.PageSize = n
			case "start":
				n, err := strconv.Atoi(val)
				if err != nil || n < 0 {
					return delivery.QueryOptions{}, &models.ValidationError{Message: "Invalid pagination[start]."}
				}
				opts.Pagination.HasOffset = true
				opts.Pagination.Start = n
			case "limit":
				n, err := strconv.Atoi(val)
				if err != nil || n < 1 {
					return delivery.QueryOptions{}, &models.ValidationError{Message: "Invalid pagination[limit]."}
				}
				opts.Pagination.HasOffset = true
				opts.Pagination.Limit = n
			case "withCount":
				b, err := strconv.ParseBool(val)
				if err != nil {
					return delivery.QueryOptions{}, &models.ValidationError{Message: "Invalid pagination[withCount]."}
				}
				opts.Pagination.WithCount = b
			default:
				return delivery.QueryOptions{}, &models.ValidationError{
					Message: "Unsupported pagination parameter: " + segs[1],
					Fields:  map[string][]string{"pagination": {"Unsupported parameter: " + segs[1]}},
				}
			}
		case strings.HasPrefix(key, "filters["):
			segs := parseBracketSegments(key)
			if len(segs) >= 2 {
				insertNestedQueryValue(rawFilterTree, segs[1:], val)
			}
		}
	}

	if len(indexedFields) > 0 {
		idxs := sortedIntKeys(indexedFields)
		for _, idx := range idxs {
			if indexedFields[idx] != "" {
				opts.Fields = append(opts.Fields, indexedFields[idx])
			}
		}
	}
	if opts.Pagination.HasPage && opts.Pagination.HasOffset {
		return delivery.QueryOptions{}, &models.ValidationError{
			Message: "Cannot combine page/pageSize with start/limit pagination.",
			Fields:  map[string][]string{"pagination": {"Use either page/pageSize or start/limit, not both."}},
		}
	}
	if len(indexedSort) > 0 {
		idxs := sortedIntKeys(indexedSort)
		for _, idx := range idxs {
			if indexedSort[idx] != "" {
				spec, err := parseSortParam(indexedSort[idx])
				if err != nil {
					return delivery.QueryOptions{}, err
				}
				opts.Sort = append(opts.Sort, spec)
			}
		}
	}
	if len(rawFilterTree) > 0 {
		if converted, ok := normalizeFilterNode(rawFilterTree).(map[string]any); ok {
			opts.Filters = converted
		}
	}
	return opts, nil
}

func parseSortParam(raw string) (delivery.SortSpec, error) {
	field, dir, hasDir := strings.Cut(strings.TrimSpace(raw), ":")
	field = strings.TrimSpace(field)
	if field == "" {
		return delivery.SortSpec{}, &models.ValidationError{
			Message: "Sort field cannot be empty.",
			Fields:  map[string][]string{"sort": {"Sort field is required."}},
		}
	}
	desc := false
	if hasDir {
		switch strings.ToLower(strings.TrimSpace(dir)) {
		case "asc":
			desc = false
		case "desc":
			desc = true
		default:
			return delivery.SortSpec{}, &models.ValidationError{
				Message: "Sort direction must be asc or desc.",
				Fields:  map[string][]string{"sort": {"Invalid direction: " + strings.TrimSpace(dir)}},
			}
		}
	}
	return delivery.SortSpec{
		Field: field,
		Desc:  desc,
	}, nil
}

func parseBracketSegments(key string) []string {
	var segs []string
	base, rest, has := strings.Cut(key, "[")
	segs = append(segs, base)
	for has {
		part, next, ok := strings.Cut(rest, "]")
		if !ok {
			break
		}
		segs = append(segs, part)
		if strings.HasPrefix(next, "[") {
			rest = next[1:]
			has = true
		} else {
			has = false
		}
	}
	return segs
}

func insertPopulatePath(root map[string]delivery.PopulateSpec, segs []string, val string) {
	if len(segs) == 0 {
		return
	}
	relKey := segs[0]
	spec := root[relKey]
	if spec.Nested == nil {
		spec.Nested = map[string]delivery.PopulateSpec{}
	}
	if len(segs) == 1 {
		if val == "*" || val == "true" {
			spec.All = true
		}
		root[relKey] = spec
		return
	}
	switch segs[1] {
	case "fields":
		if val != "" && !slices.Contains(spec.Fields, val) {
			spec.Fields = append(spec.Fields, val)
		}
	case "populate":
		if len(segs) >= 3 {
			insertPopulatePath(spec.Nested, segs[2:], val)
		}
	}
	root[relKey] = spec
}

func insertNestedQueryValue(node map[string]any, segs []string, val string) {
	if len(segs) == 0 {
		return
	}
	if len(segs) == 1 {
		node[segs[0]] = val
		return
	}
	child, ok := node[segs[0]].(map[string]any)
	if !ok {
		child = map[string]any{}
		node[segs[0]] = child
	}
	insertNestedQueryValue(child, segs[1:], val)
}

func normalizeFilterNode(node any) any {
	m, ok := node.(map[string]any)
	if !ok {
		return node
	}
	// If all keys are non-negative integers, convert to slice (e.g. $and[0], $in[0], $between[0]).
	if len(m) > 0 {
		allInt := true
		idxs := make([]int, 0, len(m))
		for k := range m {
			n, err := strconv.Atoi(k)
			if err != nil || n < 0 {
				allInt = false
				break
			}
			idxs = append(idxs, n)
		}
		if allInt {
			slices.Sort(idxs)
			arr := make([]any, 0, len(idxs))
			for _, idx := range idxs {
				arr = append(arr, normalizeFilterNode(m[strconv.Itoa(idx)]))
			}
			return arr
		}
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = normalizeFilterNode(v)
	}
	return out
}

func sortedIntKeys(m map[int]string) []int {
	keys := make([]int, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
