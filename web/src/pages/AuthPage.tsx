import { useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { ArrowRight, CheckCircle2 } from 'lucide-react';
import { api, type Project } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { BrandLogo } from '@/components/BrandLogo';
import { InstallSnippet } from '@/components/InstallSnippet';
import { Button } from '@/components/ui/button';
import { Input } from '@/components/ui/input';

export function AuthPage({ mode }: { mode: 'login' | 'signup' }) {
  const navigate = useNavigate();
  const { refreshAuth } = useApp();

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
      <div className="flex min-h-screen flex-col items-center justify-center bg-background px-4 py-12">
        <div className="w-full max-w-xl rounded-xl border border-border-strong bg-surface p-6">
          <div className="mb-5 flex items-center justify-between">
            <BrandLogo size="md" />
            <span className="inline-flex items-center gap-1.5 font-mono text-[11px] text-positive">
              <CheckCircle2 className="h-3.5 w-3.5" />
              Workspace Ready
            </span>
          </div>

          <h1 className="text-lg font-semibold tracking-tight text-foreground">
            Install Traction in 10 seconds
          </h1>
          <p className="mt-1 text-xs text-muted">
            Your organization and <span className="font-mono text-foreground">{createdProject.name}</span>{' '}
            project are ready. Add this script tag to your app or fire a test event now.
          </p>

          <div className="mt-5">
            <InstallSnippet
              projectId={createdProject.id}
              publicKey={createdProject.public_write_key}
              onTestSent={() => setTestVerified(true)}
            />
          </div>

          {testVerified && (
            <div className="mt-4 rounded-md border border-positive/30 bg-positive/10 px-3 py-2 text-xs text-positive">
              Test event ingested and stored in SQLite WAL. Your dashboard is live!
            </div>
          )}

          <div className="mt-6 flex items-center justify-between border-t border-border pt-4">
            <span className="font-mono text-[11px] text-subtle">
              Key: {createdProject.public_write_key.slice(0, 14)}...
            </span>
            <Button onClick={() => navigate('/app')}>
              Open Dashboard
              <ArrowRight className="h-3.5 w-3.5" />
            </Button>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-background px-4 py-12">
      <div className="w-full max-w-sm">
        <div className="mb-6 flex justify-center">
          <Link to="/">
            <BrandLogo size="lg" />
          </Link>
        </div>

        <div className="rounded-xl border border-border-strong bg-surface p-6">
          <h1 className="text-base font-semibold tracking-tight text-foreground">
            {mode === 'signup' ? 'Create your Traction workspace' : 'Sign in to Traction'}
          </h1>
          <p className="mt-1 text-xs text-muted">
            {mode === 'signup'
              ? 'Creates your organization and production project automatically.'
              : 'Enter your credentials to access your analytics workspace.'}
          </p>

          <form onSubmit={handleSubmit} className="mt-5 space-y-3.5">
            {mode === 'signup' && (
              <>
                <div className="space-y-1">
                  <label className="text-xs font-medium text-muted">Full Name</label>
                  <Input
                    value={name}
                    onChange={(e) => setName(e.target.value)}
                    placeholder="Ada Lovelace"
                    required
                    autoFocus
                  />
                </div>
                <div className="space-y-1">
                  <label className="text-xs font-medium text-muted">
                    Organization Name <span className="text-subtle">(optional)</span>
                  </label>
                  <Input
                    value={orgName}
                    onChange={(e) => setOrgName(e.target.value)}
                    placeholder="Acme Corp"
                  />
                </div>
              </>
            )}

            <div className="space-y-1">
              <label className="text-xs font-medium text-muted">Work Email</label>
              <Input
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="you@company.com"
                required
                autoFocus={mode === 'login'}
              />
            </div>

            <div className="space-y-1">
              <label className="text-xs font-medium text-muted">Password</label>
              <Input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={mode === 'signup' ? 'At least 8 characters' : '••••••••'}
                minLength={8}
                required
              />
            </div>

            {error && (
              <div className="rounded-md border border-negative/30 bg-negative/10 px-3 py-2 text-xs text-negative">
                {error}
              </div>
            )}

            <Button type="submit" className="w-full" disabled={submitting}>
              {submitting
                ? mode === 'signup'
                  ? 'Creating workspace...'
                  : 'Signing in...'
                : mode === 'signup'
                  ? 'Create Workspace'
                  : 'Sign in'}
            </Button>
          </form>

          <div className="mt-4 border-t border-border pt-4 text-center text-xs text-muted">
            {mode === 'signup' ? (
              <>
                Already have an account?{' '}
                <Link to="/login" className="text-primary hover:underline">
                  Sign in
                </Link>
              </>
            ) : (
              <>
                New to Traction?{' '}
                <Link to="/signup" className="text-primary hover:underline">
                  Create a free workspace
                </Link>
              </>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
