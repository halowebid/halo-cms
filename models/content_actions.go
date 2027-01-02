package models

import (
	"encoding/json"
	"slices"
)

// A null column keeps the existing role policy. An explicit empty matrix grants nothing.
func (role *Role) encodeContentActions() (*string, error) {
	if role.ContentActions == nil {
		return nil, nil
	}
	role.ManageContent = false
	role.PublishContent = false
	role.AllowedTypes = []string{}
	for key, actions := range role.ContentActions {
		if !roleKeyPattern.MatchString(key) || actions == nil {
			return nil, ErrInvalid
		}
		for i, action := range actions {
			if slices.Contains(actions[:i], action) {
				return nil, ErrInvalid
			}
			switch action {
			case "create", "read", "update", "delete":
			case "publish":
				role.PublishContent = true
			default:
				return nil, ErrInvalid
			}
		}
		if len(actions) > 0 {
			role.ManageContent = true
			role.AllowedTypes = append(role.AllowedTypes, key)
		}
	}
	slices.Sort(role.AllowedTypes)
	raw, err := json.Marshal(role.ContentActions)
	if err != nil || len(raw) > 32768 {
		return nil, ErrInvalid
	}
	value := string(raw)
	return &value, nil
}

func (s AccessScope) ForContentAction(key, action string) (AccessScope, bool) {
	if s.FullAdmin || len(s.ContentRoles) == 0 {
		return s, s.CanAccessType(key)
	}
	roles := make([]Role, 0, len(s.ContentRoles))
	own := true
	for _, role := range s.ContentRoles {
		if !roleCoversType(role, key) {
			continue
		}
		if role.ContentActions != nil {
			if !slices.Contains(role.ContentActions[key], action) {
				continue
			}
		} else if action == "publish" && !role.PublishContent {
			continue
		}
		if role.ContentScope == "all" && role.ConditionKey != "creator" {
			own = false
		}
		roles = append(roles, role)
	}
	if len(roles) == 0 || !s.CanAccessType(key) {
		return AccessScope{}, false
	}
	s.ContentRoles = roles
	s.OwnContentOnly = own
	return s, true
}

func (s AccessScope) HasContentMatrix() bool {
	for _, role := range s.ContentRoles {
		if role.ContentActions != nil {
			return true
		}
	}
	return false
}

func (s AccessScope) ActionsForType(key string) []string {
	actions := []string{}
	for _, action := range []string{"create", "read", "update", "delete", "publish"} {
		if action == "publish" && !s.CanPublishContent {
			continue
		}
		if _, allowed := s.ForContentAction(key, action); allowed {
			actions = append(actions, action)
		}
	}
	return actions
}

// Keep only grants that cover this document before checking locales and fields.
func (s AccessScope) ForCreator(creator string) AccessScope {
	if creator == s.Actor {
		return s
	}
	return s.ForOtherCreators()
}

func (s AccessScope) ForOtherCreators() AccessScope {
	if s.FullAdmin || len(s.ContentRoles) == 0 {
		return s
	}
	roles := make([]Role, 0, len(s.ContentRoles))
	for _, r := range s.ContentRoles {
		if r.ContentScope == "all" && r.ConditionKey != "creator" {
			roles = append(roles, r)
		}
	}
	s.ContentRoles = roles
	if len(roles) == 0 {
		s.CanManageContent = false
		s.CanPublishContent = false
		s.OwnContentOnly = true
	}
	return s
}

// The stored title does not record which eligible field supplied it.
func (s AccessScope) CanReadDocumentTitle(pt PostType) bool {
	locale := ""
	if len(pt.Locales) > 0 {
		locale = pt.DefaultLocale
	}
	if !s.CanAccessLocale(pt.Key, locale) {
		return false
	}
	for _, field := range pt.Fields {
		if field.CanSupplyTitle() && !s.CanEditFieldInLocale(pt.Key, field.Key, locale) {
			return false
		}
	}
	return true
}
