package models

import "errors"

var (
	ErrNotFound = errors.New("content not found")
	ErrInvalid  = errors.New("invalid content")
)

type PostType struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	Plural      string  `json:"plural"`
	Key         string  `json:"key"`
	Kind        string  `json:"kind"`
	CandidateID string  `json:"candidateId"`
	ActiveID    string  `json:"activeId"`
	Fields      []Field `json:"fields"`
}

type Field struct {
	ID       string `json:"id"`
	Key      string `json:"key"`
	Label    string `json:"label"`
	Kind     string `json:"kind"`
	Required bool   `json:"required"`
}
