package integrations

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/observability"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var allowedScopes = []string{
	"content:read",
	"content:write",
	"content:publish",
	"content:draft",
	"media:read",
	"media:write",
	"menus:read",
	"admin:read",
	"admin:write",
	"transfer:push",
	"transfer:pull",
}
var allowedAudiences = []string{
	models.TokenAudienceContent,
	models.TokenAudienceAdmin,
	models.TokenAudienceTransfer,
}
var allowedGrantActions = []string{"read", "read_draft", "create", "update", "delete", "publish"}
var allowedEvents = []string{
	"content.published",
	"content.unpublished",
	"entry.create",
	"entry.update",
	"entry.discard",
	"entry.publish",
	"entry.unpublish",
	"review.stage.changed",
	"release.completed",
}

type TokenOptions struct {
	Name           string
	Description    string
	Audience       string
	Scopes         []string
	Grants         map[string][]string
	OwnerSubject   string
	AllowedTypes   []string
	AllowedLocales []string
	ExpiresAt      string
	Creator        string
}

type DispatchOptions struct {
	DeliveryKey           string
	TypeKey               string
	ExcludeIfSubscribedTo string
	HTTPClient            *http.Client
}

type WebhookOptions struct {
	Name         string
	URL          string
	Events       []string
	TypeKeys     []string
	Headers      map[string]string
	Secret       string
	AllowPrivate bool
}

type tokenRow struct {
	ID                 string     `db:"id"`
	Name               string     `db:"name"`
	Description        string     `db:"description"`
	Audience           string     `db:"audience"`
	TokenPrefix        string     `db:"token_prefix"`
	TokenHash          string     `db:"token_hash"`
	Scopes             string     `db:"scopes"`
	GrantsJSON         *string    `db:"grants_json"`
	OwnerSubject       string     `db:"owner_subject"`
	AllowedTypesJSON   *string    `db:"allowed_types_json"`
	AllowedLocalesJSON *string    `db:"allowed_locales_json"`
	ExpiresAt          *time.Time `db:"expires_at"`
	CreatedAt          *time.Time `db:"created_at"`
	LastUsedAt         string     `db:"last_used_at"`
	Revoked            bool       `db:"revoked"`
	Creator            string     `db:"creator"`
}

type webhookRow struct {
	ID           string  `db:"id"`
	Name         string  `db:"name"`
	URL          string  `db:"url"`
	EventsJSON   string  `db:"events_json"`
	TypeKeysJSON *string `db:"type_keys_json"`
	HeadersJSON  *string `db:"headers_json"`
	Secret       string  `db:"secret"`
	Enabled      bool    `db:"enabled"`
	LastStatus   int     `db:"last_status"`
	LastError    string  `db:"last_error"`
}

func parseCSV(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomHex(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func decodeGrants(raw *string) map[string][]string {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	var out map[string][]string
	if json.Unmarshal([]byte(*raw), &out) != nil || len(out) == 0 {
		return nil
	}
	return out
}

func sanitizeGrants(raw map[string][]string) map[string][]string {
	if len(raw) == 0 {
		return nil
	}
	clean := map[string][]string{}
	for typeKey, actions := range raw {
		typeKey = strings.TrimSpace(typeKey)
		if typeKey == "" {
			continue
		}
		var list []string
		for _, act := range actions {
			act = strings.TrimSpace(act)
			if slices.Contains(allowedGrantActions, act) && !slices.Contains(list, act) {
				list = append(list, act)
			}
		}
		if len(list) > 0 {
			clean[typeKey] = list
		}
	}
	if len(clean) == 0 {
		return nil
	}
	return clean
}

func decodeStringList(raw *string) []string {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return nil
	}
	var out []string
	if json.Unmarshal([]byte(*raw), &out) != nil || len(out) == 0 {
		return nil
	}
	return out
}

func encodeStringList(items []string) *string {
	clean := make([]string, 0, len(items))
	for _, it := range items {
		v := strings.TrimSpace(it)
		if v != "" && !slices.Contains(clean, v) {
			clean = append(clean, v)
		}
	}
	if len(clean) == 0 {
		return nil
	}
	raw, _ := json.Marshal(clean)
	s := string(raw)
	return &s
}

func decodeTokenRow(r tokenRow) models.APIToken {
	aud := r.Audience
	if aud == "" {
		aud = models.TokenAudienceContent
	}
	tok := models.APIToken{
		ID:             r.ID,
		Name:           r.Name,
		Description:    r.Description,
		Audience:       aud,
		TokenPrefix:    r.TokenPrefix,
		Scopes:         parseCSV(r.Scopes),
		Grants:         decodeGrants(r.GrantsJSON),
		OwnerSubject:   r.OwnerSubject,
		AllowedTypes:   decodeStringList(r.AllowedTypesJSON),
		AllowedLocales: decodeStringList(r.AllowedLocalesJSON),
		LastUsedAt:     r.LastUsedAt,
		Revoked:        r.Revoked,
		Creator:        r.Creator,
	}
	if r.ExpiresAt != nil {
		tok.ExpiresAt = r.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if r.CreatedAt != nil {
		tok.CreatedAt = r.CreatedAt.UTC().Format(time.RFC3339)
	}
	return tok
}

const tokenSelectCols = "id,name,description,audience,token_prefix,token_hash,scopes,grants_json,owner_subject,allowed_types_json,allowed_locales_json,expires_at,created_at,last_used_at,revoked,creator"

func tokenColumns() []string {
	return strings.Split(tokenSelectCols, ",")
}

func ListTokens(ctx context.Context) ([]models.APIToken, error) {
	rows, err := db.Table("cms_api_tokens").
		Select(tokenColumns()...).
		OrderByDesc("created_at").OrderByDesc("id").
		Get[tokenRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.APIToken, 0, len(rows))
	for _, r := range rows {
		out = append(out, decodeTokenRow(r))
	}
	return out, nil
}

func CreateToken(ctx context.Context, name string, scopes []string, creator string) (models.APIToken, string, error) {
	return CreateTokenWithOptions(ctx, TokenOptions{
		Name:     name,
		Audience: models.TokenAudienceContent,
		Scopes:   scopes,
		Creator:  creator,
	})
}

func CreateTokenWithOptions(ctx context.Context, opts TokenOptions) (models.APIToken, string, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" || len(name) > 120 {
		return models.APIToken{}, "", &models.ValidationError{
			Message: "Token name is required.",
			Fields:  map[string][]string{"name": {"Enter a token name (max 120 characters)."}},
		}
	}
	audience := strings.TrimSpace(opts.Audience)
	if audience == "" {
		audience = models.TokenAudienceContent
	}
	if !slices.Contains(allowedAudiences, audience) {
		return models.APIToken{}, "", &models.ValidationError{
			Message: "Invalid token audience.",
			Fields:  map[string][]string{"audience": {"Choose content, admin, or transfer."}},
		}
	}
	var expiresAt *time.Time
	if strings.TrimSpace(opts.ExpiresAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(opts.ExpiresAt))
		if err != nil {
			return models.APIToken{}, "", &models.ValidationError{
				Message: "Invalid token expiration timestamp.",
				Fields:  map[string][]string{"expiresAt": {"Use RFC3339 format such as 2027-01-01T00:00:00Z."}},
			}
		}
		utc := parsed.UTC()
		expiresAt = &utc
	}
	cleanScopes := make([]string, 0, len(opts.Scopes))
	for _, sc := range opts.Scopes {
		trimmed := strings.TrimSpace(sc)
		if slices.Contains(allowedScopes, trimmed) && !slices.Contains(cleanScopes, trimmed) {
			cleanScopes = append(cleanScopes, trimmed)
		}
	}
	cleanGrants := sanitizeGrants(opts.Grants)
	if len(cleanScopes) == 0 && len(cleanGrants) == 0 {
		switch audience {
		case models.TokenAudienceAdmin:
			cleanScopes = []string{"admin:read"}
		case models.TokenAudienceTransfer:
			cleanScopes = []string{"transfer:pull"}
		default:
			cleanScopes = []string{"content:read"}
		}
	}

	rawHex, err := randomHex(24)
	if err != nil {
		return models.APIToken{}, "", err
	}
	prefixTag := "halo_"
	if audience == models.TokenAudienceAdmin {
		prefixTag = "haloadm_"
	} else if audience == models.TokenAudienceTransfer {
		prefixTag = "haloxfr_"
	}
	rawToken := prefixTag + rawHex
	prefix := rawToken[:min(len(rawToken), 14)]
	id, err := nanoid.New()
	if err != nil {
		return models.APIToken{}, "", err
	}
	var grantsStr *string
	if len(cleanGrants) > 0 {
		rawGrants, _ := json.Marshal(cleanGrants)
		s := string(rawGrants)
		grantsStr = &s
	}
	allowedTypesStr := encodeStringList(opts.AllowedTypes)
	allowedLocalesStr := encodeStringList(opts.AllowedLocales)
	now := date.Now(ctx).UTC()
	if err := db.Table("cms_api_tokens").Insert(ctx, db.Values{
		"id":                   id,
		"name":                 name,
		"description":          strings.TrimSpace(opts.Description),
		"audience":             audience,
		"token_prefix":         prefix,
		"token_hash":           hashToken(rawToken),
		"scopes":               strings.Join(cleanScopes, ","),
		"grants_json":          grantsStr,
		"owner_subject":        strings.TrimSpace(opts.OwnerSubject),
		"allowed_types_json":   allowedTypesStr,
		"allowed_locales_json": allowedLocalesStr,
		"expires_at":           expiresAt,
		"last_used_at":         "",
		"revoked":              false,
		"creator":              opts.Creator,
		"created_at":           now,
		"updated_at":           now,
	}); err != nil {
		return models.APIToken{}, "", err
	}

	tok := models.APIToken{
		ID:             id,
		Name:           name,
		Description:    strings.TrimSpace(opts.Description),
		Audience:       audience,
		TokenPrefix:    prefix,
		Scopes:         cleanScopes,
		Grants:         cleanGrants,
		OwnerSubject:   strings.TrimSpace(opts.OwnerSubject),
		AllowedTypes:   decodeStringList(allowedTypesStr),
		AllowedLocales: decodeStringList(allowedLocalesStr),
		CreatedAt:      now.Format(time.RFC3339),
		Creator:        opts.Creator,
	}
	if expiresAt != nil {
		tok.ExpiresAt = expiresAt.Format(time.RFC3339)
	}
	return tok, rawToken, nil
}

func UpdateToken(ctx context.Context, id string, opts TokenOptions) (models.APIToken, error) {
	row, err := db.Table("cms_api_tokens").
		Select(tokenColumns()...).
		WhereEq("id", id).
		First[tokenRow](ctx)
	if db.IsNotFound(err) {
		return models.APIToken{}, models.ErrNotFound
	}
	if err != nil {
		return models.APIToken{}, err
	}
	if row.Revoked {
		return models.APIToken{}, models.ErrConflict
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" || len(name) > 120 {
		return models.APIToken{}, &models.ValidationError{
			Message: "Token name is required.",
			Fields:  map[string][]string{"name": {"Enter a token name (max 120 characters)."}},
		}
	}
	var expiresAt *time.Time
	if strings.TrimSpace(opts.ExpiresAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(opts.ExpiresAt))
		if err != nil {
			return models.APIToken{}, &models.ValidationError{
				Message: "Invalid token expiration timestamp.",
				Fields:  map[string][]string{"expiresAt": {"Use RFC3339 format."}},
			}
		}
		utc := parsed.UTC()
		expiresAt = &utc
	}
	cleanScopes := make([]string, 0, len(opts.Scopes))
	for _, sc := range opts.Scopes {
		trimmed := strings.TrimSpace(sc)
		if slices.Contains(allowedScopes, trimmed) && !slices.Contains(cleanScopes, trimmed) {
			cleanScopes = append(cleanScopes, trimmed)
		}
	}
	cleanGrants := sanitizeGrants(opts.Grants)
	var grantsStr *string
	if len(cleanGrants) > 0 {
		rawGrants, _ := json.Marshal(cleanGrants)
		s := string(rawGrants)
		grantsStr = &s
	}
	now := date.Now(ctx).UTC()
	updates := db.Values{
		"name":        name,
		"description": strings.TrimSpace(opts.Description),
		"scopes":      strings.Join(cleanScopes, ","),
		"grants_json": grantsStr,
		"expires_at":  expiresAt,
		"updated_at":  now,
	}
	if opts.AllowedTypes != nil {
		allowedTypesStr := encodeStringList(opts.AllowedTypes)
		updates["allowed_types_json"] = allowedTypesStr
		row.AllowedTypesJSON = allowedTypesStr
	}
	if opts.AllowedLocales != nil {
		allowedLocalesStr := encodeStringList(opts.AllowedLocales)
		updates["allowed_locales_json"] = allowedLocalesStr
		row.AllowedLocalesJSON = allowedLocalesStr
	}
	if _, err := db.Table("cms_api_tokens").WhereEq("id", id).Update(ctx, updates); err != nil {
		return models.APIToken{}, err
	}
	row.Name = name
	row.Description = strings.TrimSpace(opts.Description)
	row.Scopes = strings.Join(cleanScopes, ",")
	row.GrantsJSON = grantsStr
	row.ExpiresAt = expiresAt
	return decodeTokenRow(row), nil
}

func RegenerateToken(ctx context.Context, id string) (models.APIToken, string, error) {
	row, err := db.Table("cms_api_tokens").
		Select(tokenColumns()...).
		WhereEq("id", id).
		First[tokenRow](ctx)
	if db.IsNotFound(err) {
		return models.APIToken{}, "", models.ErrNotFound
	}
	if err != nil {
		return models.APIToken{}, "", err
	}
	if row.Revoked {
		return models.APIToken{}, "", models.ErrConflict
	}
	rawHex, err := randomHex(24)
	if err != nil {
		return models.APIToken{}, "", err
	}
	prefixTag := "halo_"
	if row.Audience == models.TokenAudienceAdmin {
		prefixTag = "haloadm_"
	} else if row.Audience == models.TokenAudienceTransfer {
		prefixTag = "haloxfr_"
	}
	rawToken := prefixTag + rawHex
	prefix := rawToken[:min(len(rawToken), 14)]
	now := date.Now(ctx).UTC()
	if _, err := db.Table("cms_api_tokens").WhereEq("id", id).Update(ctx, db.Values{
		"token_prefix": prefix,
		"token_hash":   hashToken(rawToken),
		"updated_at":   now,
	}); err != nil {
		return models.APIToken{}, "", err
	}
	row.TokenPrefix = prefix
	return decodeTokenRow(row), rawToken, nil
}

func RevokeToken(ctx context.Context, id string) error {
	exists, err := db.Table("cms_api_tokens").WhereEq("id", id).Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return models.ErrNotFound
	}
	_, err = db.Table("cms_api_tokens").WhereEq("id", id).Update(ctx, db.Values{
		"revoked":    true,
		"updated_at": date.Now(ctx).UTC(),
	})
	return err
}

func AuthenticateToken(ctx context.Context, rawToken, requiredScope string) (models.APIToken, error) {
	return AuthenticateTokenForAudience(ctx, rawToken, models.TokenAudienceContent, requiredScope)
}

func AuthenticateTokenForAudience(ctx context.Context, rawToken, requiredAudience, requiredScope string) (models.APIToken, error) {
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return models.APIToken{}, models.ErrNotFound
	}
	expectedHash := hashToken(trimmed)
	row, err := db.Table("cms_api_tokens").
		Select(tokenColumns()...).
		WhereEq("token_hash", expectedHash).
		First[tokenRow](ctx)
	if db.IsNotFound(err) {
		return models.APIToken{}, models.ErrNotFound
	}
	if err != nil {
		return models.APIToken{}, err
	}
	if row.Revoked || subtle.ConstantTimeCompare([]byte(row.TokenHash), []byte(expectedHash)) != 1 {
		return models.APIToken{}, models.ErrNotFound
	}
	now := date.Now(ctx).UTC()
	if row.ExpiresAt != nil && !now.Before(row.ExpiresAt.UTC()) {
		return models.APIToken{}, models.ErrNotFound
	}
	aud := row.Audience
	if aud == "" {
		aud = models.TokenAudienceContent
	}
	if requiredAudience != "" && aud != requiredAudience {
		return models.APIToken{}, models.ErrForbidden
	}
	tok := decodeTokenRow(row)
	if aud == models.TokenAudienceAdmin && tok.OwnerSubject != "" {
		tok, err = applyLiveOwnerCeiling(ctx, tok)
		if err != nil {
			return models.APIToken{}, err
		}
	}
	if requiredScope != "" && !slices.Contains(tok.Scopes, requiredScope) {
		return models.APIToken{}, models.ErrForbidden
	}
	_, _ = db.Table("cms_api_tokens").WhereEq("id", row.ID).Update(ctx, db.Values{
		"last_used_at": now.Format(time.RFC3339),
		"updated_at":   now,
	})
	tok.LastUsedAt = now.Format(time.RFC3339)
	return tok, nil
}

func TokenAllows(tok models.APIToken, typeKey, action string) bool {
	if len(tok.Grants) > 0 {
		actions, ok := tok.Grants[typeKey]
		if !ok {
			actions, ok = tok.Grants["*"]
		}
		if !ok {
			return false
		}
		return slices.Contains(actions, action)
	}
	switch action {
	case "read":
		return slices.Contains(tok.Scopes, "content:read")
	case "read_draft":
		return slices.Contains(tok.Scopes, "content:draft")
	case "create", "update", "delete":
		return slices.Contains(tok.Scopes, "content:write")
	case "publish":
		return slices.Contains(tok.Scopes, "content:publish")
	default:
		return false
	}
}

func validateWebhookURL(raw string, allowPrivate bool) error {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return &models.ValidationError{
			Message: "Webhook URL must be a valid http or https URL.",
			Fields:  map[string][]string{"url": {"Enter a valid http:// or https:// URL."}},
		}
	}
	if !allowPrivate {
		host := strings.ToLower(parsed.Hostname())
		if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
			return &models.ValidationError{
				Message: "Private or localhost webhook endpoints are not permitted.",
				Fields:  map[string][]string{"url": {"Use a publicly reachable host."}},
			}
		}
		if ip := net.ParseIP(host); ip != nil {
			if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
				return &models.ValidationError{
					Message: "Private or loopback webhook IP addresses are not permitted.",
					Fields:  map[string][]string{"url": {"Use a publicly reachable host."}},
				}
			}
		}
	}
	return nil
}

func decodeWebhookMeta(r webhookRow) ([]string, map[string]string) {
	var typeKeys []string
	if r.TypeKeysJSON != nil && strings.TrimSpace(*r.TypeKeysJSON) != "" {
		_ = json.Unmarshal([]byte(*r.TypeKeysJSON), &typeKeys)
	}
	var headers map[string]string
	if r.HeadersJSON != nil && strings.TrimSpace(*r.HeadersJSON) != "" {
		_ = json.Unmarshal([]byte(*r.HeadersJSON), &headers)
	}
	return typeKeys, headers
}

func sanitizeWebhookHeaders(raw map[string]string) (map[string]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	forbidden := []string{"host", "content-length", "content-type", "x-halo-event", "x-halo-signature", "x-halo-delivery"}
	clean := map[string]string{}
	for k, v := range raw {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "" {
			continue
		}
		if strings.ContainsAny(k+v, "\r\n") || slices.Contains(forbidden, strings.ToLower(k)) {
			return nil, &models.ValidationError{
				Message: "Invalid custom webhook header.",
				Fields:  map[string][]string{"headers": {"Header name or value is not permitted: " + k}},
			}
		}
		clean[k] = v
	}
	if len(clean) == 0 {
		return nil, nil
	}
	return clean, nil
}

func redactPayload(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		lower := strings.ToLower(k)
		if strings.Contains(lower, "password") || strings.Contains(lower, "secret") || strings.Contains(lower, "token") || strings.HasPrefix(lower, "private") {
			continue
		}
		if nested, ok := v.(map[string]any); ok {
			out[k] = redactPayload(nested)
			continue
		}
		out[k] = v
	}
	return out
}

func ListWebhooks(ctx context.Context) ([]models.Webhook, error) {
	rows, err := db.Table("cms_webhooks").
		Select("id", "name", "url", "events_json", "type_keys_json", "headers_json", "secret", "enabled", "last_status", "last_error").
		OrderByDesc("created_at").OrderByDesc("id").
		Get[webhookRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.Webhook, 0, len(rows))
	for _, r := range rows {
		var ev []string
		_ = json.Unmarshal([]byte(r.EventsJSON), &ev)
		if ev == nil {
			ev = []string{}
		}
		typeKeys, headers := decodeWebhookMeta(r)
		out = append(out, models.Webhook{
			ID:         r.ID,
			Name:       r.Name,
			URL:        r.URL,
			Events:     ev,
			TypeKeys:   typeKeys,
			Headers:    headers,
			Enabled:    r.Enabled,
			LastStatus: r.LastStatus,
			LastError:  r.LastError,
		})
	}
	return out, nil
}

func CreateWebhook(ctx context.Context, name, targetURL string, events []string, secret string, allowPrivate bool) (models.Webhook, string, error) {
	return CreateWebhookWithOptions(ctx, WebhookOptions{
		Name:         name,
		URL:          targetURL,
		Events:       events,
		Secret:       secret,
		AllowPrivate: allowPrivate,
	})
}

func CreateWebhookWithOptions(ctx context.Context, opts WebhookOptions) (models.Webhook, string, error) {
	name := strings.TrimSpace(opts.Name)
	if name == "" || len(name) > 120 {
		return models.Webhook{}, "", &models.ValidationError{
			Message: "Webhook name is required.",
			Fields:  map[string][]string{"name": {"Enter a webhook name."}},
		}
	}
	if err := validateWebhookURL(opts.URL, opts.AllowPrivate); err != nil {
		return models.Webhook{}, "", err
	}
	cleanHeaders, err := sanitizeWebhookHeaders(opts.Headers)
	if err != nil {
		return models.Webhook{}, "", err
	}
	cleanTypeKeys := make([]string, 0, len(opts.TypeKeys))
	for _, tk := range opts.TypeKeys {
		trimmed := strings.TrimSpace(tk)
		if trimmed != "" && !slices.Contains(cleanTypeKeys, trimmed) {
			cleanTypeKeys = append(cleanTypeKeys, trimmed)
		}
	}
	cleanEvents := make([]string, 0, len(opts.Events))
	for _, ev := range opts.Events {
		trimmed := strings.TrimSpace(ev)
		if slices.Contains(allowedEvents, trimmed) && !slices.Contains(cleanEvents, trimmed) {
			cleanEvents = append(cleanEvents, trimmed)
		}
	}
	if len(cleanEvents) == 0 {
		cleanEvents = []string{"content.published", "content.unpublished"}
	}
	secret := strings.TrimSpace(opts.Secret)
	if secret == "" {
		secret, err = randomHex(24)
		if err != nil {
			return models.Webhook{}, "", err
		}
	}
	rawEvents, err := json.Marshal(cleanEvents)
	if err != nil {
		return models.Webhook{}, "", err
	}
	var typeKeysStr *string
	if len(cleanTypeKeys) > 0 {
		raw, _ := json.Marshal(cleanTypeKeys)
		s := string(raw)
		typeKeysStr = &s
	}
	var headersStr *string
	if len(cleanHeaders) > 0 {
		raw, _ := json.Marshal(cleanHeaders)
		s := string(raw)
		headersStr = &s
	}
	id, err := nanoid.New()
	if err != nil {
		return models.Webhook{}, "", err
	}
	now := date.Now(ctx).UTC()
	if err := db.Table("cms_webhooks").Insert(ctx, db.Values{
		"id":             id,
		"name":           name,
		"url":            strings.TrimSpace(opts.URL),
		"events_json":    string(rawEvents),
		"type_keys_json": typeKeysStr,
		"headers_json":   headersStr,
		"secret":         secret,
		"enabled":        true,
		"last_status":    0,
		"last_error":     "",
		"created_at":     now,
		"updated_at":     now,
	}); err != nil {
		return models.Webhook{}, "", err
	}

	return models.Webhook{
		ID:       id,
		Name:     name,
		URL:      strings.TrimSpace(opts.URL),
		Events:   cleanEvents,
		TypeKeys: cleanTypeKeys,
		Headers:  cleanHeaders,
		Enabled:  true,
	}, secret, nil
}

func TestWebhook(ctx context.Context, id string, httpClient *http.Client) (int, string, error) {
	wh, err := db.Table("cms_webhooks").
		Select("id", "name", "url", "events_json", "type_keys_json", "headers_json", "secret", "enabled", "last_status", "last_error").
		WhereEq("id", id).
		First[webhookRow](ctx)
	if db.IsNotFound(err) {
		return 0, "", models.ErrNotFound
	}
	if err != nil {
		return 0, "", err
	}
	client := httpClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	now := date.Now(ctx).UTC()
	body, _ := json.Marshal(map[string]any{
		"event":     "webhook.test",
		"timestamp": now.Format(time.RFC3339),
		"data":      map[string]any{"webhookId": wh.ID, "name": wh.Name},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, wh.URL, bytes.NewReader(body))
	if err != nil {
		return 0, err.Error(), nil
	}
	_, headers := decodeWebhookMeta(wh)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Halo-Event", "webhook.test")
	req.Header.Set("X-Halo-Signature", SignPayload(wh.Secret, body))

	statusCode := 0
	errText := ""
	resp, err := client.Do(req)
	if err != nil {
		errText = fmt.Sprintf("delivery failed: %v", err)
	} else {
		statusCode = resp.StatusCode
		_ = resp.Body.Close()
		if statusCode >= 400 {
			errText = fmt.Sprintf("HTTP %d", statusCode)
		}
	}
	_, _ = db.Table("cms_webhooks").WhereEq("id", wh.ID).Update(ctx, db.Values{
		"last_status": statusCode,
		"last_error":  errText,
		"updated_at":  now,
	})
	return statusCode, errText, nil
}

func ToggleWebhook(ctx context.Context, id string, enabled bool) error {
	exists, err := db.Table("cms_webhooks").WhereEq("id", id).Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return models.ErrNotFound
	}
	_, err = db.Table("cms_webhooks").WhereEq("id", id).Update(ctx, db.Values{
		"enabled":    enabled,
		"updated_at": date.Now(ctx).UTC(),
	})
	return err
}

func DeleteWebhook(ctx context.Context, id string) error {
	exists, err := db.Table("cms_webhooks").WhereEq("id", id).Exists(ctx)
	if err != nil {
		return err
	}
	if !exists {
		return models.ErrNotFound
	}
	_, _ = db.Table("cms_webhook_deliveries").WhereEq("webhook_id", id).Delete(ctx)
	_, err = db.Table("cms_webhooks").WhereEq("id", id).Delete(ctx)
	return err
}

func SignPayload(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func DispatchEvent(ctx context.Context, eventName string, payload map[string]any, httpClient *http.Client) {
	DispatchEventWithOptions(ctx, eventName, payload, DispatchOptions{HTTPClient: httpClient})
}

func DispatchEventWithOptions(ctx context.Context, eventName string, payload map[string]any, opts DispatchOptions) {
	rows, err := db.Table("cms_webhooks").
		Select("id", "name", "url", "events_json", "type_keys_json", "headers_json", "secret", "enabled", "last_status", "last_error").
		WhereEq("enabled", true).
		Get[webhookRow](ctx)
	if err != nil || len(rows) == 0 {
		return
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	now := date.Now(ctx).UTC()
	envelope := map[string]any{
		"event":     eventName,
		"timestamp": now.Format(time.RFC3339),
		"data":      redactPayload(payload),
	}
	if opts.DeliveryKey != "" {
		envelope["deliveryId"] = opts.DeliveryKey
	}
	body, err := json.Marshal(envelope)
	if err != nil {
		return
	}

	eventTypeKey := strings.TrimSpace(opts.TypeKey)
	if eventTypeKey == "" && payload != nil {
		if tk, ok := payload["typeKey"].(string); ok {
			eventTypeKey = strings.TrimSpace(tk)
		}
	}

	typeID, hasTypeID := payload["typeId"].(string)
	if eventTypeKey == "" && hasTypeID {
		row, lookupErr := db.Table("post_types").Select("type_key").WhereEq("id", typeID).First[struct {
			Key string `db:"type_key"`
		}](ctx)
		if lookupErr == nil {
			eventTypeKey = strings.TrimSpace(row.Key)
		}
	}

	for _, wh := range rows {
		var events []string
		_ = json.Unmarshal([]byte(wh.EventsJSON), &events)
		if !slices.Contains(events, eventName) {
			continue
		}
		if opts.ExcludeIfSubscribedTo != "" && slices.Contains(events, opts.ExcludeIfSubscribedTo) {
			continue
		}
		typeKeys, customHeaders := decodeWebhookMeta(wh)
		if len(typeKeys) > 0 && (eventTypeKey != "" || hasTypeID) && !slices.Contains(typeKeys, eventTypeKey) {
			continue
		}
		deliveryKey := strings.TrimSpace(opts.DeliveryKey)
		if deliveryKey != "" {
			if len(deliveryKey) > 128 {
				deliveryKey = hashToken(deliveryKey)[:32]
			}
			deliveryID, idErr := nanoid.New()
			if idErr != nil {
				continue
			}
			// Claim delivery before sending so retried dispatches do not double-deliver.
			err := db.Table("cms_webhook_deliveries").Insert(ctx, db.Values{
				"id":           deliveryID,
				"webhook_id":   wh.ID,
				"delivery_key": deliveryKey,
				"event_name":   eventName,
				"status_code":  0,
				"error_text":   "",
				"delivered_at": now,
			})
			if db.IsUniqueViolation(err) {
				continue
			}
			if err != nil {
				continue
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, wh.URL, bytes.NewReader(body))
		if err != nil {
			continue
		}
		for hk, hv := range customHeaders {
			req.Header.Set(hk, hv)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Halo-Event", eventName)
		req.Header.Set("X-Halo-Signature", SignPayload(wh.Secret, body))
		if deliveryKey != "" {
			req.Header.Set("X-Halo-Delivery", deliveryKey)
		}
		if reqID := observability.RequestID(ctx); reqID != "" {
			req.Header.Set("X-Request-ID", reqID)
		}
		if tp := observability.TraceParent(ctx); tp != "" {
			req.Header.Set("traceparent", tp)
		}

		statusCode := 0
		errText := ""
		resp, err := client.Do(req)
		if err != nil {
			errText = fmt.Sprintf("delivery failed: %v", err)
			observability.ReportError(ctx, "webhooks", eventName, err, map[string]any{
				"webhookId":   wh.ID,
				"webhookName": wh.Name,
				"targetUrl":   wh.URL,
				"headers":     customHeaders,
				"secret":      wh.Secret,
				"deliveryKey": deliveryKey,
			})
		} else {
			statusCode = resp.StatusCode
			_ = resp.Body.Close()
			if statusCode >= 400 {
				errText = fmt.Sprintf("HTTP %d", statusCode)
				observability.ReportError(ctx, "webhooks", eventName, fmt.Errorf("webhook %s failed with HTTP %d", wh.Name, statusCode), map[string]any{
					"webhookId":   wh.ID,
					"webhookName": wh.Name,
					"statusCode":  statusCode,
					"headers":     customHeaders,
					"secret":      wh.Secret,
					"deliveryKey": deliveryKey,
				})
			}
		}
		if deliveryKey != "" {
			_, _ = db.Table("cms_webhook_deliveries").
				WhereEq("webhook_id", wh.ID).
				WhereEq("delivery_key", deliveryKey).
				Update(ctx, db.Values{
					"status_code": statusCode,
					"error_text":  errText,
				})
		}
		_, _ = db.Table("cms_webhooks").WhereEq("id", wh.ID).Update(ctx, db.Values{
			"last_status": statusCode,
			"last_error":  errText,
			"updated_at":  now,
		})
	}
}
