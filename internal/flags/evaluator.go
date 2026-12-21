package flags

import (
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/traction-analytics/traction/internal/store"
)

// EvalContext holds all user, group, and cohort information for evaluating a flag.
type EvalContext struct {
	DistinctID string                    `json:"distinct_id"`
	Properties map[string]any            `json:"properties"`
	Groups     map[string]map[string]any `json:"groups,omitempty"`     // groupType -> properties (incl. group_key)
	CohortIDs  map[string]bool           `json:"cohort_ids,omitempty"` // pre-resolved cohort membership
}

// EvalTraceStep describes a single step executed during evaluation (for Playground/Debugger).
type EvalTraceStep struct {
	Stage   string `json:"stage"`
	Detail  string `json:"detail"`
	Matched bool   `json:"matched"`
}

// EvaluationResult is the rich LaunchDarkly/GrowthBook/Statsig-style evaluation outcome.
type EvaluationResult struct {
	FlagKey   string          `json:"flag_key"`
	FlagType  string          `json:"flag_type"`
	Enabled   bool            `json:"enabled"`
	Variant   string          `json:"variant"`
	Value     any             `json:"value"`
	Payload   any             `json:"payload,omitempty"`
	Reason    string          `json:"reason"` // DISABLED, PREREQUISITE_FAILED, OVERRIDE, RULE_MATCH, DEFAULT_ROLLOUT, NAMESPACE_EXCLUDED, NOT_IN_ROLLOUT
	RuleIndex int             `json:"rule_index,omitempty"`
	BucketBps int             `json:"bucket_bps"`
	HashAttr  string          `json:"hash_attribute"`
	HashVal   string          `json:"hash_value"`
	Version   int             `json:"version"`
	Trace     []EvalTraceStep `json:"trace,omitempty"`
}

// DeterministicBucketBps hashes salt + flagKey + unitValue into a stable 0..9999 bucket (0.01% precision).
func DeterministicBucketBps(salt, flagKey, unitValue string) int {
	h := fnv.New64a()
	if salt != "" {
		_, _ = h.Write([]byte(salt))
		_, _ = h.Write([]byte(":"))
	}
	_, _ = h.Write([]byte(flagKey))
	_, _ = h.Write([]byte(":"))
	_, _ = h.Write([]byte(unitValue))
	return int(h.Sum64() % 10000)
}

// Evaluator serves flag definitions per environment from memory, loading an
// environment from the store the first time it is asked for.
type Evaluator struct {
	store store.FlagStore
}

func NewEvaluator(flagStore store.FlagStore) *Evaluator {
	return &Evaluator{store: flagStore}
}

type envCacheEntry struct {
	bundle *store.FlagDefinitionsBundle
}

var (
	envCacheMu sync.RWMutex
	envCache   = map[string]*envCacheEntry{}
)

// InvalidateEnvironment drops the cached definitions of an environment.
func InvalidateEnvironment(envID string) {
	envCacheMu.Lock()
	delete(envCache, envID)
	envCacheMu.Unlock()
}

// InvalidateAll drops every cached environment (after a segment or cohort
// changes, for instance).
func InvalidateAll() {
	envCacheMu.Lock()
	envCache = map[string]*envCacheEntry{}
	envCacheMu.Unlock()
}

func (e *Evaluator) LoadEnvBundle(ctx context.Context, envID string) (*store.FlagDefinitionsBundle, error) {
	envCacheMu.RLock()
	entry, ok := envCache[envID]
	envCacheMu.RUnlock()
	if ok && entry.bundle != nil {
		return entry.bundle, nil
	}
	bundle, err := e.store.BuildDefinitionsBundle(ctx, envID)
	if err != nil {
		return nil, err
	}
	envCacheMu.Lock()
	envCache[envID] = &envCacheEntry{bundle: bundle}
	envCacheMu.Unlock()
	return bundle, nil
}

// EvaluateAll evaluates every active flag in an environment bundle.
func EvaluateAll(bundle *store.FlagDefinitionsBundle, ec EvalContext, includeTrace bool) map[string]EvaluationResult {
	flagMap := make(map[string]store.FeatureFlag, len(bundle.Flags))
	for _, f := range bundle.Flags {
		flagMap[f.Key] = f
	}
	out := make(map[string]EvaluationResult, len(bundle.Flags))
	for _, f := range bundle.Flags {
		out[f.Key] = EvaluateFlag(f, flagMap, bundle.Segments, ec, nil, includeTrace)
	}
	return out
}

// EvaluateFlag executes the deterministic LaunchDarkly/GrowthBook/Unleash evaluation pipeline:
// DISABLED -> PREREQUISITE -> OVERRIDE -> NAMESPACE -> RULES (OR/AND) -> DEFAULT ROLLOUT.
func EvaluateFlag(
	f store.FeatureFlag,
	allFlags map[string]store.FeatureFlag,
	segments map[string]store.FlagSegment,
	ec EvalContext,
	visited map[string]bool,
	includeTrace bool,
) EvaluationResult {
	cfg := f.Config
	res := EvaluationResult{
		FlagKey:   f.Key,
		FlagType:  f.Type,
		HashAttr:  firstNonEmpty(f.HashAttribute, "distinct_id"),
		RuleIndex: -1,
	}
	if cfg != nil {
		res.Version = cfg.Version
	}

	addTrace := func(stage, detail string, matched bool) {
		if includeTrace {
			res.Trace = append(res.Trace, EvalTraceStep{Stage: stage, Detail: detail, Matched: matched})
		}
	}

	hashVal := resolveHashValue(res.HashAttr, ec)
	res.HashVal = hashVal
	res.BucketBps = DeterministicBucketBps(f.Salt, f.Key, hashVal)

	if cfg == nil || !cfg.Enabled {
		addTrace("enabled", "Flag is disabled in this environment", false)
		return applyVariant(res, f, offVariantKey(f, cfg), "DISABLED", false)
	}
	addTrace("enabled", "Flag is enabled", true)

	// Cycle-safe prerequisite check.
	if len(cfg.Prerequisites) > 0 {
		if visited == nil {
			visited = map[string]bool{}
		}
		visited[f.Key] = true
		for _, pre := range cfg.Prerequisites {
			if visited[pre.FlagKey] {
				addTrace("prerequisite", fmt.Sprintf("Circular dependency detected on %q", pre.FlagKey), false)
				return applyVariant(res, f, offVariantKey(f, cfg), "PREREQUISITE_FAILED", false)
			}
			pf, ok := allFlags[pre.FlagKey]
			if !ok {
				addTrace("prerequisite", fmt.Sprintf("Prerequisite flag %q not found", pre.FlagKey), false)
				return applyVariant(res, f, offVariantKey(f, cfg), "PREREQUISITE_FAILED", false)
			}
			pRes := EvaluateFlag(pf, allFlags, segments, ec, visited, false)
			pass := pRes.Enabled
			if pre.VariantKey != "" {
				pass = pRes.Variant == pre.VariantKey
			}
			if !pass {
				addTrace("prerequisite", fmt.Sprintf("Flag %q returned %q (expected %q)", pre.FlagKey, pRes.Variant, firstNonEmpty(pre.VariantKey, "enabled")), false)
				return applyVariant(res, f, offVariantKey(f, cfg), "PREREQUISITE_FAILED", false)
			}
			addTrace("prerequisite", fmt.Sprintf("Flag %q matched %q", pre.FlagKey, pRes.Variant), true)
		}
	}

	// Individual overrides take priority over targeting rules.
	for _, ov := range cfg.Overrides {
		attr := firstNonEmpty(ov.Attribute, "distinct_id")
		actual := resolveHashValue(attr, ec)
		if actual != "" && actual == ov.Value {
			addTrace("override", fmt.Sprintf("Override matched %s == %q -> %q", attr, ov.Value, ov.VariantKey), true)
			return applyVariant(res, f, ov.VariantKey, "OVERRIDE", true)
		}
	}
	if len(cfg.Overrides) > 0 {
		addTrace("override", "No individual overrides matched", false)
	}

	// Mutual exclusion namespace range (if an experiment holds a slice of a namespace).
	if f.NamespaceID != "" && f.NamespaceRange != nil {
		startBps, endBps := f.NamespaceRange[0], f.NamespaceRange[1]
		if endBps > startBps && (startBps > 0 || endBps < 10000) {
			nsKey := firstNonEmpty(f.NamespaceKey, f.NamespaceID)
			nsBucket := DeterministicBucketBps("ns:"+f.NamespaceID, nsKey, hashVal)
			if nsBucket < startBps || nsBucket >= endBps {
				addTrace("namespace", fmt.Sprintf("Bucket %d outside [%d, %d) in namespace %q", nsBucket, startBps, endBps, nsKey), false)
				return applyVariant(res, f, offVariantKey(f, cfg), "NAMESPACE_EXCLUDED", false)
			}
			addTrace("namespace", fmt.Sprintf("Bucket %d inside [%d, %d) in namespace %q", nsBucket, startBps, endBps, nsKey), true)
		}
	}

	// Targeting rules (first matching rule wins).
	for idx, rule := range cfg.Rules {
		if matchRuleGroup(rule, ec, segments) {
			res.RuleIndex = idx
			addTrace("rule", fmt.Sprintf("Rule #%d (%s) matched", idx+1, firstNonEmpty(rule.Description, "targeting")), true)
			if len(rule.Weights) > 0 {
				vk, in := pickWeightedVariant(rule.Weights, res.BucketBps, offVariantKey(f, cfg))
				addTrace("bucket", fmt.Sprintf("Bucket %d/10000 selected variant %q", res.BucketBps, vk), in)
				return applyVariant(res, f, vk, rolloutReason("RULE_MATCH", in), vk != offVariantKey(f, cfg))
			}
			rolloutBps := rule.RolloutBps
			if rolloutBps <= 0 {
				// Treat unspecified rollout with explicit variant as 100%.
				if rule.VariantKey != "" {
					rolloutBps = 10000
				}
			}
			if rolloutBps >= 10000 || res.BucketBps < rolloutBps {
				vk := firstNonEmpty(rule.VariantKey, defaultVariantKey(f, cfg))
				addTrace("bucket", fmt.Sprintf("Bucket %d < %d bps -> %q", res.BucketBps, rolloutBps, vk), true)
				return applyVariant(res, f, vk, "RULE_MATCH", vk != offVariantKey(f, cfg))
			}
			addTrace("bucket", fmt.Sprintf("Bucket %d >= %d bps -> off variant", res.BucketBps, rolloutBps), false)
			return applyVariant(res, f, offVariantKey(f, cfg), rolloutReason("RULE_MATCH", rolloutBps > 0), false)
		}
		addTrace("rule", fmt.Sprintf("Rule #%d did not match", idx+1), false)
	}

	// Default / fallthrough rollout.
	if len(cfg.DefaultWeights) > 0 {
		vk, in := pickWeightedVariant(cfg.DefaultWeights, res.BucketBps, offVariantKey(f, cfg))
		addTrace("default", fmt.Sprintf("Weighted rollout bucket %d/10000 -> %q", res.BucketBps, vk), in)
		return applyVariant(res, f, vk, rolloutReason("DEFAULT_ROLLOUT", in), vk != offVariantKey(f, cfg))
	}
	if cfg.RolloutBps >= 10000 {
		vk := defaultVariantKey(f, cfg)
		addTrace("default", fmt.Sprintf("100%% default rollout -> %q", vk), true)
		return applyVariant(res, f, vk, "DEFAULT_ROLLOUT", vk != offVariantKey(f, cfg))
	}
	if cfg.RolloutBps > 0 && res.BucketBps < cfg.RolloutBps {
		vk := defaultVariantKey(f, cfg)
		addTrace("default", fmt.Sprintf("Rollout bucket %d < %d bps -> %q", res.BucketBps, cfg.RolloutBps, vk), true)
		return applyVariant(res, f, vk, "DEFAULT_ROLLOUT", vk != offVariantKey(f, cfg))
	}
	addTrace("default", fmt.Sprintf("Rollout bucket %d >= %d bps -> off variant", res.BucketBps, cfg.RolloutBps), false)
	return applyVariant(res, f, offVariantKey(f, cfg), rolloutReason("DEFAULT_ROLLOUT", cfg.RolloutBps > 0), false)
}

// rolloutReason tells who drew the off variant from who took no part in the
// draw: the first are an experiment's control, the second don't count in it.
func rolloutReason(reason string, in bool) string {
	if !in {
		return "NOT_IN_ROLLOUT"
	}
	return reason
}

func applyVariant(res EvaluationResult, f store.FeatureFlag, variantKey, reason string, enabled bool) EvaluationResult {
	res.Variant = variantKey
	res.Reason = reason
	res.Enabled = enabled
	for _, v := range f.Variants {
		if v.Key == variantKey {
			res.Value = v.Value
			res.Payload = v.Payload
			if f.Type == store.FlagTypeBoolean {
				if b, ok := v.Value.(bool); ok {
					res.Enabled = b
				}
			}
			return res
		}
	}
	// Fallback for boolean flags with default true/false keys.
	if f.Type == store.FlagTypeBoolean {
		b := variantKey == "true" || variantKey == "on"
		res.Value = b
		res.Enabled = b
	} else {
		res.Value = variantKey
	}
	return res
}

func pickWeightedVariant(weights map[string]int, bucketBps int, fallback string) (string, bool) {
	keys := make([]string, 0, len(weights))
	for k := range weights {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	cum := 0
	for _, k := range keys {
		w := weights[k]
		if w <= 0 {
			continue
		}
		cum += w
		if bucketBps < cum {
			return k, true
		}
	}
	return fallback, false
}

func resolveHashValue(attr string, ec EvalContext) string {
	attr = strings.TrimSpace(attr)
	if attr == "" || attr == "distinct_id" {
		return ec.DistinctID
	}
	if strings.HasPrefix(attr, "group:") {
		parts := strings.SplitN(strings.TrimPrefix(attr, "group:"), ".", 2)
		if gProps, ok := ec.Groups[parts[0]]; ok {
			prop := "group_key"
			if len(parts) == 2 {
				prop = parts[1]
			}
			if v, ok := gProps[prop]; ok && v != nil {
				return fmt.Sprint(v)
			}
		}
		return ""
	}
	if ec.Properties != nil {
		if v, ok := ec.Properties[attr]; ok && v != nil {
			return fmt.Sprint(v)
		}
	}
	return ""
}

func matchRuleGroup(rule store.FlagRuleGroup, ec EvalContext, segments map[string]store.FlagSegment) bool {
	if len(rule.OrGroups) > 0 {
		for _, grp := range rule.OrGroups {
			if matchAllConditions(grp, ec, segments) {
				return true
			}
		}
		return false
	}
	return matchAllConditions(rule.Conditions, ec, segments)
}

func matchAllConditions(conds []store.FlagCondition, ec EvalContext, segments map[string]store.FlagSegment) bool {
	if len(conds) == 0 {
		return true
	}
	for _, c := range conds {
		if !matchCondition(c, ec, segments) {
			return false
		}
	}
	return true
}

func matchCondition(c store.FlagCondition, ec EvalContext, segments map[string]store.FlagSegment) bool {
	op := strings.ToLower(strings.TrimSpace(c.Operator))

	switch op {
	case "in_segment":
		segKey := fmt.Sprint(c.Value)
		seg, ok := segments[segKey]
		if !ok {
			return false
		}
		return matchSegment(seg, ec, segments)
	case "not_in_segment":
		segKey := fmt.Sprint(c.Value)
		seg, ok := segments[segKey]
		if !ok {
			return true
		}
		return !matchSegment(seg, ec, segments)
	case "in_cohort":
		cid := fmt.Sprint(c.Value)
		return ec.CohortIDs != nil && ec.CohortIDs[cid]
	case "not_in_cohort":
		cid := fmt.Sprint(c.Value)
		return ec.CohortIDs == nil || !ec.CohortIDs[cid]
	case "in_group":
		return ec.Groups != nil && ec.Groups[fmt.Sprint(c.Value)] != nil
	}

	var raw any
	var exists bool
	if strings.HasPrefix(c.Source, "group:") {
		gType := strings.TrimPrefix(c.Source, "group:")
		if gm, ok := ec.Groups[gType]; ok {
			raw, exists = gm[c.Property]
		}
	} else if c.Property == "distinct_id" {
		raw = ec.DistinctID
		exists = ec.DistinctID != ""
	} else if ec.Properties != nil {
		raw, exists = ec.Properties[c.Property]
	}

	switch op {
	case "exists":
		return exists && raw != nil && fmt.Sprint(raw) != ""
	case "not_exists":
		return !exists || raw == nil || fmt.Sprint(raw) == ""
	case "is_true":
		return exists && isTruthy(raw)
	case "is_false":
		return exists && !isTruthy(raw)
	}

	if !exists || raw == nil {
		return op == "not_equals" || op == "neq" || op == "not_contains" || op == "not_in"
	}

	actual := fmt.Sprint(raw)
	target := fmt.Sprint(c.Value)

	switch op {
	case "equals", "eq", "=":
		return actual == target
	case "not_equals", "neq", "!=":
		return actual != target
	case "contains":
		return strings.Contains(actual, target)
	case "not_contains":
		return !strings.Contains(actual, target)
	case "starts_with", "startswith":
		return strings.HasPrefix(actual, target)
	case "ends_with", "endswith":
		return strings.HasSuffix(actual, target)
	case "regex":
		re, err := regexp.Compile(target)
		if err != nil {
			return false // fail-safe on invalid regex
		}
		return re.MatchString(actual)
	case "in":
		return listContains(c.Value, actual)
	case "not_in":
		return !listContains(c.Value, actual)
	case "gt", "gte", "lt", "lte":
		af, ok1 := parseNum(raw)
		tf, ok2 := parseNum(c.Value)
		if !ok1 || !ok2 {
			return false
		}
		switch op {
		case "gt":
			return af > tf
		case "gte":
			return af >= tf
		case "lt":
			return af < tf
		case "lte":
			return af <= tf
		}
	case "semver_eq", "semver_gt", "semver_gte", "semver_lt", "semver_lte":
		cmp, ok := compareSemver(actual, target)
		if !ok {
			return false
		}
		switch op {
		case "semver_eq":
			return cmp == 0
		case "semver_gt":
			return cmp > 0
		case "semver_gte":
			return cmp >= 0
		case "semver_lt":
			return cmp < 0
		case "semver_lte":
			return cmp <= 0
		}
	}
	return false
}

func matchSegment(seg store.FlagSegment, ec EvalContext, segments map[string]store.FlagSegment) bool {
	for _, id := range seg.ExcludedIDs {
		if id == ec.DistinctID {
			return false
		}
	}
	for _, id := range seg.IncludedIDs {
		if id == ec.DistinctID {
			return true
		}
	}
	if len(seg.OrGroups) > 0 {
		for _, grp := range seg.OrGroups {
			if matchAllConditions(grp, ec, segments) {
				return true
			}
		}
		return false
	}
	if len(seg.Conditions) == 0 {
		return false
	}
	return matchAllConditions(seg.Conditions, ec, segments)
}

func listContains(val any, actual string) bool {
	switch list := val.(type) {
	case []string:
		for _, s := range list {
			if strings.TrimSpace(s) == actual {
				return true
			}
		}
	case []any:
		for _, item := range list {
			if fmt.Sprint(item) == actual {
				return true
			}
		}
	case string:
		for _, part := range strings.Split(list, ",") {
			if strings.TrimSpace(part) == actual {
				return true
			}
		}
	}
	return false
}

func parseNum(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func isTruthy(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		l := strings.ToLower(strings.TrimSpace(x))
		return l == "true" || l == "1" || l == "yes"
	case float64:
		return x != 0
	case int:
		return x != 0
	default:
		return v != nil
	}
}

func compareSemver(a, b string) (int, bool) {
	pa, ok1 := parseSemver(a)
	pb, ok2 := parseSemver(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1, true
		}
		if pa[i] > pb[i] {
			return 1, true
		}
	}
	return 0, true
}

func parseSemver(s string) ([3]int, bool) {
	var out [3]int
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) == 0 || len(parts) > 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func offVariantKey(f store.FeatureFlag, cfg *store.FlagConfig) string {
	if cfg != nil && cfg.OffVariantKey != "" {
		return cfg.OffVariantKey
	}
	if len(f.Variants) > 0 {
		return f.Variants[0].Key
	}
	return "false"
}

func defaultVariantKey(f store.FeatureFlag, cfg *store.FlagConfig) string {
	if cfg != nil && cfg.DefaultVariantKey != "" {
		return cfg.DefaultVariantKey
	}
	if len(f.Variants) > 0 {
		return f.Variants[len(f.Variants)-1].Key
	}
	return "true"
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}
