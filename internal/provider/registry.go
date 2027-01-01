package provider

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
)

// ProviderInfo summarizes a registered provider for the /_admin/providers compatibility matrix.
type ProviderInfo struct {
	ID           string                `json:"id"`
	DisplayName  string                `json:"displayName"`
	APIVersion   string                `json:"apiVersion"`
	Auth         AuthSpec              `json:"auth"`
	Policy       domain.ProviderPolicy `json:"policy"`
	Capabilities []Capability          `json:"capabilities"`
	Routes       []RouteBinding        `json:"routes"`
}

// Registry holds all registered gateway adapters keyed by lowercase provider ID.
type Registry struct {
	mu        sync.RWMutex
	providers map[string]Provider
}

func NewRegistry() *Registry {
	return &Registry{
		providers: make(map[string]Provider),
	}
}

func (r *Registry) Register(p Provider) error {
	if p == nil {
		return fmt.Errorf("cannot register nil provider")
	}
	id := strings.ToLower(strings.TrimSpace(p.ID()))
	if id == "" {
		return fmt.Errorf("provider ID cannot be empty")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.providers[id]; exists {
		return fmt.Errorf("provider %q already registered", id)
	}
	r.providers[id] = p
	return nil
}

func (r *Registry) Get(id string) (Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[strings.ToLower(strings.TrimSpace(id))]
	return p, ok
}

func (r *Registry) List() []Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]Provider, 0, len(r.providers))
	for _, p := range r.providers {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID() < out[j].ID()
	})
	return out
}

func (r *Registry) Matrix() []ProviderInfo {
	list := r.List()
	out := make([]ProviderInfo, len(list))
	for i, p := range list {
		out[i] = ProviderInfo{
			ID:           p.ID(),
			DisplayName:  p.DisplayName(),
			APIVersion:   p.APIVersion(),
			Auth:         p.AuthSpec(),
			Policy:       p.Policy(),
			Capabilities: p.Capabilities(),
			Routes:       p.Routes(),
		}
	}
	return out
}
