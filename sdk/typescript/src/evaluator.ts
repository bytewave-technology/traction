import type { EventProperties } from './types';

export interface FlagVariant {
  key: string;
  value: unknown;
  payload?: unknown;
}

export interface FlagCondition {
  source?: string;
  property: string;
  operator: string;
  value: unknown;
}

export interface FlagRuleGroup {
  conditions?: FlagCondition[];
  or_groups?: FlagCondition[][];
  variant_key?: string;
  weights?: Record<string, number>;
  rollout_bps?: number;
}

export interface FlagOverride {
  attribute: string;
  value: string;
  variant_key: string;
}

export interface FlagPrerequisite {
  flag_key: string;
  variant_key?: string;
}

export interface FlagConfig {
  enabled: boolean;
  default_variant_key: string;
  off_variant_key: string;
  default_weights?: Record<string, number>;
  rollout_bps: number;
  rules?: FlagRuleGroup[];
  overrides?: FlagOverride[];
  prerequisites?: FlagPrerequisite[];
  version: number;
}

export interface FeatureFlagDef {
  key: string;
  type: 'boolean' | 'string' | 'number' | 'json';
  salt: string;
  hash_attribute: string;
  namespace_id?: string;
  namespace_key?: string;
  namespace_range?: [number, number];
  variants: FlagVariant[];
  config?: FlagConfig;
}

export interface CohortConditionDef {
  kind: string;
  property?: string;
  operator?: string;
  value?: unknown;
}

export interface CohortDef {
  id: string;
  definition: {
    match?: string;
    conditions?: CohortConditionDef[];
  };
}

export interface SegmentDef {
  key: string;
  conditions?: FlagCondition[];
  or_groups?: FlagCondition[][];
  included_ids?: string[];
  excluded_ids?: string[];
}

export interface FlagDefinitionsBundle {
  environment_id: string;
  environment_key: string;
  version: number;
  flags: FeatureFlagDef[];
  segments: Record<string, SegmentDef>;
  cohorts?: Record<string, CohortDef>;
  replay_enabled: boolean;
}

export interface LocalEvalResult {
  flagKey: string;
  enabled: boolean;
  variant: string;
  value: unknown;
  payload?: unknown;
  reason: string;
  version: number;
}

// Exact FNV-1a 64-bit hash matching Go's hash/fnv.New64a() modulo 10000.
const FNV_OFFSET = 14695981039346656037n;
const FNV_PRIME = 1099511628211n;
const MASK_64 = 0xffffffffffffffffn;

export function deterministicBucketBps(salt: string, flagKey: string, unitValue: string): number {
  const input = salt ? `${salt}:${flagKey}:${unitValue}` : `${flagKey}:${unitValue}`;
  const bytes = new TextEncoder().encode(input);
  let h = FNV_OFFSET;
  for (let i = 0; i < bytes.length; i++) {
    h ^= BigInt(bytes[i]);
    h = (h * FNV_PRIME) & MASK_64;
  }
  return Number(h % 10000n);
}

export function evaluateFlagLocal(
  flag: FeatureFlagDef,
  allFlags: Record<string, FeatureFlagDef>,
  segments: Record<string, SegmentDef>,
  distinctId: string,
  properties: EventProperties = {},
  groups: Record<string, EventProperties> = {},
  visited: Set<string> = new Set(),
  cohortIds: Set<string> = new Set()
): LocalEvalResult {
  const cfg = flag.config;
  const offKey = cfg?.off_variant_key || flag.variants?.[0]?.key || 'false';
  const defKey = cfg?.default_variant_key || flag.variants?.[flag.variants.length - 1]?.key || 'true';
  const base: LocalEvalResult = {
    flagKey: flag.key,
    enabled: false,
    variant: offKey,
    value: flag.type === 'boolean' ? false : offKey,
    reason: 'DISABLED',
    version: cfg?.version ?? 0,
  };
  if (!cfg || !cfg.enabled) return applyVar(base, flag, offKey, 'DISABLED', false);

  const hashAttr = flag.hash_attribute || 'distinct_id';
  const hashVal = resolveAttr(hashAttr, distinctId, properties, groups);
  const bucket = deterministicBucketBps(flag.salt || '', flag.key, hashVal);

  if (cfg.prerequisites?.length) {
    visited.add(flag.key);
    for (const pre of cfg.prerequisites) {
      if (visited.has(pre.flag_key) || !allFlags[pre.flag_key]) {
        return applyVar(base, flag, offKey, 'PREREQUISITE_FAILED', false);
      }
      const pRes = evaluateFlagLocal(allFlags[pre.flag_key], allFlags, segments, distinctId, properties, groups, visited, cohortIds);
      const ok = pre.variant_key ? pRes.variant === pre.variant_key : pRes.enabled;
      if (!ok) return applyVar(base, flag, offKey, 'PREREQUISITE_FAILED', false);
    }
  }

  for (const ov of cfg.overrides || []) {
    const val = resolveAttr(ov.attribute || 'distinct_id', distinctId, properties, groups);
    if (val && val === ov.value) return applyVar(base, flag, ov.variant_key, 'OVERRIDE', true);
  }

  if (flag.namespace_id && flag.namespace_range && flag.namespace_range.length === 2) {
    const [startBps, endBps] = flag.namespace_range;
    if (endBps > startBps && (startBps > 0 || endBps < 10000)) {
      const nsKey = flag.namespace_key || flag.namespace_id;
      const nsBucket = deterministicBucketBps(`ns:${flag.namespace_id}`, nsKey, hashVal);
      if (nsBucket < startBps || nsBucket >= endBps) {
        return applyVar(base, flag, offKey, 'NAMESPACE_EXCLUDED', false);
      }
    }
  }

  for (const rule of cfg.rules || []) {
    if (matchRule(rule, distinctId, properties, groups, segments, cohortIds)) {
      if (rule.weights && Object.keys(rule.weights).length > 0) {
        const vk = pickWeighted(rule.weights, bucket);
        return applyVar(base, flag, vk ?? offKey, vk === undefined ? 'NOT_IN_ROLLOUT' : 'RULE_MATCH', vk !== undefined && vk !== offKey);
      }
      const rBps = rule.rollout_bps && rule.rollout_bps > 0 ? rule.rollout_bps : rule.variant_key ? 10000 : 0;
      if (rBps >= 10000 || bucket < rBps) {
        const vk = rule.variant_key || defKey;
        return applyVar(base, flag, vk, 'RULE_MATCH', vk !== offKey);
      }
      return applyVar(base, flag, offKey, rBps > 0 ? 'RULE_MATCH' : 'NOT_IN_ROLLOUT', false);
    }
  }

  if (cfg.default_weights && Object.keys(cfg.default_weights).length > 0) {
    const vk = pickWeighted(cfg.default_weights, bucket);
    return applyVar(base, flag, vk ?? offKey, vk === undefined ? 'NOT_IN_ROLLOUT' : 'DEFAULT_ROLLOUT', vk !== undefined && vk !== offKey);
  }
  if (cfg.rollout_bps >= 10000 || (cfg.rollout_bps > 0 && bucket < cfg.rollout_bps)) {
    return applyVar(base, flag, defKey, 'DEFAULT_ROLLOUT', defKey !== offKey);
  }
  // Whoever drew the off variant is an experiment's control. Whoever took no
  // part in the draw doesn't count in it.
  return applyVar(base, flag, offKey, cfg.rollout_bps > 0 ? 'DEFAULT_ROLLOUT' : 'NOT_IN_ROLLOUT', false);
}

function applyVar(res: LocalEvalResult, f: FeatureFlagDef, variantKey: string, reason: string, enabled: boolean): LocalEvalResult {
  const v = f.variants?.find((x) => x.key === variantKey);
  res.variant = variantKey;
  res.reason = reason;
  res.enabled = enabled;
  if (v) {
    res.value = v.value;
    res.payload = v.payload;
    if (f.type === 'boolean' && typeof v.value === 'boolean') res.enabled = v.value;
  } else if (f.type === 'boolean') {
    const b = variantKey === 'true' || variantKey === 'on';
    res.value = b;
    res.enabled = b;
  } else {
    res.value = variantKey;
  }
  return res;
}

function pickWeighted(weights: Record<string, number>, bucket: number): string | undefined {
  const keys = Object.keys(weights).sort();
  let cum = 0;
  for (const k of keys) {
    const w = weights[k] || 0;
    if (w <= 0) continue;
    cum += w;
    if (bucket < cum) return k;
  }
  return undefined;
}

function resolveAttr(attr: string, distinctId: string, props: EventProperties, groups: Record<string, EventProperties>): string {
  if (!attr || attr === 'distinct_id') return distinctId;
  if (attr.startsWith('group:')) {
    const [gt, gp = 'group_key'] = attr.slice(6).split('.', 2);
    const v = groups[gt]?.[gp];
    return v !== undefined && v !== null ? String(v) : '';
  }
  const v = props[attr];
  return v !== undefined && v !== null ? String(v) : '';
}

export function resolvePropertyCohorts(
  cohorts: Record<string, CohortDef> | undefined,
  distinctId: string,
  properties: EventProperties = {},
  groups: Record<string, EventProperties> = {}
): Set<string> {
  const matched = new Set<string>();
  if (!cohorts) return matched;
  for (const [id, coh] of Object.entries(cohorts)) {
    const conds = coh.definition?.conditions || [];
    if (!conds.length || conds.some((c) => c.kind === 'event')) continue;
    const isAny = (coh.definition?.match || '').toLowerCase() === 'any';
    const check = (c: CohortConditionDef) =>
      matchCond(
        { source: c.kind === 'group_property' ? 'group' : 'user', property: c.property || '', operator: c.operator || 'equals', value: c.value },
        distinctId,
        properties,
        groups,
        {},
        new Set()
      );
    if (isAny ? conds.some(check) : conds.every(check)) {
      matched.add(id);
    }
  }
  return matched;
}

function matchRule(
  rule: FlagRuleGroup,
  distinctId: string,
  props: EventProperties,
  groups: Record<string, EventProperties>,
  segments: Record<string, SegmentDef>,
  cohortIds: Set<string>
): boolean {
  if (rule.or_groups && rule.or_groups.length > 0) {
    return rule.or_groups.some((grp) => grp.every((c) => matchCond(c, distinctId, props, groups, segments, cohortIds)));
  }
  return (rule.conditions || []).every((c) => matchCond(c, distinctId, props, groups, segments, cohortIds));
}

function matchCond(
  c: FlagCondition,
  distinctId: string,
  props: EventProperties,
  groups: Record<string, EventProperties>,
  segments: Record<string, SegmentDef>,
  cohortIds: Set<string>
): boolean {
  const op = (c.operator || '').toLowerCase().trim();
  if (op === 'in_segment' || op === 'not_in_segment') {
    const seg = segments[String(c.value)];
    const hit = seg ? matchSegment(seg, distinctId, props, groups, segments, cohortIds) : false;
    return op === 'in_segment' ? hit : !hit;
  }
  if (op === 'in_cohort') return cohortIds.has(String(c.value));
  if (op === 'not_in_cohort') return !cohortIds.has(String(c.value));
  if (op === 'in_group') return Boolean(groups[String(c.value)]);

  let raw: unknown;
  let exists = false;
  if (c.source?.startsWith('group:')) {
    const gt = c.source.slice(6);
    if (groups[gt] && c.property in groups[gt]) {
      raw = groups[gt][c.property];
      exists = true;
    }
  } else if (c.property === 'distinct_id') {
    raw = distinctId;
    exists = distinctId !== '';
  } else if (c.property in props) {
    raw = props[c.property];
    exists = true;
  }

  if (op === 'exists') return exists && raw !== null && String(raw) !== '';
  if (op === 'not_exists') return !exists || raw === null || String(raw) === '';
  if (op === 'is_true') return exists && isTruthy(raw);
  if (op === 'is_false') return exists && !isTruthy(raw);
  if (!exists || raw === null || raw === undefined) return op === 'not_equals' || op === 'neq' || op === 'not_contains' || op === 'not_in';

  const actual = String(raw);
  const target = String(c.value ?? '');
  switch (op) {
    case 'equals':
    case 'eq':
    case '=':
      return actual === target;
    case 'not_equals':
    case 'neq':
    case '!=':
      return actual !== target;
    case 'contains':
      return actual.includes(target);
    case 'not_contains':
      return !actual.includes(target);
    case 'starts_with':
    case 'startswith':
      return actual.startsWith(target);
    case 'ends_with':
    case 'endswith':
      return actual.endsWith(target);
    case 'regex':
      try {
        return new RegExp(target).test(actual);
      } catch {
        return false;
      }
    case 'in':
    case 'not_in': {
      const list = Array.isArray(c.value)
        ? c.value.map(String)
        : String(c.value ?? '')
            .split(',')
            .map((s) => s.trim());
      const found = list.includes(actual);
      return op === 'in' ? found : !found;
    }
    case 'gt':
    case 'gte':
    case 'lt':
    case 'lte': {
      const af = Number(raw);
      const tf = Number(c.value);
      if (Number.isNaN(af) || Number.isNaN(tf)) return false;
      if (op === 'gt') return af > tf;
      if (op === 'gte') return af >= tf;
      if (op === 'lt') return af < tf;
      return af <= tf;
    }
    case 'semver_eq':
    case 'semver_gt':
    case 'semver_gte':
    case 'semver_lt':
    case 'semver_lte': {
      const cmp = compareSemver(actual, target);
      if (cmp === undefined) return false;
      if (op === 'semver_eq') return cmp === 0;
      if (op === 'semver_gt') return cmp > 0;
      if (op === 'semver_gte') return cmp >= 0;
      if (op === 'semver_lt') return cmp < 0;
      return cmp <= 0;
    }
    default:
      return false;
  }
}

function isTruthy(v: unknown): boolean {
  if (typeof v === 'string') return ['true', '1', 'yes'].includes(v.trim().toLowerCase());
  if (typeof v === 'boolean' || typeof v === 'number') return Boolean(v);
  return v !== null && v !== undefined;
}

function compareSemver(a: string, b: string): number | undefined {
  const parse = (s: string) => {
    const parts = s.trim().replace(/^v/, '').split(/[-+]/)[0].split('.');
    return parts.length <= 3 && parts.every((p) => /^\d+$/.test(p)) ? parts.map(Number) : undefined;
  };
  const [x, y] = [parse(a), parse(b)];
  if (!x || !y) return undefined;
  for (let i = 0; i < 3; i++) {
    const d = (x[i] ?? 0) - (y[i] ?? 0);
    if (d) return Math.sign(d);
  }
  return 0;
}

function matchSegment(
  seg: SegmentDef,
  distinctId: string,
  props: EventProperties,
  groups: Record<string, EventProperties>,
  segments: Record<string, SegmentDef>,
  cohortIds: Set<string>
): boolean {
  if (seg.excluded_ids?.includes(distinctId)) return false;
  if (seg.included_ids?.includes(distinctId)) return true;
  if (seg.or_groups?.length) {
    return seg.or_groups.some((g) => g.every((c) => matchCond(c, distinctId, props, groups, segments, cohortIds)));
  }
  return Boolean(seg.conditions?.length && seg.conditions.every((c) => matchCond(c, distinctId, props, groups, segments, cohortIds)));
}
