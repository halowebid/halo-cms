package feature_test

import (
	"net/url"
	"testing"

	"github.com/halowebid/halo-cms/tests"
)

func TestInverseRelationsRejectInvalidInput(t *testing.T) {
	client := tests.New(t)
	path := "/dashboard/content/missing/missing/inverse-relations"
	client.From(path).Post(path, url.Values{}).AssertInvalid("sourceTypeId", "fieldId", "sourceIdsJson", "expectedIdsJson")
}
