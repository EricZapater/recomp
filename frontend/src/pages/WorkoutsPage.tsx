import { useCallback, useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { Plus, RefreshCw, ShieldAlert, Upload } from 'lucide-react';
import { fetchDashboard } from '../api/dashboard';
import { listOffDays } from '../api/offDays';
import { fetchIntegrations, fetchSettings } from '../api/settings';
import {
  createManualWorkout,
  deleteManualWorkout,
  importHealthConnectFile,
  listDailyActivity,
  listWorkouts,
  submitGarminMFA,
  syncAllIntegrations,
  updateWorkoutCategory,
  upsertDailyActivity,
} from '../api/workouts';
import { DailyActivityTab } from '../components/workouts/DailyActivityTab';
import { WorkoutHistoryTab } from '../components/workouts/WorkoutHistoryTab';
import type {
  DailyActivity,
  DashboardData,
  IntegrationsStatus,
  OffDay,
  UpsertDailyActivityPayload,
  Workout,
  WorkoutCategory,
  WorkoutSource,
} from '../types/api';

import { getTodayLocalISO } from '../utils/dates';

type TabKey = 'history' | 'activity';

const SOURCE_LABELS: Record<string, string> = {
  hevy: 'Hevy',
  garmin: 'Garmin',
  coros: 'COROS',
  health_connect: 'Health Connect',
  manual: 'Manual',
};

function formatSyncTime(iso: string | null): string {
  if (!iso) return 'Mai';
  const dt = new Date(iso);
  return dt.toLocaleString('ca-ES', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
}

function defaultLocalDateTime(): string {
  const now = new Date();
  const tzOffsetMs = now.getTimezoneOffset() * 60000;
  return new Date(now.getTime() - tzOffsetMs).toISOString().slice(0, 16);
}

const MANUAL_SPORTS = [
  { value: 'running', label: 'Córrer' },
  { value: 'cycling', label: 'Bici / Ciclisme' },
  { value: 'swimming', label: 'Piscina / Natació' },
  { value: 'trail_running', label: 'Trail running' },
  { value: 'walking', label: 'Caminada ràpida' },
  { value: 'hiking', label: 'Senderisme' },
  { value: 'rowing', label: 'Rem' },
  { value: 'elliptical', label: 'El·líptica' },
  { value: 'cardio', label: 'Altres cardio' },
  { value: 'strength_training', label: 'Força' },
];

export function WorkoutsPage() {
  const [tab, setTab] = useState<TabKey>('history');
  const [sourceFilter, setSourceFilter] = useState<WorkoutSource | 'all'>('all');

  const [integrations, setIntegrations] = useState<IntegrationsStatus | null>(null);
  const [stepsTarget, setStepsTarget] = useState(7500);
  const [strengthTarget, setStrengthTarget] = useState(4);
  const [cardioTarget, setCardioTarget] = useState(2);
  const [weeklyProgress, setWeeklyProgress] = useState<DashboardData['weekly'] | null>(null);
  const [workouts, setWorkouts] = useState<Workout[]>([]);
  const [activity, setActivity] = useState<DailyActivity[]>([]);
  const [todayOffDay, setTodayOffDay] = useState<OffDay | null>(null);
  const [loading, setLoading] = useState(true);

  const [syncingAll, setSyncingAll] = useState(false);
  const [importingHC, setImportingHC] = useState(false);
  const hcFileInputRef = useRef<HTMLInputElement | null>(null);
  const [mfaRequired, setMfaRequired] = useState(false);
  const [mfaCode, setMfaCode] = useState('');
  const [submittingMfa, setSubmittingMfa] = useState(false);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  // Manual cardio / workout logging
  const [showManualForm, setShowManualForm] = useState(false);
  const [manualType, setManualType] = useState('running');
  const [manualTitle, setManualTitle] = useState('');
  const [manualStartedAt, setManualStartedAt] = useState(defaultLocalDateTime);
  const [manualDuration, setManualDuration] = useState('45');
  const [manualDistance, setManualDistance] = useState('');
  const [manualCalories, setManualCalories] = useState('');
  const [manualAvgHR, setManualAvgHR] = useState('');
  const [savingManual, setSavingManual] = useState(false);

  const loadAll = useCallback(async (source: WorkoutSource | 'all') => {
    const today = getTodayLocalISO();
    const [integ, cfg, dash, wk, act, offRes] = await Promise.all([
      fetchIntegrations(),
      fetchSettings(),
      fetchDashboard(today).catch(() => null),
      listWorkouts(30, source),
      listDailyActivity(14),
      listOffDays(today, today).catch(() => [] as OffDay[]),
    ]);
    setIntegrations(integ);
    setMfaRequired(integ.garmin_mfa_pending);
    setStepsTarget(cfg.steps_target);
    setStrengthTarget(cfg.strength_sessions_target);
    setCardioTarget(cfg.cardio_sessions_target);
    setWeeklyProgress(dash?.weekly ?? null);
    setWorkouts(wk);
    setActivity(act);
    setTodayOffDay(offRes[0] ?? null);
  }, []);

  useEffect(() => {
    let active = true;
    setLoading(true);
    loadAll(sourceFilter)
      .catch((err) => {
        if (active) {
          setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error carregant entrenaments' });
        }
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [sourceFilter, loadAll]);

  const handleSyncAll = async () => {
    setSyncingAll(true);
    setFeedback(null);
    try {
      const res = await syncAllIntegrations(3);
      if (res.mfa_required) {
        setMfaRequired(true);
      }
      await loadAll(sourceFilter);
      const hasError = res.providers.some((p) => p.status === 'error');
      const summaryText = res.notes && res.notes.length > 0 ? res.notes.join(' · ') : 'Sincronització completada.';
      setFeedback({ type: hasError ? 'err' : 'ok', text: summaryText });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error sincronitzant integracions' });
      setIntegrations(await fetchIntegrations().catch(() => integrations));
    } finally {
      setSyncingAll(false);
    }
  };

  const handleSubmitMFA = async (e: FormEvent) => {
    e.preventDefault();
    setSubmittingMfa(true);
    setFeedback(null);
    try {
      const res = await submitGarminMFA(mfaCode);
      setMfaRequired(false);
      setMfaCode('');
      await loadAll(sourceFilter);
      setFeedback({
        type: 'ok',
        text: `MFA verificat! Sincronitzats ${res.daily_synced} dies i ${res.workouts_synced} sessions.`,
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Codi MFA incorrecte' });
    } finally {
      setSubmittingMfa(false);
    }
  };

  const handleImportHCFile = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    setImportingHC(true);
    setFeedback(null);
    try {
      const res = await importHealthConnectFile(file);
      await loadAll(sourceFilter);
      setFeedback({
        type: 'ok',
        text: `Health Connect importat: ${res.daily_synced} dies i ${res.workouts_synced} sessions (${res.merged} fusionades).`,
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error important arxiu de Health Connect' });
    } finally {
      setImportingHC(false);
    }
  };

  const handleSaveManualWorkout = async (e: FormEvent) => {
    e.preventDefault();
    setSavingManual(true);
    setFeedback(null);
    try {
      await createManualWorkout({
        activity_type: manualType,
        title: manualTitle.trim() || undefined,
        started_at: manualStartedAt || undefined,
        duration_minutes: Number(manualDuration),
        distance_km: manualDistance.trim() ? Number(manualDistance) : null,
        calories_burned: manualCalories.trim() ? Number(manualCalories) : null,
        avg_hr: manualAvgHR.trim() ? Number(manualAvgHR) : null,
      });
      await loadAll(sourceFilter);
      setShowManualForm(false);
      setManualTitle('');
      setManualDistance('');
      setManualCalories('');
      setManualAvgHR('');
      setTab('history');
      setFeedback({ type: 'ok', text: 'Sessió registrada correctament.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error registrant sessió' });
    } finally {
      setSavingManual(false);
    }
  };

  const handleDeleteManual = async (id: number) => {
    setFeedback(null);
    try {
      await deleteManualWorkout(id);
      await loadAll(sourceFilter);
      setFeedback({ type: 'ok', text: 'Sessió manual eliminada.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'No s\'ha pogut eliminar la sessió' });
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="text-xl font-semibold text-white">Entrenaments i Activitat</h1>
        <button
          type="button"
          onClick={() => setShowManualForm((v) => !v)}
          className="inline-flex min-h-[38px] items-center gap-1.5 rounded-xl bg-indigo-500/20 px-3.5 text-xs font-semibold text-indigo-200 hover:bg-indigo-500/30"
        >
          <Plus className="h-3.5 w-3.5" aria-hidden="true" />
          <span>{showManualForm ? 'Tancar formulari' : 'Registrar cardio / activitat'}</span>
        </button>
      </div>

      {todayOffDay?.skip_workouts && (
        <div className="rounded-2xl border border-amber-500/40 bg-amber-500/10 px-4 py-2.5 text-xs text-amber-100">
          <strong className="text-amber-200">
            {todayOffDay.label ? `Dia lliure (${todayOffDay.label}):` : 'Dia lliure:'}
          </strong>{' '}
          l&apos;entrenament és opcional avui i no hi ha penalitzacions. Si entrenes, compta com a extra (+25 XP / +10 RC)!
        </div>
      )}

      {showManualForm && (
        <form onSubmit={handleSaveManualWorkout} className="space-y-3 rounded-2xl border border-indigo-500/30 bg-slate-900/80 p-4">
          <h2 className="text-sm font-semibold text-white">Nou registre manual (cardio o força)</h2>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
            <div>
              <label htmlFor="mw-type" className="mb-1 block text-xs text-slate-400">Esport</label>
              <select
                id="mw-type"
                value={manualType}
                onChange={(e) => setManualType(e.target.value)}
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              >
                {MANUAL_SPORTS.map((sp) => (
                  <option key={sp.value} value={sp.value}>
                    {sp.label}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label htmlFor="mw-duration" className="mb-1 block text-xs text-slate-400">Durada (min)</label>
              <input
                id="mw-duration"
                type="number"
                required
                min={1}
                max={720}
                value={manualDuration}
                onChange={(e) => setManualDuration(e.target.value)}
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="mw-when" className="mb-1 block text-xs text-slate-400">Data i hora</label>
              <input
                id="mw-when"
                type="datetime-local"
                value={manualStartedAt}
                onChange={(e) => setManualStartedAt(e.target.value)}
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="mw-dist" className="mb-1 block text-xs text-slate-400">Distància (km · opcional)</label>
              <input
                id="mw-dist"
                type="number"
                step="0.01"
                min={0}
                value={manualDistance}
                onChange={(e) => setManualDistance(e.target.value)}
                placeholder="Ex: 5.5"
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="mw-cal" className="mb-1 block text-xs text-slate-400">Calories (kcal · opcional)</label>
              <input
                id="mw-cal"
                type="number"
                min={0}
                value={manualCalories}
                onChange={(e) => setManualCalories(e.target.value)}
                placeholder="Ex: 380"
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="mw-hr" className="mb-1 block text-xs text-slate-400">FC mitjana (bpm · opcional)</label>
              <input
                id="mw-hr"
                type="number"
                min={30}
                max={240}
                value={manualAvgHR}
                onChange={(e) => setManualAvgHR(e.target.value)}
                placeholder="Ex: 142"
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
          </div>
          <div>
            <label htmlFor="mw-title" className="mb-1 block text-xs text-slate-400">Títol / notes (opcional)</label>
            <input
              id="mw-title"
              type="text"
              value={manualTitle}
              onChange={(e) => setManualTitle(e.target.value)}
              placeholder="Ex: Piscina crol suau, Sortida bici Z2..."
              className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setShowManualForm(false)}
              className="min-h-[38px] rounded-xl border border-slate-700 px-3.5 text-xs font-medium text-slate-300 hover:bg-slate-800"
            >
              Cancel·lar
            </button>
            <button
              type="submit"
              disabled={savingManual}
              className="min-h-[38px] rounded-xl bg-indigo-500 px-4 text-xs font-semibold text-white hover:bg-indigo-400 disabled:opacity-50"
            >
              {savingManual ? 'Desant...' : 'Desar sessió'}
            </button>
          </div>
        </form>
      )}

      {/* Unified sync bar */}
      {(() => {
        const activeChips: { label: string; lastSync: string | null; error: string | null; cls: string }[] = [];
        if (integrations?.hevy_configured && integrations.hevy_enabled) {
          activeChips.push({
            label: 'Hevy',
            lastSync: integrations.hevy_last_sync_at,
            error: integrations.hevy_last_error,
            cls: 'border-sky-500/30 bg-sky-500/15 text-sky-300',
          });
        }
        if (integrations?.garmin_configured && integrations.garmin_enabled) {
          activeChips.push({
            label: 'Garmin',
            lastSync: integrations.garmin_last_sync_at,
            error: integrations.garmin_last_error,
            cls: 'border-amber-500/30 bg-amber-500/15 text-amber-300',
          });
        }
        if (integrations?.coros_configured && integrations.coros_enabled) {
          activeChips.push({
            label: 'COROS',
            lastSync: integrations.coros_last_sync_at,
            error: integrations.coros_last_error,
            cls: 'border-violet-500/30 bg-violet-500/15 text-violet-300',
          });
        }
        if (integrations?.health_connect_configured && integrations.health_connect_enabled) {
          activeChips.push({
            label: 'Health Connect / Apple',
            lastSync: integrations.health_connect_last_sync_at,
            error: integrations.health_connect_last_error,
            cls: 'border-teal-500/30 bg-teal-500/15 text-teal-300',
          });
        }

        const hasPullProvider = Boolean(
          (integrations?.hevy_configured && integrations.hevy_enabled) ||
            (integrations?.garmin_configured && integrations.garmin_enabled) ||
            (integrations?.coros_configured && integrations.coros_enabled),
        );

        const latestIso = activeChips
          .map((c) => c.lastSync)
          .filter((v): v is string => Boolean(v))
          .sort()
          .pop() ?? null;
        const activeErrors = activeChips.filter((c) => Boolean(c.error));

        return (
          <section className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-800 bg-slate-900/70 p-4">
            <div className="min-w-0 flex-1 space-y-1.5">
              <div className="flex flex-wrap items-center gap-1.5">
                {activeChips.length > 0 ? (
                  activeChips.map((chip) => (
                    <span
                      key={chip.label}
                      className={`rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${chip.cls}`}
                    >
                      {chip.label}
                    </span>
                  ))
                ) : (
                  <p className="text-xs text-slate-400">
                    Cap integració activa.{' '}
                    <Link to="/settings" className="font-semibold text-emerald-400 hover:text-emerald-300">
                      Configura i marca què vols sincronitzar a Ajustos
                    </Link>
                  </p>
                )}
              </div>
              {activeChips.length > 0 && (
                <p className="text-[11px] text-slate-400">
                  Última sincronització: {formatSyncTime(latestIso)} · Automàtica amb el timer i el resum matinal
                </p>
              )}
              {activeErrors.map((item) => (
                <p key={item.label} className="truncate text-[11px] text-rose-400">
                  {item.label}: {item.error}
                </p>
              ))}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {integrations?.health_connect_enabled && (
                <>
                  <input
                    ref={hcFileInputRef}
                    type="file"
                    accept=".json,.csv,.zip,.db,.sqlite"
                    className="hidden"
                    onChange={(e) => void handleImportHCFile(e)}
                  />
                  <button
                    type="button"
                    disabled={importingHC}
                    onClick={() => hcFileInputRef.current?.click()}
                    className="inline-flex min-h-[40px] items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-950 px-3 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-40"
                  >
                    <Upload className={`h-3.5 w-3.5 ${importingHC ? 'animate-pulse' : ''}`} aria-hidden="true" />
                    <span>{importingHC ? 'Important...' : 'Importar arxiu'}</span>
                  </button>
                </>
              )}

              <button
                type="button"
                disabled={!hasPullProvider || syncingAll}
                onClick={() => void handleSyncAll()}
                className="inline-flex min-h-[40px] items-center gap-1.5 rounded-xl bg-emerald-500 px-4 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-40"
              >
                <RefreshCw className={`h-3.5 w-3.5 ${syncingAll ? 'animate-spin' : ''}`} aria-hidden="true" />
                <span>{syncingAll ? 'Sincronitzant...' : 'Sincronitzar'}</span>
              </button>
            </div>
          </section>
        );
      })()}

      {/* Garmin MFA input */}
      {mfaRequired && (
        <form onSubmit={handleSubmitMFA} className="space-y-3 rounded-2xl border border-amber-500/40 bg-amber-500/10 p-4">
          <div className="flex items-center gap-2 text-sm font-semibold text-amber-200">
            <ShieldAlert className="h-4 w-4" aria-hidden="true" />
            <span>Verificació MFA de Garmin requerida</span>
          </div>
          <p className="text-xs text-amber-100/80">
            Introdueix el codi de verificació que t&apos;ha enviat Garmin per desar els tokens persistents.
          </p>
          <div className="flex gap-2">
            <input
              type="text"
              required
              inputMode="numeric"
              value={mfaCode}
              onChange={(e) => setMfaCode(e.target.value)}
              placeholder="Codi MFA (ex: 123456)"
              className="min-h-[42px] flex-1 rounded-xl border border-amber-500/40 bg-slate-950 px-3 text-sm text-white"
            />
            <button
              type="submit"
              disabled={submittingMfa}
              className="min-h-[42px] rounded-xl bg-amber-400 px-4 text-xs font-semibold text-slate-950 hover:bg-amber-300 disabled:opacity-50"
            >
              {submittingMfa ? 'Verificant...' : 'Enviar codi'}
            </button>
          </div>
        </form>
      )}

      {feedback && (
        <div
          role="status"
          className={`rounded-xl border px-4 py-2.5 text-xs ${
            feedback.type === 'ok'
              ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200'
              : 'border-rose-500/40 bg-rose-500/10 text-rose-200'
          }`}
        >
          {feedback.text}
        </div>
      )}

      {/* Weekly session goals summary (replaces hidden workout plan) */}
      <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/70 p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold text-white">Objectiu setmanal de sessions</h2>
            {weeklyProgress && (
              <p className="text-[11px] text-slate-400">
                Setmana {weeklyProgress.week_start} → {weeklyProgress.week_end}
              </p>
            )}
          </div>
          <Link
            to="/settings"
            className="text-xs font-semibold text-emerald-400 hover:text-emerald-300"
          >
            Orígens i objectius →
          </Link>
        </div>

        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <div className="space-y-1.5 rounded-xl border border-slate-800 bg-slate-950/70 p-3">
            <div className="flex items-baseline justify-between gap-2">
              <span className="text-xs font-semibold text-sky-300">Força</span>
              <span className="text-sm font-bold tabular-nums text-white">
                {weeklyProgress?.strength_sessions_done ?? 0}
                <span className="ml-1 text-xs font-normal text-slate-400">/ {strengthTarget} sess.</span>
              </span>
            </div>
            <div className="h-2 w-full overflow-hidden rounded-full bg-slate-800">
              <div
                className="h-full rounded-full bg-sky-400 transition-all duration-300"
                style={{
                  width: `${strengthTarget > 0 ? Math.min(100, Math.round(((weeklyProgress?.strength_sessions_done ?? 0) / strengthTarget) * 100)) : 0}%`,
                }}
              />
            </div>
            <p className="text-[10px] text-slate-400">
              Orígens:{' '}
              {(integrations?.sync_sources?.strength ?? []).length > 0
                ? (integrations?.sync_sources?.strength ?? []).map((s) => SOURCE_LABELS[s] ?? s).join(', ')
                : 'Cap seleccionat'}
            </p>
          </div>

          <div className="space-y-1.5 rounded-xl border border-slate-800 bg-slate-950/70 p-3">
            <div className="flex items-baseline justify-between gap-2">
              <span className="text-xs font-semibold text-amber-300">Cardio</span>
              <span className="text-sm font-bold tabular-nums text-white">
                {weeklyProgress?.cardio_sessions_done ?? 0}
                <span className="ml-1 text-xs font-normal text-slate-400">/ {cardioTarget} sess.</span>
              </span>
            </div>
            <div className="h-2 w-full overflow-hidden rounded-full bg-slate-800">
              <div
                className="h-full rounded-full bg-amber-400 transition-all duration-300"
                style={{
                  width: `${cardioTarget > 0 ? Math.min(100, Math.round(((weeklyProgress?.cardio_sessions_done ?? 0) / cardioTarget) * 100)) : 0}%`,
                }}
              />
            </div>
            <p className="text-[10px] text-slate-400">
              Orígens:{' '}
              {(integrations?.sync_sources?.cardio ?? []).length > 0
                ? (integrations?.sync_sources?.cardio ?? []).map((s) => SOURCE_LABELS[s] ?? s).join(', ')
                : 'Cap seleccionat'}
            </p>
          </div>
        </div>
      </section>

      {/* Sub-tabs */}
      <div role="tablist" className="grid grid-cols-2 gap-1.5 rounded-2xl border border-slate-800 bg-slate-900/50 p-1">
        {(
          [
            { key: 'history', label: `Historial (${workouts.length})` },
            { key: 'activity', label: 'Activitat' },
          ] as const
        ).map((item) => (
          <button
            key={item.key}
            role="tab"
            type="button"
            aria-selected={tab === item.key}
            onClick={() => setTab(item.key)}
            className={`min-h-[38px] rounded-xl px-2 text-xs font-semibold transition ${
              tab === item.key ? 'bg-slate-800 text-white shadow' : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            {item.label}
          </button>
        ))}
      </div>

      {loading ? (
        <div className="h-44 animate-pulse rounded-2xl bg-slate-900" />
      ) : tab === 'history' ? (
        <WorkoutHistoryTab
          workouts={workouts}
          sourceFilter={sourceFilter}
          onFilterChange={setSourceFilter}
          onDeleteManual={handleDeleteManual}
          onChangeCategory={async (id: number, category: WorkoutCategory) => {
            setFeedback(null);
            try {
              const updated = await updateWorkoutCategory(id, category);
              setWorkouts((prev) => prev.map((item) => (item.id === id ? updated : item)));
              const dash = await fetchDashboard(getTodayLocalISO()).catch(() => null);
              if (dash) setWeeklyProgress(dash.weekly);
              setFeedback({
                type: 'ok',
                text: `Sessió classificada com a ${category === 'strength' ? 'Força' : 'Cardio'}.`,
              });
            } catch (err) {
              setFeedback({
                type: 'err',
                text: err instanceof Error ? err.message : 'No s\'ha pogut actualitzar la categoria',
              });
            }
          }}
        />
      ) : (
        <DailyActivityTab
          activity={activity}
          stepsTarget={stepsTarget}
          onSaveDailyActivity={async (date, payload: UpsertDailyActivityPayload) => {
            try {
              await upsertDailyActivity(date, payload);
              await loadAll(sourceFilter);
              setFeedback({ type: 'ok', text: `Activitat de ${date} desada correctament.` });
            } catch (err) {
              setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error desant activitat' });
            }
          }}
        />
      )}
    </div>
  );
}
