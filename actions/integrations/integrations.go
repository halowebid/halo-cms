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

	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var allowedScopes = []string{"content:read", "menus:read"}
var allowedEvents = []string{
	"content.published",
	"content.unpublished",
	"entry.publish",
	"entry.unpublish",
	"review.stage.changed",
	"release.completed",
}

type DispatchOptions struct {
	DeliveryKey           string
	ExcludeIfSubscribedTo string
	HTTPClient            *http.Client
}

type tokenRow struct {
	ID          string `db:"id"`
	Name        string `db:"name"`
	TokenPrefix string `db:"token_prefix"`
	TokenHash   string `db:"token_hash"`
	Scopes      string `db:"scopes"`
	LastUsedAt  string `db:"last_used_at"`
	Revoked     bool   `db:"revoked"`
	Creator     string `db:"creator"`
}

type webhookRow struct {
	ID         string `db:"id"`
	Name       string `db:"name"`
	URL        string `db:"url"`
	EventsJSON string `db:"events_json"`
	Secret     string `db:"secret"`
	Enabled    bool   `db:"enabled"`
	LastStatus int    `db:"last_status"`
	LastError  string `db:"last_error"`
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

func ListTokens(ctx context.Context) ([]models.APIToken, error) {
	rows, err := db.Table("cms_api_tokens").
		Select("id", "name", "token_prefix", "token_hash", "scopes", "last_used_at", "revoked", "creator").
		OrderByDesc("created_at").OrderByDesc("id").
		Get[tokenRow](ctx)
	if err != nil {
		return nil, err
	}
	out := make([]models.APIToken, 0, len(rows))
	for _, r := range rows {
		out = append(out, models.APIToken{
			ID:          r.ID,
			Name:        r.Name,
			TokenPrefix: r.TokenPrefix,
			Scopes:      parseCSV(r.Scopes),
			LastUsedAt:  r.LastUsedAt,
			Revoked:     r.Revoked,
			Creator:     r.Creator,
		})
	}
	return out, nil
}

func CreateToken(ctx context.Context, name string, scopes []string, creator string) (models.APIToken, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return models.APIToken{}, "", &models.ValidationError{
			Message: "Token name is required.",
			Fields:  map[string][]string{"name": {"Enter a token name (max 120 characters)."}},
		}
	}
	cleanScopes := make([]string, 0, len(scopes))
	for _, sc := range scopes {
		trimmed := strings.TrimSpace(sc)
		if slices.Contains(allowedScopes, trimmed) && !slices.Contains(cleanScopes, trimmed) {
			cleanScopes = append(cleanScopes, trimmed)
		}
	}
	if len(cleanScopes) == 0 {
		cleanScopes = []string{"content:read"}
	}

	rawHex, err := randomHex(24)
	if err != nil {
		return models.APIToken{}, "", err
	}
	rawToken := "halo_" + rawHex
	prefix := rawToken[:13]
	id, err := nanoid.New()
	if err != nil {
		return models.APIToken{}, "", err
	}
	now := date.Now(ctx).UTC()
	if err := db.Table("cms_api_tokens").Insert(ctx, db.Values{
		"id":           id,
		"name":         name,
		"token_prefix": prefix,
		"token_hash":   hashToken(rawToken),
		"scopes":       strings.Join(cleanScopes, ","),
		"last_used_at": "",
		"revoked":      false,
		"creator":      creator,
		"created_at":   now,
		"updated_at":   now,
	}); err != nil {
		return models.APIToken{}, "", err
	}

	return models.APIToken{
		ID:          id,
		Name:        name,
		TokenPrefix: prefix,
		Scopes:      cleanScopes,
		Creator:     creator,
	}, rawToken, nil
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
	trimmed := strings.TrimSpace(rawToken)
	if trimmed == "" {
		return models.APIToken{}, models.ErrNotFound
	}
	expectedHash := hashToken(trimmed)
	row, err := db.Table("cms_api_tokens").
		Select("id", "name", "token_prefix", "token_hash", "scopes", "last_used_at", "revoked", "creator").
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
	scopes := parseCSV(row.Scopes)
	if requiredScope != "" && !slices.Contains(scopes, requiredScope) {
		return models.APIToken{}, models.ErrForbidden
	}
	now := date.Now(ctx).UTC()
	_, _ = db.Table("cms_api_tokens").WhereEq("id", row.ID).Update(ctx, db.Values{
		"last_used_at": now.Format(time.RFC3339),
		"updated_at":   now,
	})
	return models.APIToken{
		ID:          row.ID,
		Name:        row.Name,
		TokenPrefix: row.TokenPrefix,
		Scopes:      scopes,
		LastUsedAt:  now.Format(time.RFC3339),
		Creator:     row.Creator,
	}, nil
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

func ListWebhooks(ctx context.Context) ([]models.Webhook, error) {
	rows, err := db.Table("cms_webhooks").
		Select("id", "name", "url", "events_json", "secret", "enabled", "last_status", "last_error").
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
		out = append(out, models.Webhook{
			ID:         r.ID,
			Name:       r.Name,
			URL:        r.URL,
			Events:     ev,
			Enabled:    r.Enabled,
			LastStatus: r.LastStatus,
			LastError:  r.LastError,
		})
	}
	return out, nil
}

func CreateWebhook(ctx context.Context, name, targetURL string, events []string, secret string, allowPrivate bool) (models.Webhook, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 120 {
		return models.Webhook{}, "", &models.ValidationError{
			Message: "Webhook name is required.",
			Fields:  map[string][]string{"name": {"Enter a webhook name."}},
		}
	}
	if err := validateWebhookURL(targetURL, allowPrivate); err != nil {
		return models.Webhook{}, "", err
	}
	cleanEvents := make([]string, 0, len(events))
	for _, ev := range events {
		trimmed := strings.TrimSpace(ev)
		if slices.Contains(allowedEvents, trimmed) && !slices.Contains(cleanEvents, trimmed) {
			cleanEvents = append(cleanEvents, trimmed)
		}
	}
	if len(cleanEvents) == 0 {
		cleanEvents = []string{"content.published", "content.unpublished"}
	}
	secret = strings.TrimSpace(secret)
	if secret == "" {
		var err error
		secret, err = randomHex(24)
		if err != nil {
			return models.Webhook{}, "", err
		}
	}
	rawEvents, err := json.Marshal(cleanEvents)
	if err != nil {
		return models.Webhook{}, "", err
	}
	id, err := nanoid.New()
	if err != nil {
		return models.Webhook{}, "", err
	}
	now := date.Now(ctx).UTC()
	if err := db.Table("cms_webhooks").Insert(ctx, db.Values{
		"id":          id,
		"name":        name,
		"url":         strings.TrimSpace(targetURL),
		"events_json": string(rawEvents),
		"secret":      secret,
		"enabled":     true,
		"last_status": 0,
		"last_error":  "",
		"created_at":  now,
		"updated_at":  now,
	}); err != nil {
		return models.Webhook{}, "", err
	}

	return models.Webhook{
		ID:      id,
		Name:    name,
		URL:     strings.TrimSpace(targetURL),
		Events:  cleanEvents,
		Enabled: true,
	}, secret, nil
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
		Select("id", "name", "url", "events_json", "secret", "enabled", "last_status", "last_error").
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
		"data":      payload,
	}
	if opts.DeliveryKey != "" {
		envelope["deliveryId"] = opts.DeliveryKey
	}
	body, err := json.Marshal(envelope)
	if err != nil {
		return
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
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Halo-Event", eventName)
		req.Header.Set("X-Halo-Signature", SignPayload(wh.Secret, body))
		if deliveryKey != "" {
			req.Header.Set("X-Halo-Delivery", deliveryKey)
		}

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
