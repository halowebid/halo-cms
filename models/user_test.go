package models

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
)

func TestUserHidesCredentials(t *testing.T) {
	token := "secret-token"
	user := User{ID: "existing-user", Password: "secret-password", RememberToken: &token}
	data, err := json.Marshal(user)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "secret") {
		t.Fatalf("credentials exposed: %s", data)
	}
	if user.AuthIdentifier() != "existing-user" || user.AuthPassword() != "secret-password" || user.AuthRememberToken() != token {
		t.Fatal("authentication fields do not match")
	}
	user.RememberToken = nil
	if user.AuthRememberToken() != "" {
		t.Fatal("missing token must be empty")
	}
}

func TestUserGetsNanoIDBeforeInsert(t *testing.T) {
	format := regexp.MustCompile(`^[A-Za-z0-9_-]{21}$`)
	first, second := User{}, User{}
	for _, user := range []*User{&first, &second} {
		if err := user.Creating(t.Context()); err != nil {
			t.Fatal(err)
		}
		if !format.MatchString(user.ID) {
			t.Fatalf("expected a Nano ID, got %q", user.ID)
		}
	}
	if first.ID == second.ID {
		t.Fatal("new users must have distinct IDs")
	}
	id := first.ID
	if err := first.Creating(t.Context()); err != nil {
		t.Fatal(err)
	}
	if first.ID != id {
		t.Fatal("an assigned ID must not change")
	}
}
