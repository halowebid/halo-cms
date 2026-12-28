package rules

import (
	"encoding/json/jsontext"
	"mime"
	"slices"

	"go.laravel.com/web"
)

// Content forms accept flat fields only. Laravel binds known fields and ignores the rest.
func ContentFields(r *web.Request, allowed ...string) bool {
	if r.IsJSON() {
		fields, err := r.JSON[map[string]jsontext.Value]()
		if err != nil || fields == nil {
			return false
		}
		for key := range fields {
			if !slices.Contains(allowed, key) {
				return false
			}
		}
		return true
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/x-www-form-urlencoded" || r.ParseForm() != nil {
		return false
	}
	for key, values := range r.PostForm {
		if len(values) != 1 || !slices.Contains(allowed, key) {
			return false
		}
	}
	return true
}
