import { useCallback, useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import { RefreshCw, ShieldAlert, Upload } from 'lucide-react';
import { fetchIntegrations, fetchSettings, importDefaults } from '../api/settings';
import {
  deleteWorkoutPlanDay,
  importHealthConnectFile,
  listDailyActivity,
  listWorkoutPlan,
  listWorkouts,
  submitGarminMFA,
  syncCoros,
  syncGarmin,
  syncHevy,
  upsertWorkoutPlanDay,
} from '../api/workouts';
import { DailyActivityTab } from '../components/workouts/DailyActivityTab';
import { WorkoutHistoryTab } from '../components/workouts/WorkoutHistoryTab';
import { WorkoutPlanTab } from '../components/workouts/WorkoutPlanTab';
import type {
  DailyActivity,
  DayOfWeek,
  IntegrationsStatus,
  UpsertPlanDayPayload,
  Workout,
  WorkoutPlanDay,
  WorkoutSource,
} from '../types/api';

type TabKey = 'plan' | 'history' | 'activity';

function formatSyncTime(iso: string | null): string {
  if (!iso) return 'Mai';
  const dt = new Date(iso);
  return dt.toLocaleString('ca-ES', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' });
}

export function WorkoutsPage() {
  const [tab, setTab] = useState<TabKey>('plan');
  const [sourceFilter, setSourceFilter] = useState<WorkoutSource | 'all'>('all');

  const [integrations, setIntegrations] = useState<IntegrationsStatus | null>(null);
  const [stepsTarget, setStepsTarget] = useState(7500);
  const [plan, setPlan] = useState<WorkoutPlanDay[]>([]);
  const [workouts, setWorkouts] = useState<Workout[]>([]);
  const [activity, setActivity] = useState<DailyActivity[]>([]);
  const [loading, setLoading] = useState(true);

  const [syncingHevy, setSyncingHevy] = useState(false);
  const [syncingGarmin, setSyncingGarmin] = useState(false);
  const [syncingCoros, setSyncingCoros] = useState(false);
  const [importingHC, setImportingHC] = useState(false);
  const hcFileInputRef = useRef<HTMLInputElement | null>(null);
  const [mfaRequired, setMfaRequired] = useState(false);
  const [mfaCode, setMfaCode] = useState('');
  const [submittingMfa, setSubmittingMfa] = useState(false);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  const loadAll = useCallback(async (source: WorkoutSource | 'all') => {
    const [integ, cfg, pl, wk, act] = await Promise.all([
      fetchIntegrations(),
      fetchSettings(),
      listWorkoutPlan(),
      listWorkouts(30, source),
      listDailyActivity(14),
    ]);
    setIntegrations(integ);
    setMfaRequired(integ.garmin_mfa_pending);
    setStepsTarget(cfg.steps_target);
    setPlan(pl);
    setWorkouts(wk);
    setActivity(act);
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

  const handleSyncHevy = async () => {
    setSyncingHevy(true);
    setFeedback(null);
    try {
      const res = await syncHevy();
      await loadAll(sourceFilter);
      setFeedback({
        type: 'ok',
        text: `Hevy sincronitzat: ${res.synced} sessions processades (${res.merged} fusionades amb Garmin).`,
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error sincronitzant Hevy' });
      setIntegrations(await fetchIntegrations().catch(() => integrations));
    } finally {
      setSyncingHevy(false);
    }
  };

  const handleSyncGarmin = async () => {
    setSyncingGarmin(true);
    setFeedback(null);
    try {
      const res = await syncGarmin(3);
      if (res.status === 'mfa_required') {
        setMfaRequired(true);
        setFeedback({ type: 'ok', text: 'Garmin demana codi MFA (revisa correu o SMS) per completar el login.' });
      } else {
        setMfaRequired(false);
        await loadAll(sourceFilter);
        setFeedback({
          type: 'ok',
          text: `Garmin sincronitzat: ${res.daily_synced} dies d'activitat i ${res.workouts_synced} sessions (${res.merged} fusionades).`,
        });
      }
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error sincronitzant Garmin' });
      setIntegrations(await fetchIntegrations().catch(() => integrations));
    } finally {
      setSyncingGarmin(false);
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

  const handleSyncCoros = async () => {
    setSyncingCoros(true);
    setFeedback(null);
    try {
      const res = await syncCoros(7);
      await loadAll(sourceFilter);
      const warnNote = res.warnings && res.warnings.length > 0 ? ` (${res.warnings.join('; ')})` : '';
      setFeedback({
        type: 'ok',
        text: `COROS sincronitzat: ${res.daily_synced} dies i ${res.workouts_synced} sessions (${res.merged} fusionades)${warnNote}.`,
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error sincronitzant COROS' });
      setIntegrations(await fetchIntegrations().catch(() => integrations));
    } finally {
      setSyncingCoros(false);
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

  const handleUpsertDay = async (day: DayOfWeek, payload: UpsertPlanDayPayload) => {
    await upsertWorkoutPlanDay(day, payload);
    setPlan(await listWorkoutPlan());
    setFeedback({ type: 'ok', text: 'Rutina actualitzada.' });
  };

  const handleDeleteDay = async (day: DayOfWeek) => {
    await deleteWorkoutPlanDay(day);
    setPlan(await listWorkoutPlan());
  };

  const handleImportPlanDefaults = async () => {
    await importDefaults({ meals: false, carbs: false, workouts: true, replace: false });
    setPlan(await listWorkoutPlan());
    setFeedback({ type: 'ok', text: 'Rutina base importada.' });
  };

  return (
    <div className="space-y-4">
      <h1 className="text-xl font-semibold text-white">Entrenaments i Activitat</h1>

      {/* Sync status & actions */}
      <section className="grid gap-2.5 sm:grid-cols-2">
        <div className="flex items-center justify-between gap-2 rounded-2xl border border-slate-800 bg-slate-900/70 p-3.5">
          <div className="min-w-0">
            <p className="text-xs font-semibold text-white">Hevy (Força)</p>
            <p className="truncate text-[11px] text-slate-400">
              {integrations?.hevy_configured
                ? `Última sync: ${formatSyncTime(integrations.hevy_last_sync_at)}`
                : 'No configurat a Ajustos'}
            </p>
            {integrations?.hevy_last_error && (
              <p className="truncate text-[11px] text-rose-400">{integrations.hevy_last_error}</p>
            )}
          </div>
          <button
            type="button"
            disabled={!integrations?.hevy_configured || syncingHevy}
            onClick={() => void handleSyncHevy()}
            className="inline-flex min-h-[38px] shrink-0 items-center gap-1.5 rounded-xl bg-sky-500/20 px-3 text-xs font-semibold text-sky-300 hover:bg-sky-500/30 disabled:opacity-40"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${syncingHevy ? 'animate-spin' : ''}`} aria-hidden="true" />
            <span>Sync</span>
          </button>
        </div>

        <div className="flex items-center justify-between gap-2 rounded-2xl border border-slate-800 bg-slate-900/70 p-3.5">
          <div className="min-w-0">
            <p className="text-xs font-semibold text-white">Garmin Connect</p>
            <p className="truncate text-[11px] text-slate-400">
              {integrations?.garmin_configured
                ? `Última sync: ${formatSyncTime(integrations.garmin_last_sync_at)}`
                : 'No configurat a Ajustos'}
            </p>
            {integrations?.garmin_last_error && (
              <p className="truncate text-[11px] text-rose-400">{integrations.garmin_last_error}</p>
            )}
          </div>
          <button
            type="button"
            disabled={!integrations?.garmin_configured || syncingGarmin}
            onClick={() => void handleSyncGarmin()}
            className="inline-flex min-h-[38px] shrink-0 items-center gap-1.5 rounded-xl bg-amber-500/20 px-3 text-xs font-semibold text-amber-300 hover:bg-amber-500/30 disabled:opacity-40"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${syncingGarmin ? 'animate-spin' : ''}`} aria-hidden="true" />
            <span>Sync</span>
          </button>
        </div>

        <div className="flex items-center justify-between gap-2 rounded-2xl border border-slate-800 bg-slate-900/70 p-3.5">
          <div className="min-w-0">
            <p className="text-xs font-semibold text-white">COROS MCP</p>
            <p className="truncate text-[11px] text-slate-400">
              {integrations?.coros_configured
                ? `Última sync: ${formatSyncTime(integrations.coros_last_sync_at)}`
                : 'No connectat a Ajustos'}
            </p>
            {integrations?.coros_last_error && (
              <p className="truncate text-[11px] text-rose-400">{integrations.coros_last_error}</p>
            )}
          </div>
          <button
            type="button"
            disabled={!integrations?.coros_configured || syncingCoros}
            onClick={() => void handleSyncCoros()}
            className="inline-flex min-h-[38px] shrink-0 items-center gap-1.5 rounded-xl bg-violet-500/20 px-3 text-xs font-semibold text-violet-300 hover:bg-violet-500/30 disabled:opacity-40"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${syncingCoros ? 'animate-spin' : ''}`} aria-hidden="true" />
            <span>Sync</span>
          </button>
        </div>

        <div className="flex items-center justify-between gap-2 rounded-2xl border border-slate-800 bg-slate-900/70 p-3.5">
          <div className="min-w-0">
            <p className="text-xs font-semibold text-white">Health Connect</p>
            <p className="truncate text-[11px] text-slate-400">
              {integrations?.health_connect_configured
                ? `Últim webhook: ${formatSyncTime(integrations.health_connect_last_sync_at)}`
                : 'Pots importar .json / .csv / .zip'}
            </p>
            {integrations?.health_connect_last_error && (
              <p className="truncate text-[11px] text-rose-400">{integrations.health_connect_last_error}</p>
            )}
          </div>
          <input
            ref={hcFileInputRef}
            type="file"
            accept=".json,.csv,.zip"
            className="hidden"
            onChange={(e) => void handleImportHCFile(e)}
          />
          <button
            type="button"
            disabled={importingHC}
            onClick={() => hcFileInputRef.current?.click()}
            className="inline-flex min-h-[38px] shrink-0 items-center gap-1.5 rounded-xl bg-teal-500/20 px-3 text-xs font-semibold text-teal-300 hover:bg-teal-500/30 disabled:opacity-40"
          >
            <Upload className={`h-3.5 w-3.5 ${importingHC ? 'animate-pulse' : ''}`} aria-hidden="true" />
            <span>{importingHC ? 'Important...' : 'Importar'}</span>
          </button>
        </div>
      </section>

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

      {/* Sub-tabs */}
      <div role="tablist" className="grid grid-cols-3 gap-1.5 rounded-2xl border border-slate-800 bg-slate-900/50 p-1">
        {(
          [
            { key: 'plan', label: 'Pla' },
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
      ) : tab === 'plan' ? (
        <WorkoutPlanTab
          plan={plan}
          hevyConfigured={Boolean(integrations?.hevy_configured)}
          onUpsertDay={handleUpsertDay}
          onDeleteDay={handleDeleteDay}
          onImportDefaults={handleImportPlanDefaults}
          onHevyImported={(updatedPlan) => {
            setPlan(updatedPlan);
            setFeedback({ type: 'ok', text: "Rutines d'Hevy importades al pla setmanal." });
          }}
        />
      ) : tab === 'history' ? (
        <WorkoutHistoryTab
          workouts={workouts}
          sourceFilter={sourceFilter}
          onFilterChange={setSourceFilter}
        />
      ) : (
        <DailyActivityTab activity={activity} stepsTarget={stepsTarget} />
      )}
    </div>
  );
}
