import type { ReactNode } from 'react';
import { NavLink, Link } from 'react-router-dom';
import {
  Activity,
  Bot,
  Dumbbell,
  Home,
  Settings,
  Shield,
  Trophy,
  Utensils,
} from 'lucide-react';
import { useAuthStore } from '../store/authStore';

interface AppLayoutProps {
  children: ReactNode;
}

export function AppLayout({ children }: AppLayoutProps) {
  const user = useAuthStore((s) => s.user);
  const isMaster = user?.role === 'master';

  const navItems = [
    { to: '/', label: 'Inici', icon: Home, end: true },
    { to: '/meals', label: 'Àpats', icon: Utensils },
    { to: '/workouts', label: 'Entrenos', icon: Dumbbell },
    { to: '/progress', label: 'Progrés', icon: Activity },
    { to: '/coach', label: 'Coach', icon: Bot },
    { to: '/settings', label: 'Ajustos', icon: Settings },
  ];

  return (
    <div className="min-h-dvh bg-slate-950 text-slate-100 flex flex-col">
      <header className="sticky top-0 z-30 border-b border-slate-800/80 bg-slate-950/90 backdrop-blur">
        <div className="mx-auto flex max-w-3xl items-center justify-between px-4 py-3">
          <Link to="/" className="flex items-center gap-2.5">
            <img src="/icon.svg" alt="" className="h-8 w-8 rounded-lg" />
            <div>
              <span className="font-semibold tracking-tight text-white">Recomp</span>
              <span className="ml-2 rounded-full bg-emerald-500/15 px-2 py-0.5 text-xs font-medium text-emerald-300">
                {user?.name}
              </span>
            </div>
          </Link>

          <div className="flex items-center gap-2">
            <NavLink
              to="/rpg"
              className={({ isActive }) =>
                `inline-flex min-h-[38px] items-center gap-1.5 rounded-xl px-3 py-1.5 text-xs font-semibold transition ${
                  isActive
                    ? 'bg-emerald-500/20 text-emerald-300 ring-1 ring-emerald-500/40'
                    : 'bg-slate-900 text-amber-300 hover:bg-slate-800'
                }`
              }
            >
              <Trophy className="h-3.5 w-3.5" aria-hidden="true" />
              <span>RPG</span>
            </NavLink>
            {isMaster && (
              <NavLink
                to="/admin/users"
                className={({ isActive }) =>
                  `inline-flex min-h-[38px] items-center gap-1.5 rounded-xl px-3 py-1.5 text-xs font-medium transition ${
                    isActive
                      ? 'bg-emerald-500/20 text-emerald-300 ring-1 ring-emerald-500/40'
                      : 'bg-slate-900 text-slate-300 hover:bg-slate-800'
                  }`
                }
              >
                <Shield className="h-3.5 w-3.5" aria-hidden="true" />
                <span>Usuaris</span>
              </NavLink>
            )}
          </div>
        </div>
      </header>

      <main className="mx-auto w-full max-w-3xl flex-1 px-4 pb-24 pt-5 sm:pb-10">
        {children}
      </main>

      <nav
        aria-label="Navegació principal"
        className="fixed inset-x-0 bottom-0 z-30 border-t border-slate-800 bg-slate-950/95 backdrop-blur pb-[env(safe-area-inset-bottom)]"
      >
        <div className="mx-auto grid max-w-3xl grid-cols-6">
          {navItems.map((item) => {
            const Icon = item.icon;
            return (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                className={({ isActive }) =>
                  `flex min-h-[56px] flex-col items-center justify-center gap-1 px-1 py-2 text-[11px] font-medium transition ${
                    isActive
                      ? 'text-emerald-400'
                      : 'text-slate-400 hover:text-slate-200'
                  }`
                }
              >
                <Icon className="h-5 w-5" aria-hidden="true" />
                <span>{item.label}</span>
              </NavLink>
            );
          })}
        </div>
      </nav>
    </div>
  );
}
