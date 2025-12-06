package repository

import (
	"container/heap"
	"context"
	"dictionary/domain"
	"sync"
	"time"

	"github.com/google/uuid"
)

type DictionaryRepository interface {
	// Dictionary Operations
	CreateDictionary(ctx context.Context, dictionary *domain.Dictionary) error
	GetDictionary(ctx context.Context, id string) (*domain.Dictionary, error)
	DeleteDictionary(ctx context.Context, id string) error

	// Item Operations
	CreateDictionaryItem(ctx context.Context, key string, value string, dictionaryID string) error
	GetDictionaryItem(ctx context.Context, id string) (*domain.DictionaryItem, error)
	GetDictionaryItemByKey(ctx context.Context, key string, dictionaryID string) (*domain.DictionaryItem, error)
	UpdateDictionaryItemValue(ctx context.Context, dictionaryItem *domain.DictionaryItem) error
	DeleteDictionaryItem(ctx context.Context, id string) error

	// Search Operations
	SearchDictionaryItems(ctx context.Context, query string, dictionaryID string, limit int) ([]*domain.DictionaryItem, error)
}

type dictionaryRepository struct {
	dictionaries             map[string]*domain.Dictionary                // dictionary id -> dictionary
	dictionaryItems          map[string]*domain.DictionaryItem            // dictionary item id -> dictionary item
	dictionaryItemsByKey     map[string]map[string]*domain.DictionaryItem // dictionary id -> dictionary item key -> dictionary item
	dictionaryItemHeadNodes  map[string]*dictionaryItemNode               // dictionary id -> dictionary item head node
	dictionaryItemNodesByKey map[string]map[string]*dictionaryItemNode    // dictionary id -> dictionary item key -> dictionary item node
	comparator               *Comparator
	mu                       sync.RWMutex
}

type dictionaryItemNode struct {
	children     map[string]*dictionaryItemNode
	heap         dictionaryItemHeap
	heapIndex    map[string]*heapItem
	isWord       bool
	key          string
	meaning      string
	frequency    int
	lastAccessed time.Time
}

type heapItem struct {
	node  *dictionaryItemNode
	key   string
	index int
}

type dictionaryItemHeap struct {
	items      []*heapItem
	Comparator func(a, b *heapItem) bool
}

func (h *dictionaryItemHeap) Len() int {
	return len(h.items)
}

func (h *dictionaryItemHeap) Less(i, j int) bool {
	return h.Comparator(h.items[i], h.items[j])
}

func (h *dictionaryItemHeap) Swap(i, j int) {
	h.items[i], h.items[j] = h.items[j], h.items[i]
	h.items[i].index, h.items[j].index = i, j
}

func (h *dictionaryItemHeap) Push(x interface{}) {
	item := x.(*heapItem)
	item.index = len(h.items)
	h.items = append(h.items, item)
}

func (h *dictionaryItemHeap) Pop() interface{} {
	old := h.items
	n := len(old)
	item := old[n-1]
	old[n-1] = nil
	item.index = -1
	h.items = old[:n-1]
	return item
}

type Comparator func(a, b *heapItem) bool

// DefaultComparator returns a comparator that orders by frequency (descending),
// then by last accessed time (most recent first)
func DefaultComparator() Comparator {
	return func(a, b *heapItem) bool {
		if a.node.frequency == b.node.frequency {
			return a.node.lastAccessed.After(b.node.lastAccessed)
		}
		return a.node.frequency > b.node.frequency
	}
}

func NewDictionaryRepository(comparator *Comparator) DictionaryRepository {
	if comparator == nil {
		com := DefaultComparator()
		comparator = &com
	}
	return &dictionaryRepository{
		dictionaries:             make(map[string]*domain.Dictionary),
		dictionaryItems:          make(map[string]*domain.DictionaryItem),
		dictionaryItemsByKey:     make(map[string]map[string]*domain.DictionaryItem),
		dictionaryItemNodesByKey: make(map[string]map[string]*dictionaryItemNode),
		dictionaryItemHeadNodes:  make(map[string]*dictionaryItemNode),
		comparator:               comparator,
	}
}

// checkContext checks if the context has been cancelled or timed out
func checkContext(ctx context.Context) error {
	select {
	case <-ctx.Done():
		if ctx.Err() == context.Canceled {
			return domain.ErrOperationCancelled
		}
		if ctx.Err() == context.DeadlineExceeded {
			return domain.ErrOperationTimeout
		}
		return ctx.Err()
	default:
		return nil
	}
}

// validateKey validates a dictionary key
func validateKey(key string) error {
	if key == "" {
		return domain.ErrEmptyKey
	}
	if len(key) > domain.MaxKeyLength {
		return domain.ErrKeyTooLong
	}
	return nil
}

// validateValue validates a dictionary value
func validateValue(value string) error {
	if value == "" {
		return domain.ErrEmptyValue
	}
	if len(value) > domain.MaxValueLength {
		return domain.ErrValueTooLong
	}
	return nil
}

func (r *dictionaryRepository) CreateDictionary(ctx context.Context, dictionary *domain.Dictionary) error {
	if err := checkContext(ctx); err != nil {
		return domain.NewRepositoryError("CreateDictionary", err)
	}

	if dictionary == nil {
		return domain.NewValidationError("dictionary", "dictionary cannot be nil")
	}
	if dictionary.ID == "" {
		return domain.NewValidationError("id", "dictionary ID cannot be empty")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Check context again after acquiring lock
	if err := checkContext(ctx); err != nil {
		return domain.NewRepositoryError("CreateDictionary", err)
	}

	// Check for duplicate dictionary
	if _, exists := r.dictionaries[dictionary.ID]; exists {
		return domain.NewValidationError("id", "dictionary with this ID already exists")
	}

	r.dictionaries[dictionary.ID] = dictionary

	// Initialize the inner maps for this dictionary
	r.dictionaryItemsByKey[dictionary.ID] = make(map[string]*domain.DictionaryItem)
	r.dictionaryItemNodesByKey[dictionary.ID] = make(map[string]*dictionaryItemNode)

	dictionaryItemHeadNode := &dictionaryItemNode{
		children: make(map[string]*dictionaryItemNode),
		heap: dictionaryItemHeap{
			items:      make([]*heapItem, 0),
			Comparator: *r.comparator,
		},
		heapIndex: make(map[string]*heapItem),
	}
	heap.Init(&dictionaryItemHeadNode.heap)
	r.dictionaryItemHeadNodes[dictionary.ID] = dictionaryItemHeadNode
	r.dictionaryItemNodesByKey[dictionary.ID][""] = dictionaryItemHeadNode

	return nil
}

func (r *dictionaryRepository) GetDictionary(ctx context.Context, id string) (*domain.Dictionary, error) {
	if err := checkContext(ctx); err != nil {
		return nil, domain.NewRepositoryError("GetDictionary", err)
	}

	if id == "" {
		return nil, domain.NewValidationError("id", "dictionary ID cannot be empty")
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	dictionary, exists := r.dictionaries[id]
	if !exists {
		return nil, domain.NewDictionaryNotFoundError(id)
	}
	return dictionary, nil
}

func (r *dictionaryRepository) DeleteDictionary(ctx context.Context, id string) error {
	if err := checkContext(ctx); err != nil {
		return domain.NewRepositoryError("DeleteDictionary", err)
	}

	if id == "" {
		return domain.NewValidationError("id", "dictionary ID cannot be empty")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Check context again after acquiring lock
	if err := checkContext(ctx); err != nil {
		return domain.NewRepositoryError("DeleteDictionary", err)
	}

	if _, exists := r.dictionaries[id]; !exists {
		return domain.NewDictionaryNotFoundError(id)
	}

	// Clean up all related data
	delete(r.dictionaryItemHeadNodes, id)
	delete(r.dictionaryItemNodesByKey, id)
	delete(r.dictionaryItemsByKey, id)

	// Remove all dictionary items belonging to this dictionary
	for itemID, item := range r.dictionaryItems {
		if item.DictionaryID == id {
			delete(r.dictionaryItems, itemID)
		}
	}

	delete(r.dictionaries, id)
	return nil
}

func (r *dictionaryRepository) CreateDictionaryItem(ctx context.Context, key string, value string, dictionaryID string) error {
	if err := checkContext(ctx); err != nil {
		return domain.NewRepositoryError("CreateDictionaryItem", err)
	}

	// Validate inputs
	if err := validateKey(key); err != nil {
		return err
	}
	if err := validateValue(value); err != nil {
		return err
	}
	if dictionaryID == "" {
		return domain.NewValidationError("dictionaryID", "dictionary ID cannot be empty")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Check context again after acquiring lock
	if err := checkContext(ctx); err != nil {
		return domain.NewRepositoryError("CreateDictionaryItem", err)
	}

	// Check if dictionary exists
	if _, exists := r.dictionaries[dictionaryID]; !exists {
		return domain.NewDictionaryNotFoundError(dictionaryID)
	}

	// Initialize inner map if needed (defensive)
	if r.dictionaryItemsByKey[dictionaryID] == nil {
		r.dictionaryItemsByKey[dictionaryID] = make(map[string]*domain.DictionaryItem)
	}
	if r.dictionaryItemNodesByKey[dictionaryID] == nil {
		r.dictionaryItemNodesByKey[dictionaryID] = make(map[string]*dictionaryItemNode)
	}

	// Check for duplicate key
	if _, exists := r.dictionaryItemsByKey[dictionaryID][key]; exists {
		return domain.NewDuplicateKeyError(key, dictionaryID)
	}

	// Create dictionary item
	dictionaryItem := &domain.DictionaryItem{
		ID:           uuid.New().String(),
		DictionaryID: dictionaryID,
		Key:          key,
		Value:        value,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	r.dictionaryItems[dictionaryItem.ID] = dictionaryItem
	r.dictionaryItemsByKey[dictionaryID][key] = dictionaryItem

	path := make([]*dictionaryItemNode, 0, len(key)+1)

	// Insert into Trie
	tmp := r.dictionaryItemHeadNodes[dictionaryID]
	if tmp == nil {
		return domain.NewRepositoryError("CreateDictionaryItem", domain.NewDictionaryNotFoundError(dictionaryID))
	}
	path = append(path, tmp)

	for _, char := range key {
		ch := string(char)
		child, exists := tmp.children[ch]
		if !exists {
			child = &dictionaryItemNode{
				children: make(map[string]*dictionaryItemNode),
				heap: dictionaryItemHeap{
					items:      make([]*heapItem, 0),
					Comparator: *r.comparator,
				},
				heapIndex: make(map[string]*heapItem),
			}
			tmp.children[ch] = child
			heap.Init(&child.heap)
		}
		tmp = child
		path = append(path, tmp)
	}

	tmp.isWord = true
	tmp.key = key
	tmp.meaning = value
	tmp.lastAccessed = time.Now()
	tmp.frequency = 1

	createdNode := tmp
	r.dictionaryItemNodesByKey[dictionaryID][key] = createdNode

	// Save to heap for all the parents
	for _, node := range path {
		if existingItem, ok := node.heapIndex[key]; ok {
			existingItem.node.frequency = createdNode.frequency
			existingItem.node.lastAccessed = createdNode.lastAccessed
			heap.Fix(&node.heap, existingItem.index)
		} else {
			item := &heapItem{node: createdNode, key: key, index: -1}
			heap.Push(&node.heap, item)
			node.heapIndex[key] = item
		}
	}

	return nil
}

func (r *dictionaryRepository) GetDictionaryItem(ctx context.Context, id string) (*domain.DictionaryItem, error) {
	if err := checkContext(ctx); err != nil {
		return nil, domain.NewRepositoryError("GetDictionaryItem", err)
	}

	if id == "" {
		return nil, domain.NewValidationError("id", "item ID cannot be empty")
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	dictionaryItem, exists := r.dictionaryItems[id]
	if !exists {
		return nil, domain.NewDictionaryItemNotFoundError(id)
	}
	return dictionaryItem, nil
}

func (r *dictionaryRepository) GetDictionaryItemByKey(ctx context.Context, key string, dictionaryID string) (*domain.DictionaryItem, error) {
	if err := checkContext(ctx); err != nil {
		return nil, domain.NewRepositoryError("GetDictionaryItemByKey", err)
	}

	if err := validateKey(key); err != nil {
		return nil, err
	}
	if dictionaryID == "" {
		return nil, domain.NewValidationError("dictionaryID", "dictionary ID cannot be empty")
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	itemsByKey, exists := r.dictionaryItemsByKey[dictionaryID]
	if !exists {
		return nil, domain.NewDictionaryNotFoundError(dictionaryID)
	}

	dictionaryItem, exists := itemsByKey[key]
	if !exists {
		return nil, domain.NewDictionaryItemNotFoundError(key)
	}
	return dictionaryItem, nil
}

func (r *dictionaryRepository) UpdateDictionaryItemValue(ctx context.Context, dictionaryItem *domain.DictionaryItem) error {
	if err := checkContext(ctx); err != nil {
		return domain.NewRepositoryError("UpdateDictionaryItemValue", err)
	}

	if dictionaryItem == nil {
		return domain.NewValidationError("dictionaryItem", "dictionary item cannot be nil")
	}
	if dictionaryItem.ID == "" {
		return domain.NewValidationError("id", "item ID cannot be empty")
	}
	if err := validateValue(dictionaryItem.Value); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Check context again after acquiring lock
	if err := checkContext(ctx); err != nil {
		return domain.NewRepositoryError("UpdateDictionaryItemValue", err)
	}

	existingItem, exists := r.dictionaryItems[dictionaryItem.ID]
	if !exists {
		return domain.NewDictionaryItemNotFoundError(dictionaryItem.ID)
	}

	existingItem.Value = dictionaryItem.Value
	existingItem.UpdatedAt = time.Now()

	// Update the dictionary item node
	oldNode, exists := r.dictionaryItemNodesByKey[existingItem.DictionaryID][existingItem.Key]
	if !exists {
		return domain.NewRepositoryError("UpdateDictionaryItemValue",
			domain.NewDictionaryItemNotFoundError(existingItem.Key))
	}
	oldNode.frequency++
	oldNode.lastAccessed = time.Now()
	oldNode.meaning = dictionaryItem.Value

	// Update heap entries along the path
	tmp := r.dictionaryItemHeadNodes[existingItem.DictionaryID]
	if tmp == nil {
		return domain.NewRepositoryError("UpdateDictionaryItemValue",
			domain.NewDictionaryNotFoundError(existingItem.DictionaryID))
	}

	// Update heap at head node
	if existingHeapItem, ok := tmp.heapIndex[existingItem.Key]; ok {
		heap.Fix(&tmp.heap, existingHeapItem.index)
	}

	for _, char := range existingItem.Key {
		ch := string(char)
		child, exists := tmp.children[ch]
		if !exists {
			return domain.NewRepositoryError("UpdateDictionaryItemValue",
				domain.NewDictionaryItemNotFoundError(existingItem.Key))
		}
		if existingHeapItem, ok := child.heapIndex[existingItem.Key]; ok {
			heap.Fix(&child.heap, existingHeapItem.index)
		}
		tmp = child
	}

	return nil
}

func (r *dictionaryRepository) DeleteDictionaryItem(ctx context.Context, id string) error {
	if err := checkContext(ctx); err != nil {
		return domain.NewRepositoryError("DeleteDictionaryItem", err)
	}

	if id == "" {
		return domain.NewValidationError("id", "item ID cannot be empty")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Check context again after acquiring lock
	if err := checkContext(ctx); err != nil {
		return domain.NewRepositoryError("DeleteDictionaryItem", err)
	}

	// Get the item first before deleting
	item, exists := r.dictionaryItems[id]
	if !exists {
		return domain.NewDictionaryItemNotFoundError(id)
	}

	dictionaryID := item.DictionaryID
	key := item.Key

	// Remove from heaps along the path
	tmp := r.dictionaryItemHeadNodes[dictionaryID]
	if tmp != nil {
		// Remove from head node's heap
		if heapItem, ok := tmp.heapIndex[key]; ok {
			heap.Remove(&tmp.heap, heapItem.index)
			delete(tmp.heapIndex, key)
		}

		// Traverse and remove from all nodes along the path
		for _, char := range key {
			ch := string(char)
			child, exists := tmp.children[ch]
			if !exists {
				break
			}
			if heapItem, ok := child.heapIndex[key]; ok {
				heap.Remove(&child.heap, heapItem.index)
				delete(child.heapIndex, key)
			}
			tmp = child
		}

		// Mark the final node as not a word
		if tmp != nil {
			tmp.isWord = false
			tmp.meaning = ""
			tmp.key = ""
		}
	}

	// Clean up empty trie nodes
	r.cleanupTrieNodes(dictionaryID, key)

	// Remove from node lookup
	if nodesByKey, exists := r.dictionaryItemNodesByKey[dictionaryID]; exists {
		delete(nodesByKey, key)
	}

	// Remove from items by key
	if itemsByKey, exists := r.dictionaryItemsByKey[dictionaryID]; exists {
		delete(itemsByKey, key)
	}

	// Finally, remove from main items map
	delete(r.dictionaryItems, id)

	return nil
}

// cleanupTrieNodes removes empty trie nodes after deletion
func (r *dictionaryRepository) cleanupTrieNodes(dictionaryID, key string) {
	if key == "" {
		return
	}

	headNode := r.dictionaryItemHeadNodes[dictionaryID]
	if headNode == nil {
		return
	}

	// Build path to the node
	path := make([]*dictionaryItemNode, 0, len(key)+1)
	chars := make([]string, 0, len(key))
	tmp := headNode
	path = append(path, tmp)

	for _, char := range key {
		ch := string(char)
		child, exists := tmp.children[ch]
		if !exists {
			return
		}
		chars = append(chars, ch)
		path = append(path, child)
		tmp = child
	}

	// Walk back and remove empty nodes
	for i := len(path) - 1; i > 0; i-- {
		node := path[i]
		// Keep node if it's a word or has children or has heap items
		if node.isWord || len(node.children) > 0 || node.heap.Len() > 0 {
			break
		}
		// Remove this node from parent
		parent := path[i-1]
		charToRemove := chars[i-1]
		delete(parent.children, charToRemove)
	}
}

func (r *dictionaryRepository) SearchDictionaryItems(ctx context.Context, query string, dictionaryID string, limit int) ([]*domain.DictionaryItem, error) {
	if err := checkContext(ctx); err != nil {
		return nil, domain.NewRepositoryError("SearchDictionaryItems", err)
	}

	if dictionaryID == "" {
		return nil, domain.NewValidationError("dictionaryID", "dictionary ID cannot be empty")
	}
	if limit <= 0 {
		return nil, domain.ErrInvalidLimit
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*domain.DictionaryItem, 0, limit)

	// Check if dictionary exists
	if _, exists := r.dictionaries[dictionaryID]; !exists {
		return nil, domain.NewDictionaryNotFoundError(dictionaryID)
	}

	// Check for exact match first
	if nodesByKey, exists := r.dictionaryItemNodesByKey[dictionaryID]; exists {
		if node, exists := nodesByKey[query]; exists && node.isWord {
			if item, exists := r.dictionaryItemsByKey[dictionaryID][query]; exists {
				result = append(result, item)
				return result, nil
			}
		}
	}

	// Traverse to the prefix node
	tmp := r.dictionaryItemHeadNodes[dictionaryID]
	if tmp == nil {
		return result, nil
	}

	for _, char := range query {
		// Check context periodically for long queries
		if err := checkContext(ctx); err != nil {
			return nil, domain.NewRepositoryError("SearchDictionaryItems", err)
		}

		ch := string(char)
		child, exists := tmp.children[ch]
		if !exists {
			return result, nil
		}
		tmp = child
	}

	// Get top items from heap (without modifying the heap)
	if tmp.heap.Len() == 0 {
		return result, nil
	}

	// Create a copy of heap items for iteration
	heapCopy := &dictionaryItemHeap{
		items:      make([]*heapItem, tmp.heap.Len()),
		Comparator: tmp.heap.Comparator,
	}
	copy(heapCopy.items, tmp.heap.items)
	// Fix indices after copy
	for i, item := range heapCopy.items {
		// Create a shallow copy of heapItem to avoid modifying original indices
		heapCopy.items[i] = &heapItem{
			node:  item.node,
			key:   item.key,
			index: i,
		}
	}
	heap.Init(heapCopy)

	// Pop items up to limit
	count := 0
	for heapCopy.Len() > 0 && count < limit {
		item := heap.Pop(heapCopy).(*heapItem)
		if item.node != nil && item.node.isWord {
			if dictItem, exists := r.dictionaryItemsByKey[dictionaryID][item.key]; exists {
				result = append(result, dictItem)
				count++
			}
		}
	}

	return result, nil
}
