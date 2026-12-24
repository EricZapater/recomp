import { useEffect, useState, type FormEvent } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import {
  ArrowRight,
  CalendarDays,
  CalendarOff,
  Cloud,
  Coins,
  Database,
  Dumbbell,
  Flame,
  Footprints,
  HardDrive,
  Loader2,
  Pencil,
  Plus,
  Trophy,
  Utensils,
  X,
} from 'lucide-react';
import { fetchDashboard } from '../api/dashboard';
import { fetchGamificationOverview } from '../api/gamification';
import { deleteOffDay, upsertOffDay } from '../api/offDays';
import { upsertDailyActivity } from '../api/workouts';
import { DateNavigator } from '../components/DateNavigator';
import { loadAvatarAppearance } from '../components/gamification/avatarEvolution';
import { RpgHeroAvatar } from '../components/gamification/RpgHeroAvatar';
import { useAuthStore } from '../store/authStore';
import type { DashboardData, GamificationOverview } from '../types/api';
import { getTodayLocalISO, MEAL_TYPE_LABELS, toLocalTimeHHMM } from '../utils/dates';

interface ProgressBarProps {
  label: string;
  consumed: number;
  target: number;
  unit: string;
  colorClass: string;
}

function ProgressBar({ label, consumed, target, unit, colorClass }: ProgressBarProps) {
  const safeTarget = target > 0 ? target : 1;
  const pct = Math.min(100, Math.round((consumed / safeTarget) * 100));
  const diff = Math.round((target - consumed) * 10) / 10;
  const isOver = diff < 0;

  return (
    <div className="space-y-1.5">
      <div className="flex items-baseline justify-between text-xs">
        <span className="font-medium text-slate-300">{label}</span>
        <span className="tabular-nums text-slate-400">
          <strong className="text-white">{consumed}</strong> / {target} {unit}
          <span className={`ml-2 ${isOver ? 'text-amber-300' : 'text-emerald-400'}`}>
            ({isOver ? `+${Math.abs(diff)} sobre objectiu` : `${diff} ${unit} restants`})
          </span>
        </span>
      </div>
      <div className="h-2.5 w-full overflow-hidden rounded-full bg-slate-800">
        <div
          className={`h-full rounded-full transition-all duration-300 ${isOver ? 'bg-amber-400' : colorClass}`}
          style={{ width: `${pct}%` }}
        />
      </div>
    </div>
  );
}

export function DashboardPage() {
  const user = useAuthStore((s) => s.user);
  const [searchParams, setSearchParams] = useSearchParams();
  const selectedDate = searchParams.get('date') || getTodayLocalISO();

  const [data, setData] = useState<DashboardData | null>(null);
  const [rpg, setRpg] = useState<GamificationOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Quick manual steps / sleep entry
  const [editingActivity, setEditingActivity] = useState(false);
  const [stepsInput, setStepsInput] = useState('');
  const [sleepHoursInput, setSleepHoursInput] = useState('');
  const [activeKcalInput, setActiveKcalInput] = useState('');
  const [restingHRInput, setRestingHRInput] = useState('');
  const [savingActivity, setSavingActivity] = useState(false);

  // Off-day quick toggle
  const [showOffDayForm, setShowOffDayForm] = useState(false);
  const [offDayLabel, setOffDayLabel] = useState('');
  const [offSkipMeals, setOffSkipMeals] = useState(true);
  const [offSkipWorkouts, setOffSkipWorkouts] = useState(true);
  const [savingOffDay, setSavingOffDay] = useState(false);

  const handleDateChange = (nextDate: string) => {
    setEditingActivity(false);
    setShowOffDayForm(false);
    setSearchParams({ date: nextDate });
  };

  const handleSaveOffDay = async (e: FormEvent) => {
    e.preventDefault();
    if (!offSkipMeals && !offSkipWorkouts) return;
    setSavingOffDay(true);
    setError(null);
    try {
      await upsertOffDay(selectedDate, {
        label: offDayLabel.trim(),
        skip_meals: offSkipMeals,
        skip_workouts: offSkipWorkouts,
      });
      const [freshDash, freshRpg] = await Promise.all([
        fetchDashboard(selectedDate),
        fetchGamificationOverview().catch(() => null),
      ]);
      setData(freshDash);
      if (freshRpg) setRpg(freshRpg);
      setShowOffDayForm(false);
      setOffDayLabel('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'No s\'ha pogut marcar el dia lliure');
    } finally {
      setSavingOffDay(false);
    }
  };

  const handleRemoveOffDay = async () => {
    setSavingOffDay(true);
    setError(null);
    try {
      await deleteOffDay(selectedDate);
      const [freshDash, freshRpg] = await Promise.all([
        fetchDashboard(selectedDate),
        fetchGamificationOverview().catch(() => null),
      ]);
      setData(freshDash);
      if (freshRpg) setRpg(freshRpg);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'No s\'ha pogut treure el dia lliure');
    } finally {
      setSavingOffDay(false);
    }
  };

  const openActivityEditor = () => {
    if (!data) return;
    setStepsInput(data.daily.activity.steps > 0 ? String(data.daily.activity.steps) : '');
    setSleepHoursInput(
      data.daily.activity.sleep_minutes != null && data.daily.activity.sleep_minutes > 0
        ? String(Math.round((data.daily.activity.sleep_minutes / 60) * 10) / 10)
        : '',
    );
    setActiveKcalInput(data.daily.activity.active_kcal > 0 ? String(data.daily.activity.active_kcal) : '');
    setRestingHRInput(data.daily.activity.resting_hr != null ? String(data.daily.activity.resting_hr) : '');
    setEditingActivity(true);
  };

  const handleSaveDailyActivity = async (e: FormEvent) => {
    e.preventDefault();
    setSavingActivity(true);
    setError(null);
    try {
      const payload: {
        steps?: number;
        active_kcal?: number;
        sleep_minutes?: number | null;
        resting_hr?: number | null;
      } = {};
      if (stepsInput.trim() !== '') payload.steps = Number(stepsInput);
      if (activeKcalInput.trim() !== '') payload.active_kcal = Number(activeKcalInput);
      if (sleepHoursInput.trim() !== '') {
        payload.sleep_minutes = Math.round(Number(sleepHoursInput) * 60);
      }
      if (restingHRInput.trim() !== '') payload.resting_hr = Number(restingHRInput);

      await upsertDailyActivity(selectedDate, payload);
      const [freshDash, freshRpg] = await Promise.all([
        fetchDashboard(selectedDate),
        fetchGamificationOverview().catch(() => null),
      ]);
      setData(freshDash);
      if (freshRpg) setRpg(freshRpg);
      setEditingActivity(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'No s\'ha pogut desar l\'activitat diària');
    } finally {
      setSavingActivity(false);
    }
  };

  useEffect(() => {
    let active = true;
    setLoading(true);
    setError(null);
    fetchDashboard(selectedDate)
      .then((res) => {
        if (active) setData(res);
      })
      .catch((err) => {
        if (active) setError(err instanceof Error ? err.message : 'Error carregant dashboard');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [selectedDate]);

  useEffect(() => {
    const hasActivePending = data?.meals.some(
      (m) => m.analysis_status === 'pending' || m.analysis_status === 'processing',
    );
    if (!hasActivePending) {
      return;
    }
    const timer = window.setInterval(() => {
      if (document.visibilityState !== 'visible') return;
      fetchDashboard(selectedDate)
        .then((res) => setData(res))
        .catch(() => {
          // ignore transient polling errors
        });
    }, 5000);
    return () => {
      window.clearInterval(timer);
    };
  }, [data, selectedDate]);

  useEffect(() => {
    let active = true;
    fetchGamificationOverview()
      .then((res) => {
        if (active) setRpg(res);
      })
      .catch(() => {
        // RPG widget optional if offline
      });
    return () => {
      active = false;
    };
  }, []);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-xl font-semibold text-white">Hola, {user?.name}</h1>
          {data && (
            <div className="mt-1 flex items-center gap-2 text-[11px] text-slate-400">
              <span className="inline-flex items-center gap-1">
                <Database className="h-3 w-3 text-emerald-400" aria-hidden="true" /> DB OK
              </span>
              <span>·</span>
              <span className="inline-flex items-center gap-1">
                {data.storage === 'r2' ? (
                  <Cloud className="h-3 w-3 text-sky-400" aria-hidden="true" />
                ) : (
                  <HardDrive className="h-3 w-3 text-amber-400" aria-hidden="true" />
                )}
                {data.storage === 'r2' ? 'R2 privat' : 'Local'}
              </span>
            </div>
          )}
        </div>

        <Link
          to={`/meals?date=${encodeURIComponent(selectedDate)}`}
          className="inline-flex min-h-[42px] items-center gap-1.5 rounded-xl bg-emerald-500 px-3.5 text-sm font-semibold text-slate-950 transition hover:bg-emerald-400"
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          <span>Registrar àpat</span>
        </Link>
      </div>

      <DateNavigator date={selectedDate} onChange={handleDateChange} />

      {data && (
        data.off_day ? (
          <section className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-amber-500/40 bg-amber-500/10 px-4 py-3">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="inline-flex items-center gap-1.5 text-sm font-semibold text-amber-200">
                  <CalendarOff className="h-4 w-4 text-amber-300" aria-hidden="true" />
                  {data.off_day.label ? `Dia lliure: ${data.off_day.label}` : 'Dia lliure (sense report)'}
                </span>
                {data.off_day.skip_meals && (
                  <span className="rounded-full bg-amber-500/20 px-2 py-0.5 text-[10px] font-semibold text-amber-200">
                    Menjar opcional
                  </span>
                )}
                {data.off_day.skip_workouts && (
                  <span className="rounded-full bg-sky-500/20 px-2 py-0.5 text-[10px] font-semibold text-sky-200">
                    Entreno opcional
                  </span>
                )}
              </div>
              <p className="mt-0.5 text-xs text-amber-100/80">
                Sense recordatoris ni penalitzacions. Si fas àpats o entrenes, compta com a extra (+XP / +RC)!
              </p>
            </div>
            <div className="flex shrink-0 items-center gap-2">
              <Link
                to="/settings"
                className="text-[11px] font-medium text-amber-200/90 hover:text-white"
              >
                Gestionar festius
              </Link>
              <button
                type="button"
                disabled={savingOffDay}
                onClick={() => void handleRemoveOffDay()}
                className="inline-flex min-h-[32px] items-center gap-1 rounded-xl border border-amber-400/30 bg-slate-950/60 px-2.5 text-xs font-medium text-amber-200 hover:bg-slate-900 disabled:opacity-50"
              >
                <X className="h-3.5 w-3.5" aria-hidden="true" />
                <span>Treure</span>
              </button>
            </div>
          </section>
        ) : showOffDayForm ? (
          <form onSubmit={handleSaveOffDay} className="space-y-2.5 rounded-2xl border border-amber-500/30 bg-slate-900/80 p-3.5">
            <div className="flex items-center justify-between">
              <span className="inline-flex items-center gap-1.5 text-xs font-semibold text-amber-200">
                <CalendarOff className="h-4 w-4 text-amber-300" aria-hidden="true" />
                Marcar {selectedDate} com a dia lliure
              </span>
              <button
                type="button"
                onClick={() => setShowOffDayForm(false)}
                aria-label="Tancar formulari de dia lliure"
                className="text-slate-400 hover:text-white"
              >
                <X className="h-4 w-4" aria-hidden="true" />
              </button>
            </div>
            <div className="flex flex-wrap gap-1.5">
              {['Nit de Nadal', 'Nadal', "Cap d'Any", 'Festiu'].map((chip) => (
                <button
                  key={chip}
                  type="button"
                  onClick={() => setOffDayLabel(chip)}
                  className={`rounded-full px-2.5 py-0.5 text-[11px] font-medium transition ${
                    offDayLabel === chip
                      ? 'bg-amber-400 text-slate-950'
                      : 'bg-slate-800 text-slate-300 hover:bg-slate-700'
                  }`}
                >
                  {chip}
                </button>
              ))}
            </div>
            <input
              type="text"
              maxLength={80}
              value={offDayLabel}
              onChange={(e) => setOffDayLabel(e.target.value)}
              placeholder="Motiu opcional (ex: Nadal, aniversari...)"
              className="min-h-[38px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-xs text-white placeholder:text-slate-500"
            />
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-4 text-xs text-slate-200">
                <label className="flex cursor-pointer items-center gap-1.5">
                  <input
                    type="checkbox"
                    checked={offSkipMeals}
                    onChange={(e) => setOffSkipMeals(e.target.checked)}
                    className="h-4 w-4 accent-amber-400"
                  />
                  <span>Menjar opcional</span>
                </label>
                <label className="flex cursor-pointer items-center gap-1.5">
                  <input
                    type="checkbox"
                    checked={offSkipWorkouts}
                    onChange={(e) => setOffSkipWorkouts(e.target.checked)}
                    className="h-4 w-4 accent-amber-400"
                  />
                  <span>Entreno opcional</span>
                </label>
              </div>
              <button
                type="submit"
                disabled={savingOffDay || (!offSkipMeals && !offSkipWorkouts)}
                className="min-h-[34px] rounded-xl bg-amber-400 px-3.5 text-xs font-semibold text-slate-950 hover:bg-amber-300 disabled:opacity-50"
              >
                {savingOffDay ? 'Desant...' : 'Desar'}
              </button>
            </div>
          </form>
        ) : (
          <div className="flex justify-end">
            <button
              type="button"
              onClick={() => {
                setOffSkipMeals(true);
                setOffSkipWorkouts(true);
                setShowOffDayForm(true);
              }}
              className="inline-flex min-h-[32px] items-center gap-1.5 rounded-xl border border-slate-800 bg-slate-900/50 px-3 text-[11px] font-medium text-slate-400 transition hover:border-amber-500/40 hover:text-amber-200"
            >
              <CalendarOff className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Marcar aquest dia com a lliure</span>
            </button>
          </div>
        )
      )}

      {error && (
        <div role="alert" className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">
          {error}
        </div>
      )}

      {loading && !data ? (
        <div className="space-y-4">
          <div className="h-56 animate-pulse rounded-2xl bg-slate-900" />
          <div className="h-36 animate-pulse rounded-2xl bg-slate-900" />
        </div>
      ) : data ? (
        <>
          {/* Targeta diària de calories, macros i passos */}
          <section className="space-y-4 rounded-2xl border border-slate-800 bg-slate-900/60 p-5">
            <div className="flex items-baseline justify-between gap-2">
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <p className="text-xs font-medium uppercase tracking-wider text-slate-400">Balanç calòric del dia</p>
                  {data.targets.day_mode === 'training' && (
                    <span className="rounded-full bg-sky-500/15 px-2 py-0.5 text-[10px] font-semibold text-sky-300">
                      Dia d&apos;entreno
                    </span>
                  )}
                  {data.targets.day_mode === 'rest' && (
                    <span className="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-semibold text-emerald-300">
                      Dia de descans
                    </span>
                  )}
                </div>
                <p className="mt-1 text-3xl font-bold tabular-nums text-white">
                  {data.daily.consumed.kcal}
                  <span className="ml-1.5 text-sm font-normal text-slate-400">/ {data.targets.kcal} kcal</span>
                </p>
              </div>
              <div className="space-y-1 text-right">
                <span
                  className={`inline-block rounded-full px-2.5 py-1 text-xs font-semibold tabular-nums ${
                    data.off_day?.skip_meals
                      ? 'bg-amber-500/15 text-amber-200'
                      : data.daily.remaining.kcal < 0
                        ? 'bg-amber-500/15 text-amber-300'
                        : 'bg-emerald-500/15 text-emerald-300'
                  }`}
                >
                  {data.off_day?.skip_meals
                    ? 'Extra en dia lliure'
                    : data.daily.remaining.kcal < 0
                      ? `+${Math.abs(data.daily.remaining.kcal)} kcal excés`
                      : `${data.daily.remaining.kcal} kcal restants`}
                </span>
                <div>
                  <Link
                    to="/meals?tab=plan"
                    className="text-[11px] font-medium text-emerald-400 hover:text-emerald-300"
                  >
                    Editar pauta →
                  </Link>
                </div>
              </div>
            </div>

            <div className="h-3 w-full overflow-hidden rounded-full bg-slate-800">
              <div
                className={`h-full rounded-full transition-all duration-300 ${
                  data.daily.remaining.kcal < 0 ? 'bg-amber-400' : 'bg-emerald-500'
                }`}
                style={{
                  width: `${Math.min(100, Math.round((data.daily.consumed.kcal / Math.max(1, data.targets.kcal)) * 100))}%`,
                }}
              />
            </div>

            <div className="space-y-3 pt-1">
              <ProgressBar
                label="Proteïna"
                consumed={data.daily.consumed.protein_g}
                target={data.targets.protein_g}
                unit="g"
                colorClass="bg-emerald-400"
              />
              <ProgressBar
                label="Hidrats de carboni"
                consumed={data.daily.consumed.carbs_g}
                target={data.targets.carbs_g}
                unit="g"
                colorClass="bg-sky-400"
              />
              <ProgressBar
                label="Greixos"
                consumed={data.daily.consumed.fat_g}
                target={data.targets.fat_g}
                unit="g"
                colorClass="bg-violet-400"
              />
            </div>

            <div className="border-t border-slate-800 pt-3">
              <div className="flex items-center justify-between gap-2 text-xs">
                <span className="inline-flex items-center gap-1.5 font-medium text-slate-300">
                  <Footprints className="h-4 w-4 text-emerald-400" aria-hidden="true" />
                  Passos NEAT
                </span>
                <div className="flex items-center gap-2">
                  <span className="tabular-nums text-slate-400">
                    <strong className="text-white">{data.daily.activity.steps.toLocaleString('ca-ES')}</strong> /{' '}
                    {data.targets.steps.toLocaleString('ca-ES')} passos
                  </span>
                  <button
                    type="button"
                    onClick={() => (editingActivity ? setEditingActivity(false) : openActivityEditor())}
                    className="inline-flex items-center gap-1 rounded-lg border border-slate-700 bg-slate-950 px-2 py-1 text-[11px] font-medium text-slate-300 hover:bg-slate-800"
                  >
                    <Pencil className="h-3 w-3" aria-hidden="true" />
                    <span>{editingActivity ? 'Tancar' : 'Apuntar'}</span>
                  </button>
                </div>
              </div>
              <div className="mt-1.5 h-2 w-full overflow-hidden rounded-full bg-slate-800">
                <div
                  className="h-full rounded-full bg-teal-400 transition-all duration-300"
                  style={{
                    width: `${Math.min(100, Math.round((data.daily.activity.steps / Math.max(1, data.targets.steps)) * 100))}%`,
                  }}
                />
              </div>

              {editingActivity && (
                <form onSubmit={handleSaveDailyActivity} className="mt-3 space-y-2.5 rounded-xl border border-slate-800 bg-slate-950/70 p-3">
                  <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                    <div>
                      <label htmlFor="dash-steps" className="mb-1 block text-[11px] text-slate-400">Passos</label>
                      <input
                        id="dash-steps"
                        type="number"
                        min={0}
                        max={200000}
                        value={stepsInput}
                        onChange={(e) => setStepsInput(e.target.value)}
                        placeholder="Ex: 8500"
                        className="min-h-[36px] w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 text-xs text-white"
                      />
                    </div>
                    <div>
                      <label htmlFor="dash-sleep" className="mb-1 block text-[11px] text-slate-400">Son (hores)</label>
                      <input
                        id="dash-sleep"
                        type="number"
                        step="0.1"
                        min={0}
                        max={24}
                        value={sleepHoursInput}
                        onChange={(e) => setSleepHoursInput(e.target.value)}
                        placeholder="Ex: 7.5"
                        className="min-h-[36px] w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 text-xs text-white"
                      />
                    </div>
                    <div>
                      <label htmlFor="dash-kcal" className="mb-1 block text-[11px] text-slate-400">Kcal actives (opc.)</label>
                      <input
                        id="dash-kcal"
                        type="number"
                        min={0}
                        value={activeKcalInput}
                        onChange={(e) => setActiveKcalInput(e.target.value)}
                        placeholder="Ex: 350"
                        className="min-h-[36px] w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 text-xs text-white"
                      />
                    </div>
                    <div>
                      <label htmlFor="dash-rhr" className="mb-1 block text-[11px] text-slate-400">FC repòs (opc.)</label>
                      <input
                        id="dash-rhr"
                        type="number"
                        min={25}
                        max={220}
                        value={restingHRInput}
                        onChange={(e) => setRestingHRInput(e.target.value)}
                        placeholder="Ex: 55"
                        className="min-h-[36px] w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 text-xs text-white"
                      />
                    </div>
                  </div>
                  <div className="flex justify-end gap-2">
                    <button
                      type="button"
                      onClick={() => setEditingActivity(false)}
                      className="min-h-[34px] rounded-lg border border-slate-700 px-3 text-xs text-slate-300 hover:bg-slate-800"
                    >
                      Cancel·lar
                    </button>
                    <button
                      type="submit"
                      disabled={savingActivity}
                      className="min-h-[34px] rounded-lg bg-teal-500 px-3.5 text-xs font-semibold text-slate-950 hover:bg-teal-400 disabled:opacity-50"
                    >
                      {savingActivity ? 'Desant...' : 'Desar'}
                    </button>
                  </div>
                </form>
              )}
            </div>
          </section>

          {/* Targeta compacta RPG amb Avatar */}
          {rpg && (
            <section className="space-y-3 rounded-2xl border border-emerald-500/30 bg-gradient-to-br from-slate-900 via-slate-900 to-emerald-950/25 p-4">
              <div className="flex items-center gap-3">
                <Link
                  to="/rpg"
                  aria-label="Obrir el meu heroi RPG"
                  className="shrink-0 rounded-xl border border-slate-800/80 bg-slate-950/70 p-1 transition hover:border-emerald-500/50"
                >
                  <RpgHeroAvatar
                    compact
                    appearance={loadAvatarAppearance(user?.id)}
                    stats={{
                      level: rpg.level_progress.level,
                      rank: rpg.level_progress.rank,
                      archetypeCode: rpg.archetype.code,
                      archetypeName: rpg.archetype.name,
                      hybridBonus: rpg.archetype.hybrid_bonus,
                      str: rpg.profile.str,
                      end: rpg.profile.end,
                      vit: rpg.profile.vit,
                      rec: rpg.profile.rec,
                      intScore: rpg.profile.int,
                      streak: rpg.profile.tracking_streak,
                      shields: rpg.profile.shields,
                      flexDayToday: rpg.flex_day_today,
                    }}
                  />
                </Link>

                <div className="min-w-0 flex-1 space-y-2.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <Trophy className="h-4 w-4 text-emerald-400" aria-hidden="true" />
                      <span className="rounded-full bg-emerald-500 px-2 py-0.5 text-[11px] font-bold text-slate-950">
                        Nivell {rpg.level_progress.level} · {rpg.level_progress.rank}
                      </span>
                      <span className="text-xs font-medium text-sky-300">{rpg.archetype.name}</span>
                    </div>

                    <Link
                      to="/rpg"
                      className="inline-flex items-center gap-1 text-xs font-semibold text-emerald-400 hover:text-emerald-300"
                    >
                      Obrir RPG <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
                    </Link>
                  </div>

                  <div className="space-y-1">
                    <div className="flex items-center justify-between text-[11px] tabular-nums">
                      <span className="inline-flex items-center gap-3 text-slate-300">
                        <span className="inline-flex items-center gap-1 font-semibold text-amber-300">
                          <Coins className="h-3.5 w-3.5" aria-hidden="true" />
                          {rpg.profile.rc_balance} RC
                        </span>
                        <span className="inline-flex items-center gap-1 font-semibold text-orange-300">
                          <Flame className="h-3.5 w-3.5" aria-hidden="true" />
                          {rpg.profile.tracking_streak}d
                        </span>
                      </span>
                      <span className="font-medium text-emerald-300">
                        {rpg.level_progress.current_level_xp} / {rpg.level_progress.next_level_xp} XP
                      </span>
                    </div>
                    <div className="h-2 w-full overflow-hidden rounded-full bg-slate-800">
                      <div
                        className="h-full rounded-full bg-emerald-500 transition-all duration-300"
                        style={{ width: `${rpg.level_progress.progress_pct}%` }}
                      />
                    </div>
                  </div>
                </div>
              </div>

              <div className="grid grid-cols-5 gap-1.5 text-center tabular-nums">
                {(
                  [
                    { label: 'STR', val: rpg.profile.str, cls: 'text-rose-300' },
                    { label: 'END', val: rpg.profile.end, cls: 'text-sky-300' },
                    { label: 'VIT', val: rpg.profile.vit, cls: 'text-emerald-300' },
                    { label: 'REC', val: rpg.profile.rec, cls: 'text-violet-300' },
                    { label: 'INT', val: rpg.profile.int, cls: 'text-amber-300' },
                  ] as const
                ).map((s) => (
                  <Link
                    key={s.label}
                    to="/rpg"
                    className="rounded-lg border border-slate-800 bg-slate-950/70 py-1.5 transition hover:border-emerald-500/40"
                  >
                    <p className={`text-[10px] font-semibold ${s.cls}`}>{s.label}</p>
                    <p className="text-xs font-bold text-white">{s.val}</p>
                  </Link>
                ))}
              </div>
            </section>
          )}

          {/* Adherència setmanal */}
          <section className="rounded-2xl border border-slate-800 bg-slate-900/60 p-5">
            <div className="mb-3 flex items-center justify-between">
              <div className="flex items-center gap-2">
                <CalendarDays className="h-4 w-4 text-emerald-400" aria-hidden="true" />
                <h2 className="text-sm font-semibold text-white">Adherència setmanal</h2>
              </div>
              <span className="text-xs text-slate-400">
                {data.weekly.week_start} → {data.weekly.week_end}
              </span>
            </div>

            <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
              {(data.weekly.strength_sessions_goal > 0 || data.weekly.strength_sessions_done > 0) && (
                <div className="rounded-xl border border-slate-800 bg-slate-950/70 p-3">
                  <p className="text-[11px] text-slate-400">Força</p>
                  <p className="mt-0.5 text-base font-semibold tabular-nums text-white">
                    {data.weekly.strength_sessions_goal > 0
                      ? `${data.weekly.strength_sessions_done} / ${data.weekly.strength_sessions_goal}`
                      : `${data.weekly.strength_sessions_done} sess.`}
                  </p>
                </div>
              )}
              {(data.weekly.cardio_sessions_goal > 0 || data.weekly.cardio_sessions_done > 0) && (
                <div className="rounded-xl border border-slate-800 bg-slate-950/70 p-3">
                  <p className="text-[11px] text-slate-400">Cardio</p>
                  <p className="mt-0.5 text-base font-semibold tabular-nums text-sky-300">
                    {data.weekly.cardio_sessions_goal > 0
                      ? `${data.weekly.cardio_sessions_done} / ${data.weekly.cardio_sessions_goal}`
                      : `${data.weekly.cardio_sessions_done} sess.`}
                  </p>
                </div>
              )}
              {data.weekly.strength_sessions_goal === 0 &&
                data.weekly.strength_sessions_done === 0 &&
                data.weekly.cardio_sessions_goal === 0 &&
                data.weekly.cardio_sessions_done === 0 && (
                  <div className="rounded-xl border border-slate-800 bg-slate-950/70 p-3">
                    <p className="text-[11px] text-slate-400">Mitjana passos</p>
                    <p className="mt-0.5 text-base font-semibold tabular-nums text-teal-300">
                      {data.weekly.avg_steps > 0 ? data.weekly.avg_steps.toLocaleString('ca-ES') : '—'}
                    </p>
                    <p className="text-[10px] text-slate-500">Objectiu {data.targets.steps.toLocaleString('ca-ES')}/d</p>
                  </div>
                )}
              <div className="rounded-xl border border-slate-800 bg-slate-950/70 p-3">
                <p className="text-[11px] text-slate-400">Mitjana kcal</p>
                <p className="mt-0.5 text-base font-semibold tabular-nums text-white">
                  {data.weekly.avg_kcal > 0 ? `${data.weekly.avg_kcal}` : '—'}
                </p>
                <p className="text-[10px] text-slate-500">
                  {data.weekly.days_on_kcal_target}/{data.weekly.days_logged_meals} dies en rang
                </p>
              </div>
              <div className="rounded-xl border border-slate-800 bg-slate-950/70 p-3">
                <p className="text-[11px] text-slate-400">Mitjana proteïna</p>
                <p className="mt-0.5 text-base font-semibold tabular-nums text-emerald-300">
                  {data.weekly.avg_protein_g > 0 ? `${data.weekly.avg_protein_g} g` : '—'}
                </p>
                <p className="text-[10px] text-slate-500">
                  {data.weekly.days_on_protein_target}/{data.weekly.days_logged_meals} dies en objectiu
                </p>
              </div>
              <div className="rounded-xl border border-slate-800 bg-slate-950/70 p-3">
                <p className="text-[11px] text-slate-400">
                  {data.weekly.avg_weight_kg != null ? 'Pes mitjà' : 'Mitjana passos'}
                </p>
                <p className="mt-0.5 text-base font-semibold tabular-nums text-white">
                  {data.weekly.avg_weight_kg != null
                    ? `${data.weekly.avg_weight_kg} kg`
                    : data.weekly.avg_steps > 0
                      ? data.weekly.avg_steps.toLocaleString('ca-ES')
                      : '—'}
                </p>
                <p className="text-[10px] text-slate-500">
                  {data.weekly.avg_weight_kg != null
                    ? `${data.weekly.weigh_ins_count} pesatges`
                    : 'Mitjana setmanal'}
                </p>
              </div>
            </div>
          </section>

          {/* Rutina del dia (si n'hi ha) o mode Hevy Trainer */}
          {data.today_plan ? (
            <section className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
              <div className="flex items-center gap-3">
                <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-sky-500/15 text-sky-400">
                  <Dumbbell className="h-5 w-5" aria-hidden="true" />
                </div>
                <div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <p className="text-xs text-slate-400">
                      Sessió planificada ({data.today_plan.duration_minutes} min)
                    </p>
                    {data.today_plan.source_label && (
                      <span
                        className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                          data.today_plan.source_mode === 'manual'
                            ? 'bg-slate-800 text-slate-300'
                            : 'bg-sky-500/15 text-sky-300'
                        }`}
                      >
                        {data.today_plan.source_label}
                      </span>
                    )}
                  </div>
                  <p className="text-sm font-semibold text-white">{data.today_plan.name}</p>
                </div>
              </div>
              <div className="flex items-center gap-2">
                <span className="rounded-lg bg-slate-800 px-2.5 py-1 text-xs font-medium text-slate-300">
                  {data.today_plan.exercises_count} exercicis
                </span>
                <Link
                  to="/workouts"
                  className="text-xs font-medium text-sky-400 hover:text-sky-300"
                >
                  Pla →
                </Link>
              </div>
            </section>
          ) : data.workout_plan_mode === 'hevy_trainer' ? (
            <section className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-emerald-500/30 bg-slate-900/60 p-4">
              <div className="flex items-center gap-3">
                <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-emerald-500/15 text-emerald-400">
                  <Dumbbell className="h-5 w-5" aria-hidden="true" />
                </div>
                <div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-semibold text-emerald-300">
                      Hevy Trainer actiu
                    </span>
                    <p className="text-xs text-slate-400">Sense pla fix a Recomp</p>
                  </div>
                  {data.last_hevy_workout ? (
                    <p className="mt-0.5 text-sm font-semibold text-white">
                      Última sessió: {data.last_hevy_workout.title}
                      {data.last_hevy_workout.duration_minutes ? (
                        <span className="ml-1.5 text-xs font-normal text-slate-400">
                          ({data.last_hevy_workout.duration_minutes} min)
                        </span>
                      ) : null}
                    </p>
                  ) : (
                    <p className="mt-0.5 text-sm font-medium text-slate-200">
                      Segueixes les sessions directament a Hevy
                    </p>
                  )}
                </div>
              </div>
              <Link
                to="/workouts"
                className="text-xs font-medium text-emerald-400 hover:text-emerald-300"
              >
                Pla →
              </Link>
            </section>
          ) : null}

          {/* Àpats del dia */}
          <section className="rounded-2xl border border-slate-800 bg-slate-900/60 p-5">
            <div className="mb-3 flex items-center justify-between">
              <div className="flex items-center gap-2">
                <Utensils className="h-4 w-4 text-emerald-400" aria-hidden="true" />
                <h2 className="text-sm font-semibold text-white">Àpats del dia ({data.meals.length})</h2>
              </div>
              <Link
                to={`/meals?date=${encodeURIComponent(selectedDate)}`}
                className="inline-flex items-center gap-1 text-xs font-medium text-emerald-400 hover:text-emerald-300"
              >
                Gestionar <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
              </Link>
            </div>

            {data.meals.length === 0 ? (
              <div className="rounded-xl border border-dashed border-slate-800 p-4 text-center">
                <p className="text-xs text-slate-400">Encara no hi ha cap àpat registrat per aquest dia.</p>
                <Link
                  to={`/meals?date=${encodeURIComponent(selectedDate)}`}
                  className="mt-2 inline-flex items-center gap-1 text-xs font-semibold text-emerald-400 hover:text-emerald-300"
                >
                  <Plus className="h-3.5 w-3.5" aria-hidden="true" /> Afegir ara
                </Link>
              </div>
            ) : (
              <ul className="divide-y divide-slate-800/80">
                {data.meals.map((m) => {
                  const status = m.analysis_status ?? 'completed';
                  const isPending = status === 'pending';
                  const isProcessing = status === 'processing';
                  const isFailed = status === 'failed';
                  const isActiveAnalysis = isPending || isProcessing;

                  return (
                    <li key={m.id} className="flex items-center justify-between gap-3 py-2.5">
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-medium text-slate-300">
                            {MEAL_TYPE_LABELS[m.meal_type]}
                          </span>
                          <span className="text-[11px] text-slate-500">{toLocalTimeHHMM(m.eaten_at)}</span>
                          {isPending && (
                            <span className="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-semibold text-amber-300">
                              <Loader2 className="h-2.5 w-2.5 animate-spin" aria-hidden="true" />
                              Pendent IA
                            </span>
                          )}
                          {isProcessing && (
                            <span className="inline-flex items-center gap-1 rounded-full bg-sky-500/15 px-1.5 py-0.5 text-[10px] font-semibold text-sky-300">
                              <Loader2 className="h-2.5 w-2.5 animate-spin" aria-hidden="true" />
                              Analitzant...
                            </span>
                          )}
                          {isFailed && (
                            <span className="inline-flex items-center rounded-full bg-rose-500/15 px-1.5 py-0.5 text-[10px] font-semibold text-rose-300">
                              Error IA
                            </span>
                          )}
                        </div>
                        <p className="mt-0.5 truncate text-sm text-slate-200">
                          {m.user_description || MEAL_TYPE_LABELS[m.meal_type]}
                        </p>
                      </div>
                      <div className="shrink-0 text-right tabular-nums">
                        {isActiveAnalysis ? (
                          <p className="text-xs italic text-slate-400">Calculant...</p>
                        ) : (
                          <>
                            <p className="text-sm font-semibold text-white">{m.kcal} kcal</p>
                            <p className="text-[11px] text-slate-400">
                              P {m.protein_g}g · C {m.carbs_g}g · G {m.fat_g}g
                            </p>
                          </>
                        )}
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
          </section>
        </>
      ) : null}
    </div>
  );
}
