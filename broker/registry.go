package broker

import (
	"fmt"
	"net"
	"sync"
)

// Registry manages agent registrations and scope enforcement.
type Registry struct {
	mu     sync.RWMutex
	agents map[string]*RegistryEntry
}

// RegistryEntry is one agent's registration.
type RegistryEntry struct {
	AgentID      string
	SessionID    string
	ScopeMode    string
	PatcherScope string
	PatcherTree  []string
	Zone         *Zone
	Conn         net.Conn
}

func NewRegistry() *Registry {
	return &Registry{agents: make(map[string]*RegistryEntry)}
}

// Register adds an agent to the registry, validating scope and zone conflicts.
// Returns the resulting PatcherTree on success.
func (r *Registry) Register(agentID, sessionID, scopeMode, patcherScope string, patcherTree []string, zone *Zone) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if scopeMode != "readonly" {
		for _, existing := range r.agents {
			if existing.AgentID == agentID {
				continue // re-registering replaces this agent's own entry; it cannot conflict with itself
			}
			if existing.ScopeMode == "readonly" {
				// readonly coexists with any mode (rules/broker.md), whichever registers first: a readonly
				// agent used to count as a shared one here and blocked a later exclusive claim.
				continue
			}
			if !patchersOverlap(existing.PatcherScope, existing.PatcherTree, patcherScope, patcherTree) {
				continue
			}
			if existing.ScopeMode == "exclusive" {
				return fmt.Errorf("patcher %s already claimed exclusively by agent %s", patcherScope, existing.AgentID)
			}
			if scopeMode == "exclusive" {
				return fmt.Errorf("patcher %s already has shared agents, cannot claim exclusive", patcherScope)
			}
			// Both shared — check zone overlap
			if zone != nil && existing.Zone != nil && zonesOverlap(zone, existing.Zone) {
				return fmt.Errorf("zone overlaps with agent %s", existing.AgentID)
			}
		}
	}

	if patcherTree == nil {
		patcherTree = []string{patcherScope}
	}

	r.agents[agentID] = &RegistryEntry{
		AgentID:      agentID,
		SessionID:    sessionID,
		ScopeMode:    scopeMode,
		PatcherScope: patcherScope,
		PatcherTree:  patcherTree,
		Zone:         zone,
	}
	return nil
}

// Deregister removes an agent from the registry, releasing its scope.
func (r *Registry) Deregister(agentID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.agents, agentID)
}

// HasScope reports whether agentID has any scope covering patcher.
func (r *Registry) HasScope(agentID, patcher string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.agents[agentID]
	if !ok {
		return false
	}
	for _, p := range entry.PatcherTree {
		if p == patcher {
			return true
		}
	}
	return false
}

// CanMutate reports whether agentID is allowed to mutate patcher (i.e., not readonly).
func (r *Registry) CanMutate(agentID, patcher string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.agents[agentID]
	if !ok {
		return false
	}
	if entry.ScopeMode == "readonly" {
		return false
	}
	for _, p := range entry.PatcherTree {
		if p == patcher {
			return true
		}
	}
	return false
}

// PatcherTree returns the patcher tree for an agent, or nil if not registered.
func (r *Registry) PatcherTree(agentID string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	entry, ok := r.agents[agentID]
	if !ok {
		return nil
	}
	return append([]string(nil), entry.PatcherTree...) // a copy: callers read it outside the lock
}

func patchersOverlap(scope1 string, tree1 []string, scope2 string, tree2 []string) bool {
	if scope1 == scope2 {
		return true
	}
	for _, p := range tree1 {
		if p == scope2 {
			return true
		}
	}
	for _, p := range tree2 {
		if p == scope1 {
			return true
		}
	}
	return false
}

func zonesOverlap(a, b *Zone) bool {
	if a.X >= b.X+b.Width || b.X >= a.X+a.Width {
		return false
	}
	if a.Y >= b.Y+b.Height || b.Y >= a.Y+a.Height {
		return false
	}
	return true
}
