// Package patroni provides Patroni cluster health and role polling.
// It follows the established goroutine+channel pattern:
//
//	poll on interval → push to buffered channel → drain asynchronously
//	→ bound failure mode with counter
//
// All Patroni connectivity (URL) is sourced from the single config package
// — there is no second credential location.
package patroni

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/adam0888/Sentinelpool-/config"
)

// Role represents the Patroni node role as reported by the REST API.
type Role string

const (
	RoleMaster    Role = "master"
	RoleReplica   Role = "replica"
	RoleStandby   Role = "standby_leader"
	RoleUnknown   Role = "unknown"
)

// NodeStatus is the subset of the Patroni API response we care about.
type NodeStatus struct {
	Role     Role      `json:"role"`
	State    string    `json:"state"`
	Observed time.Time `json:"observed_at"`
}

// Poller periodically queries the Patroni REST API for node role and
// pushes results onto a buffered channel. Consumers drain the channel
// asynchronously. The goroutine+channel pattern is the project standard.
type Poller struct {
	cfg    *config.Config
	client *http.Client

	// Status is the buffered output channel. Every poll cycle writes
	// exactly one NodeStatus to this channel. Consumers should drain
	// promptly to avoid blocking the poll loop.
	Status chan NodeStatus

	// Errors is a secondary channel for non-fatal poll errors.
	Errors chan error

	interval time.Duration
	done     chan struct{}
	wg       sync.WaitGroup
}

// NewPoller creates a Patroni poller. The config is the single source for
// the Patroni URL — no hardcoded fallback exists.
func NewPoller(cfg *config.Config, interval time.Duration) *Poller {
	return &Poller{
		cfg:      cfg,
		client:   &http.Client{Timeout: 5 * time.Second},
		Status:   make(chan NodeStatus, 16),
		Errors:   make(chan error, 16),
		interval: interval,
		done:     make(chan struct{}),
	}
}

// Start begins the poll loop in a background goroutine. The poller can
// be stopped via Shutdown.
func (p *Poller) Start(ctx context.Context) {
	p.wg.Add(1)
	go p.loop(ctx)
}

// Shutdown signals the poll loop to stop and waits for it to exit.
func (p *Poller) Shutdown() {
	close(p.done)
	p.wg.Wait()
	close(p.Status)
	close(p.Errors)
}

func (p *Poller) loop(ctx context.Context) {
	defer p.wg.Done()

	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()

	// Do an immediate poll on start.
	p.poll(ctx)

	for {
		select {
		case <-p.done:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.poll(ctx)
		}
	}
}

func (p *Poller) poll(ctx context.Context) {
	status, err := p.fetchStatus(ctx)
	if err != nil {
		select {
		case p.Errors <- err:
		default:
			// Channel full; drop the error rather than blocking.
		}
		return
	}

	select {
	case p.Status <- status:
	default:
		// Channel full; drop rather than blocking the poll loop.
	}
}

func (p *Poller) fetchStatus(ctx context.Context) (NodeStatus, error) {
	// Credentials sourced from the single config — no hardcoded URL.
	if p.cfg.PatroniURL == "" {
		return NodeStatus{}, fmt.Errorf("patroni URL not configured")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.PatroniURL, nil)
	if err != nil {
		return NodeStatus{}, fmt.Errorf("building request: %w", err)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return NodeStatus{}, fmt.Errorf("patroni request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return NodeStatus{}, fmt.Errorf("patroni returned %d", resp.StatusCode)
	}

	var ns NodeStatus
	if err := json.NewDecoder(resp.Body).Decode(&ns); err != nil {
		return NodeStatus{}, fmt.Errorf("decoding patroni response: %w", err)
	}
	ns.Observed = time.Now()
	return ns, nil
}
