package feature_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/halowebid/halo-cms/models"
	"go.laravel.com/db"
)

func TestSchemaFolderCollisionPreservesNestedContents(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	article := createAndActivateType(t, auth, "Article", "Articles", "articles", "collection", "", "", []models.Field{
		{Key: "title", Label: "Title", Kind: "text", Required: true},
	})

	createFolder := func(name, parentID string) models.SchemaFolder {
		t.Helper()
		response := auth.PostJSON("/dashboard/schema-folders", map[string]string{"name": name, "parentId": parentID}).AssertStatus(http.StatusCreated)
		var folder models.SchemaFolder
		if err := json.Unmarshal([]byte(response.Body), &folder); err != nil || folder.ID == "" {
			t.Fatalf("invalid folder response: %s (%v)", response.Body, err)
		}
		return folder
	}
	listFolders := func() []models.SchemaFolder {
		t.Helper()
		response := auth.Get("/dashboard/schema-folders").AssertOK()
		var result struct {
			Folders []models.SchemaFolder `json:"folders"`
		}
		if err := json.Unmarshal([]byte(response.Body), &result); err != nil {
			t.Fatalf("invalid folder list: %v", err)
		}
		return result.Folders
	}

	createFolder("Digital", "")
	archive := createFolder("Archive", "")
	moving := createFolder("digital", archive.ID)
	child := createFolder("Articles", moving.ID)
	auth.PatchJSON(postTypesPath+"/"+article.ID+"/folder", map[string]string{"folderId": child.ID}).AssertOK()
	before := listFolders()

	auth.PatchJSON("/dashboard/schema-folders/"+moving.ID, map[string]string{"parentId": ""}).AssertStatus(http.StatusUnprocessableEntity).AssertInvalid("parentId")
	if after := listFolders(); !reflect.DeepEqual(before, after) {
		t.Fatalf("blocked move changed folders: before=%+v after=%+v", before, after)
	}
	client.AssertDatabaseHas("post_types", db.Values{"id": article.ID, "folder_id": child.ID})
	auth.Get("/dashboard/content/" + article.ID + "/create").AssertOK().AssertInertia("entries/create")
}
