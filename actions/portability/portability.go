package portability

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/halowebid/halo-cms/actions/editorial"
	mediaactions "github.com/halowebid/halo-cms/actions/media"
	"github.com/halowebid/halo-cms/actions/posttypes"
	siteactions "github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/models"
	nanoid "github.com/matoous/go-nanoid/v2"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

var ErrDecryptionFailed = errors.New("invalid archive decryption key or corrupted payload")

type ExportScope struct {
	Stages   []string `json:"stages,omitempty"` // schemas, content, menus, redirects, media
	TypeKeys []string `json:"typeKeys,omitempty"`
	Locales  []string `json:"locales,omitempty"`
}

type ScopedBundle struct {
	Version    string                  `json:"version"`
	ExportedAt string                  `json:"exportedAt"`
	Stages     []string                `json:"stages"`
	PostTypes  []models.PostType       `json:"postTypes,omitempty"`
	Documents  []models.BackupDocument `json:"documents,omitempty"`
	Menus      []models.SiteMenu       `json:"menus,omitempty"`
	Redirects  []models.SiteRedirect   `json:"redirects,omitempty"`
	Media      []models.BackupMedia    `json:"media,omitempty"`
	Warnings   []string                `json:"warnings,omitempty"`
}

type RestorePreview struct {
	Stages            []string                  `json:"stages"`
	Variants          int                       `json:"variants"`
	MissingTypes      []string                  `json:"missingTypes"`
	SchemaConflicts   []string                  `json:"schemaConflicts"`
	MissingVariants   []editorial.BackupVariant `json:"missingVariants"`
	DocumentConflicts []editorial.BackupVariant `json:"documentConflicts"`
	MissingMedia      []string                  `json:"missingMedia"`
	MediaConflicts    []string                  `json:"mediaConflicts"`
	BrokenMediaRefs   []string                  `json:"brokenMediaRefs"`
}

type RestoreOptions struct {
	ConfirmReplace bool     `json:"confirmReplace"`
	Stages         []string `json:"stages,omitempty"`
}

type RestoreResult struct {
	AppliedStages     []string `json:"appliedStages"`
	RestoredTypes     int      `json:"restoredTypes"`
	RestoredDocuments int      `json:"restoredDocuments"`
	RestoredMenus     int      `json:"restoredMenus"`
	RestoredRedirects int      `json:"restoredRedirects"`
}

var allStages = []string{"schemas", "content", "menus", "redirects", "media"}

func normalizeStages(requested []string) ([]string, error) {
	if len(requested) == 0 {
		return slices.Clone(allStages), nil
	}
	out := make([]string, 0, len(requested))
	for _, s := range requested {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !slices.Contains(allStages, s) {
			return nil, &models.ValidationError{
				Message: "Unsupported portability stage: " + s,
				Fields:  map[string][]string{"stages": {"Allowed stages: schemas, content, menus, redirects, media."}},
			}
		}
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return slices.Clone(allStages), nil
	}
	return out, nil
}

// Export builds a scoped portable snapshot excluding all staff accounts, credentials, tokens, and secrets.
func Export(ctx context.Context, scope ExportScope) (ScopedBundle, error) {
	stages, err := normalizeStages(scope.Stages)
	if err != nil {
		return ScopedBundle{}, err
	}
	full, err := editorial.BuildBackupBundle(ctx)
	if err != nil {
		return ScopedBundle{}, err
	}
	bundle := ScopedBundle{
		Version:    "1.0",
		ExportedAt: full.ExportedAt,
		Stages:     stages,
	}

	selectedTypeIDs := map[string]bool{}
	if len(scope.TypeKeys) > 0 {
		for _, pt := range full.PostTypes {
			if slices.Contains(scope.TypeKeys, pt.Key) {
				selectedTypeIDs[pt.ID] = true
			}
		}
	}

	if slices.Contains(stages, "schemas") {
		pts := make([]models.PostType, 0, len(full.PostTypes))
		for _, pt := range full.PostTypes {
			if len(scope.TypeKeys) > 0 && !selectedTypeIDs[pt.ID] {
				continue
			}
			pts = append(pts, pt)
		}
		bundle.PostTypes = pts
	}
	if slices.Contains(stages, "content") {
		docs := make([]models.BackupDocument, 0, len(full.Documents))
		for _, d := range full.Documents {
			if len(scope.TypeKeys) > 0 && !selectedTypeIDs[d.TypeID] {
				continue
			}
			if len(scope.Locales) > 0 && !slices.Contains(scope.Locales, d.Locale) {
				continue
			}
			docs = append(docs, d)
		}
		bundle.Documents = docs
		if !slices.Contains(stages, "media") && len(full.Media) > 0 {
			bundle.Warnings = append(bundle.Warnings, "Content stage exported without media manifest; media references may require matching assets on the target.")
		}
	}
	if slices.Contains(stages, "menus") {
		bundle.Menus = full.Menus
	}
	if slices.Contains(stages, "redirects") {
		bundle.Redirects = full.Redirects
	}
	if slices.Contains(stages, "media") {
		bundle.Media = full.Media
	}
	return bundle, nil
}

type encryptedEnvelope struct {
	Format     string `json:"format"`
	Ciphertext string `json:"ciphertext"`
}

func deriveKey(passphrase string) []byte {
	sum := sha256.Sum256([]byte("halo-cms-portability-v1:" + passphrase))
	return sum[:]
}

func EncryptBundle(bundle ScopedBundle, passphrase string) ([]byte, error) {
	if len(passphrase) < 8 {
		return nil, &models.ValidationError{
			Message: "Encryption passphrase must be at least 8 characters.",
			Fields:  map[string][]string{"passphrase": {"Use a passphrase of at least 8 characters."}},
		}
	}
	plain, err := json.Marshal(bundle)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(deriveKey(passphrase))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	sealed := gcm.Seal(nonce, nonce, plain, []byte("halo-cms-bundle-v1"))
	return json.Marshal(encryptedEnvelope{
		Format:     "halo-enc-v1",
		Ciphertext: base64.StdEncoding.EncodeToString(sealed),
	})
}

func DecryptBundle(raw []byte, passphrase string) (ScopedBundle, error) {
	var env encryptedEnvelope
	if err := json.Unmarshal(raw, &env); err != nil || env.Format != "halo-enc-v1" || env.Ciphertext == "" {
		return ScopedBundle{}, ErrDecryptionFailed
	}
	data, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil {
		return ScopedBundle{}, ErrDecryptionFailed
	}
	block, err := aes.NewCipher(deriveKey(passphrase))
	if err != nil {
		return ScopedBundle{}, ErrDecryptionFailed
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return ScopedBundle{}, ErrDecryptionFailed
	}
	if len(data) < gcm.NonceSize() {
		return ScopedBundle{}, ErrDecryptionFailed
	}
	nonce, ct := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ct, []byte("halo-cms-bundle-v1"))
	if err != nil {
		return ScopedBundle{}, ErrDecryptionFailed
	}
	var bundle ScopedBundle
	if err := json.Unmarshal(plain, &bundle); err != nil {
		return ScopedBundle{}, ErrDecryptionFailed
	}
	return bundle, nil
}

func PreviewRestore(ctx context.Context, bundle ScopedBundle, requestedStages []string) (RestorePreview, error) {
	if bundle.Version != "1.0" {
		return RestorePreview{}, fmt.Errorf("%w: unsupported bundle version %q", models.ErrInvalid, bundle.Version)
	}
	stages := bundle.Stages
	if len(requestedStages) > 0 {
		var err error
		stages, err = normalizeStages(requestedStages)
		if err != nil {
			return RestorePreview{}, err
		}
	} else if len(stages) == 0 {
		stages = slices.Clone(allStages)
	}

	preview := RestorePreview{
		Stages:            stages,
		MissingTypes:      []string{},
		SchemaConflicts:   []string{},
		MissingVariants:   []editorial.BackupVariant{},
		DocumentConflicts: []editorial.BackupVariant{},
		MissingMedia:      []string{},
		MediaConflicts:    []string{},
		BrokenMediaRefs:   []string{},
	}

	localTypes, err := posttypes.List(ctx)
	if err != nil {
		return RestorePreview{}, err
	}
	localTypeMap := make(map[string]models.PostType, len(localTypes))
	for _, pt := range localTypes {
		localTypeMap[pt.ID] = pt
	}

	knownTypeIDs := map[string]bool{}
	for id := range localTypeMap {
		knownTypeIDs[id] = true
	}

	if slices.Contains(stages, "schemas") {
		seenIDs := map[string]bool{}
		seenKeys := map[string]bool{}
		for _, pt := range bundle.PostTypes {
			if pt.ID == "" || pt.Key == "" || pt.Fields == nil || seenIDs[pt.ID] || seenKeys[pt.Key] {
				return RestorePreview{}, fmt.Errorf("%w: invalid or duplicate post type in bundle", models.ErrInvalid)
			}
			seenIDs[pt.ID] = true
			seenKeys[pt.Key] = true
			knownTypeIDs[pt.ID] = true
			if local, ok := localTypeMap[pt.ID]; !ok {
				preview.MissingTypes = append(preview.MissingTypes, pt.ID)
			} else if !reflect.DeepEqual(local, pt) {
				preview.SchemaConflicts = append(preview.SchemaConflicts, pt.ID)
			}
		}
	}

	if slices.Contains(stages, "content") {
		currentBundle, err := editorial.BuildBackupBundle(ctx)
		if err != nil {
			return RestorePreview{}, err
		}
		localDocs := map[editorial.BackupVariant]models.BackupDocument{}
		for _, d := range currentBundle.Documents {
			localDocs[editorial.BackupVariant{ID: d.ID, Locale: d.Locale}] = d
		}
		seenVar := map[editorial.BackupVariant]bool{}
		docOwner := map[string]string{}
		preview.Variants = len(bundle.Documents)
		for _, d := range bundle.Documents {
			key := editorial.BackupVariant{ID: d.ID, Locale: d.Locale}
			if d.ID == "" || !knownTypeIDs[d.TypeID] || d.Values == nil || seenVar[key] {
				return RestorePreview{}, fmt.Errorf("%w: invalid document or missing target schema %q", models.ErrInvalid, d.TypeID)
			}
			if prevType, exists := docOwner[d.ID]; exists && prevType != d.TypeID {
				return RestorePreview{}, fmt.Errorf("%w: conflicting type ownership for document %q", models.ErrInvalid, d.ID)
			}
			docOwner[d.ID] = d.TypeID
			seenVar[key] = true
			if local, ok := localDocs[key]; !ok {
				preview.MissingVariants = append(preview.MissingVariants, key)
			} else if !reflect.DeepEqual(local, d) {
				preview.DocumentConflicts = append(preview.DocumentConflicts, key)
			}
		}
	}

	if slices.Contains(stages, "media") {
		localAssets, err := db.Table("media_assets").
			Select("id", "filename", "mime_type", "size_bytes", "sha256").
			Get[models.BackupMedia](ctx)
		if err != nil {
			return RestorePreview{}, err
		}
		localMedia := make(map[string]models.BackupMedia, len(localAssets))
		for _, a := range localAssets {
			localMedia[a.ID] = a
		}
		seenMedia := map[string]bool{}
		for _, asset := range bundle.Media {
			if asset.ID == "" || seenMedia[asset.ID] || asset.SizeBytes < 0 || len(asset.SHA256) != 64 {
				return RestorePreview{}, fmt.Errorf("%w: invalid media manifest entry %q", models.ErrInvalid, asset.ID)
			}
			if _, err := hex.DecodeString(asset.SHA256); err != nil {
				return RestorePreview{}, fmt.Errorf("%w: invalid sha256 for media %q", models.ErrInvalid, asset.ID)
			}
			seenMedia[asset.ID] = true
			if local, ok := localMedia[asset.ID]; !ok {
				preview.MissingMedia = append(preview.MissingMedia, asset.ID)
			} else if local != asset {
				preview.MediaConflicts = append(preview.MediaConflicts, asset.ID)
			} else {
				exists, matches, vErr := mediaactions.VerifyBackupFile(ctx, asset)
				if vErr != nil {
					return RestorePreview{}, vErr
				}
				if !exists {
					preview.MissingMedia = append(preview.MissingMedia, asset.ID)
				} else if !matches {
					preview.MediaConflicts = append(preview.MediaConflicts, asset.ID)
				}
			}
		}
	}

	return preview, nil
}

// ApplyRestore atomically applies the selected stages into the destination database while preserving staff accounts, tokens, and secrets.
func ApplyRestore(ctx context.Context, bundle ScopedBundle, opts RestoreOptions, actor string) (RestoreResult, error) {
	if !opts.ConfirmReplace {
		return RestoreResult{}, &models.ValidationError{
			Message: "Explicit confirmation is required before restoring a backup bundle.",
			Fields:  map[string][]string{"confirmReplace": {"Confirm replacement before applying restore."}},
		}
	}
	preview, err := PreviewRestore(ctx, bundle, opts.Stages)
	if err != nil {
		return RestoreResult{}, err
	}

	now := date.Now(ctx).UTC()
	res := RestoreResult{AppliedStages: preview.Stages}

	err = db.Transaction(ctx, func(ctx context.Context) error {
		if slices.Contains(preview.Stages, "schemas") {
			for _, pt := range bundle.PostTypes {
				if err := restorePostType(ctx, pt, actor, now); err != nil {
					return err
				}
				res.RestoredTypes++
			}
		}
		if slices.Contains(preview.Stages, "content") {
			schemas := map[string]models.PostType{}
			for _, doc := range bundle.Documents {
				pt, ok := schemas[doc.TypeID]
				if !ok {
					pt, err = posttypes.Get(ctx, doc.TypeID, true)
					if errors.Is(err, models.ErrNotFound) {
						pt, err = posttypes.Get(ctx, doc.TypeID, false)
						pt.ActiveID = pt.CandidateID
					}
					if err != nil {
						return err
					}
					schemas[doc.TypeID] = pt
				}
				if err := restoreDocumentVariant(ctx, doc, pt, actor, now); err != nil {
					return err
				}
				res.RestoredDocuments++
			}
		}
		if slices.Contains(preview.Stages, "menus") {
			for _, m := range bundle.Menus {
				if _, err := siteactions.SaveMenu(ctx, siteactions.SaveMenuInput{
					Key: m.Key, Name: m.Name, Location: m.Location, Items: m.Items,
				}); err != nil {
					return err
				}
				res.RestoredMenus++
			}
		}
		if slices.Contains(preview.Stages, "redirects") {
			for _, r := range bundle.Redirects {
				exists, _ := db.Table("site_redirects").WhereEq("source_path", r.SourcePath).Exists(ctx)
				if exists {
					_, err := db.Table("site_redirects").WhereEq("source_path", r.SourcePath).Update(ctx, db.Values{
						"target_url":  r.TargetURL,
						"status_code": r.StatusCode,
						"enabled":     r.Enabled,
						"notes":       r.Notes,
						"updated_at":  now,
					})
					if err != nil {
						return err
					}
				} else {
					if _, err := siteactions.CreateRedirect(ctx, siteactions.CreateRedirectInput{
						SourcePath: r.SourcePath, TargetURL: r.TargetURL, StatusCode: r.StatusCode, Notes: r.Notes,
					}); err != nil {
						return err
					}
				}
				res.RestoredRedirects++
			}
		}
		return nil
	})
	return res, err
}

func restorePostType(ctx context.Context, pt models.PostType, actor string, now time.Time) error {
	if err := posttypes.ValidateCustomFields(ctx, pt.Fields); err != nil {
		return err
	}
	defPayload, err := json.Marshal(struct {
		Label         string         `json:"label"`
		Plural        string         `json:"plural"`
		Key           string         `json:"key"`
		Kind          string         `json:"kind"`
		Locales       []string       `json:"locales,omitempty"`
		DefaultLocale string         `json:"defaultLocale,omitempty"`
		Fields        []models.Field `json:"fields"`
	}{
		Label: pt.Label, Plural: pt.Plural, Key: pt.Key, Kind: pt.Kind,
		Locales: pt.Locales, DefaultLocale: pt.DefaultLocale, Fields: pt.Fields,
	})
	if err != nil {
		return err
	}
	revID := pt.ActiveID
	if revID == "" {
		revID = pt.CandidateID
	}
	if revID == "" {
		revID, err = nanoid.New()
		if err != nil {
			return err
		}
	}
	fp := sha256.Sum256(defPayload)
	fingerprint := hex.EncodeToString(fp[:])

	exists, err := db.Table("post_types").WhereEq("id", pt.ID).Exists(ctx)
	if err != nil {
		return err
	}
	status := "draft"
	if pt.ActiveID != "" {
		status = "active"
	}
	if !exists {
		if err := db.Table("post_types").Insert(ctx, db.Values{
			"id":           pt.ID,
			"type_key":     pt.Key,
			"kind":         pt.Kind,
			"status":       status,
			"candidate_id": "",
			"active_id":    "",
			"generation":   1,
			"created_at":   now,
			"updated_at":   now,
		}); err != nil {
			return err
		}
	}
	revExists, err := db.Table("type_revisions").WhereEq("id", revID).Exists(ctx)
	if err != nil {
		return err
	}
	if !revExists {
		if err := db.Table("type_revisions").Insert(ctx, db.Values{
			"id":          revID,
			"type_id":     pt.ID,
			"base_id":     "",
			"definition":  string(defPayload),
			"fingerprint": fingerprint,
			"actor":       actor,
			"created_at":  now,
		}); err != nil {
			return err
		}
	} else {
		if _, err := db.Table("type_revisions").WhereEq("id", revID).Update(ctx, db.Values{
			"definition":  string(defPayload),
			"fingerprint": fingerprint,
		}); err != nil {
			return err
		}
	}
	activeID := ""
	if pt.ActiveID != "" {
		activeID = revID
	}
	_, err = db.Table("post_types").WhereEq("id", pt.ID).Update(ctx, db.Values{
		"type_key":     pt.Key,
		"kind":         pt.Kind,
		"candidate_id": revID,
		"active_id":    activeID,
		"updated_at":   now,
	})
	return err
}

func restoreDocumentVariant(ctx context.Context, doc models.BackupDocument, pt models.PostType, actor string, now time.Time) error {
	docExists, err := db.Table("documents").WhereEq("id", doc.ID).Exists(ctx)
	if err != nil {
		return err
	}
	status := doc.Status
	if status == "" {
		status = "draft"
	}
	if !docExists {
		if err := db.Table("documents").Insert(ctx, db.Values{
			"id":         doc.ID,
			"type_id":    doc.TypeID,
			"slot":       doc.ID,
			"title":      doc.Title,
			"status":     status,
			"creator":    actor,
			"created_at": now,
			"updated_at": now,
		}); err != nil {
			return err
		}
	} else {
		if _, err := db.Table("documents").WhereEq("id", doc.ID).Update(ctx, db.Values{
			"title":      doc.Title,
			"status":     status,
			"updated_at": now,
		}); err != nil {
			return err
		}
	}

	var variantID string
	var existingVar struct {
		ID      string `db:"id"`
		Version int    `db:"version"`
	}
	existingVar, err = db.Table("document_variants").
		Select("id", "version").
		WhereEq("document_id", doc.ID).
		WhereEq("locale", doc.Locale).
		First[struct {
		ID      string `db:"id"`
		Version int    `db:"version"`
	}](ctx)
	if db.IsNotFound(err) {
		variantID, err = nanoid.New()
		if err != nil {
			return err
		}
		if err := db.Table("document_variants").Insert(ctx, db.Values{
			"id":                  variantID,
			"document_id":         doc.ID,
			"locale":              doc.Locale,
			"draft_id":            "",
			"published_id":        "",
			"shared_published_id": "",
			"version":             1,
		}); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		variantID = existingVar.ID
	}

	for _, field := range pt.Fields {
		if field.Kind == "password" {
			if _, ok := doc.Values[field.ID]; ok || field.Required {
				return fmt.Errorf("cannot restore password fields from content bundles")
			}
		}
	}
	payload, err := json.Marshal(doc.Values)
	if err != nil {
		return err
	}
	revID, err := nanoid.New()
	if err != nil {
		return err
	}
	if err := db.Table("content_revisions").Insert(ctx, db.Values{
		"id":         revID,
		"variant_id": variantID,
		"schema_id":  pt.ActiveID,
		"parent_id":  "",
		"payload":    string(payload),
		"origin":     "restore_backup",
		"actor":      actor,
		"created_at": now,
	}); err != nil {
		return err
	}
	var projected map[string]json.RawMessage
	if err := json.Unmarshal(payload, &projected); err != nil {
		return err
	}
	if err := posttypes.ProjectRevision(ctx, pt, revID, projected); err != nil {
		return err
	}
	_, err = db.Table("document_variants").WhereEq("id", variantID).Update(ctx, db.Values{
		"draft_id": revID,
		"version":  existingVar.Version + 1,
	})
	return err
}
