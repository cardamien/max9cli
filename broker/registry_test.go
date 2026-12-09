package broker

import (
	"testing"
)

func TestRegisterExclusive(t *testing.T) {
	r := NewRegistry()
	err := r.Register("agent-1", "sess_1", "exclusive", "Foo.maxpat", nil, nil)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	if !r.HasScope("agent-1", "Foo.maxpat") {
		t.Error("agent-1 should have scope on Foo.maxpat")
	}
}

func TestExclusiveConflict(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("agent-1", "sess_1", "exclusive", "Foo.maxpat", nil, nil)
	err := r.Register("agent-2", "sess_2", "exclusive", "Foo.maxpat", nil, nil)
	if err == nil {
		t.Error("should reject second exclusive registration")
	}
}

func TestSharedMultiple(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("agent-1", "sess_1", "shared", "Foo.maxpat", nil, nil)
	err := r.Register("agent-2", "sess_2", "shared", "Foo.maxpat", nil, nil)
	if err != nil {
		t.Errorf("shared should allow multiple: %v", err)
	}
}

func TestSharedAfterExclusive(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("agent-1", "sess_1", "exclusive", "Foo.maxpat", nil, nil)
	err := r.Register("agent-2", "sess_2", "shared", "Foo.maxpat", nil, nil)
	if err == nil {
		t.Error("should reject shared on exclusively-claimed patcher")
	}
}

func TestReadonlyNoConflict(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("agent-1", "sess_1", "exclusive", "Foo.maxpat", nil, nil)
	err := r.Register("agent-2", "sess_2", "readonly", "Foo.maxpat", nil, nil)
	if err != nil {
		t.Errorf("readonly should never conflict: %v", err)
	}
}

func TestDeregister(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("agent-1", "sess_1", "exclusive", "Foo.maxpat", nil, nil)
	r.Deregister("agent-1")
	if r.HasScope("agent-1", "Foo.maxpat") {
		t.Error("scope should be released after deregister")
	}
	err := r.Register("agent-2", "sess_2", "exclusive", "Foo.maxpat", nil, nil)
	if err != nil {
		t.Errorf("should succeed after deregister: %v", err)
	}
}

func TestSubtreeInheritance(t *testing.T) {
	r := NewRegistry()
	tree := []string{"Foo.maxpat", "Foo.maxpat/gen~", "Foo.maxpat/poly~"}
	_ = r.Register("agent-1", "sess_1", "exclusive", "Foo.maxpat", tree, nil)

	if !r.HasScope("agent-1", "Foo.maxpat/gen~") {
		t.Error("should inherit scope on subpatcher")
	}
	if !r.HasScope("agent-1", "Foo.maxpat/poly~") {
		t.Error("should inherit scope on poly~ subpatcher")
	}
	if r.HasScope("agent-1", "Bar.maxpat") {
		t.Error("should not have scope on unrelated patcher")
	}
}

func TestScopeEnforcementReadonly(t *testing.T) {
	r := NewRegistry()
	_ = r.Register("agent-1", "sess_1", "readonly", "Foo.maxpat", nil, nil)
	if r.CanMutate("agent-1", "Foo.maxpat") {
		t.Error("readonly agent should not be able to mutate")
	}
}

func TestZoneOverlapRejected(t *testing.T) {
	r := NewRegistry()
	zone1 := &Zone{X: 0, Y: 0, Width: 500, Height: 500}
	zone2 := &Zone{X: 200, Y: 200, Width: 500, Height: 500} // overlaps
	zone3 := &Zone{X: 600, Y: 0, Width: 400, Height: 500}   // no overlap

	_ = r.Register("agent-1", "sess_1", "shared", "Foo.maxpat", nil, zone1)
	err := r.Register("agent-2", "sess_2", "shared", "Foo.maxpat", nil, zone2)
	if err == nil {
		t.Error("should reject overlapping zones")
	}
	err = r.Register("agent-3", "sess_3", "shared", "Foo.maxpat", nil, zone3)
	if err != nil {
		t.Errorf("non-overlapping zone should succeed: %v", err)
	}
}
