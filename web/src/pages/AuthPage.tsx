import { useState } from 'react';
import { Link, Navigate, useNavigate, useSearchParams } from 'react-router-dom';
import { api } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { BrandLogo } from '@/components/BrandLogo';
import { Ramp } from '@/components/Ramp';
import { Button } from '@/components/ui/button';
import { Field, Input } from '@/components/ui/input';
import { errorMessage } from '@/components/ui/page';

// The password was right, but the browser threw the session away: in production
// it is only kept over HTTPS.
const NOT_KEPT =
  window.location.protocol === 'http:'
    ? 'Your browser didn’t keep the sign-in, because this address has no HTTPS. Open Traction over HTTPS, or start the server with APP_ENV=development while you try it out.'
    : 'Your browser didn’t keep the sign-in. Allow cookies for this address and try again.';

export function AuthPage({ mode }: { mode: 'login' | 'signup' }) {
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const { user, loading, refreshAuth } = useApp();
  const [form, setForm] = useState({ name: '', org_name: '', email: '', password: '' });
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');
  const signup = mode === 'signup';

  // Only ever a page of ours: never follow a link to another site.
  const next = params.get('next');
  const after = next && /^\/app(\/|\?|$)/.test(next) ? next : '/app';

  if (user && !loading && !submitting) return <Navigate to={after} replace />;

  const set = (key: keyof typeof form) => (e: React.ChangeEvent<HTMLInputElement>) => setForm((f) => ({ ...f, [key]: e.target.value }));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setSubmitting(true);
    try {
      if (signup) {
        const res = await api.signup({ ...form, org_name: form.org_name || undefined });
        if (!(await refreshAuth())) throw new Error(NOT_KEPT);
        // Someone connecting an app goes back to that, not to the setup.
        navigate(next ? after : `/app/${res.default_project.id}/setup`, { replace: true });
      } else {
        await api.login({ email: form.email, password: form.password });
        if (!(await refreshAuth())) throw new Error(NOT_KEPT);
        navigate(after, { replace: true });
      }
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="grid min-h-dvh lg:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)]">
      <div className="flex flex-col px-5 py-6 sm:px-10">
        <Link to="/" className="self-start rounded"><BrandLogo /></Link>
        <main className="mx-auto flex w-full max-w-sm flex-1 flex-col justify-center py-10">
          <h1 className="text-2xl font-semibold">{signup ? 'Create your account' : 'Sign in'}</h1>
          <p className="mt-1.5 text-sm text-muted">{signup ? 'You get an organization with one project, ready to take events.' : 'Good to see you again.'}</p>
          <form onSubmit={submit} className="mt-7 space-y-4">
            {signup && (
              <>
                <Field label="Your name"><Input value={form.name} onChange={set('name')} autoComplete="name" required autoFocus /></Field>
                <Field label="Company or team" hint="Optional"><Input value={form.org_name} onChange={set('org_name')} autoComplete="organization" /></Field>
              </>
            )}
            <Field label="Email"><Input type="email" value={form.email} onChange={set('email')} autoComplete="email" required autoFocus={!signup} /></Field>
            <Field label="Password" hint={signup ? 'At least 8 characters' : undefined}>
              <Input type="password" value={form.password} onChange={set('password')} autoComplete={signup ? 'new-password' : 'current-password'} minLength={signup ? 8 : undefined} required />
            </Field>
            {error && <p role="alert" className="rounded-lg bg-negative/10 px-3 py-2.5 text-sm text-negative">{error}</p>}
            <Button type="submit" size="lg" className="w-full" disabled={submitting}>
              {signup ? (submitting ? 'Creating your account…' : 'Create account') : submitting ? 'Signing in…' : 'Sign in'}
            </Button>
          </form>
          <p className="mt-6 text-sm text-muted">
            {signup ? 'Have an account?' : 'New here?'}{' '}
            <Link to={{ pathname: signup ? '/login' : '/signup', search: params.toString() }} className="link">{signup ? 'Sign in' : 'Create an account'}</Link>
          </p>
        </main>
      </div>
      <div className="relative hidden overflow-hidden bg-[#2f56e0] lg:block" aria-hidden="true">
        <Ramp white className="absolute inset-0 h-full w-full" />
      </div>
    </div>
  );
}
