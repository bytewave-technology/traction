import { lazy, Suspense } from 'react';
import { BrowserRouter, Link, Navigate, Route, Routes, useLocation, useParams } from 'react-router-dom';
import { QueryClientProvider } from '@tanstack/react-query';
import { Toaster } from 'sonner';
import { ThemeProvider, useTheme } from '@/lib/theme';
import { queryClient } from '@/lib/query';
import { AppProvider, useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { ConfirmProvider } from '@/components/ui/confirm';
import { EmptyState, ErrorState } from '@/components/ui/page';
import { BrandLogo } from '@/components/BrandLogo';
import { ErrorBoundary } from '@/components/ErrorBoundary';

// Every page is its own file, so the first one opens without the rest. So is
// the app's frame, which the landing page has no use for.
const layout = () => import('@/components/AppLayout');
if (location.pathname.startsWith('/app')) void layout().catch(() => {});
const AppLayout = lazy(() => layout().then((m) => ({ default: m.AppLayout })));
const LandingPage = lazy(() => import('@/pages/LandingPage').then((m) => ({ default: m.LandingPage })));
const AuthPage = lazy(() => import('@/pages/AuthPage').then((m) => ({ default: m.AuthPage })));
const OverviewPage = lazy(() => import('@/pages/OverviewPage').then((m) => ({ default: m.OverviewPage })));
const SetupPage = lazy(() => import('@/pages/SetupPage').then((m) => ({ default: m.SetupPage })));
const EventsPage = lazy(() => import('@/pages/EventsPage').then((m) => ({ default: m.EventsPage })));
const InsightsPage = lazy(() => import('@/pages/InsightsPage').then((m) => ({ default: m.InsightsPage })));
const DashboardsPage = lazy(() => import('@/pages/DashboardsPage').then((m) => ({ default: m.DashboardsPage })));
const DashboardPage = lazy(() => import('@/pages/DashboardsPage').then((m) => ({ default: m.DashboardPage })));
const PersonsPage = lazy(() => import('@/pages/PersonsPage').then((m) => ({ default: m.PersonsPage })));
const FlagsPage = lazy(() => import('@/pages/FlagsPage').then((m) => ({ default: m.FlagsPage })));
const ExperimentsPage = lazy(() => import('@/pages/ExperimentsPage').then((m) => ({ default: m.ExperimentsPage })));
const SurveysPage = lazy(() => import('@/pages/SurveysPage').then((m) => ({ default: m.SurveysPage })));
const ReplaysPage = lazy(() => import('@/pages/ReplaysPage').then((m) => ({ default: m.ReplaysPage })));
const ErrorsPage = lazy(() => import('@/pages/ErrorsPage').then((m) => ({ default: m.ErrorsPage })));
const ConnectPage = lazy(() => import('@/pages/ConnectPage').then((m) => ({ default: m.ConnectPage })));
const SettingsPage = lazy(() => import('@/pages/SettingsPage').then((m) => ({ default: m.SettingsPage })));

function SignedIn({ children }: { children: React.ReactNode }) {
  const { user, loading, offline, refreshAuth } = useApp();
  const { pathname, search } = useLocation();
  if (loading) {
    return (
      <div className="flex h-dvh items-center justify-center" role="status" aria-label="Loading">
        <span className="animate-pulse"><BrandLogo size="lg" showWordmark={false} /></span>
      </div>
    );
  }
  if (offline) {
    return (
      <div className="flex h-dvh items-center justify-center">
        <ErrorState error={new Error('The Traction server can’t be reached. Check that it is running and try again.')} onRetry={refreshAuth} />
      </div>
    );
  }
  if (!user) return <Navigate to={`/login?next=${encodeURIComponent(pathname + search)}`} replace />;
  return <>{children}</>;
}

/** /app and the old addresses (/app/funnels) lead to the last project used. */
const OLD_PAGES: Record<string, string> = {
  setup: 'setup', dashboards: 'dashboards', events: 'events', insights: 'insights', funnels: 'insights/funnel', retention: 'insights/retention', persons: 'persons',
  replays: 'replays', flags: 'flags', experiments: 'experiments', errors: 'errors', surveys: 'surveys', settings: 'settings',
};

function ToProject() {
  const { currentProject } = useApp();
  if (!currentProject) {
    return (
      <div className="flex h-dvh items-center justify-center">
        <EmptyState title="You have no projects" description="Ask the owner of your organization to add you to one, or create your own organization." />
      </div>
    );
  }
  return <Navigate to={`/app/${currentProject.id}`} replace />;
}

function ProjectShell() {
  const { projectId = '', '*': rest = '' } = useParams();
  const { search } = useLocation();
  const { currentProject, allProjects } = useApp();
  if (OLD_PAGES[projectId]) {
    let last = localStorage.getItem('traction_project');
    if (!allProjects.some((p) => p.id === last)) last = allProjects[0]?.id ?? null;
    return <Navigate to={last ? `/app/${last}/${OLD_PAGES[projectId]}${rest ? `/${rest}` : ''}${search}` : '/app'} replace />;
  }
  if (!currentProject) {
    return (
      <div className="flex h-dvh items-center justify-center">
        <EmptyState
          title="This project isn’t here"
          description="It may have been deleted, or your account may not have access to it."
          action={<Button asChild><Link to="/app">Open my projects</Link></Button>}
        />
      </div>
    );
  }
  // A new project is a new screen: nothing of the old one may stay on it.
  return <AppLayout key={currentProject.id} />;
}

function Toasts() {
  const { theme } = useTheme();
  return (
    <Toaster
      theme={theme}
      position="bottom-right"
      toastOptions={{
        style: { background: 'var(--surface)', color: 'var(--fg)', border: '1px solid var(--border-strong)', fontFamily: 'inherit', fontSize: 14 },
      }}
    />
  );
}

export default function App() {
  return (
    <ThemeProvider>
      <QueryClientProvider client={queryClient}>
        <BrowserRouter>
          <AppProvider>
            <ConfirmProvider>
              <ErrorBoundary full><Suspense fallback={null}>
                <Routes>
                  <Route path="/" element={<LandingPage />} />
                  <Route path="/login" element={<AuthPage mode="login" />} />
                  <Route path="/signup" element={<AuthPage mode="signup" />} />
                  <Route path="/app" element={<SignedIn><ToProject /></SignedIn>} />
                  <Route path="/app/connect" element={<SignedIn><ConnectPage /></SignedIn>} />
                  <Route path="/app/:projectId" element={<SignedIn><ProjectShell /></SignedIn>}>
                    <Route index element={<OverviewPage />} />
                    <Route path="setup" element={<SetupPage />} />
                    <Route path="events" element={<EventsPage />} />
                    <Route path="insights/:kind?" element={<InsightsPage />} />
                    <Route path="dashboards" element={<DashboardsPage />} />
                    <Route path="dashboards/:dashboardId" element={<DashboardPage />} />
                    <Route path="persons/:personId?" element={<PersonsPage />} />
                    <Route path="flags/:flagKey?" element={<FlagsPage />} />
                    <Route path="experiments/:experimentId?" element={<ExperimentsPage />} />
                    <Route path="surveys/:surveyId?" element={<SurveysPage />} />
                    <Route path="replays/:replayId?" element={<ReplaysPage />} />
                    <Route path="errors/:issueId?" element={<ErrorsPage />} />
                    <Route path="settings/:section?" element={<SettingsPage />} />
                    <Route path="*" element={<Navigate to="." replace />} />
                  </Route>
                  <Route path="*" element={<Navigate to="/" replace />} />
                </Routes>
              </Suspense></ErrorBoundary>
              <Toasts />
            </ConfirmProvider>
          </AppProvider>
        </BrowserRouter>
      </QueryClientProvider>
    </ThemeProvider>
  );
}
