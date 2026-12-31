package feature_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	ptactions "github.com/halowebid/halo-cms/actions/posttypes"
	"github.com/halowebid/halo-cms/models"
)

func TestSchemaFoldersCaseCollisionSafeAndRecursiveDelete(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)

	pt := createAndActivateType(t, auth, "Campaign", "Campaigns", "campaigns", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})

	// Create nested folders: Marketing -> Digital.
	rootResp := auth.PostJSON("/dashboard/schema-folders", map[string]any{"name": "Marketing"}).AssertStatus(http.StatusCreated)
	var marketing models.SchemaFolder
	_ = json.Unmarshal([]byte(rootResp.Body), &marketing)

	childResp := auth.PostJSON("/dashboard/schema-folders", map[string]any{"name": "Digital", "parentId": marketing.ID}).AssertStatus(http.StatusCreated)
	var digital models.SchemaFolder
	_ = json.Unmarshal([]byte(childResp.Body), &digital)

	// Case-only sibling collision rejected ("marketing" vs "Marketing" at root).
	auth.PostJSON("/dashboard/schema-folders", map[string]any{"name": "marketing"}).AssertInvalid("name")

	// Move post type into nested folder "Digital".
	auth.PatchJSON("/dashboard/post-types/"+pt.ID+"/folder", map[string]any{"folderId": digital.ID}).AssertOK()
	gotFolder, err := ptactions.TypeFolderID(client.Context(), pt.ID)
	if err != nil || gotFolder != digital.ID {
		t.Fatalf("expected type in Digital folder %s, got %q (err=%v)", digital.ID, gotFolder, err)
	}

	// Non-recursive delete of parent "Marketing" preserves child folder "Digital" (reparented to root) and post type!
	auth.Delete("/dashboard/schema-folders/" + marketing.ID).AssertOK().AssertSee(`"deletedFolders":1`)
	foldersAfter, _ := ptactions.ListFolders(client.Context())
	if len(foldersAfter) != 1 || foldersAfter[0].ID != digital.ID || foldersAfter[0].ParentID != "" {
		t.Fatalf("expected Digital folder preserved at root after non-recursive parent delete, got %+v", foldersAfter)
	}

	// Create a second sibling "digital" inside a new parent "Archive", then attempt moving it to root -> case collision blocked!
	archResp := auth.PostJSON("/dashboard/schema-folders", map[string]any{"name": "Archive"}).AssertStatus(http.StatusCreated)
	var archive models.SchemaFolder
	_ = json.Unmarshal([]byte(archResp.Body), &archive)
	dupResp := auth.PostJSON("/dashboard/schema-folders", map[string]any{"name": "digital", "parentId": archive.ID}).AssertStatus(http.StatusCreated)
	var dupDigital models.SchemaFolder
	_ = json.Unmarshal([]byte(dupResp.Body), &dupDigital)

	auth.PatchJSON("/dashboard/schema-folders/"+dupDigital.ID, map[string]any{"parentId": ""}).AssertInvalid("parentId")

	// Recursive deletion removes Archive + its child "digital" while preserving unrelated folders and types.
	auth.Delete("/dashboard/schema-folders/" + archive.ID + "?recursive=true").AssertOK().AssertSee(`"deletedFolders":2`)
	remaining, _ := ptactions.ListFolders(client.Context())
	if len(remaining) != 1 || remaining[0].ID != digital.ID {
		t.Fatalf("expected only Digital folder remaining after recursive delete of Archive, got %+v", remaining)
	}
}

func TestPersistentPostTypeLayoutRespectsRevokedFieldPermissions(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)

	pt := createAndActivateType(t, auth, "Listing", "Listings", "listings", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
		{Key: "city", Label: "City", Kind: "text"},
		{Key: "internal_margin", Label: "Internal Margin", Kind: "text"},
	})

	// Save persistent list & form layout including internal_margin.
	auth.PutJSON("/dashboard/post-types/"+pt.ID+"/layout", map[string]any{
		"listColumnsCsv":       "title,city,internal_margin",
		"defaultSort":          "title_asc",
		"pageSize":             50,
		"relationDisplayField": "internal_margin",
		"fieldWidthsJson":      `{"title":"full","city":"half","internal_margin":"third"}`,
	}).AssertOK().AssertSee(`"pageSize":50`)

	// Full admin sees all three columns and relation display field.
	fullLayout, err := ptactions.GetLayoutForScope(client.Context(), models.FullAccess("admin"), pt)
	if err != nil {
		t.Fatalf("full layout: %v", err)
	}
	if len(fullLayout.ListColumns) != 3 || fullLayout.RelationDisplayField != "internal_margin" {
		t.Fatalf("expected full admin layout, got %+v", fullLayout)
	}

	// D06: Staff member whose read permission on listings.internal_margin was revoked must NEVER see it restored by the saved layout!
	restrictedScope := models.AccessScope{
		Actor:            "editor@example.com",
		CanManageContent: true,
		AllowedTypes:     map[string]bool{"listings": true},
		DeniedFields:     map[string]bool{"listings.internal_margin": true},
	}
	restrictedLayout, err := ptactions.GetLayoutForScope(client.Context(), restrictedScope, pt)
	if err != nil {
		t.Fatalf("restricted layout: %v", err)
	}
	if slices.Contains(restrictedLayout.ListColumns, "internal_margin") || restrictedLayout.RelationDisplayField == "internal_margin" {
		t.Fatalf("saved layout leaked revoked field internal_margin: %+v", restrictedLayout)
	}
	if _, leakedWidth := restrictedLayout.FieldWidths["internal_margin"]; leakedWidth {
		t.Fatalf("saved layout leaked revoked field width: %+v", restrictedLayout.FieldWidths)
	}
	if len(restrictedLayout.ListColumns) != 2 || restrictedLayout.PageSize != 50 {
		t.Fatalf("expected permitted columns and pageSize preserved, got %+v", restrictedLayout)
	}
}
