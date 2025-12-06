package main

import (
	"context"
	"dictionary/domain"
	"dictionary/repository"
	"dictionary/service"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"
)

func main() {
	// Create context with timeout for the entire operation
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Initialize repository and service
	dictionaryRepository := repository.NewDictionaryRepository(nil)
	
	// Configure service with custom settings
	config := service.ServiceConfig{
		DefaultTimeout: 5 * time.Second,
		MaxSearchLimit: 50,
		EnableLogging:  true,
		EnableMetrics:  false,
	}
	dictionaryService := service.NewDictionaryServiceWithConfig(dictionaryRepository, config)

	// Create dictionary and items
	dictionary, err := createDictionary(ctx, dictionaryService)
	if err != nil {
		log.Fatalf("Failed to create dictionary: %v", err)
	}

	// Demonstrate error handling - try to create duplicate key
	fmt.Println("\n--- Testing duplicate key error ---")
	err = dictionaryService.CreateDictionaryItem(ctx, "test", "duplicate value", dictionary.ID)
	if err != nil {
		if errors.Is(err, domain.ErrDuplicateKey) {
			fmt.Printf("✓ Correctly caught duplicate key error: %v\n", err)
		} else {
			fmt.Printf("✗ Unexpected error: %v\n", err)
		}
	}

	// Demonstrate search with prefix
	fmt.Println("\n--- Testing prefix search ---")
	dictionaryItems, err := dictionaryService.SearchDictionaryItems(ctx, "tes", dictionary.ID, 10)
	if err != nil {
		log.Fatalf("Failed to search dictionary items: %v", err)
	}
	fmt.Printf("Search results for 'tes': %d items\n", len(dictionaryItems))
	for _, item := range dictionaryItems {
		fmt.Printf("  - %s: %s\n", item.Key, item.Value)
	}

	// Demonstrate search with more specific prefix
	fmt.Println("\n--- Testing more specific prefix ---")
	dictionaryItems, err = dictionaryService.SearchDictionaryItems(ctx, "testi", dictionary.ID, 10)
	if err != nil {
		log.Fatalf("Failed to search dictionary items: %v", err)
	}
	fmt.Printf("Search results for 'testi': %d items\n", len(dictionaryItems))
	for _, item := range dictionaryItems {
		fmt.Printf("  - %s: %s\n", item.Key, item.Value)
	}

	// Demonstrate not found error
	fmt.Println("\n--- Testing not found error ---")
	_, err = dictionaryService.GetDictionary(ctx, "non-existent-id")
	if err != nil {
		if errors.Is(err, domain.ErrDictionaryNotFound) {
			fmt.Printf("✓ Correctly caught not found error: %v\n", err)
		} else {
			fmt.Printf("✗ Unexpected error: %v\n", err)
		}
	}

	// Demonstrate context cancellation
	fmt.Println("\n--- Testing context cancellation ---")
	cancelledCtx, cancelFunc := context.WithCancel(context.Background())
	cancelFunc() // Cancel immediately
	_, err = dictionaryService.SearchDictionaryItems(cancelledCtx, "test", dictionary.ID, 10)
	if err != nil {
		if errors.Is(err, domain.ErrOperationCancelled) {
			fmt.Printf("✓ Correctly caught cancellation error: %v\n", err)
		} else {
			fmt.Printf("  Got error (may be wrapped): %v\n", err)
		}
	}

	// Demonstrate validation error
	fmt.Println("\n--- Testing validation error ---")
	err = dictionaryService.CreateDictionaryItem(ctx, "", "value", dictionary.ID)
	if err != nil {
		if errors.Is(err, domain.ErrEmptyKey) {
			fmt.Printf("✓ Correctly caught validation error: %v\n", err)
		} else {
			fmt.Printf("  Got error: %v\n", err)
		}
	}

	fmt.Println("\n--- All tests completed ---")
}

func createDictionary(ctx context.Context, dictionaryService service.DictionaryService) (*domain.Dictionary, error) {
	dictionary := &domain.Dictionary{
		ID:          uuid.New().String(),
		Name:        "Test Dictionary",
		Description: "This is a test dictionary",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	if err := dictionaryService.CreateDictionary(ctx, dictionary); err != nil {
		return nil, fmt.Errorf("failed to create dictionary: %w", err)
	}

	// Create multiple dictionary items
	items := []struct {
		key   string
		value string
	}{
		{"test", "a procedure to evaluate something"},
		{"testis", "male reproductive gland"},
		{"testing", "the process of evaluating"},
		{"tester", "a person who tests"},
		{"testament", "a will or covenant"},
		{"apple", "a fruit"},
		{"application", "a program or formal request"},
	}

	for _, item := range items {
		if err := dictionaryService.CreateDictionaryItem(ctx, item.key, item.value, dictionary.ID); err != nil {
			return nil, fmt.Errorf("failed to create dictionary item '%s': %w", item.key, err)
		}
	}

	// Verify an item was created
	dictionaryItem, err := dictionaryService.GetDictionaryItemByKey(ctx, "test", dictionary.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to get dictionary item: %w", err)
	}
	fmt.Printf("Created dictionary item: %s -> %s\n", dictionaryItem.Key, dictionaryItem.Value)

	return dictionary, nil
}
