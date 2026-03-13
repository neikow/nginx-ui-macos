// Package acl implements IP-based access control for proxy hosts.
// Both whitelist (allow-only) and blacklist (deny-listed) rules are supported.
// CIDR notation is accepted in addition to bare IP addresses.
package acl

import (
	"fmt"
	"net"
	"time"

	"github.com/google/uuid"
	"github.com/neikow/nginx-ui-macos/internal/store"
)

// RuleType indicates whether a rule is an allowlist or a denylist entry.
type RuleType string

const (
	RuleAllow RuleType = "allow"
	RuleDeny  RuleType = "deny"
)

// Rule represents a single IP ACL rule.
type Rule struct {
	ID        string    `json:"id"`
	HostID    string    `json:"host_id"` // empty = global
	CIDR      string    `json:"cidr"`    // e.g. "192.168.1.0/24" or "10.0.0.1"
	Type      RuleType  `json:"type"`    // allow | deny
	Comment   string    `json:"comment"`
	CreatedAt time.Time `json:"created_at"`
}

// Service manages ACL rules in the store.
type Service struct {
	store *store.Store
}

// NewService creates a new ACL Service backed by s.
func NewService(s *store.Store) *Service {
	return &Service{store: s}
}

// Add validates and persists a new rule.
func (svc *Service) Add(hostID, cidr string, ruleType RuleType, comment string) (*Rule, error) {
	if err := validateCIDR(cidr); err != nil {
		return nil, err
	}
	r := &Rule{
		ID:        uuid.NewString(),
		HostID:    hostID,
		CIDR:      cidr,
		Type:      ruleType,
		Comment:   comment,
		CreatedAt: time.Now(),
	}
	return r, svc.store.Put(store.BucketACL, r.ID, r)
}

// Delete removes a rule by ID.
func (svc *Service) Delete(id string) error {
	return svc.store.Delete(store.BucketACL, id)
}

// List returns all ACL rules.
func (svc *Service) List() ([]*Rule, error) {
	raw, err := svc.store.List(store.BucketACL, func() any { return &Rule{} })
	if err != nil {
		return nil, err
	}
	rules := make([]*Rule, 0, len(raw))
	for _, r := range raw {
		rules = append(rules, r.(*Rule))
	}
	return rules, nil
}

// ListForHost returns rules that apply to the given hostID plus global rules.
func (svc *Service) ListForHost(hostID string) ([]*Rule, error) {
	all, err := svc.List()
	if err != nil {
		return nil, err
	}
	var out []*Rule
	for _, r := range all {
		if r.HostID == "" || r.HostID == hostID {
			out = append(out, r)
		}
	}
	return out, nil
}

// Allowed returns true if the given IP address is permitted under the rules
// applicable to hostID.  Deny rules take priority over allow rules when both
// match. If only allow rules exist, any IP not explicitly listed is denied.
func (svc *Service) Allowed(hostID, ipStr string) (bool, error) {
	rules, err := svc.ListForHost(hostID)
	if err != nil {
		return false, err
	}
	if len(rules) == 0 {
		return true, nil // no rules → open
	}

	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false, fmt.Errorf("invalid IP: %q", ipStr)
	}

	hasAllowRules := false
	matchedAllow := false

	for _, r := range rules {
		if r.Type == RuleAllow {
			hasAllowRules = true
		}
		_, network, err := net.ParseCIDR(r.CIDR)
		if err != nil {
			// Try bare IP as /32.
			singleIP := net.ParseIP(r.CIDR)
			if singleIP == nil || !singleIP.Equal(ip) {
				continue
			}
		} else if !network.Contains(ip) {
			continue
		}

		// IP matched this rule.
		if r.Type == RuleDeny {
			return false, nil // explicit deny always wins immediately
		}
		if r.Type == RuleAllow {
			matchedAllow = true
		}
	}

	if matchedAllow {
		return true, nil
	}
	// If there are allow rules but none matched, deny by default (whitelist mode).
	if hasAllowRules {
		return false, nil
	}
	// Only deny rules existed and none matched → allow.
	return true, nil
}

// NginxDirectives returns the nginx allow/deny directives for a host's rules.
func (svc *Service) NginxDirectives(hostID string) ([]string, error) {
	rules, err := svc.ListForHost(hostID)
	if err != nil {
		return nil, err
	}
	directives := make([]string, 0, len(rules)+1)
	for _, r := range rules {
		directives = append(directives, fmt.Sprintf("%s %s;", r.Type, r.CIDR))
	}
	if len(directives) > 0 {
		directives = append(directives, "deny all;")
	}
	return directives, nil
}

// validateCIDR accepts bare IP addresses (converting them to /32 or /128) and
// proper CIDR notation.
func validateCIDR(cidr string) error {
	// Try strict CIDR first.
	if _, _, err := net.ParseCIDR(cidr); err == nil {
		return nil
	}
	// Try bare IP.
	if net.ParseIP(cidr) != nil {
		return nil
	}
	return fmt.Errorf("invalid CIDR/IP: %q", cidr)
}
