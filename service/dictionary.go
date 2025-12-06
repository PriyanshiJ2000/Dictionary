package service

import (
	"context"
	"dictionary/domain"
	"dictionary/repository"
	"errors"
	"fmt"
	"log"
	"time"
)

type DictionaryService interface {
	CreateDictionary(ctx context.Context, dictionary *domain.Dictionary) error
	GetDictionary(ctx context.Context, id string) (*domain.Dictionary, error)
	DeleteDictionary(ctx context.Context, id string) error

	CreateDictionaryItem(ctx context.Context, key string, value string, dictionaryID string) error
	UpdateDictionaryItemValue(ctx context.Context, dictionaryItem *domain.DictionaryItem) error
	DeleteDictionaryItem(ctx context.Context, id string) error

	SearchDictionaryItems(ctx context.Context, query string, dictionaryID string, limit int) ([]*domain.DictionaryItem, error)
	GetDictionaryItemByKey(ctx context.Context, key string, dictionaryID string) (*domain.DictionaryItem, error)
}

// ServiceConfig holds configuration for the dictionary service
type ServiceConfig struct {
	DefaultTimeout    time.Duration
	MaxSearchLimit    int
	EnableLogging     bool
	EnableMetrics     bool
}

// DefaultServiceConfig returns a default configuration
func DefaultServiceConfig() ServiceConfig {
	return ServiceConfig{
		DefaultTimeout:    30 * time.Second,
		MaxSearchLimit:    100,
		EnableLogging:     true,
		EnableMetrics:     false,
	}
}

type dictionaryService struct {
	repository repository.DictionaryRepository
	config     ServiceConfig
}

// NewDictionaryService creates a new dictionary service with default configuration
func NewDictionaryService(repository repository.DictionaryRepository) DictionaryService {
	return NewDictionaryServiceWithConfig(repository, DefaultServiceConfig())
}

// NewDictionaryServiceWithConfig creates a new dictionary service with custom configuration
func NewDictionaryServiceWithConfig(repository repository.DictionaryRepository, config ServiceConfig) DictionaryService {
	return &dictionaryService{
		repository: repository,
		config:     config,
	}
}

// ServiceError wraps service-level errors with additional context
type ServiceError struct {
	Operation string
	Err       error
}

func (e *ServiceError) Error() string {
	return fmt.Sprintf("service error in %s: %v", e.Operation, e.Err)
}

func (e *ServiceError) Unwrap() error {
	return e.Err
}

func newServiceError(operation string, err error) *ServiceError {
	return &ServiceError{Operation: operation, Err: err}
}

// logOperation logs the operation if logging is enabled
func (s *dictionaryService) logOperation(operation string, args ...interface{}) {
	if s.config.EnableLogging {
		log.Printf("[DictionaryService] %s: %v", operation, args)
	}
}

// logError logs errors if logging is enabled
func (s *dictionaryService) logError(operation string, err error) {
	if s.config.EnableLogging {
		log.Printf("[DictionaryService] ERROR in %s: %v", operation, err)
	}
}

// ensureTimeout wraps context with a timeout if none exists
func (s *dictionaryService) ensureTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return ctx, func() {} // No-op cancel func
	}
	return context.WithTimeout(ctx, s.config.DefaultTimeout)
}

func (s *dictionaryService) CreateDictionary(ctx context.Context, dictionary *domain.Dictionary) error {
	ctx, cancel := s.ensureTimeout(ctx)
	defer cancel()

	s.logOperation("CreateDictionary", "id", dictionary.ID, "name", dictionary.Name)

	// Validation
	if dictionary == nil {
		return newServiceError("CreateDictionary", domain.NewValidationError("dictionary", "cannot be nil"))
	}
	if dictionary.ID == "" {
		return newServiceError("CreateDictionary", domain.NewValidationError("id", "cannot be empty"))
	}
	if dictionary.Name == "" {
		return newServiceError("CreateDictionary", domain.NewValidationError("name", "cannot be empty"))
	}

	// Set timestamps if not provided
	now := time.Now()
	if dictionary.CreatedAt.IsZero() {
		dictionary.CreatedAt = now
	}
	if dictionary.UpdatedAt.IsZero() {
		dictionary.UpdatedAt = now
	}

	err := s.repository.CreateDictionary(ctx, dictionary)
	if err != nil {
		s.logError("CreateDictionary", err)
		return newServiceError("CreateDictionary", err)
	}

	return nil
}

func (s *dictionaryService) GetDictionary(ctx context.Context, id string) (*domain.Dictionary, error) {
	ctx, cancel := s.ensureTimeout(ctx)
	defer cancel()

	s.logOperation("GetDictionary", "id", id)

	if id == "" {
		return nil, newServiceError("GetDictionary", domain.NewValidationError("id", "cannot be empty"))
	}

	dictionary, err := s.repository.GetDictionary(ctx, id)
	if err != nil {
		s.logError("GetDictionary", err)
		// Don't wrap NotFoundError - let it propagate for proper error checking
		if errors.Is(err, domain.ErrDictionaryNotFound) {
			return nil, err
		}
		return nil, newServiceError("GetDictionary", err)
	}

	return dictionary, nil
}

func (s *dictionaryService) DeleteDictionary(ctx context.Context, id string) error {
	ctx, cancel := s.ensureTimeout(ctx)
	defer cancel()

	s.logOperation("DeleteDictionary", "id", id)

	if id == "" {
		return newServiceError("DeleteDictionary", domain.NewValidationError("id", "cannot be empty"))
	}

	err := s.repository.DeleteDictionary(ctx, id)
	if err != nil {
		s.logError("DeleteDictionary", err)
		if errors.Is(err, domain.ErrDictionaryNotFound) {
			return err
		}
		return newServiceError("DeleteDictionary", err)
	}

	return nil
}

func (s *dictionaryService) CreateDictionaryItem(ctx context.Context, key string, value string, dictionaryID string) error {
	ctx, cancel := s.ensureTimeout(ctx)
	defer cancel()

	s.logOperation("CreateDictionaryItem", "key", key, "dictionaryID", dictionaryID)

	// Validation
	if key == "" {
		return newServiceError("CreateDictionaryItem", domain.ErrEmptyKey)
	}
	if len(key) > domain.MaxKeyLength {
		return newServiceError("CreateDictionaryItem", domain.ErrKeyTooLong)
	}
	if value == "" {
		return newServiceError("CreateDictionaryItem", domain.ErrEmptyValue)
	}
	if len(value) > domain.MaxValueLength {
		return newServiceError("CreateDictionaryItem", domain.ErrValueTooLong)
	}
	if dictionaryID == "" {
		return newServiceError("CreateDictionaryItem", domain.NewValidationError("dictionaryID", "cannot be empty"))
	}

	err := s.repository.CreateDictionaryItem(ctx, key, value, dictionaryID)
	if err != nil {
		s.logError("CreateDictionaryItem", err)
		// Let specific errors propagate
		if errors.Is(err, domain.ErrDictionaryNotFound) || errors.Is(err, domain.ErrDuplicateKey) {
			return err
		}
		return newServiceError("CreateDictionaryItem", err)
	}

	return nil
}

func (s *dictionaryService) UpdateDictionaryItemValue(ctx context.Context, dictionaryItem *domain.DictionaryItem) error {
	ctx, cancel := s.ensureTimeout(ctx)
	defer cancel()

	s.logOperation("UpdateDictionaryItemValue", "id", dictionaryItem.ID)

	// Validation
	if dictionaryItem == nil {
		return newServiceError("UpdateDictionaryItemValue", domain.NewValidationError("dictionaryItem", "cannot be nil"))
	}
	if dictionaryItem.ID == "" {
		return newServiceError("UpdateDictionaryItemValue", domain.NewValidationError("id", "cannot be empty"))
	}
	if dictionaryItem.Value == "" {
		return newServiceError("UpdateDictionaryItemValue", domain.ErrEmptyValue)
	}
	if len(dictionaryItem.Value) > domain.MaxValueLength {
		return newServiceError("UpdateDictionaryItemValue", domain.ErrValueTooLong)
	}

	err := s.repository.UpdateDictionaryItemValue(ctx, dictionaryItem)
	if err != nil {
		s.logError("UpdateDictionaryItemValue", err)
		if errors.Is(err, domain.ErrDictionaryItemNotFound) {
			return err
		}
		return newServiceError("UpdateDictionaryItemValue", err)
	}

	return nil
}

func (s *dictionaryService) DeleteDictionaryItem(ctx context.Context, id string) error {
	ctx, cancel := s.ensureTimeout(ctx)
	defer cancel()

	s.logOperation("DeleteDictionaryItem", "id", id)

	if id == "" {
		return newServiceError("DeleteDictionaryItem", domain.NewValidationError("id", "cannot be empty"))
	}

	err := s.repository.DeleteDictionaryItem(ctx, id)
	if err != nil {
		s.logError("DeleteDictionaryItem", err)
		if errors.Is(err, domain.ErrDictionaryItemNotFound) {
			return err
		}
		return newServiceError("DeleteDictionaryItem", err)
	}

	return nil
}

func (s *dictionaryService) SearchDictionaryItems(ctx context.Context, query string, dictionaryID string, limit int) ([]*domain.DictionaryItem, error) {
	ctx, cancel := s.ensureTimeout(ctx)
	defer cancel()

	s.logOperation("SearchDictionaryItems", "query", query, "dictionaryID", dictionaryID, "limit", limit)

	// Validation
	if dictionaryID == "" {
		return nil, newServiceError("SearchDictionaryItems", domain.NewValidationError("dictionaryID", "cannot be empty"))
	}
	if limit <= 0 {
		return nil, newServiceError("SearchDictionaryItems", domain.ErrInvalidLimit)
	}
	// Cap limit to max allowed
	if limit > s.config.MaxSearchLimit {
		limit = s.config.MaxSearchLimit
	}

	items, err := s.repository.SearchDictionaryItems(ctx, query, dictionaryID, limit)
	if err != nil {
		s.logError("SearchDictionaryItems", err)
		if errors.Is(err, domain.ErrDictionaryNotFound) {
			return nil, err
		}
		return nil, newServiceError("SearchDictionaryItems", err)
	}

	return items, nil
}

func (s *dictionaryService) GetDictionaryItemByKey(ctx context.Context, key string, dictionaryID string) (*domain.DictionaryItem, error) {
	ctx, cancel := s.ensureTimeout(ctx)
	defer cancel()

	s.logOperation("GetDictionaryItemByKey", "key", key, "dictionaryID", dictionaryID)

	// Validation
	if key == "" {
		return nil, newServiceError("GetDictionaryItemByKey", domain.ErrEmptyKey)
	}
	if dictionaryID == "" {
		return nil, newServiceError("GetDictionaryItemByKey", domain.NewValidationError("dictionaryID", "cannot be empty"))
	}

	item, err := s.repository.GetDictionaryItemByKey(ctx, key, dictionaryID)
	if err != nil {
		s.logError("GetDictionaryItemByKey", err)
		if errors.Is(err, domain.ErrDictionaryNotFound) || errors.Is(err, domain.ErrDictionaryItemNotFound) {
			return nil, err
		}
		return nil, newServiceError("GetDictionaryItemByKey", err)
	}

	return item, nil
}
