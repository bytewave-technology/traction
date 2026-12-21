import { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import { QuerySettings } from '@/components/insights/QuerySettings';
import {
  AlertCircle,
  Check,
  Copy,
  CreditCard,
  ExternalLink,
  FolderPlus,
  KeyRound,
  RefreshCw,
  Shield,
  Trash2,
  UserPlus,
} from 'lucide-react';
import {
  api,
  type OrganizationMember,
  type OrgUsageResponse,
  type PlanInfo,
} from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { formatNumber } from '@/lib/utils';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { Switch } from '@/components/ui/switch';
import { Badge, Card } from '@/components/ui/badge';
import { InstallSnippet } from '@/components/InstallSnippet';
import { ReverseProxySettings } from '@/components/ReverseProxySettings';

type Tab = 'projects' | 'proxy' | 'team' | 'billing';

export function SettingsPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const initialTab = (searchParams.get('tab') as Tab) || 'projects';
  const [tab, setTab] = useState<Tab>(
    ['projects', 'proxy', 'team', 'billing'].includes(initialTab) ? initialTab : 'projects'
  );

  const {
    currentOrg,
    projects,
    currentProject,
    selectProject,
    refreshProjects,
    selfHosted,
    stripeConfigured,
  } = useApp();

  // Project settings state
  const [projName, setProjName] = useState('');
  const [allowedDomains, setAllowedDomains] = useState('');
  const [replayEnabled, setReplayEnabled] = useState(true);
  const [savingProj, setSavingProj] = useState(false);
  const [newProjName, setNewProjName] = useState('');
  const [creatingProj, setCreatingProj] = useState(false);
  const [copiedField, setCopiedField] = useState('');
  const [projNotice, setProjNotice] = useState('');
  const [projError, setProjError] = useState('');

  // Team state
  const [members, setMembers] = useState<OrganizationMember[]>([]);
  const [memberEmail, setMemberEmail] = useState('');
  const [memberRole, setMemberRole] = useState<'admin' | 'member' | 'viewer'>('member');
  const [teamError, setTeamError] = useState('');

  // Billing & usage state
  const [usageData, setUsageData] = useState<OrgUsageResponse | null>(null);
  const [plans, setPlans] = useState<PlanInfo[]>([]);
  const [yearly, setYearly] = useState(false);
  const [billingError, setBillingError] = useState('');
  const [billingBusy, setBillingBusy] = useState('');

  useEffect(() => {
    if (currentProject) {
      setProjName(currentProject.name);
      setAllowedDomains(currentProject.allowed_domains || '');
      setReplayEnabled(currentProject.replay_enabled);
    }
  }, [currentProject]);

  const loadOrgData = useCallback(async () => {
    if (!currentOrg) return;
    const [mRes, uRes, pRes] = await Promise.all([
      api.listMembers(currentOrg.id).catch(() => ({ members: [] })),
      api.getOrgUsage(currentOrg.id).catch(() => null),
      api.listPlans().catch(() => ({ plans: [] })),
    ]);
    setMembers(mRes.members || []);
    setUsageData(uRes);
    setPlans(pRes.plans || []);
  }, [currentOrg]);

  useEffect(() => {
    loadOrgData();
  }, [loadOrgData]);

  const switchTab = (next: Tab) => {
    setTab(next);
    setSearchParams({ tab: next }, { replace: true });
  };

  const copyText = async (id: string, val: string) => {
    await navigator.clipboard.writeText(val).catch(() => {});
    setCopiedField(id);
    setTimeout(() => setCopiedField(''), 1500);
  };

  const handleSaveProject = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentProject) return;
    setSavingProj(true);
    setProjError('');
    setProjNotice('');
    try {
      await api.updateProject(currentProject.id, {
        name: projName.trim(),
        allowed_domains: allowedDomains.trim(),
        replay_enabled: replayEnabled,
      });
      await refreshProjects();
      setProjNotice('Project settings saved.');
    } catch (err) {
      setProjError(err instanceof Error ? err.message : 'Failed to update project');
    } finally {
      setSavingProj(false);
    }
  };

  const handleRotateKeys = async () => {
    if (!currentProject) return;
    if (
      !window.confirm(
        'Rotate public and secret API keys? Existing SDK installs using the old key will stop ingesting until updated.'
      )
    ) {
      return;
    }
    setProjError('');
    try {
      await api.rotateProjectKeys(currentProject.id);
      await refreshProjects();
      setProjNotice('API keys rotated successfully.');
    } catch (err) {
      setProjError(err instanceof Error ? err.message : 'Failed to rotate keys');
    }
  };

  const handleCreateProject = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentOrg || !newProjName.trim()) return;
    setCreatingProj(true);
    setProjError('');
    try {
      const res = await api.createProject(currentOrg.id, { name: newProjName.trim() });
      await refreshProjects();
      selectProject(res.project.id);
      setNewProjName('');
      await loadOrgData();
    } catch (err) {
      setProjError(err instanceof Error ? err.message : 'Failed to create project');
    } finally {
      setCreatingProj(false);
    }
  };

  const handleAddMember = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!currentOrg || !memberEmail.trim()) return;
    setTeamError('');
    try {
      const res = await api.addMember(currentOrg.id, memberEmail.trim(), memberRole);
      setMembers(res.members || []);
      setMemberEmail('');
    } catch (err) {
      setTeamError(err instanceof Error ? err.message : 'Failed to add team member');
    }
  };

  const handleRemoveMember = async (userId: string) => {
    if (!currentOrg) return;
    setTeamError('');
    try {
      await api.removeMember(currentOrg.id, userId);
      setMembers((prev) => prev.filter((m) => m.user_id !== userId));
    } catch (err) {
      setTeamError(err instanceof Error ? err.message : 'Failed to remove member');
    }
  };

  const handleCheckout = async (planId: string) => {
    if (!currentOrg) return;
    setBillingError('');
    setBillingBusy(planId);
    try {
      const res = await api.createCheckout(currentOrg.id, planId, yearly ? 'yearly' : 'monthly');
      if (res.url) {
        window.location.href = res.url;
      }
    } catch (err) {
      setBillingError(err instanceof Error ? err.message : 'Checkout failed');
    } finally {
      setBillingBusy('');
    }
  };

  const handlePortal = async () => {
    if (!currentOrg) return;
    setBillingError('');
    setBillingBusy('portal');
    try {
      const res = await api.createPortal(currentOrg.id);
      if (res.url) {
        window.location.href = res.url;
      }
    } catch (err) {
      setBillingError(err instanceof Error ? err.message : 'Could not open billing portal');
    } finally {
      setBillingBusy('');
    }
  };

  if (!currentOrg) return null;

  const eventsUsed = usageData?.usage.events_count || 0;
  const eventsLimit = usageData?.organization.monthly_event_limit || 100000;
  const eventsPct = Math.min(100, (eventsUsed / Math.max(1, eventsLimit)) * 100);

  const replaysUsed = usageData?.usage.replays_count || 0;
  const replaysLimit = usageData?.organization.monthly_replay_limit || 500;
  const replaysPct = Math.min(100, (replaysUsed / Math.max(1, replaysLimit)) * 100);

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">
            Settings &amp; Billing
          </h1>
          <p className="text-xs text-muted">
            Manage projects, API keys, RBAC permissions, usage quotas, and Stripe billing for{' '}
            <span className="font-medium text-foreground">{currentOrg.name}</span>.
          </p>
        </div>
        <div className="flex items-center rounded-md border border-border bg-surface p-0.5">
          {[
            { id: 'projects', label: 'Projects & Keys' },
            { id: 'proxy', label: 'Reverse Proxy' },
            { id: 'team', label: 'Team & RBAC' },
            { id: 'billing', label: 'Usage & Billing' },
          ].map((t) => (
            <button
              key={t.id}
              type="button"
              onClick={() => switchTab(t.id as Tab)}
              className={`rounded px-3 py-1.5 text-xs font-medium transition-colors ${
                tab === t.id
                  ? 'bg-surface-elevated text-foreground border border-border'
                  : 'text-muted hover:text-foreground border border-transparent'
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>
      </div>

      {/* PROJECTS & API KEYS */}
      {tab === 'projects' && currentProject && (
        <div className="space-y-5">
          <Card className="p-5 space-y-4">
            <div className="flex items-center justify-between">
              <h2 className="text-xs font-semibold text-foreground">Active Project Settings</h2>
              <Badge className="font-mono">{currentProject.id}</Badge>
            </div>

            <form onSubmit={handleSaveProject} className="space-y-4">
              <div className="grid gap-4 sm:grid-cols-2">
                <div className="space-y-1">
                  <label className="text-xs font-medium text-muted">Project Name</label>
                  <Input value={projName} onChange={(e) => setProjName(e.target.value)} required />
                </div>
                <div className="space-y-1">
                  <label className="text-xs font-medium text-muted">
                    Allowed Domains <span className="text-subtle">(comma-separated, empty = any)</span>
                  </label>
                  <Input
                    value={allowedDomains}
                    onChange={(e) => setAllowedDomains(e.target.value)}
                    placeholder="app.acme.io, acme.io"
                    className="font-mono"
                  />
                </div>
              </div>

              <div className="flex items-center justify-between rounded-md border border-border bg-background px-3.5 py-2.5">
                <div>
                  <div className="text-xs font-medium text-foreground">Session Replay Recording</div>
                  <div className="text-[11px] text-muted">
                    When enabled, <code className="font-mono">/sdk.js</code> asynchronously loads
                    rrweb and streams compressed DOM snapshots.
                  </div>
                </div>
                <Switch checked={replayEnabled} onCheckedChange={setReplayEnabled} />
              </div>

              <div className="flex items-center justify-between">
                <div>
                  {projNotice && <span className="text-xs text-positive">{projNotice}</span>}
                  {projError && <span className="text-xs text-negative">{projError}</span>}
                </div>
                <Button type="submit" size="sm" disabled={savingProj}>
                  {savingProj ? 'Saving...' : 'Save Project'}
                </Button>
              </div>
            </form>
          </Card>

          <QuerySettings projectId={currentProject.id} orgId={currentOrg?.id} />

          <Card className="p-5 space-y-4">
            <div className="flex items-center justify-between">
              <div>
                <h2 className="text-xs font-semibold text-foreground">API Keys &amp; SDK Snippet</h2>
                <p className="text-[11px] text-muted">
                  Use the public write key in browser code. Keep the secret API key server-side.
                </p>
              </div>
              <Button variant="outline" size="sm" onClick={handleRotateKeys}>
                <RefreshCw className="h-3.5 w-3.5" />
                Rotate Keys
              </Button>
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <div className="rounded-md border border-border bg-background p-3">
                <div className="flex items-center justify-between text-[11px] text-muted">
                  <span className="flex items-center gap-1.5">
                    <KeyRound className="h-3 w-3 text-primary" />
                    Public Write Key
                  </span>
                  <button
                    type="button"
                    onClick={() => copyText('pub', currentProject.public_write_key)}
                    className="inline-flex items-center gap-1 text-foreground hover:text-primary"
                  >
                    {copiedField === 'pub' ? (
                      <Check className="h-3 w-3 text-positive" />
                    ) : (
                      <Copy className="h-3 w-3" />
                    )}
                    Copy
                  </button>
                </div>
                <div className="mt-1.5 truncate font-mono text-xs text-foreground">
                  {currentProject.public_write_key}
                </div>
              </div>

              <div className="rounded-md border border-border bg-background p-3">
                <div className="flex items-center justify-between text-[11px] text-muted">
                  <span className="flex items-center gap-1.5">
                    <Shield className="h-3 w-3 text-warning" />
                    Secret API Key
                  </span>
                  <button
                    type="button"
                    onClick={() => copyText('sec', currentProject.secret_api_key)}
                    className="inline-flex items-center gap-1 text-foreground hover:text-primary"
                  >
                    {copiedField === 'sec' ? (
                      <Check className="h-3 w-3 text-positive" />
                    ) : (
                      <Copy className="h-3 w-3" />
                    )}
                    Copy
                  </button>
                </div>
                <div className="mt-1.5 truncate font-mono text-xs text-foreground">
                  {currentProject.secret_api_key}
                </div>
              </div>
            </div>

            <InstallSnippet
              projectId={currentProject.id}
              publicKey={currentProject.public_write_key}
            />
          </Card>

          <Card className="p-5 space-y-4">
            <h2 className="text-xs font-semibold text-foreground">
              Organization Projects ({projects.length})
            </h2>
            <div className="divide-y divide-border rounded-md border border-border bg-background">
              {projects.map((p) => (
                <div key={p.id} className="flex items-center justify-between px-3.5 py-2.5 text-xs">
                  <div>
                    <span className="font-medium text-foreground">{p.name}</span>
                    <span className="ml-2 font-mono text-[11px] text-subtle">
                      {p.public_write_key.slice(0, 14)}...
                    </span>
                  </div>
                  <Button
                    variant={p.id === currentProject.id ? 'secondary' : 'ghost'}
                    size="sm"
                    onClick={() => selectProject(p.id)}
                  >
                    {p.id === currentProject.id ? 'Selected' : 'Switch'}
                  </Button>
                </div>
              ))}
            </div>

            <form onSubmit={handleCreateProject} className="flex items-center gap-2">
              <Input
                value={newProjName}
                onChange={(e) => setNewProjName(e.target.value)}
                placeholder="New project name (e.g. Staging, Marketing Site)"
              />
              <Button type="submit" size="sm" disabled={creatingProj || !newProjName.trim()}>
                <FolderPlus className="h-3.5 w-3.5" />
                {creatingProj ? 'Adding...' : 'Create Project'}
              </Button>
            </form>
          </Card>
        </div>
      )}

      {/* MANAGED & PATH REVERSE PROXY */}
      {tab === 'proxy' && <ReverseProxySettings />}

      {/* TEAM & RBAC */}
      {tab === 'team' && (
        <div className="space-y-4">
          <Card className="p-5 space-y-4">
            <div>
              <h2 className="text-xs font-semibold text-foreground">Add Organization Member</h2>
              <p className="text-[11px] text-muted">
                Assign granular RBAC roles (<code className="font-mono">owner</code>,{' '}
                <code className="font-mono">admin</code>, <code className="font-mono">member</code>,{' '}
                <code className="font-mono">viewer</code>).
              </p>
            </div>
            <form onSubmit={handleAddMember} className="flex flex-wrap items-center gap-2">
              <Input
                type="email"
                value={memberEmail}
                onChange={(e) => setMemberEmail(e.target.value)}
                placeholder="teammate@company.com"
                className="flex-1 min-w-[200px]"
                required
              />
              <select
                value={memberRole}
                onChange={(e) => setMemberRole(e.target.value as typeof memberRole)}
                className="h-8 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
              >
                <option value="admin">Admin</option>
                <option value="member">Member</option>
                <option value="viewer">Viewer</option>
              </select>
              <Button type="submit" size="sm">
                <UserPlus className="h-3.5 w-3.5" />
                Add / Update Role
              </Button>
            </form>
            {teamError && <p className="text-xs text-negative">{teamError}</p>}
          </Card>

          <Card className="overflow-hidden">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-border bg-surface-elevated text-[11px] text-muted">
                <tr>
                  <th className="px-4 py-2.5 font-medium">Member</th>
                  <th className="px-4 py-2.5 font-medium">Email</th>
                  <th className="px-4 py-2.5 font-medium">Role</th>
                  <th className="px-4 py-2.5 font-medium text-right">Actions</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-border">
                {members.map((m) => (
                  <tr key={m.user_id}>
                    <td className="px-4 py-2.5 font-medium text-foreground">{m.name}</td>
                    <td className="px-4 py-2.5 font-mono text-[11px] text-muted">{m.email}</td>
                    <td className="px-4 py-2.5">
                      <Badge variant={m.role === 'owner' ? 'primary' : 'default'} className="uppercase">
                        {m.role}
                      </Badge>
                    </td>
                    <td className="px-4 py-2.5 text-right">
                      {m.role !== 'owner' && (
                        <Button
                          variant="ghost"
                          size="icon"
                          onClick={() => handleRemoveMember(m.user_id)}
                          title="Remove member"
                        >
                          <Trash2 className="h-3.5 w-3.5 text-muted hover:text-negative" />
                        </Button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </Card>
        </div>
      )}

      {/* USAGE & BILLING */}
      {tab === 'billing' && (
        <div className="space-y-5">
          {!stripeConfigured && (
            <div className="flex items-start gap-2.5 rounded-lg border border-warning/30 bg-warning/10 p-3.5 text-xs text-warning">
              <AlertCircle className="mt-0.5 h-4 w-4 shrink-0" />
              <div>
                <div className="font-medium">Stripe Development Fallback Active</div>
                <p className="mt-0.5 opacity-90">
                  <code className="font-mono">STRIPE_SECRET_KEY</code> is not configured on this
                  server. Usage metering works normally; configure Stripe env vars to enable live
                  Checkout &amp; Billing Portal redirects.
                </p>
              </div>
            </div>
          )}

          {/* Monthly Usage Bars */}
          <Card className="p-5 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <div className="flex items-center gap-2">
                  <h2 className="text-xs font-semibold text-foreground">
                    Monthly Usage ({usageData?.usage.year_month || 'Current Month'})
                  </h2>
                  <Badge variant="primary" className="uppercase">
                    {currentOrg.plan_tier} plan
                  </Badge>
                  {selfHosted && <Badge variant="positive">SELF_HOSTED=true (Unlimited)</Badge>}
                </div>
                <p className="mt-0.5 text-[11px] text-muted">
                  Tracked in memory with periodic SQLite WAL flushes.
                </p>
              </div>
              {currentOrg.stripe_customer_id && (
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={handlePortal}
                  disabled={billingBusy === 'portal'}
                >
                  <CreditCard className="h-3.5 w-3.5" />
                  Manage Subscription
                  <ExternalLink className="h-3 w-3" />
                </Button>
              )}
            </div>

            <div className="grid gap-4 sm:grid-cols-2">
              <div className="space-y-1.5 rounded-md border border-border bg-background p-3.5">
                <div className="flex items-center justify-between text-xs">
                  <span className="text-muted">Events ingested</span>
                  <span className="font-mono text-foreground tabular-nums">
                    {formatNumber(eventsUsed)} /{' '}
                    {selfHosted ? '∞' : formatNumber(eventsLimit)}
                  </span>
                </div>
                <div className="h-1.5 w-full overflow-hidden rounded-full bg-surface-elevated">
                  <div
                    className={`h-full rounded-full transition-all ${
                      eventsPct > 90 && !selfHosted ? 'bg-negative' : 'bg-primary'
                    }`}
                    style={{ width: `${selfHosted ? Math.min(100, eventsUsed > 0 ? 12 : 0) : eventsPct}%` }}
                  />
                </div>
              </div>

              <div className="space-y-1.5 rounded-md border border-border bg-background p-3.5">
                <div className="flex items-center justify-between text-xs">
                  <span className="text-muted">Session replays</span>
                  <span className="font-mono text-foreground tabular-nums">
                    {formatNumber(replaysUsed)} /{' '}
                    {selfHosted ? '∞' : formatNumber(replaysLimit)}
                  </span>
                </div>
                <div className="h-1.5 w-full overflow-hidden rounded-full bg-surface-elevated">
                  <div
                    className={`h-full rounded-full transition-all ${
                      replaysPct > 90 && !selfHosted ? 'bg-negative' : 'bg-primary'
                    }`}
                    style={{ width: `${selfHosted ? Math.min(100, replaysUsed > 0 ? 12 : 0) : replaysPct}%` }}
                  />
                </div>
              </div>
            </div>
            {billingError && <p className="text-xs text-negative">{billingError}</p>}
          </Card>

          {/* Plans Grid */}
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <h2 className="text-xs font-semibold text-foreground">Available Plans (USD)</h2>
              <div className="flex items-center rounded-md border border-border bg-surface p-0.5 text-xs">
                <button
                  type="button"
                  onClick={() => setYearly(false)}
                  className={`rounded px-2.5 py-1 text-[11px] font-medium ${
                    !yearly ? 'bg-surface-elevated text-foreground border border-border' : 'text-muted'
                  }`}
                >
                  Monthly
                </button>
                <button
                  type="button"
                  onClick={() => setYearly(true)}
                  className={`rounded px-2.5 py-1 text-[11px] font-medium ${
                    yearly ? 'bg-surface-elevated text-foreground border border-border' : 'text-muted'
                  }`}
                >
                  Yearly (-20%)
                </button>
              </div>
            </div>

            <div className="grid gap-3 md:grid-cols-2 lg:grid-cols-4">
              {plans.map((p) => {
                const isCurrent = currentOrg.plan_tier === p.id;
                const price = yearly ? p.price_yearly : p.price_monthly;
                return (
                  <Card
                    key={p.id}
                    className={`flex flex-col justify-between p-4 ${
                      isCurrent ? 'border-primary/60 bg-surface-elevated/70' : ''
                    }`}
                  >
                    <div>
                      <div className="flex items-center justify-between">
                        <span className="text-xs font-semibold text-foreground">{p.name}</span>
                        {isCurrent && <Badge variant="primary">Current</Badge>}
                      </div>
                      <div className="mt-2 font-mono text-2xl font-semibold tabular-nums">
                        {price === -1 ? 'Custom' : `$${price}`}
                        {price >= 0 && (
                          <span className="text-[11px] font-normal text-muted">/mo</span>
                        )}
                      </div>
                      <ul className="mt-3 space-y-1.5 text-[11px] text-muted">
                        {p.features.map((f) => (
                          <li key={f} className="flex items-start gap-1.5">
                            <Check className="mt-0.5 h-3 w-3 shrink-0 text-primary" />
                            <span>{f}</span>
                          </li>
                        ))}
                      </ul>
                    </div>

                    <div className="mt-4 pt-2">
                      {p.id === 'enterprise' ? (
                        <Button variant="outline" size="sm" className="w-full" asChild>
                          <a href="mailto:sales@traction.dev?subject=Traction%20Enterprise">
                            Contact Sales
                          </a>
                        </Button>
                      ) : p.id === 'free' ? (
                        <Button variant="secondary" size="sm" className="w-full" disabled={isCurrent}>
                          {isCurrent ? 'Current Plan' : 'Included'}
                        </Button>
                      ) : (
                        <Button
                          size="sm"
                          variant={isCurrent ? 'secondary' : 'default'}
                          className="w-full"
                          disabled={isCurrent || billingBusy === p.id}
                          onClick={() => handleCheckout(p.id)}
                        >
                          {isCurrent
                            ? 'Current Plan'
                            : billingBusy === p.id
                              ? 'Redirecting...'
                              : `Upgrade to ${p.name}`}
                        </Button>
                      )}
                    </div>
                  </Card>
                );
              })}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
