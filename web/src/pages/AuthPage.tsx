import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ArrowRight, CheckCircle2 } from 'lucide-react';
import { api, type Project } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { BrandLogo } from '@/components/BrandLogo';
import { InstallSnippet } from '@/components/InstallSnippet';
import { ShaderBackdrop } from '@/components/ShaderBackdrop';
import { SquircleFrame } from '@/components/ui/squircle-frame';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';
import { useTheme } from '@/lib/theme';

export function AuthPage({ mode }: { mode: 'login' | 'signup' }) {
  const navigate = useNavigate();
  const { refreshAuth } = useApp();
  const { theme } = useTheme();

  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [name, setName] = useState('');
  const [orgName, setOrgName] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const [createdProject, setCreatedProject] = useState<Project | null>(null);
  const [testVerified, setTestVerified] = useState(false);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSubmitting(true);
    try {
      if (mode === 'signup') {
        const res = await api.signup({
          email,
          password,
          name,
          org_name: orgName || undefined,
        });
        await refreshAuth();
        setCreatedProject(res.default_project);
      } else {
        await api.login({ email, password });
        await refreshAuth();
        navigate('/app');
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Authentication failed');
    } finally {
      setSubmitting(false);
    }
  };

  if (createdProject) {
    return (
      <div className="relative flex min-h-screen flex-col items-center justify-center overflow-hidden bg-background px-4 py-12">
        <ShaderBackdrop
          alpha={theme === 'dark' ? 0.48 : 0.36}
          className="pointer-events-none absolute inset-0 h-full w-full"
        />
        <div className="relative w-full max-w-xl skel-in">
          <SquircleFrame
            header={
              <div className="flex items-center justify-between">
                <BrandLogo size="sm" />
                <span className="inline-flex items-center gap-1.5 font-mono text-[11px] text-positive">
                  <CheckCircle2 className="h-3.5 w-3.5" />
                  Workspace ready
                </span>
              </div>
            }
            innerClassName="p-6"
          >
            <h1 className="text-lg font-normal tracking-tight text-foreground">
              Install Traction in 10 seconds
            </h1>
            <p className="mt-1 text-xs leading-relaxed text-muted">
              Your organization and <span className="font-mono text-foreground">{createdProject.name}</span>{' '}
              project are live. Drop in the snippet, hand the prompt to your coding agent, or fire a test event now.
            </p>

            <div className="mt-5">
              <InstallSnippet
                projectId={createdProject.id}
                publicKey={createdProject.public_write_key}
                onTestSent={() => setTestVerified(true)}
              />
            </div>

            {testVerified && (
              <div className="mt-4 rounded-xl border border-positive/30 bg-positive/10 px-3 py-2 text-xs text-positive">
                Test event ingested into SQLite WAL. Your dashboard is live!
              </div>
            )}

            <div className="mt-6 flex items-center justify-between border-t border-border pt-4">
              <span className="font-mono text-[11px] text-subtle">
                Key: {createdProject.public_write_key.slice(0, 14)}...
              </span>
              <Button className="rounded-xl" onClick={() => navigate('/app')}>
                Open dashboard
                <ArrowRight className="h-3.5 w-3.5" />
              </Button>
            </div>
          </SquircleFrame>
        </div>
      </div>
    );
  }

  return (
    <div className="relative flex min-h-screen flex-col items-center justify-center overflow-hidden bg-background px-4 py-12">
      <ShaderBackdrop
        alpha={theme === 'dark' ? 0.52 : 0.38}
        className="pointer-events-none absolute inset-0 h-full w-full"
      />
      <div className="relative w-full max-w-sm skel-in">
        <SquircleFrame
          header={
            <Link to="/" className="inline-flex items-center">
              <BrandLogo size="sm" />
            </Link>
          }
          innerClassName="p-6"
        >
          <h1 className="text-lg font-normal tracking-tight text-foreground">
            {mode === 'signup' ? 'Create your workspace' : 'Welcome back'}
          </h1>
          <p className="mt-1 text-xs leading-relaxed text-muted">
            {mode === 'signup'
              ? 'Creates your organization, environments, and production project automatically.'
              : 'Sign in to access your analytics, flags, and experiments.'}
          </p>

          <form onSubmit={handleSubmit} className="mt-5 space-y-3">
            {mode === 'signup' && (
              <>
                <div className="space-y-1">
                  <label className="text-[11px] font-medium text-muted">Full name</label>
                  <Input
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="Ada Lovelace"
                    className="h-9 rounded-xl"
                    required
                    autoFocus
                  />
                </div>
                <div className="space-y-1">
                  <label className="text-[11px] font-medium text-muted">
                    Organization <span className="text-subtle">(optional)</span>
                  </label>
                  <Input
                    value={orgName}
                    onChange={(e) => setOrgName(e.target.value)}
                    placeholder="Acme Corp"
                    className="h-9 rounded-xl"
                  />
                </div>
              </>
            )}

            <div className="space-y-1">
              <label className="text-[11px] font-medium text-muted">Work email</label>
              <Input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="you@company.com"
                className="h-9 rounded-xl"
                required
                autoFocus={mode === 'login'}
              />
            </div>

            <div className="space-y-1">
              <label className="text-[11px] font-medium text-muted">Password</label>
              <Input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={mode === 'signup' ? 'At least 8 characters' : '••••••••'}
                className="h-9 rounded-xl"
                minLength={8}
                required
              />
            </div>

            {error && (
              <div className="rounded-xl border border-negative/30 bg-negative/10 px-3 py-2 text-xs text-negative">
                {error}
              </div>
            )}

            <Button type="submit" className="w-full h-9 rounded-xl" disabled={submitting}>
              {submitting
                ? mode === 'signup'
                  ? 'Creating workspace...'
                  : 'Signing in...'
                : mode === 'signup'
                  ? 'Create workspace'
                  : 'Sign in'}
            </Button>
          </form>

          <div className="mt-4 border-t border-border pt-4 text-center text-xs text-muted">
            {mode === 'signup' ? (
              <>
                Already have an account?{' '}
                <Link to="/login" className="font-medium text-primary hover:underline">
                  Sign in
                </Link>
              </>
            ) : (
              <>
                New to Traction?{' '}
                <Link to="/signup" className="font-medium text-primary hover:underline">
                  Create a free workspace
                </Link>
              </>
            )}
          </div>
        </SquircleFrame>
      </div>
    </div>
  );
}
