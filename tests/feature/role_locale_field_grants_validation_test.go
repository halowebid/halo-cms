package feature_test

import (
	"reflect"
	"testing"

	"github.com/halowebid/halo-cms/models"
)

func TestRoleCreateAndUpdateRejectMalformedLocaleFieldGrants(t *testing.T) {
	client, auth, _ := setupDeliveryEnv(t)
	const path = "/dashboard/roles"
	form := map[string]string{
		"name": "Reviewers", "key": "reviewers", "contentScope": "own",
		"manageContent":         "true",
		"localeFieldGrantsJson": `[{"typeKey":"articles","locale":"fr","fields":["title"]}]`,
	}
	auth.PostJSON(path, form).AssertStatus(201)
	original, err := models.ListRoles(client.Context())
	if err != nil || len(original) != 1 {
		t.Fatalf("load original role: %v %v", original, err)
	}

	cases := []struct {
		name   string
		grants string
	}{
		{"null array entry", `[null]`},
		{"unknown object property", `[{"typeKey":"articles","locale":"fr","fields":["title"],"unexpected":true}]`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			create := map[string]string{
				"name": "Editors", "key": "editors", "contentScope": "own",
				"manageContent": "true", "localeFieldGrantsJson": tc.grants,
			}
			auth.PostJSON(path, create).AssertUnprocessable().AssertInvalid("localeFieldGrantsJson")

			update := map[string]string{
				"name": "Changed reviewers", "key": "reviewers", "contentScope": "own",
				"manageContent": "true", "localeFieldGrantsJson": tc.grants,
			}
			auth.PatchJSON(path+"/"+original[0].ID, update).AssertUnprocessable().AssertInvalid("localeFieldGrantsJson")

			roles, err := models.ListRoles(client.Context())
			if err != nil || !reflect.DeepEqual(roles, original) {
				t.Fatalf("roles changed after invalid requests: %v %v", roles, err)
			}
		})
	}
}
