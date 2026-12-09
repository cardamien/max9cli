package broker

import (
	"testing"
	"time"
)

func TestTxBeginAndEnd(t *testing.T) {
	tm := NewTxManager()
	err := tm.Begin("agent-1", "Foo.maxpat")
	if err != nil {
		t.Fatalf("tx begin: %v", err)
	}
	if !tm.IsLocked("Foo.maxpat") {
		t.Error("patcher should be locked")
	}
	if tm.Owner("Foo.maxpat") != "agent-1" {
		t.Error("owner should be agent-1")
	}
	tm.End("agent-1")
	if tm.IsLocked("Foo.maxpat") {
		t.Error("patcher should be unlocked after end")
	}
}

func TestTxConflict(t *testing.T) {
	tm := NewTxManager()
	_ = tm.Begin("agent-1", "Foo.maxpat")
	err := tm.Begin("agent-2", "Foo.maxpat")
	if err == nil {
		t.Error("should reject second tx on same patcher")
	}
}

func TestTxNoCrossPatcherBlock(t *testing.T) {
	tm := NewTxManager()
	_ = tm.Begin("agent-1", "Foo.maxpat")
	err := tm.Begin("agent-2", "Bar.maxpat")
	if err != nil {
		t.Errorf("different patcher should not conflict: %v", err)
	}
}

func TestTxTimeout(t *testing.T) {
	tm := NewTxManager()
	tm.timeout = 100 * time.Millisecond
	_ = tm.Begin("agent-1", "Foo.maxpat")

	time.Sleep(200 * time.Millisecond)
	tm.CleanExpired()

	if tm.IsLocked("Foo.maxpat") {
		t.Error("transaction should have expired")
	}
}

func TestTxOnePerAgent(t *testing.T) {
	tm := NewTxManager()
	_ = tm.Begin("agent-1", "Foo.maxpat")
	err := tm.Begin("agent-1", "Bar.maxpat")
	if err == nil {
		t.Error("should reject second tx from same agent")
	}
}

func TestTxCleanupOnAgentDisconnect(t *testing.T) {
	tm := NewTxManager()
	_ = tm.Begin("agent-1", "Foo.maxpat")
	tm.CleanAgent("agent-1")
	if tm.IsLocked("Foo.maxpat") {
		t.Error("tx should be cleaned on agent disconnect")
	}
}
