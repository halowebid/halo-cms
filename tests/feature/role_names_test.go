package feature_test

import (
	"net/http"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestUniqueRoleNamesU09(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	ctx := client.Context()
	const path = "/dashboard/roles"
	first, err := models.CreateRole(ctx, models.Role{Name: "Editors", Key: "editors", ContentScope: "own", ManageContent: true})
	if err != nil {
		t.Fatal(err)
	}
	second, err := models.CreateRole(ctx, models.Role{Name: "Writers", Key: "writers", ContentScope: "own", ManageContent: true})
	if err != nil {
		t.Fatal(err)
	}
	form := map[string]string{"name": "  EDITORS  ", "key": "copy", "contentScope": "own", "manageContent": "true"}
	auth.WithHeader("Accept", "application/json").PostJSON(path, form).AssertStatus(http.StatusUnprocessableEntity).AssertSee("name")
	form["key"] = second.Key
	auth.WithHeader("Accept", "application/json").PatchJSON(path+"/"+second.ID, form).AssertStatus(http.StatusUnprocessableEntity).AssertSee("name")
	roles, err := models.ListRoles(ctx)
	if err != nil || len(roles) != 2 || roles[1].Name != "Writers" {
		t.Fatalf("duplicate changed stored roles: %v %v", roles, err)
	}
	form["key"] = first.Key
	auth.WithHeader("Accept", "application/json").PatchJSON(path+"/"+first.ID, form).AssertOK()
}
