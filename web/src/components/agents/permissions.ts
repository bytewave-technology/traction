import type { AgentPreset, AgentResource, Role } from '@/lib/api';

/** The level chosen for each part of the product; '' is no access. */
export type Access = Record<string, string>;

const RANK: Record<Role, number> = { viewer: 1, member: 2, admin: 3, owner: 4 };

export const LEVELS: Record<string, string> = { read: 'Read', write: 'Read and change', release: 'Also change production', delete: 'Also delete' };

/** Parts whose levels are better called by another name. */
export function levelName(resource: AgentResource, action: string): string {
  if (resource.key === 'keys') return action === 'read' ? 'Reveal' : 'Reveal and replace';
  if (resource.key === 'maintenance') return 'Run';
  return LEVELS[action] ?? action;
}

export function allowedLevels(r: AgentResource, role: Role, limited: boolean) {
  return r.org_wide && limited ? [] : r.levels.filter((l) => RANK[role] >= RANK[l.role]);
}

/** Permissions as chosen levels, without what this person can't give. */
export function toAccess(scopes: string[], resources: AgentResource[], role: Role, limited: boolean): Access {
  const out: Access = {};
  for (const r of resources) {
    const asked = Math.max(-1, ...scopes.map((s) => r.levels.findIndex((l) => s === `${r.key}:${l.action}`)));
    const can = allowedLevels(r, role, limited).filter((l) => r.levels.indexOf(l) <= asked);
    out[r.key] = can.length ? can[can.length - 1].action : '';
  }
  return out;
}

export function toScopes(access: Access): string[] {
  return Object.entries(access).filter(([, action]) => action).map(([key, action]) => `${key}:${action}`);
}

export const sameAccess = (a: Access, b: Access) => toScopes(a).sort().join() === toScopes(b).sort().join();

/** What to call a set of permissions in a list: the preset it matches, or how many it has. */
export function describeScopes(scopes: string[], presets: AgentPreset[]): string {
  const key = [...scopes].sort().join();
  return presets.find((p) => [...p.scopes].sort().join() === key)?.title ?? (scopes.length === 1 ? '1 permission' : `${scopes.length} permissions`);
}
