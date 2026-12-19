import { useEffect } from 'react';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { AppLayout } from './components/AppLayout';
import { AIConsensusLogsPage } from './pages/AIConsensusLogsPage';
import { AdminUsersPage } from './pages/AdminUsersPage';
import { CoachPage } from './pages/CoachPage';
import { DashboardPage } from './pages/DashboardPage';
import { GamificationPage } from './pages/GamificationPage';
import { LoginPage } from './pages/LoginPage';
import { MealsPage } from './pages/MealsPage';
import { ProgressPage } from './pages/ProgressPage';
import { SettingsPage } from './pages/SettingsPage';
import { SetupPage } from './pages/SetupPage';
import { WorkoutsPage } from './pages/WorkoutsPage';
import { useAuthStore } from './store/authStore';

export function App() {
  const { user, needsSetup, initializing, bootstrap } = useAuthStore();

  useEffect(() => {
    void bootstrap();
  }, [bootstrap]);

  if (initializing) {
    return (
      <div className="flex min-h-dvh items-center justify-center bg-slate-950 text-sm text-slate-400">
        Carregant Recomp...
      </div>
    );
  }

  if (needsSetup) {
    return <SetupPage />;
  }

  if (!user) {
    return <LoginPage />;
  }

  return (
    <BrowserRouter>
      <AppLayout>
        <Routes>
          <Route path="/" element={<DashboardPage />} />
          <Route path="/meals" element={<MealsPage />} />
          <Route path="/meals/new" element={<Navigate to="/meals" replace />} />
          <Route path="/workouts" element={<WorkoutsPage />} />
          <Route path="/plan" element={<Navigate to="/workouts" replace />} />
          <Route path="/progress" element={<ProgressPage />} />
          <Route path="/body" element={<Navigate to="/progress" replace />} />
          <Route path="/rpg" element={<GamificationPage />} />
          <Route path="/coach" element={<CoachPage />} />
          <Route path="/settings" element={<SettingsPage />} />
          <Route path="/ai-logs" element={<AIConsensusLogsPage />} />
          <Route
            path="/admin/users"
            element={user.role === 'master' ? <AdminUsersPage /> : <Navigate to="/" replace />}
          />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </AppLayout>
    </BrowserRouter>
  );
}

export default App;
