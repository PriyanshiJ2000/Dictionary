package domain

import (
	"errors"
	"time"
)

type Dictionary struct {
	ID          string
	Name        string
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type DictionaryItem struct {
	ID           string
	DictionaryID string
	Key          string
	Value        string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (d *DictionaryItem) Validate() error {
	if d.Key == "" {
		return errors.New("key is required")
	}
	if d.DictionaryID == "" {
		return errors.New("dictionary id is required")
	}
	if d.CreatedAt.IsZero() {
		return errors.New("created at is required")
	}
	if d.UpdatedAt.IsZero() {
		return errors.New("updated at is required")
	}
	return nil
}
