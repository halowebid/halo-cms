package factories

import (
	"context"
	"testing"

	"go.laravel.com/hash"
)

func TestUserFactory(t *testing.T) {
	user := User.Make(context.Background())
	if user.Name == "" || user.Email == "" || user.EmailVerifiedAt == nil {
		t.Fatal("missing user defaults")
	}
	if !hash.Check("password", user.Password) {
		t.Fatal("factory password must match password")
	}
	unverified := User.State(Unverified).Make(context.Background())
	if unverified.EmailVerifiedAt != nil {
		t.Fatal("email must be unverified")
	}
}
