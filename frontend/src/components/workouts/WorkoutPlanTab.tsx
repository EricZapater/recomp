import { useRef, useState, type FormEvent } from 'react';
import { Clock, Download, Dumbbell, Loader2, Pencil, Plus, Trash2, X } from 'lucide-react';
import { fetchHevyRoutines, importHevyRoutines } from '../../api/workouts';
import type {
  DayOfWeek,
  HevyRoutineSummary,
  ImportHevyRoutineAssignment,
  SessionType,
  UpsertPlanDayPayload,
  WorkoutPlanDay,
  WorkoutPlanExercise,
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
  const idx = new Date().getDay(); // 0=Sun..6=Sat
  const map: DayOfWeek[] = ['sunday', 'monday', 'tuesday', 'wednesday', 'thursday', 'friday', 'saturday'];
  return map[idx] ?? 'monday';
}

interface WorkoutPlanTabProps {
  plan: WorkoutPlanDay[];
  hevyConfigured?: boolean;
  onUpsertDay: (day: DayOfWeek, payload: UpsertPlanDayPayload) => Promise<void>;
  onDeleteDay: (day: DayOfWeek) => Promise<void>;
  onImportDefaults: () => Promise<void>;
  onHevyImported: (updatedPlan: WorkoutPlanDay[]) => void;
}

export function WorkoutPlanTab({
  plan,
  hevyConfigured = false,
  onUpsertDay,
  onDeleteDay,
  onImportDefaults,
  onHevyImported,
}: WorkoutPlanTabProps) {
  const todayKey = getTodayKey();
  const [importing, setImporting] = useState(false);

  const hevyDialogRef = useRef<HTMLDialogElement | null>(null);
  const [hevyRoutines, setHevyRoutines] = useState<HevyRoutineSummary[]>([]);
  const [hevyDayMap, setHevyDayMap] = useState<Record<string, DayOfWeek | ''>>({});
  const [loadingHevy, setLoadingHevy] = useState(false);
  const [importingHevy, setImportingHevy] = useState(false);
  const [hevyError, setHevyError] = useState<string | null>(null);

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

  const openHevyImporter = async () => {
    setHevyError(null);
    setHevyRoutines([]);
    setHevyDayMap({});
    hevyDialogRef.current?.showModal();
    setLoadingHevy(true);
    try {
      const list = await fetchHevyRoutines();
      setHevyRoutines(list);
      const initialMap: Record<string, DayOfWeek | ''> = {};
      list.forEach((r, idx) => {
        initialMap[r.id] = idx < 5 ? DAYS_ORDER[idx] : '';
      });
      setHevyDayMap(initialMap);
    } catch (err) {
      setHevyError(err instanceof Error ? err.message : "No s'han pogut obtenir les rutines d'Hevy");
    } finally {
      setLoadingHevy(false);
    }
  };

  const handleImportHevySubmit = async (e: FormEvent) => {
    e.preventDefault();
    const assignments: ImportHevyRoutineAssignment[] = [];
    for (const r of hevyRoutines) {
      const day = hevyDayMap[r.id];
      if (!day) continue;
      assignments.push({
        day_of_week: day,
        title: r.title,
        duration_minutes: r.duration_minutes,
        exercises: r.exercises,
      });
    }
    if (assignments.length === 0) {
      setHevyError('Assigna almenys una rutina a un dia de la setmana.');
      return;
    }
    setImportingHevy(true);
    setHevyError(null);
    try {
      const updatedPlan = await importHevyRoutines(assignments);
      onHevyImported(updatedPlan);
      hevyDialogRef.current?.close();
    } catch (err) {
      setHevyError(err instanceof Error ? err.message : "Error important rutines d'Hevy");
    } finally {
      setImportingHevy(false);
    }
  };

  const renderPlanCard = (item: WorkoutPlanDay, isToday: boolean) => (
    <article
      key={item.day_of_week}
      className={`rounded-2xl border p-4 ${
        isToday
          ? 'border-emerald-500/40 bg-emerald-500/5'
          : 'border-slate-800 bg-slate-900/60'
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

  return (
    <div className="space-y-4">
      {plan.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/40 p-6 text-center">
          <Dumbbell className="mx-auto h-7 w-7 text-slate-500" aria-hidden="true" />
          <p className="mt-2 text-sm font-medium text-white">Encara no tens cap rutina configurada</p>
          <p className="mt-1 text-xs text-slate-400">
            Pots importar la rutina base de 5 dies (4 força + dimecres Cardio Z2) o crear cada dia manualment.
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
              disabled={!hevyConfigured}
              onClick={() => void openHevyImporter()}
              className="inline-flex min-h-[42px] items-center gap-1.5 rounded-xl border border-sky-500/40 bg-sky-500/15 px-4 text-sm font-semibold text-sky-300 hover:bg-sky-500/25 disabled:opacity-40"
            >
              <Download className="h-4 w-4" aria-hidden="true" />
              <span>Importar d&apos;Hevy</span>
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
              <div className="flex items-center gap-2">
                <button
                  type="button"
                  disabled={!hevyConfigured}
                  onClick={() => void openHevyImporter()}
                  className="inline-flex min-h-[34px] items-center gap-1 rounded-xl border border-sky-500/40 bg-sky-500/15 px-2.5 text-xs font-semibold text-sky-300 hover:bg-sky-500/25 disabled:opacity-40"
                >
                  <Download className="h-3.5 w-3.5" aria-hidden="true" />
                  <span>Importar d&apos;Hevy</span>
                </button>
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

      <dialog
        ref={hevyDialogRef}
        className="m-auto w-full max-w-lg rounded-2xl border border-slate-700 bg-slate-900 p-5 text-slate-100 backdrop:bg-black/75"
      >
        <div className="mb-3 flex items-center justify-between gap-2">
          <h3 className="text-base font-semibold text-white">Importar rutines d&apos;Hevy</h3>
          <button
            type="button"
            onClick={() => hevyDialogRef.current?.close()}
            aria-label="Tancar"
            className="flex h-8 w-8 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-800 hover:text-white"
          >
            <X className="h-4 w-4" aria-hidden="true" />
          </button>
        </div>

        {hevyError && (
          <div role="alert" className="mb-3 rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
            {hevyError}
          </div>
        )}

        {loadingHevy ? (
          <div className="flex items-center justify-center gap-2 py-8 text-xs text-slate-300">
            <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
            <span>Carregant rutines des d&apos;Hevy...</span>
          </div>
        ) : hevyRoutines.length === 0 ? (
          <p className="py-6 text-center text-xs text-slate-400">
            No s&apos;han trobat rutines guardades al teu compte d&apos;Hevy.
          </p>
        ) : (
          <form onSubmit={handleImportHevySubmit} className="space-y-3">
            <p className="text-xs text-slate-400">
              Assigna cada rutina d&apos;Hevy al dia de la setmana que vulguis al teu pla:
            </p>
            <div className="max-h-80 space-y-2.5 overflow-y-auto pr-1">
              {hevyRoutines.map((r) => (
                <div key={r.id} className="flex items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/70 p-3">
                  <div className="min-w-0 flex-1">
                    <p className="truncate text-sm font-semibold text-white">{r.title}</p>
                    <p className="text-[11px] text-slate-400">
                      {r.exercises.length} exercicis · ~{r.duration_minutes} min
                    </p>
                  </div>
                  <select
                    value={hevyDayMap[r.id] ?? ''}
                    onChange={(e) =>
                      setHevyDayMap((prev) => ({
                        ...prev,
                        [r.id]: e.target.value as DayOfWeek | '',
                      }))
                    }
                    className="min-h-[38px] rounded-xl border border-slate-700 bg-slate-900 px-2.5 text-xs text-white"
                  >
                    <option value="">No importar</option>
                    {DAYS_ORDER.map((d) => (
                      <option key={d} value={d}>{DAY_LABELS[d]}</option>
                    ))}
                  </select>
                </div>
              ))}
            </div>

            <div className="flex justify-end gap-2 pt-2">
              <button
                type="button"
                onClick={() => hevyDialogRef.current?.close()}
                className="min-h-[40px] rounded-xl border border-slate-700 px-3.5 text-sm text-slate-300"
              >
                Cancel·lar
              </button>
              <button
                type="submit"
                disabled={importingHevy}
                className="min-h-[40px] rounded-xl bg-emerald-500 px-4 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
              >
                {importingHevy ? 'Important...' : 'Importar dies seleccionats'}
              </button>
            </div>
          </form>
        )}
      </dialog>
    </div>
  );
}
