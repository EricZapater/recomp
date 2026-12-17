import { useState, type FormEvent } from 'react';
import { Flame, Footprints, Heart, Moon, Pencil, Plus } from 'lucide-react';
import type { DailyActivity, UpsertDailyActivityPayload } from '../../types/api';

interface DailyActivityTabProps {
  activity: DailyActivity[];
  stepsTarget: number;
  onSaveDailyActivity?: (date: string, payload: UpsertDailyActivityPayload) => Promise<void>;
}

function formatSleep(minutes: number | null): string {
  if (minutes == null || minutes <= 0) return '—';
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  return `${h}h ${String(m).padStart(2, '0')}m`;
}

function todayLocalISO(): string {
  const now = new Date();
  return new Date(now.getTime() - now.getTimezoneOffset() * 60000).toISOString().slice(0, 10);
}

export function DailyActivityTab({ activity, stepsTarget, onSaveDailyActivity }: DailyActivityTabProps) {
  const [showForm, setShowForm] = useState(false);
  const [dateVal, setDateVal] = useState(todayLocalISO);
  const [stepsVal, setStepsVal] = useState('');
  const [sleepHoursVal, setSleepHoursVal] = useState('');
  const [kcalVal, setKcalVal] = useState('');
  const [rhrVal, setRhrVal] = useState('');
  const [saving, setSaving] = useState(false);

  const openForRow = (d?: DailyActivity) => {
    if (d) {
      setDateVal(d.activity_date);
      setStepsVal(d.steps > 0 ? String(d.steps) : '');
      setSleepHoursVal(
        d.sleep_minutes != null && d.sleep_minutes > 0
          ? String(Math.round((d.sleep_minutes / 60) * 10) / 10)
          : '',
      );
      setKcalVal(d.active_kcal > 0 ? String(d.active_kcal) : '');
      setRhrVal(d.resting_hr != null ? String(d.resting_hr) : '');
    } else {
      setDateVal(todayLocalISO());
      setStepsVal('');
      setSleepHoursVal('');
      setKcalVal('');
      setRhrVal('');
    }
    setShowForm(true);
  };

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!onSaveDailyActivity) return;
    const payload: UpsertDailyActivityPayload = {};
    if (stepsVal.trim() !== '') payload.steps = Number(stepsVal);
    if (kcalVal.trim() !== '') payload.active_kcal = Number(kcalVal);
    if (sleepHoursVal.trim() !== '') payload.sleep_minutes = Math.round(Number(sleepHoursVal) * 60);
    if (rhrVal.trim() !== '') payload.resting_hr = Number(rhrVal);
    setSaving(true);
    try {
      await onSaveDailyActivity(dateVal, payload);
      setShowForm(false);
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-3">
      {onSaveDailyActivity && (
        <div className="flex justify-end">
          <button
            type="button"
            onClick={() => (showForm ? setShowForm(false) : openForRow())}
            className="inline-flex min-h-[36px] items-center gap-1.5 rounded-xl bg-teal-500/20 px-3 text-xs font-semibold text-teal-200 hover:bg-teal-500/30"
          >
            <Plus className="h-3.5 w-3.5" aria-hidden="true" />
            <span>{showForm ? 'Tancar' : 'Registrar passos / son'}</span>
          </button>
        </div>
      )}

      {showForm && onSaveDailyActivity && (
        <form onSubmit={handleSubmit} className="space-y-3 rounded-2xl border border-teal-500/30 bg-slate-900/80 p-4">
          <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-5">
            <div>
              <label htmlFor="act-date" className="mb-1 block text-[11px] text-slate-400">Data</label>
              <input
                id="act-date"
                type="date"
                required
                value={dateVal}
                onChange={(e) => setDateVal(e.target.value)}
                className="min-h-[38px] w-full rounded-xl border border-slate-700 bg-slate-950 px-2.5 text-xs text-white"
              />
            </div>
            <div>
              <label htmlFor="act-steps" className="mb-1 block text-[11px] text-slate-400">Passos</label>
              <input
                id="act-steps"
                type="number"
                min={0}
                max={200000}
                value={stepsVal}
                onChange={(e) => setStepsVal(e.target.value)}
                placeholder="Ex: 8500"
                className="min-h-[38px] w-full rounded-xl border border-slate-700 bg-slate-950 px-2.5 text-xs text-white"
              />
            </div>
            <div>
              <label htmlFor="act-sleep" className="mb-1 block text-[11px] text-slate-400">Son (hores)</label>
              <input
                id="act-sleep"
                type="number"
                step="0.1"
                min={0}
                max={24}
                value={sleepHoursVal}
                onChange={(e) => setSleepHoursVal(e.target.value)}
                placeholder="Ex: 7.5"
                className="min-h-[38px] w-full rounded-xl border border-slate-700 bg-slate-950 px-2.5 text-xs text-white"
              />
            </div>
            <div>
              <label htmlFor="act-kcal" className="mb-1 block text-[11px] text-slate-400">Kcal actives (opc.)</label>
              <input
                id="act-kcal"
                type="number"
                min={0}
                value={kcalVal}
                onChange={(e) => setKcalVal(e.target.value)}
                placeholder="Ex: 320"
                className="min-h-[38px] w-full rounded-xl border border-slate-700 bg-slate-950 px-2.5 text-xs text-white"
              />
            </div>
            <div>
              <label htmlFor="act-rhr" className="mb-1 block text-[11px] text-slate-400">FC repòs (opc.)</label>
              <input
                id="act-rhr"
                type="number"
                min={25}
                max={220}
                value={rhrVal}
                onChange={(e) => setRhrVal(e.target.value)}
                placeholder="Ex: 55"
                className="min-h-[38px] w-full rounded-xl border border-slate-700 bg-slate-950 px-2.5 text-xs text-white"
              />
            </div>
          </div>
          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => setShowForm(false)}
              className="min-h-[36px] rounded-xl border border-slate-700 px-3 text-xs text-slate-300 hover:bg-slate-800"
            >
              Cancel·lar
            </button>
            <button
              type="submit"
              disabled={saving}
              className="min-h-[36px] rounded-xl bg-teal-500 px-4 text-xs font-semibold text-slate-950 hover:bg-teal-400 disabled:opacity-50"
            >
              {saving ? 'Desant...' : 'Desar activitat'}
            </button>
          </div>
        </form>
      )}

      {activity.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/30 p-6 text-center">
          <p className="text-sm text-slate-400">Encara no hi ha dades d&apos;activitat diària.</p>
        </div>
      ) : (
        <div className="space-y-2.5">
          {activity.map((d) => {
            const pct = Math.min(100, Math.round((d.steps / Math.max(1, stepsTarget)) * 100));
            const reached = d.steps >= stepsTarget;
            return (
              <div key={d.activity_date} className="space-y-2 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
                <div className="flex items-center justify-between gap-2 text-xs">
                  <span className="font-semibold text-white">{d.activity_date}</span>
                  <div className="flex items-center gap-2">
                    <span className={`inline-flex items-center gap-1 font-semibold tabular-nums ${reached ? 'text-emerald-300' : 'text-slate-200'}`}>
                      <Footprints className="h-3.5 w-3.5 text-emerald-400" aria-hidden="true" />
                      {d.steps.toLocaleString('ca-ES')} / {stepsTarget.toLocaleString('ca-ES')}
                    </span>
                    {onSaveDailyActivity && (
                      <button
                        type="button"
                        aria-label={`Editar ${d.activity_date}`}
                        onClick={() => openForRow(d)}
                        className="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-white"
                      >
                        <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                      </button>
                    )}
                  </div>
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
      )}
    </div>
  );
}
