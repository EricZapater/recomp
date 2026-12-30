import { useState } from 'react';
import { ChevronDown, ChevronUp, Flame, Heart, Loader2, Route, Trash2, Weight } from 'lucide-react';
import type { Workout, WorkoutCategory, WorkoutSource } from '../../types/api';

interface WorkoutHistoryTabProps {
  workouts: Workout[];
  sourceFilter: WorkoutSource | 'all';
  onFilterChange: (source: WorkoutSource | 'all') => void;
  onDeleteManual?: (id: number) => Promise<void>;
  onChangeCategory?: (id: number, category: WorkoutCategory) => Promise<void>;
}

const SOURCE_BADGES: Record<WorkoutSource, { label: string; cls: string }> = {
  merged: { label: 'Hevy + Garmin', cls: 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30' },
  hevy: { label: 'Hevy', cls: 'bg-sky-500/15 text-sky-300 border-sky-500/30' },
  garmin: { label: 'Garmin', cls: 'bg-amber-500/15 text-amber-300 border-amber-500/30' },
  coros: { label: 'COROS', cls: 'bg-violet-500/15 text-violet-300 border-violet-500/30' },
  health_connect: { label: 'Health Connect', cls: 'bg-teal-500/15 text-teal-300 border-teal-500/30' },
  manual: { label: 'Manual', cls: 'bg-indigo-500/15 text-indigo-300 border-indigo-500/30' },
};

function resolveBadge(w: Workout): { label: string; cls: string } {
  if (w.source === 'merged') {
    if (w.wearable_source === 'coros' || w.coros_external_id) {
      return { label: 'Hevy + COROS', cls: SOURCE_BADGES.merged.cls };
    }
    if (w.wearable_source === 'health_connect' || w.health_connect_external_id) {
      return { label: 'Hevy + Health Connect', cls: SOURCE_BADGES.merged.cls };
    }
    return SOURCE_BADGES.merged;
  }
  return SOURCE_BADGES[w.source] ?? SOURCE_BADGES.hevy;
}

export function WorkoutHistoryTab({
  workouts,
  sourceFilter,
  onFilterChange,
  onDeleteManual,
  onChangeCategory,
}: WorkoutHistoryTabProps) {
  const [expandedId, setExpandedId] = useState<number | null>(null);
  const [deletingId, setDeletingId] = useState<number | null>(null);
  const [updatingCatId, setUpdatingCatId] = useState<number | null>(null);

  const handleCategoryClick = (id: number, next: WorkoutCategory, current: WorkoutCategory) => {
    if (!onChangeCategory || updatingCatId === id || next === current) return;
    setUpdatingCatId(id);
    void onChangeCategory(id, next).finally(() => setUpdatingCatId(null));
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-1.5">
        {(
          [
            { key: 'all', label: 'Tots' },
            { key: 'merged', label: 'Fusionats' },
            { key: 'hevy', label: 'Hevy' },
            { key: 'garmin', label: 'Garmin' },
            { key: 'coros', label: 'COROS' },
            { key: 'health_connect', label: 'Health Connect' },
            { key: 'manual', label: 'Manual' },
          ] as const
        ).map((item) => (
          <button
            key={item.key}
            type="button"
            onClick={() => onFilterChange(item.key)}
            className={`min-h-[34px] rounded-xl px-3 text-xs font-medium transition ${
              sourceFilter === item.key
                ? 'bg-emerald-500 text-slate-950 font-semibold'
                : 'border border-slate-700 bg-slate-900 text-slate-300 hover:bg-slate-800'
            }`}
          >
            {item.label}
          </button>
        ))}
      </div>

      {workouts.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/30 p-6 text-center">
          <p className="text-sm text-slate-400">No hi ha entrenaments sincronitzats en els últims 30 dies.</p>
          <p className="mt-1 text-xs text-slate-500">
            Configura Hevy o Garmin a Ajustos i prem el botó de sincronització de dalt.
          </p>
        </div>
      ) : (
        <div className="space-y-2.5">
          {workouts.map((w) => {
            const badge = resolveBadge(w);
            const isExpanded = expandedId === w.id;
            const exercises = Array.isArray(w.raw_payload?.exercises) ? w.raw_payload.exercises : [];
            const dt = new Date(w.started_at);

            return (
              <article key={w.id} className="rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
                <button
                  type="button"
                  onClick={() => setExpandedId(isExpanded ? null : w.id)}
                  className="flex w-full items-start justify-between gap-3 text-left"
                >
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className={`rounded-full border px-2 py-0.5 text-[10px] font-semibold ${badge.cls}`}>
                        {badge.label}
                      </span>
                      <span className="text-xs text-slate-400">
                        {dt.toLocaleDateString('ca-ES', { weekday: 'short', day: 'numeric', month: 'short' })} ·{' '}
                        {dt.toLocaleTimeString('ca-ES', { hour: '2-digit', minute: '2-digit' })}
                      </span>
                    </div>

                    <h3 className="mt-1 font-semibold text-white">{w.title || w.activity_type || 'Sessió'}</h3>
                    {w.activity_type && w.title && w.activity_type.toLowerCase() !== w.title.toLowerCase() && (
                      <p className="text-[11px] text-slate-500">Tipus: {w.activity_type}</p>
                    )}

                    <div className="mt-1.5 flex flex-wrap gap-3 text-xs tabular-nums text-slate-400">
                      {w.duration_minutes != null && <span>{w.duration_minutes} min</span>}
                      {w.total_volume_kg != null && w.total_volume_kg > 0 && (
                        <span className="inline-flex items-center gap-1 text-emerald-300">
                          <Weight className="h-3.5 w-3.5" aria-hidden="true" />
                          {w.total_volume_kg.toLocaleString('ca-ES')} kg
                        </span>
                      )}
                      {w.avg_hr != null && w.avg_hr > 0 && (
                        <span className="inline-flex items-center gap-1 text-rose-300">
                          <Heart className="h-3.5 w-3.5" aria-hidden="true" />
                          {w.avg_hr} bpm
                        </span>
                      )}
                      {w.calories_burned != null && w.calories_burned > 0 && (
                        <span className="inline-flex items-center gap-1 text-amber-300">
                          <Flame className="h-3.5 w-3.5" aria-hidden="true" />
                          {w.calories_burned} kcal
                        </span>
                      )}
                      {typeof w.raw_payload?.distance_km === 'number' && w.raw_payload.distance_km > 0 && (
                        <span className="inline-flex items-center gap-1 text-sky-300">
                          <Route className="h-3.5 w-3.5" aria-hidden="true" />
                          {w.raw_payload.distance_km} km
                        </span>
                      )}
                    </div>
                  </div>

                  <div className="flex shrink-0 flex-col items-end gap-1.5">
                    <div className="flex items-center gap-1">
                      {w.source === 'manual' && onDeleteManual && (
                        <button
                          type="button"
                          disabled={deletingId === w.id}
                          aria-label="Esborrar sessió manual"
                          onClick={(e) => {
                            e.stopPropagation();
                            setDeletingId(w.id);
                            void onDeleteManual(w.id).finally(() => setDeletingId(null));
                          }}
                          className="rounded-lg p-1.5 text-slate-500 hover:bg-slate-800 hover:text-rose-400 disabled:opacity-40"
                        >
                          <Trash2 className="h-4 w-4" aria-hidden="true" />
                        </button>
                      )}
                      {exercises.length > 0 && (
                        <span className="mt-1 shrink-0 text-slate-400">
                          {isExpanded ? <ChevronUp className="h-4 w-4" /> : <ChevronDown className="h-4 w-4" />}
                        </span>
                      )}
                    </div>

                    {onChangeCategory && (() => {
                      const effectiveCat: WorkoutCategory =
                        w.category === 'strength' || w.category === 'cardio'
                          ? w.category
                          : w.source === 'hevy' || w.source === 'merged'
                            ? 'strength'
                            : 'cardio';
                      const isUpdating = updatingCatId === w.id;
                      return (
                        <div
                          role="group"
                          aria-label="Categoria de la sessió"
                          onClick={(e) => e.stopPropagation()}
                          className="inline-flex items-center rounded-lg border border-slate-700/80 bg-slate-950/90 p-0.5 text-[10px] font-semibold"
                        >
                          {isUpdating && (
                            <Loader2 className="mx-1 h-3 w-3 animate-spin text-slate-400" aria-hidden="true" />
                          )}
                          <button
                            type="button"
                            disabled={isUpdating}
                            onClick={(e) => {
                              e.stopPropagation();
                              handleCategoryClick(w.id, 'strength', effectiveCat);
                            }}
                            className={`rounded-md px-2 py-0.5 transition ${
                              effectiveCat === 'strength'
                                ? 'bg-emerald-500/20 text-emerald-300 ring-1 ring-emerald-500/40'
                                : 'text-slate-400 hover:text-slate-200'
                            }`}
                          >
                            Força
                          </button>
                          <button
                            type="button"
                            disabled={isUpdating}
                            onClick={(e) => {
                              e.stopPropagation();
                              handleCategoryClick(w.id, 'cardio', effectiveCat);
                            }}
                            className={`rounded-md px-2 py-0.5 transition ${
                              effectiveCat === 'cardio'
                                ? 'bg-amber-500/20 text-amber-300 ring-1 ring-amber-500/40'
                                : 'text-slate-400 hover:text-slate-200'
                            }`}
                          >
                            Cardio
                          </button>
                        </div>
                      );
                    })()}
                  </div>
                </button>

                {isExpanded && exercises.length > 0 && (
                  <div className="mt-3 space-y-2.5 border-t border-slate-800 pt-3">
                    {exercises.map((ex, i) => (
                      <div key={`${ex.title ?? 'ex'}-${i}`} className="rounded-xl bg-slate-950/70 p-2.5">
                        <p className="text-xs font-semibold text-slate-200">{ex.title || `Exercici ${i + 1}`}</p>
                        {ex.sets && ex.sets.length > 0 && (
                          <div className="mt-1.5 flex flex-wrap gap-1.5">
                            {ex.sets.map((s, si) => (
                              <span
                                key={si}
                                className="rounded-lg border border-slate-800 bg-slate-900 px-2 py-0.5 text-[11px] tabular-nums text-slate-300"
                              >
                                {s.weight_kg ?? 0}kg × {s.reps ?? 0}
                                {s.rpe != null ? ` @RPE ${s.rpe}` : ''}
                              </span>
                            ))}
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                )}
              </article>
            );
          })}
        </div>
      )}
    </div>
  );
}
