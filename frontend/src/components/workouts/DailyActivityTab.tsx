import { Flame, Footprints, Heart, Moon } from 'lucide-react';
import type { DailyActivity } from '../../types/api';

interface DailyActivityTabProps {
  activity: DailyActivity[];
  stepsTarget: number;
}

function formatSleep(minutes: number | null): string {
  if (minutes == null || minutes <= 0) return '—';
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  return `${h}h ${String(m).padStart(2, '0')}m`;
}

export function DailyActivityTab({ activity, stepsTarget }: DailyActivityTabProps) {
  if (activity.length === 0) {
    return (
      <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/30 p-6 text-center">
        <p className="text-sm text-slate-400">Encara no hi ha dades d&apos;activitat diària de Garmin.</p>
      </div>
    );
  }

  return (
    <div className="space-y-2.5">
      {activity.map((d) => {
        const pct = Math.min(100, Math.round((d.steps / Math.max(1, stepsTarget)) * 100));
        const reached = d.steps >= stepsTarget;
        return (
          <div key={d.activity_date} className="space-y-2 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
            <div className="flex items-center justify-between text-xs">
              <span className="font-semibold text-white">{d.activity_date}</span>
              <span className={`inline-flex items-center gap-1 font-semibold tabular-nums ${reached ? 'text-emerald-300' : 'text-slate-200'}`}>
                <Footprints className="h-3.5 w-3.5 text-emerald-400" aria-hidden="true" />
                {d.steps.toLocaleString('ca-ES')} / {stepsTarget.toLocaleString('ca-ES')}
              </span>
            </div>

            <div className="h-2 w-full overflow-hidden rounded-full bg-slate-800">
              <div
                className={`h-full rounded-full ${reached ? 'bg-emerald-400' : 'bg-teal-500'}`}
                style={{ width: `${pct}%` }}
              />
            </div>

            <div className="flex flex-wrap gap-4 text-[11px] tabular-nums text-slate-400">
              <span className="inline-flex items-center gap-1">
                <Moon className="h-3.5 w-3.5 text-sky-400" aria-hidden="true" /> Son: {formatSleep(d.sleep_minutes)}
              </span>
              <span className="inline-flex items-center gap-1">
                <Flame className="h-3.5 w-3.5 text-amber-400" aria-hidden="true" /> Actives: {d.active_kcal} kcal
              </span>
              {d.resting_hr != null && (
                <span className="inline-flex items-center gap-1">
                  <Heart className="h-3.5 w-3.5 text-rose-400" aria-hidden="true" /> Repòs: {d.resting_hr} bpm
                </span>
              )}
            </div>
          </div>
        );
      })}
    </div>
  );
}
