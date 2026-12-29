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
	client.From(path).Post(path, url.Values{
		"sourceTypeId": {"source"}, "fieldId": {"field"},
		"sourceIdsJson": {"null"}, "expectedIdsJson": {"[]"},
	}).AssertInvalid("sourceIdsJson")
	client.From(path).Post(path, url.Values{
		"sourceTypeId": {"source"}, "fieldId": {"field"},
		"sourceIdsJson": {"[]"}, "expectedIdsJson": {"{}"},
	}).AssertInvalid("expectedIdsJson")
	client.Post(path, url.Values{
		"sourceTypeId": {"source"}, "fieldId": {"field"},
		"sourceIdsJson": {"[]"}, "expectedIdsJson": {"[]"},
	}).AssertNotFound()
}
