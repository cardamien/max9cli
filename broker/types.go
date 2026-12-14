// broker/types.go
package broker

import (
	"net"
	"sync"
	"time"
)

// BrokerMessage is the envelope for all broker-level messages (not forwarded to Max).
type BrokerMessage struct {
	Type    string `json:"type"` // register, deregister, register_ack, tx_begin, tx_end, broker_status, ping
	AgentID string `json:"agent_id,omitempty"`
	// Registration fields
	SessionID    string `json:"session_id,omitempty"`
	ScopeMode    string `json:"scope_mode,omitempty"` // exclusive, shared, readonly
	PatcherScope string `json:"patcher_scope,omitempty"`
	Zone         *Zone  `json:"zone,omitempty"`
	// Transaction fields
	Patcher string `json:"patcher,omitempty"`
	// Response fields
	Success     bool     `json:"success"`
	Error       string   `json:"error,omitempty"`
	PatcherTree []string `json:"patcher_tree,omitempty"`
	// Status fields
	Status string `json:"status,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// Zone defines a spatial region in patcher coordinates.
type Zone struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// AgentState tracks a connected agent.
type AgentState struct {
	AgentID      string
	SessionID    string
	ScopeMode    string // exclusive, shared, readonly
	PatcherScope string
	PatcherTree  []string
	Zone         *Zone
	Conn         net.Conn
	ConnectedAt  time.Time
}

// Broker is the central coordinator.
type Broker struct {
	mu sync.RWMutex

	// Upstream (agents)
	agents   map[string]*AgentState // keyed by agent_id
	registry *Registry

	// Downstream (Max)
	maxConnMu  sync.Mutex // serializes requests on the health monitor's connection
	socketPath string
	health     *HealthMonitor // guarded by mu; nil before ConnectToMax

	// Transactions (patcher locks; not enforced on forwarded requests)
	txManager *TxManager
	txConns   map[string]net.Conn // agent_id -> the connection that began its open transaction; guarded by mu

	// Config
	listenPath  string                      // the agents' Unix socket
	peerUID     func(net.Conn) (int, error) // the connecting process's uid (peercred_*.go)
	idleTimeout time.Duration

	// Lifecycle
	listener net.Listener // guarded by mu
	done     chan struct{}
	stopOnce sync.Once
}
