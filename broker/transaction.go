package broker

import (
	"fmt"
	"sync"
	"time"
)

const DefaultTxTimeout = 30 * time.Second

type TxManager struct {
	mu      sync.Mutex
	locks   map[string]*TxLock // keyed by patcher
	byAgent map[string]string  // agent_id -> patcher
	timeout time.Duration
}

type TxLock struct {
	AgentID   string
	Patcher   string
	StartedAt time.Time
}

func NewTxManager() *TxManager {
	return &TxManager{
		locks:   make(map[string]*TxLock),
		byAgent: make(map[string]string),
		timeout: DefaultTxTimeout,
	}
}

func (tm *TxManager) Begin(agentID, patcher string) error {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.cleanExpiredLocked() // a lock held past the timeout by a live but stuck agent is released here

	if existing, ok := tm.byAgent[agentID]; ok {
		return fmt.Errorf("agent %s already has transaction on %s", agentID, existing)
	}
	if lock, ok := tm.locks[patcher]; ok {
		return fmt.Errorf("patcher %s locked by agent %s", patcher, lock.AgentID)
	}

	tm.locks[patcher] = &TxLock{
		AgentID:   agentID,
		Patcher:   patcher,
		StartedAt: time.Now(),
	}
	tm.byAgent[agentID] = patcher
	return nil
}

func (tm *TxManager) End(agentID string) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if patcher, ok := tm.byAgent[agentID]; ok {
		delete(tm.locks, patcher)
		delete(tm.byAgent, agentID)
	}
}

func (tm *TxManager) IsLocked(patcher string) bool {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.cleanExpiredLocked()
	_, ok := tm.locks[patcher]
	return ok
}

func (tm *TxManager) Owner(patcher string) string {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.cleanExpiredLocked()
	lock, ok := tm.locks[patcher]
	if !ok {
		return ""
	}
	return lock.AgentID
}

func (tm *TxManager) CleanExpired() {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.cleanExpiredLocked()
}

// cleanExpiredLocked releases locks older than the timeout. Callers hold tm.mu.
func (tm *TxManager) cleanExpiredLocked() {
	now := time.Now()
	for patcher, lock := range tm.locks {
		if now.Sub(lock.StartedAt) > tm.timeout {
			delete(tm.byAgent, lock.AgentID)
			delete(tm.locks, patcher)
		}
	}
}

func (tm *TxManager) CleanAgent(agentID string) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if patcher, ok := tm.byAgent[agentID]; ok {
		delete(tm.locks, patcher)
		delete(tm.byAgent, agentID)
	}
}
