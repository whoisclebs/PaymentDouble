package storage

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

type TokenData struct {
	Token     string
	ExpiresAt time.Time
}

type MemoryStorage struct {
	mu           sync.RWMutex
	transactions map[string]interface{}               // key: gateway:tid
	references   map[string]string                    // key: gateway:reference, val: tid
	refunds      map[string][]interface{}             // key: gateway:tid
	tokens       map[string]TokenData                 // key: gateway:token
	credentials  map[string]string                    // key: gateway:clientId, val: clientSecret
}

func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{
		transactions: make(map[string]interface{}),
		references:   make(map[string]string),
		refunds:      make(map[string][]interface{}),
		tokens:       make(map[string]TokenData),
		credentials:  make(map[string]string),
	}
}

// Helper to partition keys by gateway
func key(gateway, k string) string {
	return fmt.Sprintf("%s:%s", gateway, k)
}

// Credentials
func (s *MemoryStorage) AddCredential(gateway, clientId, clientSecret string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.credentials[key(gateway, clientId)] = clientSecret
}

func (s *MemoryStorage) ValidateCredential(gateway, clientId, clientSecret string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	secret, exists := s.credentials[key(gateway, clientId)]
	if !exists {
		return false
	}
	return secret == clientSecret
}

// Tokens
func (s *MemoryStorage) SaveToken(gateway, token string, expiresIn int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[key(gateway, token)] = TokenData{
		Token:     token,
		ExpiresAt: time.Now().Add(time.Duration(expiresIn) * time.Second),
	}
}

func (s *MemoryStorage) IsTokenValid(gateway, token string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tData, exists := s.tokens[key(gateway, token)]
	if !exists {
		return false
	}
	return time.Now().Before(tData.ExpiresAt)
}

// Transactions
func (s *MemoryStorage) SaveTransaction(gateway string, tid string, ref string, t interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	kRef := key(gateway, ref)
	kTid := key(gateway, tid)

	if ref != "" {
		if _, exists := s.references[kRef]; exists {
			return errors.New("reference already exists")
		}
		s.references[kRef] = tid
	}
	s.transactions[kTid] = t
	return nil
}

func (s *MemoryStorage) GetTransactionByTid(gateway, tid string) (interface{}, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	t, exists := s.transactions[key(gateway, tid)]
	return t, exists
}

func (s *MemoryStorage) GetTransactionByReference(gateway, ref string) (interface{}, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	tid, exists := s.references[key(gateway, ref)]
	if !exists {
		return nil, false
	}
	t, exists := s.transactions[key(gateway, tid)]
	return t, exists
}

func (s *MemoryStorage) UpdateTransaction(gateway, tid string, updated interface{}) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kTid := key(gateway, tid)
	if _, exists := s.transactions[kTid]; !exists {
		return errors.New("transaction not found")
	}
	s.transactions[kTid] = updated
	return nil
}

// Refunds
func (s *MemoryStorage) SaveRefund(gateway, tid string, r interface{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	kTid := key(gateway, tid)
	s.refunds[kTid] = append(s.refunds[kTid], r)
}

func (s *MemoryStorage) GetRefunds(gateway, tid string) []interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.refunds[key(gateway, tid)]
}
