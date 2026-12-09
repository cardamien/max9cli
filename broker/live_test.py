#!/usr/bin/env python3
"""Live broker test — persistent connections to the broker socket simulating multiple agents."""

import json
import os
import socket
import sys
import time

BROKER_SOCK = os.path.expanduser("~/.max9cli/broker.sock")

def send(sock, msg):
    sock.sendall((json.dumps(msg) + "\n").encode())

def recv(sock, timeout=3):
    sock.settimeout(timeout)
    buf = b""
    while True:
        chunk = sock.recv(4096)
        buf += chunk
        if b"\n" in buf:
            break
    return json.loads(buf.decode().strip())

def connect():
    s = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
    s.connect(BROKER_SOCK)
    return s

def test_exclusive_conflict():
    """Two agents register exclusive on same patcher — second should fail."""
    print("\n=== Test: Exclusive Conflict ===")
    a1 = connect()
    a2 = connect()
    try:
        send(a1, {"type": "register", "agent_id": "a1", "session_id": "s1",
                   "scope_mode": "exclusive", "patcher_scope": "Untitled1"})
        r1 = recv(a1)
        print(f"  agent-1 register: success={r1['success']}")
        assert r1["success"], f"agent-1 should succeed: {r1}"

        send(a2, {"type": "register", "agent_id": "a2", "session_id": "s2",
                   "scope_mode": "exclusive", "patcher_scope": "Untitled1"})
        r2 = recv(a2)
        print(f"  agent-2 register: success={r2['success']}, error={r2.get('error','')}")
        assert not r2["success"], f"agent-2 should be REJECTED but was accepted"
        print("  PASS")
    finally:
        a1.close()
        a2.close()

def test_shared_multiple():
    """Two agents register shared on same patcher — both should succeed."""
    print("\n=== Test: Shared Multiple ===")
    time.sleep(0.5)  # let previous scopes release
    a1 = connect()
    a2 = connect()
    try:
        send(a1, {"type": "register", "agent_id": "a1", "session_id": "s1",
                   "scope_mode": "shared", "patcher_scope": "Untitled1"})
        r1 = recv(a1)
        print(f"  agent-1 register (shared): success={r1['success']}")
        assert r1["success"], f"agent-1 shared should succeed: {r1}"

        send(a2, {"type": "register", "agent_id": "a2", "session_id": "s2",
                   "scope_mode": "shared", "patcher_scope": "Untitled1"})
        r2 = recv(a2)
        print(f"  agent-2 register (shared): success={r2['success']}")
        assert r2["success"], f"agent-2 shared should succeed: {r2}"
        print("  PASS")
    finally:
        a1.close()
        a2.close()

def test_shared_after_exclusive():
    """Shared registration rejected when exclusive exists."""
    print("\n=== Test: Shared After Exclusive ===")
    time.sleep(0.5)
    a1 = connect()
    a2 = connect()
    try:
        send(a1, {"type": "register", "agent_id": "a1", "session_id": "s1",
                   "scope_mode": "exclusive", "patcher_scope": "Untitled1"})
        r1 = recv(a1)
        print(f"  agent-1 register (exclusive): success={r1['success']}")
        assert r1["success"]

        send(a2, {"type": "register", "agent_id": "a2", "session_id": "s2",
                   "scope_mode": "shared", "patcher_scope": "Untitled1"})
        r2 = recv(a2)
        print(f"  agent-2 register (shared): success={r2['success']}, error={r2.get('error','')}")
        assert not r2["success"], f"shared after exclusive should be REJECTED"
        print("  PASS")
    finally:
        a1.close()
        a2.close()

def test_readonly_no_conflict():
    """Readonly never conflicts."""
    print("\n=== Test: Readonly No Conflict ===")
    time.sleep(0.5)
    a1 = connect()
    a2 = connect()
    try:
        send(a1, {"type": "register", "agent_id": "a1", "session_id": "s1",
                   "scope_mode": "exclusive", "patcher_scope": "Untitled1"})
        r1 = recv(a1)
        assert r1["success"]

        send(a2, {"type": "register", "agent_id": "a2", "session_id": "s2",
                   "scope_mode": "readonly", "patcher_scope": "Untitled1"})
        r2 = recv(a2)
        print(f"  agent-2 register (readonly): success={r2['success']}")
        assert r2["success"], f"readonly should ALWAYS succeed: {r2}"
        print("  PASS")
    finally:
        a1.close()
        a2.close()

def test_request_through_broker():
    """Send a Max request through the broker and get a response."""
    print("\n=== Test: Request Routing Through Broker ===")
    time.sleep(0.5)
    a1 = connect()
    try:
        send(a1, {"type": "register", "agent_id": "a1", "session_id": "s1",
                   "scope_mode": "exclusive", "patcher_scope": "Untitled1"})
        r1 = recv(a1)
        assert r1["success"]

        # Send a list_objects request
        send(a1, {"id": "req-001", "session_id": "s1", "action": "list_open_patchers", "params": {}})
        resp = recv(a1, timeout=5)
        print(f"  list_open_patchers response: success={resp.get('success')}")
        result = resp.get('result', [])
        if isinstance(result, list):
            print(f"  patchers returned: {len(result)}")
        else:
            print(f"  result: {result}")
        assert resp.get("success"), f"Max request should succeed: {resp}"
        print("  PASS")
    finally:
        a1.close()

def test_transaction_serialization():
    """Two shared agents — tx blocks should serialize access."""
    print("\n=== Test: Transaction Serialization ===")
    time.sleep(0.5)
    a1 = connect()
    a2 = connect()
    try:
        # Both register shared
        send(a1, {"type": "register", "agent_id": "a1", "session_id": "s1",
                   "scope_mode": "shared", "patcher_scope": "Untitled1"})
        r1 = recv(a1)
        assert r1["success"]

        send(a2, {"type": "register", "agent_id": "a2", "session_id": "s2",
                   "scope_mode": "shared", "patcher_scope": "Untitled1"})
        r2 = recv(a2)
        assert r2["success"]

        # Agent-1 begins transaction
        send(a1, {"type": "tx_begin", "agent_id": "a1", "patcher": "Untitled1"})
        tx_ack = recv(a1)
        print(f"  agent-1 tx_begin: success={tx_ack.get('success')}")
        assert tx_ack.get("success"), f"tx_begin should succeed: {tx_ack}"

        # Agent-1 sends a request inside tx — should work
        send(a1, {"id": "tx-req-1", "session_id": "s1", "action": "list_open_patchers", "params": {}})
        tx_resp = recv(a1, timeout=5)
        print(f"  agent-1 request inside tx: success={tx_resp.get('success')}")
        assert tx_resp.get("success")

        # Agent-1 ends transaction
        send(a1, {"type": "tx_end", "agent_id": "a1"})
        tx_end_ack = recv(a1)
        print(f"  agent-1 tx_end: success={tx_end_ack.get('success')}")
        assert tx_end_ack.get("success"), f"tx_end should succeed: {tx_end_ack}"
        print("  PASS")
    finally:
        a1.close()
        a2.close()

def test_deregister():
    """Clean deregistration releases scope."""
    print("\n=== Test: Clean Deregistration ===")
    time.sleep(0.5)
    a1 = connect()
    a2 = connect()
    try:
        send(a1, {"type": "register", "agent_id": "a1", "session_id": "s1",
                   "scope_mode": "exclusive", "patcher_scope": "Untitled1"})
        r1 = recv(a1)
        assert r1["success"]

        # Deregister agent-1
        send(a1, {"type": "deregister", "agent_id": "a1"})
        dr = recv(a1)
        print(f"  agent-1 deregister: success={dr['success']}")
        assert dr["success"]

        # Now agent-2 should be able to register exclusive
        send(a2, {"type": "register", "agent_id": "a2", "session_id": "s2",
                   "scope_mode": "exclusive", "patcher_scope": "Untitled1"})
        r2 = recv(a2)
        print(f"  agent-2 register after deregister: success={r2['success']}")
        assert r2["success"], f"should succeed after deregister: {r2}"
        print("  PASS")
    finally:
        a1.close()
        a2.close()

if __name__ == "__main__":
    print("=== Broker Live Test Suite ===")
    print(f"Target: {BROKER_SOCK}")

    tests = [
        test_exclusive_conflict,
        test_shared_multiple,
        test_shared_after_exclusive,
        test_readonly_no_conflict,
        test_request_through_broker,
        test_transaction_serialization,
        test_deregister,
    ]

    passed = 0
    failed = 0
    for t in tests:
        try:
            t()
            passed += 1
        except Exception as e:
            print(f"  FAIL: {e}")
            failed += 1

    print(f"\n=== Results: {passed} passed, {failed} failed ===")
    sys.exit(1 if failed else 0)
