package feature_test

import (
	"encoding/json"
	"testing"

	"github.com/halowebid/halo-cms/actions/portability"
	"github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/actions/site"
	"github.com/halowebid/halo-cms/models"
)

func TestBackupRestoreRollsBackEarlierStagesOnInvalidMenu(t *testing.T) {
	_, source, _ := setupDeliveryEnv(t)
	createAndActivateType(t, source, "Guide", "Guides", "guides", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})
	export := source.Get("/dashboard/backups/export.json").AssertOK()
	var bundle portability.ScopedBundle
	if err := json.Unmarshal([]byte(export.Body), &bundle); err != nil {
		t.Fatal(err)
	}
	if len(bundle.PostTypes) != 1 {
		t.Fatalf("expected one exported post type, got %d", len(bundle.PostTypes))
	}

	target, auth, _ := setupDeliveryEnv(t)
	_, err := site.SaveMenu(target.Context(), site.SaveMenuInput{
		Key: "main", Name: "Original menu", Location: "header",
	})
	if err != nil {
		t.Fatal(err)
	}
	bundle.Stages = []string{"schemas", "menus"}
	bundle.Menus = []models.SiteMenu{
		{Key: "main", Name: "Imported menu", Location: "header"},
		{Key: "invalid key", Name: "Invalid menu", Location: "header"},
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		t.Fatal(err)
	}
	auth.PostJSON("/dashboard/backups/restore", struct {
		BundleJSON     string `json:"bundleJson"`
		ConfirmReplace bool   `json:"confirmReplace"`
	}{BundleJSON: string(raw), ConfirmReplace: true}).AssertInvalid("key")

	types, err := posttypes.List(target.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(types) != 0 {
		t.Fatalf("failed restore left imported schemas: %+v", types)
	}
	menus, err := site.ListMenus(target.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(menus) != 1 || menus[0].Key != "main" || menus[0].Name != "Original menu" {
		t.Fatalf("failed restore changed destination menus: %+v", menus)
	}
}
