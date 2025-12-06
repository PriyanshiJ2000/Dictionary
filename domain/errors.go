package domain

import (
	"errors"
	"fmt"
)

// Sentinel errors for common cases
var (
	ErrDictionaryNotFound     = errors.New("dictionary not found")
	ErrDictionaryItemNotFound = errors.New("dictionary item not found")
	ErrDuplicateKey           = errors.New("key already exists")
	ErrEmptyKey               = errors.New("key cannot be empty")
	ErrEmptyValue             = errors.New("value cannot be empty")
	ErrKeyTooLong             = errors.New("key exceeds maximum length")
	ErrValueTooLong           = errors.New("value exceeds maximum length")
	ErrInvalidLimit           = errors.New("limit must be greater than 0")
	ErrOperationCancelled     = errors.New("operation cancelled")
	ErrOperationTimeout       = errors.New("operation timeout")
)

// Validation constraints
const (
	MaxKeyLength   = 1000
	MaxValueLength = 10000
)

// ValidationError represents a validation failure with field context
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validation error on field '%s': %s", e.Field, e.Message)
}

func NewValidationError(field, message string) *ValidationError {
	return &ValidationError{Field: field, Message: message}
}

// NotFoundError represents a resource not found error with context
type NotFoundError struct {
	Resource string
	ID       string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("%s not found: %s", e.Resource, e.ID)
}

func (e *NotFoundError) Is(target error) bool {
	switch target {
	case ErrDictionaryNotFound:
		return e.Resource == "dictionary"
	case ErrDictionaryItemNotFound:
		return e.Resource == "dictionary_item"
	}
	return false
}

func NewDictionaryNotFoundError(id string) *NotFoundError {
	return &NotFoundError{Resource: "dictionary", ID: id}
}

func NewDictionaryItemNotFoundError(id string) *NotFoundError {
	return &NotFoundError{Resource: "dictionary_item", ID: id}
}

// DuplicateKeyError represents a duplicate key error with context
type DuplicateKeyError struct {
	Key          string
	DictionaryID string
}

func (e *DuplicateKeyError) Error() string {
	return fmt.Sprintf("key '%s' already exists in dictionary '%s'", e.Key, e.DictionaryID)
}

func (e *DuplicateKeyError) Is(target error) bool {
	return target == ErrDuplicateKey
}

func NewDuplicateKeyError(key, dictionaryID string) *DuplicateKeyError {
	return &DuplicateKeyError{Key: key, DictionaryID: dictionaryID}
}

// RepositoryError wraps repository-level errors with context
type RepositoryError struct {
	Operation string
	Err       error
}

func (e *RepositoryError) Error() string {
	return fmt.Sprintf("repository error during %s: %v", e.Operation, e.Err)
}

func (e *RepositoryError) Unwrap() error {
	return e.Err
}

func NewRepositoryError(operation string, err error) *RepositoryError {
	return &RepositoryError{Operation: operation, Err: err}
}
