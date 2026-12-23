import { useEffect, useRef, useState, type FormEvent } from 'react';
import {
  CheckCircle2,
  ChevronRight,
  Clock,
  Download,
  Dumbbell,
  Loader2,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
} from 'lucide-react';
import {
  discoverHevySources,
  getWorkoutPlanConfig,
  saveWorkoutPlanConfig,
  selectRotationSession,
} from '../../api/workouts';
import type {
  DayOfWeek,
  HevyDetectedSource,
  HevyDiscoveryResponse,
  HevyRoutineSummary,
  ImportHevyRoutineAssignment,
  SessionType,
  UpsertPlanDayPayload,
  WorkoutPlanDay,
  WorkoutPlanExercise,
  WorkoutPlanMode,
} from '../../types/api';

const DAYS_ORDER: DayOfWeek[] = ['monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday', 'sunday'];

const DAY_LABELS: Record<DayOfWeek, string> = {
  monday: 'Dilluns',
  tuesday: 'Dimarts',
  wednesday: 'Dimecres',
  thursday: 'Dijous',
  friday: 'Divendres',
  saturday: 'Dissabte',
  sunday: 'Diumenge',
};

const SESSION_LABELS: Record<SessionType, string> = {
  strength: 'Força',
  cardio: 'Cardio Z2',
  rest: 'Descans',
  other: 'Altres',
};

function getTodayKey(): DayOfWeek {
  const idx = new Date().getDay();
  const map: DayOfWeek[] = ['sunday', 'monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday'];
  return map[idx] ?? 'monday';
}

function getSourceKeyFromConfig(cfg: HevyDiscoveryResponse['config']): string {
  if (cfg.hevy_source_type === 'folder' && cfg.hevy_folder_id != null) {
    return `folder:${cfg.hevy_folder_id}`;
  }
  if (cfg.hevy_source_type === 'my_routines') return 'my_routines';
  if (cfg.hevy_source_type === 'recent_history') return 'recent_history';
  return '';
}

interface WorkoutPlanTabProps {
  plan: WorkoutPlanDay[];
  hevyConfigured?: boolean;
  cardioSessionsTarget?: number;
  onUpsertDay: (day: DayOfWeek, payload: UpsertPlanDayPayload) => Promise<void>;
  onDeleteDay: (day: DayOfWeek) => Promise<void>;
  onImportDefaults: () => Promise<void>;
  onHevyImported: (updatedPlan: WorkoutPlanDay[]) => void;
  onRefreshPlan: () => Promise<void>;
}

export function WorkoutPlanTab({
  plan,
  hevyConfigured = false,
  cardioSessionsTarget = 2,
  onUpsertDay,
  onDeleteDay,
  onImportDefaults,
  onRefreshPlan,
}: WorkoutPlanTabProps) {
  const todayKey = getTodayKey();
  const [importing, setImporting] = useState(false);

  // Discovery / Hevy-first state
  const [discovery, setDiscovery] = useState<HevyDiscoveryResponse | null>(null);
  const [detectedSources, setDetectedSources] = useState<HevyDetectedSource[]>([]);
  const [selectedMode, setSelectedMode] = useState<WorkoutPlanMode>('manual');
  const [selectedSourceKey, setSelectedSourceKey] = useState<string>('');
  const [autoSyncExercises, setAutoSyncExercises] = useState(true);
  const [loadingConfig, setLoadingConfig] = useState(true);
  const [scanningHevy, setScanningHevy] = useState(false);
  const [savingConfig, setSavingConfig] = useState(false);
  const [rotating, setRotating] = useState(false);
  const [bannerDismissed, setBannerDismissed] = useState(false);
  const [statusMsg, setStatusMsg] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  // Fixed-days Hevy mapping (day -> routine ID | '__cardio__' | '__rest__' | '')
  const [fixedDayMap, setFixedDayMap] = useState<Record<DayOfWeek, string>>({
    monday: '',
    tuesday: '',
    wednesday: '',
    thursday: '',
    friday: '',
    saturday: '',
    sunday: '',
  });
  const [replaceLegacyOnFixed, setReplaceLegacyOnFixed] = useState(true);
  const [deleteLegacyOnTrainer, setDeleteLegacyOnTrainer] = useState(true);

  // Manual day editor modal
  const dialogRef = useRef<HTMLDialogElement | null>(null);
  const [editDay, setEditDay] = useState<DayOfWeek>('monday');
  const [name, setName] = useState('');
  const [sessionType, setSessionType] = useState<SessionType>('strength');
  const [duration, setDuration] = useState('45');
  const [rir, setRir] = useState('2-3');
  const [exercises, setExercises] = useState<WorkoutPlanExercise[]>([]);
  const [saving, setSaving] = useState(false);

  const planByDay = new Map<DayOfWeek, WorkoutPlanDay>();
  for (const item of plan) {
    planByDay.set(item.day_of_week, item);
  }
  const todayPlan = planByDay.get(todayKey);

  const hydrateFromDiscovery = (res: HevyDiscoveryResponse, replaceSources: boolean) => {
    setDiscovery(res);
    setSelectedMode(res.config.mode || 'manual');
    setAutoSyncExercises(res.config.auto_sync_exercises ?? true);

    const list = replaceSources ? res.sources : detectedSources.length > 0 ? detectedSources : res.sources;
    if (replaceSources) {
      setDetectedSources(res.sources);
    }

    const cfgKey = getSourceKeyFromConfig(res.config);
    if (cfgKey) {
      setSelectedSourceKey(cfgKey);
    } else if (list.length > 0) {
      const rec = list.find((s) => s.recommended) ?? list[0];
      setSelectedSourceKey(rec.key);
    }
  };

  useEffect(() => {
    let active = true;
    setLoadingConfig(true);
    getWorkoutPlanConfig()
      .then((res) => {
        if (!active) return;
        setDiscovery(res);
        setSelectedMode(res.config.mode || 'manual');
        setAutoSyncExercises(res.config.auto_sync_exercises ?? true);
        const cfgKey = getSourceKeyFromConfig(res.config);
        if (cfgKey) setSelectedSourceKey(cfgKey);

        const initMap: Record<DayOfWeek, string> = {
          monday: '',
          tuesday: '',
          wednesday: '',
          thursday: '',
          friday: '',
          saturday: '',
          sunday: '',
        };
        for (const p of plan) {
          if (p.hevy_routine_id) {
            initMap[p.day_of_week] = p.hevy_routine_id;
          } else if (p.session_type === 'cardio') {
            initMap[p.day_of_week] = '__cardio__';
          } else if (p.session_type === 'rest') {
            initMap[p.day_of_week] = '__rest__';
          }
        }
        setFixedDayMap(initMap);

        if (hevyConfigured) {
          setScanningHevy(true);
          discoverHevySources()
            .then((fresh) => {
              if (!active) return;
              hydrateFromDiscovery(fresh, true);
            })
            .catch(() => {
              // Keep cached state if Hevy API is temporarily unavailable
            })
            .finally(() => {
              if (active) setScanningHevy(false);
            });
        }
      })
      .catch(() => {
        // Fallback silently to manual view
      })
      .finally(() => {
        if (active) setLoadingConfig(false);
      });

    return () => {
      active = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [hevyConfigured]);

  const handleScanHevy = async () => {
    setScanningHevy(true);
    setStatusMsg(null);
    try {
      const fresh = await discoverHevySources();
      hydrateFromDiscovery(fresh, true);
      setStatusMsg({
        type: 'ok',
        text: `Detectades ${fresh.sources.length} fonts d'entrenament a Hevy.`,
      });
    } catch (err) {
      setStatusMsg({
        type: 'err',
        text: err instanceof Error ? err.message : "No s'han pogut detectar les rutines d'Hevy",
      });
    } finally {
      setScanningHevy(false);
    }
  };

  const activeSource: HevyDetectedSource | undefined =
    detectedSources.find((s) => s.key === selectedSourceKey) ??
    detectedSources.find((s) => s.recommended) ??
    detectedSources[0];

  const activeRoutines: HevyRoutineSummary[] =
    activeSource?.routines ?? discovery?.config.cached_routines ?? [];

  const handleSaveConfig = async (opts?: {
    overrideMode?: WorkoutPlanMode;
    overrideSource?: HevyDetectedSource;
    replaceLegacy?: boolean;
  }) => {
    const mode = opts?.overrideMode ?? selectedMode;
    const src = opts?.overrideSource ?? activeSource;
    const replaceLegacy = opts?.replaceLegacy ?? false;

    setSavingConfig(true);
    setStatusMsg(null);
    try {
      if (mode === 'manual') {
        const res = await saveWorkoutPlanConfig({
          mode: 'manual',
          auto_sync_exercises: false,
        });
        setDiscovery(res);
        setSelectedMode('manual');
        setStatusMsg({ type: 'ok', text: 'Mode canviat a pla manual.' });
        return;
      }

      if (mode === 'hevy_trainer') {
        const res = await saveWorkoutPlanConfig({
          mode: 'hevy_trainer',
          hevy_source_label: 'Hevy Trainer',
          auto_sync_exercises: false,
          replace_legacy_plan: replaceLegacy,
        });
        setDiscovery(res);
        setSelectedMode('hevy_trainer');
        await onRefreshPlan();
        setStatusMsg({
          type: 'ok',
          text: "Mode «Hevy Trainer (sense pla fix)» activat. L'app no et proposarà plantilles estàtiques.",
        });
        return;
      }

      if (!src && activeRoutines.length === 0) {
        setStatusMsg({
          type: 'err',
          text: "No s'ha trobat cap rutina d'Hevy seleccionada. Prem «Detectar des d'Hevy».",
        });
        return;
      }

      const routinesToSave = src?.routines ?? activeRoutines;
      let fixedAssignments: ImportHevyRoutineAssignment[] | undefined;

      if (mode === 'hevy_fixed') {
        fixedAssignments = [];
        for (const day of DAYS_ORDER) {
          const val = fixedDayMap[day];
          if (!val) continue;
          if (val === '__cardio__') {
            fixedAssignments.push({
              day_of_week: day,
              title: 'Cardio Z2',
              session_type: 'cardio',
              duration_minutes: 45,
              exercises: [],
              hevy_routine_id: null,
            });
            continue;
          }
          if (val === '__rest__') {
            fixedAssignments.push({
              day_of_week: day,
              title: 'Descans',
              session_type: 'rest',
              duration_minutes: 0,
              exercises: [],
              hevy_routine_id: null,
            });
            continue;
          }
          const r = routinesToSave.find((it) => it.id === val);
          if (!r) continue;
          fixedAssignments.push({
            day_of_week: day,
            title: r.title,
            session_type: 'strength',
            duration_minutes: r.duration_minutes,
            exercises: r.exercises,
            hevy_routine_id: r.id,
          });
        }
        if (fixedAssignments.length === 0) {
          setStatusMsg({ type: 'err', text: 'Assigna almenys un dia abans de desar el calendari.' });
          return;
        }
      }

      const res = await saveWorkoutPlanConfig({
        mode,
        hevy_source_type: src?.source_type ?? discovery?.config.hevy_source_type ?? 'folder',
        hevy_folder_id: src?.folder_id ?? discovery?.config.hevy_folder_id ?? null,
        hevy_source_label: src?.name ?? discovery?.config.hevy_source_label ?? 'Hevy',
        rotation_order: routinesToSave.map((r) => r.id),
        auto_sync_exercises: autoSyncExercises,
        routines: routinesToSave,
        fixed_assignments: fixedAssignments,
        replace_legacy_plan: mode === 'hevy_rotation' ? replaceLegacy : replaceLegacyOnFixed || replaceLegacy,
      });

      setDiscovery(res);
      setSelectedMode(res.config.mode);
      if (src) setSelectedSourceKey(src.key);
      await onRefreshPlan();
      setStatusMsg({
        type: 'ok',
        text:
          mode === 'hevy_rotation'
            ? `Sincronització activa amb «${res.config.hevy_source_label || 'Hevy'}» (Rotació).`
            : `Calendari vinculat a «${res.config.hevy_source_label || 'Hevy'}» (Dies fixos).`,
      });
    } catch (err) {
      setStatusMsg({
        type: 'err',
        text: err instanceof Error ? err.message : 'Error desant la configuració del pla',
      });
    } finally {
      setSavingConfig(false);
    }
  };

  const handleRotationSelect = async (payload: { routine_id?: string; advance?: boolean }) => {
    setRotating(true);
    setStatusMsg(null);
    try {
      const res = await selectRotationSession(payload);
      setDiscovery(res);
    } catch (err) {
      setStatusMsg({
        type: 'err',
        text: err instanceof Error ? err.message : "No s'ha pogut canviar la sessió de la rotació",
      });
    } finally {
      setRotating(false);
    }
  };

  const openEditor = (day: DayOfWeek) => {
    const existing = planByDay.get(day);
    setEditDay(day);
    setName(existing?.name ?? '');
    setSessionType(existing?.session_type ?? 'strength');
    setDuration(String(existing?.duration_minutes ?? 45));
    setRir(existing?.default_rir ?? '2-3');
    setExercises(
      existing?.exercises?.length
        ? existing.exercises.map((ex) => ({ ...ex }))
        : [{ name: '', sets: 3, reps: '8-10', rest_sec: 90 }],
    );
    dialogRef.current?.showModal();
  };

  const handleSave = async (e: FormEvent) => {
    e.preventDefault();
    setSaving(true);
    try {
      const cleanExercises = exercises
        .filter((ex) => ex.name.trim() !== '')
        .map((ex) => ({
          name: ex.name.trim(),
          sets: Number(ex.sets) || 1,
          reps: ex.reps.trim() || '10',
          rest_sec: Number(ex.rest_sec) || 0,
        }));
      await onUpsertDay(editDay, {
        name: name.trim(),
        session_type: sessionType,
        duration_minutes: Number(duration) || 45,
        default_rir: rir.trim() || null,
        exercises: cleanExercises,
        is_active: true,
      });
      dialogRef.current?.close();
    } finally {
      setSaving(false);
    }
  };

  const handleImport = async () => {
    setImporting(true);
    try {
      await onImportDefaults();
    } finally {
      setImporting(false);
    }
  };

  const renderPlanCard = (item: WorkoutPlanDay, isToday: boolean) => (
    <article
      key={item.day_of_week}
      className={`rounded-2xl border p-4 ${
        isToday ? 'border-emerald-500/40 bg-emerald-500/5' : 'border-slate-800 bg-slate-900/60'
      }`}
    >
      <div className="flex items-start justify-between gap-2">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-xs font-semibold uppercase tracking-wider text-emerald-400">
              {DAY_LABELS[item.day_of_week]}
            </span>
            {isToday && (
              <span className="rounded-full bg-emerald-500/20 px-2 py-0.5 text-[10px] font-semibold text-emerald-300">
                AVUI
              </span>
            )}
            <span className="rounded-full bg-slate-800 px-2 py-0.5 text-[10px] text-slate-300">
              {SESSION_LABELS[item.session_type]}
            </span>
            {item.hevy_routine_id && (
              <span className="rounded-full bg-sky-500/15 px-2 py-0.5 text-[10px] font-semibold text-sky-300">
                Hevy
              </span>
            )}
          </div>
          <h3 className="mt-1 font-semibold text-white">{item.name}</h3>
          <p className="mt-0.5 flex items-center gap-2 text-xs text-slate-400">
            <span className="inline-flex items-center gap-1">
              <Clock className="h-3 w-3" aria-hidden="true" /> {item.duration_minutes} min
            </span>
            {item.default_rir && <span>· RIR {item.default_rir}</span>}
          </p>
        </div>

        <div className="flex items-center gap-1.5">
          <button
            type="button"
            onClick={() => openEditor(item.day_of_week)}
            aria-label={`Editar ${DAY_LABELS[item.day_of_week]}`}
            className="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-700 bg-slate-950 text-slate-300 hover:bg-slate-800"
          >
            <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
          </button>
          <button
            type="button"
            onClick={() => void onDeleteDay(item.day_of_week)}
            aria-label={`Eliminar ${DAY_LABELS[item.day_of_week]}`}
            className="flex h-9 w-9 items-center justify-center rounded-lg border border-rose-500/30 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20"
          >
            <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
          </button>
        </div>
      </div>

      {item.exercises.length > 0 && (
        <ul className="mt-3 divide-y divide-slate-800/70 border-t border-slate-800/80 pt-2">
          {item.exercises.map((ex, idx) => (
            <li key={`${ex.name}-${idx}`} className="flex items-center justify-between gap-2 py-1.5 text-xs">
              <span className="text-slate-200">{ex.name}</span>
              <span className="shrink-0 tabular-nums text-slate-400">
                {ex.sets} × {ex.reps} {ex.rest_sec > 0 ? `(${ex.rest_sec}s)` : ''}
              </span>
            </li>
          ))}
        </ul>
      )}
    </article>
  );

  const persistedMode = discovery?.config.mode ?? 'manual';
  const persistedLabel = discovery?.config.hevy_source_label || 'Hevy';
  const syncPillText =
    persistedMode === 'hevy_rotation'
      ? `Sincronitzant amb: ${persistedLabel} · Rotació`
      : persistedMode === 'hevy_fixed'
        ? `Sincronitzant amb: ${persistedLabel} · Dies fixos`
        : persistedMode === 'hevy_trainer'
          ? 'Sincronitzant amb: Hevy Trainer (sense pla fix)'
          : 'Pla manual (sense auto-sync Hevy)';

  const showLegacyMigration =
    Boolean(hevyConfigured && discovery?.has_legacy_plan && persistedMode === 'manual' && !bannerDismissed);

  const orderedRotationRoutines = (() => {
    const base = discovery?.config.cached_routines ?? [];
    if (base.length === 0) return activeRoutines;
    const byID = new Map(base.map((r) => [r.id, r]));
    const ordered: HevyRoutineSummary[] = [];
    const seen = new Set<string>();
    for (const id of discovery?.config.rotation_order ?? []) {
      const r = byID.get(id);
      if (r && !seen.has(id)) {
        ordered.push(r);
        seen.add(id);
      }
    }
    for (const r of base) {
      if (!seen.has(r.id)) {
        ordered.push(r);
        seen.add(r.id);
      }
    }
    return ordered;
  })();

  const isEditingDifferentSource =
    selectedMode !== 'manual' &&
    Boolean(activeSource) &&
    (getSourceKeyFromConfig(discovery?.config ?? { mode: 'manual', auto_sync_exercises: true }) !== activeSource?.key ||
      persistedMode !== selectedMode);

  const activeRotationIdx = discovery?.active_index ?? 0;
  const activeRotationRoutine = orderedRotationRoutines[activeRotationIdx] ?? orderedRotationRoutines[0];

  if (loadingConfig && !discovery) {
    return <div className="h-44 animate-pulse rounded-2xl bg-slate-900" />;
  }

  return (
    <div className="space-y-4">
      {/* Status feedback */}
      {statusMsg && (
        <div
          role="status"
          className={`rounded-xl border px-3.5 py-2.5 text-xs ${
            statusMsg.type === 'ok'
              ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200'
              : 'border-rose-500/40 bg-rose-500/10 text-rose-200'
          }`}
        >
          {statusMsg.text}
        </div>
      )}

      {/* Legacy migration banner */}
      {showLegacyMigration && (
        <section className="flex flex-col gap-3 rounded-2xl border border-amber-500/40 bg-amber-500/10 p-4 sm:flex-row sm:items-center sm:justify-between">
          <div className="space-y-0.5">
            <p className="text-sm font-semibold text-amber-100">
              Tens plantilles antigues del pla base
            </p>
            <p className="text-xs text-amber-200/80">
              Si segueixes directament Hevy Trainer, activa el mode sense pla fix per evitar contradiccions.
            </p>
          </div>
          <div className="flex flex-wrap shrink-0 items-center gap-2">
            <button
              type="button"
              disabled={savingConfig}
              onClick={() =>
                void handleSaveConfig({
                  overrideMode: 'hevy_trainer',
                  replaceLegacy: true,
                })
              }
              className="min-h-[38px] rounded-xl bg-emerald-500 px-3.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
            >
              Usar Hevy Trainer
            </button>
            {activeSource && (
              <button
                type="button"
                disabled={savingConfig}
                onClick={() =>
                  void handleSaveConfig({
                    overrideMode: 'hevy_rotation',
                    overrideSource: activeSource,
                    replaceLegacy: true,
                  })
                }
                className="min-h-[38px] rounded-xl border border-sky-500/40 bg-sky-500/15 px-3 text-xs font-semibold text-sky-200 hover:bg-sky-500/25 disabled:opacity-50"
              >
                Rotació ({activeSource.name})
              </button>
            )}
            <button
              type="button"
              onClick={() => setBannerDismissed(true)}
              className="min-h-[38px] rounded-xl border border-amber-500/30 px-3 text-xs font-medium text-amber-200 hover:bg-amber-500/15"
            >
              Més tard
            </button>
          </div>
        </section>
      )}

      {/* Source Detection & Mode Card */}
      <section className="space-y-4 rounded-2xl border border-slate-800 bg-slate-900/70 p-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="min-w-0">
            <h2 className="text-sm font-semibold text-white">Font del pla d&apos;entrenament</h2>
            <p className="mt-0.5 text-xs text-slate-400">
              Detectem automàticament si entrenes amb una carpeta d&apos;Hevy, rutines fetes a mà o historial recent.
            </p>
          </div>
          <span
            className={`inline-flex items-center gap-1.5 rounded-full border px-3 py-1 text-[11px] font-semibold ${
              persistedMode === 'manual'
                ? 'border-slate-700 bg-slate-800 text-slate-300'
                : 'border-emerald-500/35 bg-emerald-500/15 text-emerald-300'
            }`}
          >
            <span
              className={`h-2 w-2 rounded-full ${
                persistedMode === 'manual' ? 'bg-slate-400' : 'bg-emerald-400'
              }`}
            />
            {syncPillText}
          </span>
        </div>

        {/* Auto-detected Hevy sources */}
        {hevyConfigured && selectedMode !== 'hevy_trainer' && (
          <div className="space-y-2.5 border-t border-slate-800 pt-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                Fonts detectades a Hevy
              </span>
              <button
                type="button"
                disabled={scanningHevy}
                onClick={() => void handleScanHevy()}
                className="inline-flex min-h-[34px] items-center gap-1.5 rounded-xl border border-sky-500/40 bg-sky-500/15 px-3 text-xs font-semibold text-sky-300 hover:bg-sky-500/25 disabled:opacity-50"
              >
                <RefreshCw className={`h-3.5 w-3.5 ${scanningHevy ? 'animate-spin' : ''}`} aria-hidden="true" />
                <span>{scanningHevy ? 'Detectant...' : "Actualitzar des d'Hevy"}</span>
              </button>
            </div>

            {detectedSources.length === 0 ? (
              <p className="rounded-xl border border-dashed border-slate-800 p-3 text-center text-xs text-slate-400">
                {scanningHevy
                  ? "Consultant carpetes, rutines i historial recent d'Hevy..."
                  : "Prem «Actualitzar des d'Hevy» per detectar els teus programes i rutines."}
              </p>
            ) : (
              <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
                {detectedSources.map((src) => {
                  const isSel = selectedSourceKey === src.key && selectedMode !== 'manual';
                  const toneCls =
                    src.source_type === 'folder'
                      ? 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30'
                      : src.source_type === 'my_routines'
                        ? 'bg-sky-500/15 text-sky-300 border-sky-500/30'
                        : 'bg-amber-500/15 text-amber-300 border-amber-500/30';

                  return (
                    <button
                      key={src.key}
                      type="button"
                      onClick={() => {
                        setSelectedSourceKey(src.key);
                        if (selectedMode === 'manual') {
                          setSelectedMode('hevy_rotation');
                        }
                      }}
                      className={`space-y-2 rounded-xl border p-3 text-left transition ${
                        isSel
                          ? 'border-emerald-400 bg-emerald-500/10'
                          : 'border-slate-800 bg-slate-950/70 hover:border-slate-600'
                      }`}
                    >
                      <div className="flex flex-wrap items-center justify-between gap-1">
                        <span className={`rounded-full border px-2 py-0.5 text-[10px] font-semibold ${toneCls}`}>
                          {src.recommended
                            ? `Detectat actiu (${src.recent_sessions_14d}/14d)`
                            : `${src.recent_sessions_14d} sess. (14d)`}
                        </span>
                        {isSel && (
                          <span className="text-[10px] font-bold uppercase text-emerald-300">Sel.</span>
                        )}
                      </div>
                      <div>
                        <p className="text-[11px] text-slate-400">{src.bucket_label}</p>
                        <p className="text-sm font-semibold text-white">{src.name}</p>
                      </div>
                      <p className="text-[11px] text-slate-400">
                        {src.routines.length} {src.routines.length === 1 ? 'rutina' : 'rutines'}
                      </p>
                    </button>
                  );
                })}
              </div>
            )}
          </div>
        )}

        {/* Mode selector */}
        <div className="space-y-2 border-t border-slate-800 pt-3">
          <span className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
            Mode de planificació
          </span>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-4">
            {(
              [
                {
                  key: 'hevy_trainer',
                  title: 'Hevy Trainer (lliure)',
                  sub: 'Sense pla fix · No contradiu el Trainer',
                  disabled: !hevyConfigured,
                },
                {
                  key: 'hevy_rotation',
                  title: 'Hevy · Rotació flexible',
                  sub: 'Següent sessió automàtica de carpeta',
                  disabled: !hevyConfigured,
                },
                {
                  key: 'hevy_fixed',
                  title: 'Hevy · Dies fixos',
                  sub: 'Assigna cada dia (Dl–Dg) a una rutina',
                  disabled: !hevyConfigured,
                },
                {
                  key: 'manual',
                  title: 'Pla manual',
                  sub: 'Editor setmanal propi sense Hevy',
                  disabled: false,
                },
              ] as const
            ).map((opt) => (
              <button
                key={opt.key}
                type="button"
                disabled={opt.disabled}
                onClick={() => setSelectedMode(opt.key)}
                className={`min-h-[54px] rounded-xl border px-3 py-2 text-left transition disabled:opacity-40 ${
                  selectedMode === opt.key
                    ? 'border-emerald-500 bg-emerald-500/15 text-emerald-200'
                    : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-600'
                }`}
              >
                <div className="text-xs font-semibold">{opt.title}</div>
                <div className="mt-0.5 text-[11px] opacity-80">{opt.sub}</div>
              </button>
            ))}
          </div>
        </div>
      </section>

      {/* Mode: Hevy Trainer (no fixed plan) */}
      {selectedMode === 'hevy_trainer' && (
        <section className="space-y-4 rounded-2xl border border-emerald-500/30 bg-slate-900/60 p-4">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-sm font-semibold text-white">Hevy Trainer (sense pla fix)</h3>
                {persistedMode === 'hevy_trainer' && (
                  <span className="rounded-full border border-emerald-500/35 bg-emerald-500/15 px-2 py-0.5 text-[10px] font-semibold text-emerald-300">
                    Actiu
                  </span>
                )}
              </div>
              <p className="text-xs text-slate-400">
                L&apos;app no et proposarà cap rutina estàtica al Dashboard, al Coach IA ni als recordatoris. Només farà seguiment del teu objectiu setmanal (força + cardio) i dels entrenaments que sincronitzis d&apos;Hevy.
              </p>
            </div>
          </div>

          {discovery?.last_completed_title && (
            <div className="rounded-xl border border-slate-800 bg-slate-950/70 p-3 text-xs">
              <p className="text-[11px] uppercase tracking-wider text-slate-400">Última sessió sincronitzada d&apos;Hevy</p>
              <p className="mt-1 text-sm font-semibold text-white">{discovery.last_completed_title}</p>
              {discovery.last_completed_at && (
                <p className="mt-0.5 text-[11px] text-slate-400">
                  {new Date(discovery.last_completed_at).toLocaleString('ca-ES', {
                    day: '2-digit',
                    month: '2-digit',
                    hour: '2-digit',
                    minute: '2-digit',
                  })}
                </p>
              )}
            </div>
          )}

          {discovery?.has_legacy_plan && (
            <label className="inline-flex items-center gap-2 text-xs text-slate-300">
              <input
                type="checkbox"
                checked={deleteLegacyOnTrainer}
                onChange={(e) => setDeleteLegacyOnTrainer(e.target.checked)}
                className="h-4 w-4 accent-emerald-500"
              />
              <span>Eliminar plantilles antigues del pla base</span>
            </label>
          )}

          <div className="flex justify-end">
            <button
              type="button"
              disabled={savingConfig || (persistedMode === 'hevy_trainer' && !discovery?.has_legacy_plan)}
              onClick={() =>
                void handleSaveConfig({
                  overrideMode: 'hevy_trainer',
                  replaceLegacy: Boolean(discovery?.has_legacy_plan && deleteLegacyOnTrainer),
                })
              }
              className="inline-flex min-h-[40px] items-center gap-1.5 rounded-xl bg-emerald-500 px-4 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
            >
              {savingConfig ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <CheckCircle2 className="h-3.5 w-3.5" />}
              <span>
                {persistedMode === 'hevy_trainer' && !discovery?.has_legacy_plan
                  ? 'Mode Hevy Trainer actiu'
                  : 'Activar mode Hevy Trainer'}
              </span>
            </button>
          </div>
        </section>
      )}

      {/* Mode: Hevy Rotation */}
      {selectedMode === 'hevy_rotation' && (
        <section className="space-y-4 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <p className="text-[11px] uppercase tracking-wider text-slate-400">
                {activeSource?.bucket_label || 'Rotació activa Hevy'}
              </p>
              <h3 className="text-sm font-semibold text-white">
                {activeSource?.name || discovery?.config.hevy_source_label || 'Programa Hevy'}
              </h3>
              {discovery?.last_completed_title && (
                <p className="mt-0.5 text-[11px] text-slate-400">
                  Última sessió feta: <span className="text-slate-200">{discovery.last_completed_title}</span>
                </p>
              )}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {isEditingDifferentSource && activeSource && (
                <button
                  type="button"
                  disabled={savingConfig}
                  onClick={() => void handleSaveConfig({ overrideMode: 'hevy_rotation', overrideSource: activeSource })}
                  className="inline-flex min-h-[38px] items-center gap-1.5 rounded-xl bg-emerald-500 px-3.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
                >
                  {savingConfig ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <CheckCircle2 className="h-3.5 w-3.5" />}
                  <span>Activar aquest programa</span>
                </button>
              )}
              {persistedMode === 'hevy_rotation' && !isEditingDifferentSource && orderedRotationRoutines.length > 1 && (
                <button
                  type="button"
                  disabled={rotating}
                  onClick={() => void handleRotationSelect({ advance: true })}
                  className="inline-flex min-h-[38px] items-center gap-1.5 rounded-xl border border-emerald-500/40 bg-emerald-500/15 px-3 text-xs font-semibold text-emerald-300 hover:bg-emerald-500/25 disabled:opacity-50"
                >
                  <span>Avançar cicle</span>
                  <ChevronRight className="h-3.5 w-3.5" aria-hidden="true" />
                </button>
              )}
            </div>
          </div>

          {(isEditingDifferentSource ? activeRoutines : orderedRotationRoutines).length === 0 ? (
            <p className="rounded-xl border border-dashed border-slate-800 p-4 text-center text-xs text-slate-400">
              No hi ha rutines disponibles en aquesta font.
            </p>
          ) : (
            <>
              <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-4">
                {(isEditingDifferentSource ? activeRoutines : orderedRotationRoutines).map((r, idx) => {
                  const isCurrent = !isEditingDifferentSource && idx === activeRotationIdx;
                  const isDone = !isEditingDifferentSource && idx < activeRotationIdx;
                  return (
                    <button
                      key={r.id}
                      type="button"
                      disabled={rotating || isEditingDifferentSource}
                      onClick={() => void handleRotationSelect({ routine_id: r.id })}
                      className={`space-y-1.5 rounded-xl border p-3 text-left transition disabled:cursor-default ${
                        isCurrent
                          ? 'border-2 border-emerald-400 bg-emerald-500/10'
                          : isDone
                            ? 'border-slate-800 bg-slate-950/60 opacity-75 hover:opacity-100'
                            : 'border-slate-800 bg-slate-950/70 hover:border-slate-600'
                      }`}
                    >
                      <div className="flex items-center justify-between gap-1">
                        <span className="font-mono text-[11px] text-slate-500">#{idx + 1}</span>
                        {isCurrent ? (
                          <span className="rounded-full bg-emerald-500/20 px-2 py-0.5 text-[10px] font-semibold text-emerald-300">
                            TOCA AVUI
                          </span>
                        ) : isDone ? (
                          <span className="rounded-full bg-slate-800 px-2 py-0.5 text-[10px] text-slate-400">
                            Feta
                          </span>
                        ) : (
                          <span className="rounded-full bg-slate-800 px-2 py-0.5 text-[10px] text-slate-300">
                            Següent
                          </span>
                        )}
                      </div>
                      <p className="text-sm font-semibold text-white">{r.title}</p>
                      <p className="text-[11px] text-slate-400">
                        {r.exercises.length} exercicis · ~{r.duration_minutes} min
                      </p>
                    </button>
                  );
                })}
              </div>

              {!isEditingDifferentSource && activeRotationRoutine && (
                <div className="space-y-2 rounded-xl border border-slate-800 bg-slate-950/70 p-3.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h4 className="text-sm font-semibold text-white">{activeRotationRoutine.title}</h4>
                    <span className="rounded-full bg-sky-500/15 px-2 py-0.5 text-[10px] font-semibold text-sky-300">
                      Sincronitzat amb Hevy
                    </span>
                  </div>
                  <ul className="divide-y divide-slate-800/80">
                    {activeRotationRoutine.exercises.map((ex, idx) => (
                      <li key={`${ex.name}-${idx}`} className="flex items-center justify-between gap-2 py-1.5 text-xs">
                        <span className="text-slate-200">{ex.name}</span>
                        <span className="shrink-0 tabular-nums text-slate-400">
                          {ex.sets} × {ex.reps} {ex.rest_sec > 0 ? `(${ex.rest_sec}s)` : ''}
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </>
          )}
        </section>
      )}

      {/* Mode: Hevy Fixed Days */}
      {selectedMode === 'hevy_fixed' && (
        <section className="space-y-4 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <h3 className="text-sm font-semibold text-white">Assignació a dies fixos (vinculat a Hevy)</h3>
              <p className="text-xs text-slate-400">
                Cada dia queda enllaçat a la rutina d&apos;Hevy seleccionada.
              </p>
            </div>
            <label className="inline-flex items-center gap-2 text-xs text-slate-300">
              <input
                type="checkbox"
                checked={autoSyncExercises}
                onChange={(e) => setAutoSyncExercises(e.target.checked)}
                className="h-4 w-4 accent-emerald-500"
              />
              <span>Auto-actualitzar exercicis</span>
            </label>
          </div>

          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-4">
            {DAYS_ORDER.map((day) => (
              <div key={day} className="space-y-1.5 rounded-xl border border-slate-800 bg-slate-950/70 p-3">
                <label htmlFor={`hf-${day}`} className="block text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                  {DAY_LABELS[day]}
                </label>
                <select
                  id={`hf-${day}`}
                  value={fixedDayMap[day] ?? ''}
                  onChange={(e) =>
                    setFixedDayMap((prev) => ({
                      ...prev,
                      [day]: e.target.value,
                    }))
                  }
                  className="min-h-[38px] w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 text-xs text-white"
                >
                  <option value="">— Sense assignar —</option>
                  {activeRoutines.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.title}
                    </option>
                  ))}
                  <option value="__cardio__">Cardio Z2</option>
                  <option value="__rest__">Descans</option>
                </select>
              </div>
            ))}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-800 pt-3">
            <label className="inline-flex items-center gap-2 text-xs text-slate-300">
              <input
                type="checkbox"
                checked={replaceLegacyOnFixed}
                onChange={(e) => setReplaceLegacyOnFixed(e.target.checked)}
                className="h-4 w-4 accent-emerald-500"
              />
              <span>Substituir dies anteriors</span>
            </label>
            <button
              type="button"
              disabled={savingConfig}
              onClick={() => void handleSaveConfig({ overrideMode: 'hevy_fixed' })}
              className="inline-flex min-h-[40px] items-center gap-1.5 rounded-xl bg-emerald-500 px-4 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
            >
              {savingConfig ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : null}
              <span>Desar calendari vinculat a Hevy</span>
            </button>
          </div>
        </section>
      )}

      {/* Mode: Manual */}
      {selectedMode === 'manual' && (
        <div className="space-y-4">
          {persistedMode !== 'manual' && (
            <div className="flex items-center justify-between gap-2 rounded-xl border border-slate-700 bg-slate-900/70 p-3">
              <span className="text-xs text-slate-300">Vols passar a gestionar la rutina manualment sense Hevy?</span>
              <button
                type="button"
                disabled={savingConfig}
                onClick={() => void handleSaveConfig({ overrideMode: 'manual' })}
                className="min-h-[34px] rounded-xl bg-slate-800 px-3 text-xs font-semibold text-white hover:bg-slate-700"
              >
                Activar pla manual
              </button>
            </div>
          )}

          {plan.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/40 p-6 text-center">
              <Dumbbell className="mx-auto h-7 w-7 text-slate-500" aria-hidden="true" />
              <p className="mt-2 text-sm font-medium text-white">Encara no tens cap rutina manual configurada</p>
              <p className="mt-1 text-xs text-slate-400">
                Pots importar la rutina base de 5 dies o crear cada dia manualment.
              </p>
              <div className="mt-4 flex flex-wrap justify-center gap-2">
                <button
                  type="button"
                  disabled={importing}
                  onClick={() => void handleImport()}
                  className="inline-flex min-h-[42px] items-center gap-2 rounded-xl bg-emerald-500 px-4 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
                >
                  <Download className="h-4 w-4" aria-hidden="true" />
                  <span>{importing ? 'Important...' : 'Importar rutina base (5 dies)'}</span>
                </button>
                <button
                  type="button"
                  onClick={() => openEditor(todayKey)}
                  className="inline-flex min-h-[42px] items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-4 text-sm font-medium text-slate-200 hover:bg-slate-800"
                >
                  <Plus className="h-4 w-4" aria-hidden="true" />
                  <span>Afegir dia</span>
                </button>
              </div>
            </div>
          ) : (
            <>
              {todayPlan && (
                <section className="space-y-2">
                  <h2 className="text-xs font-semibold uppercase tracking-wider text-slate-400">Rutina d&apos;avui</h2>
                  {renderPlanCard(todayPlan, true)}
                </section>
              )}

              <section className="space-y-2.5">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <h2 className="text-xs font-semibold uppercase tracking-wider text-slate-400">Setmana completa</h2>
                  <button
                    type="button"
                    onClick={() => {
                      const firstEmpty = DAYS_ORDER.find((d) => !planByDay.has(d)) ?? 'monday';
                      openEditor(firstEmpty);
                    }}
                    className="inline-flex min-h-[34px] items-center gap-1 rounded-xl bg-emerald-500/15 px-2.5 text-xs font-semibold text-emerald-300 hover:bg-emerald-500/25"
                  >
                    <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                    <span>Configurar dia</span>
                  </button>
                </div>

                <div className="space-y-3">
                  {DAYS_ORDER.map((d) => {
                    const item = planByDay.get(d);
                    if (!item || d === todayKey) return null;
                    return renderPlanCard(item, false);
                  })}
                </div>
              </section>
            </>
          )}
        </div>
      )}

      {/* Complementary cardio target strip */}
      <section className="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-slate-800 bg-slate-900/50 px-4 py-3 text-xs">
        <div>
          <span className="font-semibold uppercase tracking-wider text-slate-400">Cardio complementari · </span>
          <span className="text-slate-200">
            Objectiu setmanal: <strong>{cardioSessionsTarget} sessions</strong>
          </span>
        </div>
        <span className="rounded-full border border-sky-500/30 bg-sky-500/15 px-2.5 py-0.5 text-[11px] font-semibold text-sky-300">
          Independent de la rotació
        </span>
      </section>

      {/* Manual day editor dialog */}
      <dialog
        ref={dialogRef}
        className="m-auto w-full max-w-lg rounded-2xl border border-slate-700 bg-slate-900 p-5 text-slate-100 backdrop:bg-black/70"
      >
        <form onSubmit={handleSave} className="space-y-3.5">
          <h3 className="text-base font-semibold text-white">Configurar dia de rutina</h3>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label htmlFor="wp-day" className="mb-1 block text-xs text-slate-400">Dia</label>
              <select
                id="wp-day"
                value={editDay}
                onChange={(e) => setEditDay(e.target.value as DayOfWeek)}
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              >
                {DAYS_ORDER.map((d) => (
                  <option key={d} value={d}>{DAY_LABELS[d]}</option>
                ))}
              </select>
            </div>
            <div>
              <label htmlFor="wp-type" className="mb-1 block text-xs text-slate-400">Tipus</label>
              <select
                id="wp-type"
                value={sessionType}
                onChange={(e) => setSessionType(e.target.value as SessionType)}
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              >
                {(['strength', 'cardio', 'rest', 'other'] as SessionType[]).map((st) => (
                  <option key={st} value={st}>{SESSION_LABELS[st]}</option>
                ))}
              </select>
            </div>
          </div>

          <div>
            <label htmlFor="wp-name" className="mb-1 block text-xs text-slate-400">Nom de la sessió</label>
            <input
              id="wp-name"
              type="text"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="Ex: Torso A (Horitzontal)"
              className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label htmlFor="wp-dur" className="mb-1 block text-xs text-slate-400">Durada (min)</label>
              <input
                id="wp-dur"
                type="number"
                min={5}
                required
                value={duration}
                onChange={(e) => setDuration(e.target.value)}
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="wp-rir" className="mb-1 block text-xs text-slate-400">RIR objectiu</label>
              <input
                id="wp-rir"
                type="text"
                value={rir}
                onChange={(e) => setRir(e.target.value)}
                placeholder="2-3"
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
          </div>

          <div className="space-y-2 border-t border-slate-800 pt-3">
            <div className="flex items-center justify-between">
              <span className="text-xs font-medium text-slate-300">Exercicis</span>
              <button
                type="button"
                onClick={() =>
                  setExercises((prev) => [...prev, { name: '', sets: 3, reps: '10-12', rest_sec: 90 }])
                }
                className="inline-flex items-center gap-1 text-xs font-semibold text-emerald-400 hover:text-emerald-300"
              >
                <Plus className="h-3.5 w-3.5" aria-hidden="true" /> Afegir exercici
              </button>
            </div>

            <div className="max-h-56 space-y-2 overflow-y-auto pr-1">
              {exercises.map((ex, idx) => (
                <div key={idx} className="grid grid-cols-12 gap-1.5 rounded-xl border border-slate-800 bg-slate-950/70 p-2">
                  <input
                    type="text"
                    placeholder="Exercici"
                    value={ex.name}
                    onChange={(e) => {
                      const val = e.target.value;
                      setExercises((prev) => prev.map((it, i) => (i === idx ? { ...it, name: val } : it)));
                    }}
                    className="col-span-12 min-h-[34px] rounded-lg border border-slate-700 bg-slate-950 px-2 text-xs text-white sm:col-span-5"
                  />
                  <input
                    type="number"
                    min={1}
                    placeholder="Sèries"
                    value={ex.sets}
                    onChange={(e) => {
                      const val = Number(e.target.value);
                      setExercises((prev) => prev.map((it, i) => (i === idx ? { ...it, sets: val } : it)));
                    }}
                    className="col-span-3 min-h-[34px] rounded-lg border border-slate-700 bg-slate-950 px-2 text-xs text-white sm:col-span-2"
                  />
                  <input
                    type="text"
                    placeholder="Reps"
                    value={ex.reps}
                    onChange={(e) => {
                      const val = e.target.value;
                      setExercises((prev) => prev.map((it, i) => (i === idx ? { ...it, reps: val } : it)));
                    }}
                    className="col-span-4 min-h-[34px] rounded-lg border border-slate-700 bg-slate-950 px-2 text-xs text-white sm:col-span-2"
                  />
                  <input
                    type="number"
                    min={0}
                    placeholder="Descans"
                    value={ex.rest_sec}
                    onChange={(e) => {
                      const val = Number(e.target.value);
                      setExercises((prev) => prev.map((it, i) => (i === idx ? { ...it, rest_sec: val } : it)));
                    }}
                    className="col-span-3 min-h-[34px] rounded-lg border border-slate-700 bg-slate-950 px-2 text-xs text-white sm:col-span-2"
                  />
                  <button
                    type="button"
                    aria-label="Eliminar exercici"
                    onClick={() => setExercises((prev) => prev.filter((_, i) => i !== idx))}
                    className="col-span-2 flex items-center justify-center rounded-lg text-rose-400 hover:bg-rose-500/15 sm:col-span-1"
                  >
                    <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                  </button>
                </div>
              ))}
            </div>
          </div>

          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={() => dialogRef.current?.close()}
              className="min-h-[40px] rounded-xl border border-slate-700 px-3.5 text-sm text-slate-300"
            >
              Cancel·lar
            </button>
            <button
              type="submit"
              disabled={saving}
              className="min-h-[40px] rounded-xl bg-emerald-500 px-4 text-sm font-semibold text-slate-950 disabled:opacity-50"
            >
              {saving ? 'Desant...' : 'Desar dia'}
            </button>
          </div>
        </form>
      </dialog>
    </div>
  );
}
