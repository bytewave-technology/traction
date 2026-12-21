import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { ThemeProvider } from '@/lib/theme';
import { AppProvider, useApp } from '@/context/AppContext';
import { LandingPage } from '@/pages/LandingPage';
import { AuthPage } from '@/pages/AuthPage';
import { AppLayout } from '@/components/AppLayout';
import { WebAnalyticsPage } from '@/pages/WebAnalyticsPage';
import { EventsPage } from '@/pages/EventsPage';
import { FunnelsPage } from '@/pages/FunnelsPage';
import { RetentionPage } from '@/pages/RetentionPage';
import { ReplaysPage } from '@/pages/ReplaysPage';
import { FlagsPage } from '@/pages/FlagsPage';
import { ExperimentsPage } from '@/pages/ExperimentsPage';
import { PersonsPage } from '@/pages/PersonsPage';
import { InsightsPage } from '@/pages/InsightsPage';
import { ErrorsPage } from '@/pages/ErrorsPage';
import { SurveysPage } from '@/pages/SurveysPage';
import { SettingsPage } from '@/pages/SettingsPage';

function ProtectedRoute({ children }: { children: React.ReactNode }) {
  const { user, loading } = useApp();
  if (loading) {
    return (
      <div className="flex h-screen items-center justify-center bg-background font-mono text-xs text-muted">
        Loading Traction...
      </div>
    );
  }
  if (!user) {
    return <Navigate to="/login" replace />;
  }
  return <>{children}</>;
}

function AppRoutes() {
  return (
    <Routes>
      <Route path="/" element={<LandingPage />} />
      <Route path="/login" element={<AuthPage mode="login" />} />
      <Route path="/signup" element={<AuthPage mode="signup" />} />

      <Route
        path="/app"
        element={
          <ProtectedRoute>
            <AppLayout />
          </ProtectedRoute>
        }
      >
        <Route index element={<WebAnalyticsPage />} />
        <Route path="events" element={<EventsPage />} />
        <Route path="funnels" element={<FunnelsPage />} />
        <Route path="retention" element={<RetentionPage />} />
        <Route path="replays" element={<ReplaysPage />} />
        <Route path="flags" element={<FlagsPage />} />
        <Route path="experiments" element={<ExperimentsPage />} />
        <Route path="persons" element={<PersonsPage />} />
        <Route path="insights" element={<InsightsPage />} />
        <Route path="errors" element={<ErrorsPage />} />
        <Route path="surveys" element={<SurveysPage />} />
        <Route path="settings" element={<SettingsPage />} />
      </Route>

      <Route path="*" element={<Navigate to="/" replace />} />
    </Routes>
  );
}

export default function App() {
  return (
    <ThemeProvider>
      <AppProvider>
        <BrowserRouter>
          <AppRoutes />
        </BrowserRouter>
      </AppProvider>
    </ThemeProvider>
  );
}
