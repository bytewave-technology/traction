package flags

import (
	"context"
	"fmt"
	"hash/fnv"
	"strings"
	"sync"

	"github.com/traction-analytics/traction/internal/store"
)

// Evaluator provides sub-millisecond feature flag evaluation backed by an in-memory RWMutex cache.
type Evaluator struct {
	meta         store.MetadataStore
	mu           sync.RWMutex
	flagsByProj  map[string][]store.FeatureFlag
	projByPubKey map[string]*store.Project
}

func NewEvaluator(meta store.MetadataStore) *Evaluator {
	return &Evaluator{
		meta:         meta,
		flagsByProj:  make(map[string][]store.FeatureFlag),
		projByPubKey: make(map[string]*store.Project),
	}
}

func (e *Evaluator) GetProjectByPublicKey(ctx context.Context, publicKey string) (*store.Project, error) {
	e.mu.RLock()
	p, ok := e.projByPubKey[publicKey]
	e.mu.RUnlock()
	if ok {
		return p, nil
	}

	proj, err := e.meta.GetProjectByPublicKey(ctx, publicKey)
	if err != nil {
		return nil, err
	}

	e.mu.Lock()
	e.projByPubKey[publicKey] = proj
	e.mu.Unlock()
	return proj, nil
}

func (e *Evaluator) InvalidateProject(projectID string) {
	e.mu.Lock()
	delete(e.flagsByProj, projectID)
	for k, p := range e.projByPubKey {
		if p.ID == projectID {
			delete(e.projByPubKey, k)
		}
	}
	e.mu.Unlock()
}

func (e *Evaluator) InvalidateFlags(projectID string) {
	e.mu.Lock()
	delete(e.flagsByProj, projectID)
	e.mu.Unlock()
}

func (e *Evaluator) getProjectFlags(ctx context.Context, projectID string) ([]store.FeatureFlag, error) {
	e.mu.RLock()
	list, ok := e.flagsByProj[projectID]
	e.mu.RUnlock()
	if ok {
		return list, nil
	}

	list, err := e.meta.ListFeatureFlags(ctx, projectID)
	if err != nil {
		return nil, err
	}

	e.mu.Lock()
	e.flagsByProj[projectID] = list
	e.mu.Unlock()
	return list, nil
}

func (e *Evaluator) EvaluateAll(ctx context.Context, projectID, distinctID string, props map[string]any) (map[string]bool, error) {
	list, err := e.getProjectFlags(ctx, projectID)
	if err != nil {
		return nil, err
	}

	out := make(map[string]bool, len(list))
	for _, f := range list {
		out[f.Key] = EvaluateFlag(f, distinctID, props)
	}
	return out, nil
}

// EvaluateFlag deterministically evaluates a single feature flag against a distinct_id and user properties.
func EvaluateFlag(f store.FeatureFlag, distinctID string, props map[string]any) bool {
	if !f.Enabled {
		return false
	}

	// If property rules are defined, all rules must match.
	if len(f.Rules) > 0 {
		for _, rule := range f.Rules {
			if !matchRule(rule, props) {
				return false
			}
		}
	}

	if f.RolloutPercentage <= 0 {
		return false
	}
	if f.RolloutPercentage >= 100 {
		return true
	}

	bucket := DeterministicBucket(f.Key, distinctID)
	return bucket < f.RolloutPercentage
}

// DeterministicBucket hashes flagKey + distinctID into a stable 0..99 bucket using FNV-1a 64-bit.
func DeterministicBucket(flagKey, distinctID string) int {
	h := fnv.New64a()
	_, _ = h.Write([]byte(flagKey))
	_, _ = h.Write([]byte(":"))
	_, _ = h.Write([]byte(distinctID))
	return int(h.Sum64() % 100)
}

func matchRule(rule store.FlagRule, props map[string]any) bool {
	if props == nil {
		return false
	}
	raw, exists := props[rule.Property]
	if !exists || raw == nil {
		return false
	}
	actual := fmt.Sprint(raw)
	target := rule.Value

	switch strings.ToLower(strings.TrimSpace(rule.Operator)) {
	case "equals", "eq", "=":
		return actual == target
	case "contains":
		return strings.Contains(actual, target)
	case "ends_with", "endswith":
		return strings.HasSuffix(actual, target)
	default:
		return false
	}
}
