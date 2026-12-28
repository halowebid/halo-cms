package models

import "errors"

var (
	ErrNotFound = errors.New("content not found")
	ErrInvalid  = errors.New("invalid content")
)

type FieldErrors map[string][]string

func (e FieldErrors) Add(field, message string) {
	e[field] = append(e[field], message)
}

type ValidationError struct {
	Message string
	Fields  FieldErrors
}

func (e *ValidationError) Error() string { return e.Message }
func (e *ValidationError) Unwrap() error { return ErrInvalid }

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
