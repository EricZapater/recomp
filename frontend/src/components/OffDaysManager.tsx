import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { CalendarOff, Plus, Sparkles, Trash2 } from 'lucide-react';
import { bulkUpsertOffDays, deleteOffDay, listOffDays, upsertOffDay } from '../api/offDays';
import type { OffDay } from '../types/api';
import { getTodayLocalISO } from '../utils/dates';

function addDaysISO(dateStr: string, delta: number): string {
  const [y, m, d] = dateStr.split('-').map(Number);
  const dt = new Date(Date.UTC(y, m - 1, d));
  dt.setUTCDate(dt.getUTCDate() + delta);
  return dt.toISOString().slice(0, 10);
}

function buildDateRange(start: string, end: string): string[] {
  if (!start) return [];
  const effectiveEnd = end && end >= start ? end : start;
  const out: string[] = [];
  let cur = start;
  let guard = 0;
  while (cur <= effectiveEnd && guard < 45) {
    out.push(cur);
    cur = addDaysISO(cur, 1);
    guard++;
  }
  return out;
}

function getChristmasPresetDates(todayISO: string): { date: string; label: string }[] {
  const [y, m] = todayISO.split('-').map(Number);
  // If we are in Jan 1..6, include current year's Jan 1/6 plus upcoming Dec 24..31; otherwise this year's Dec -> next year's Jan.
  const baseYear = m <= 1 ? y - 1 : y;
  return [
    { date: `${baseYear}-12-24`, label: 'Nit de Nadal' },
    { date: `${baseYear}-12-25`, label: 'Nadal' },
    { date: `${baseYear}-12-26`, label: 'Sant Esteve' },
    { date: `${baseYear}-12-31`, label: "Cap d'Any" },
    { date: `${baseYear + 1}-01-01`, label: 'Any Nou' },
    { date: `${baseYear + 1}-01-06`, label: 'Reis' },
  ];
}

export function OffDaysManager() {
  const today = getTodayLocalISO();
  const [days, setDays] = useState<OffDay[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  const [startDate, setStartDate] = useState(today);
  const [endDate, setEndDate] = useState('');
  const [label, setLabel] = useState('');
  const [skipMeals, setSkipMeals] = useState(true);
  const [skipWorkouts, setSkipWorkouts] = useState(true);

  const load = useCallback(async () => {
    const items = await listOffDays();
    setDays(items);
  }, []);

  useEffect(() => {
    let active = true;
    setLoading(true);
    load()
      .catch((err) => {
        if (active) setMsg({ type: 'err', text: err instanceof Error ? err.message : 'Error carregant dies lliures' });
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [load]);

  const handleAdd = async (e: FormEvent) => {
    e.preventDefault();
    if (!startDate || (!skipMeals && !skipWorkouts)) return;
    setBusy(true);
    setMsg(null);
    try {
      const range = buildDateRange(startDate, endDate);
      if (range.length === 1) {
        await upsertOffDay(range[0], {
          label: label.trim(),
          skip_meals: skipMeals,
          skip_workouts: skipWorkouts,
        });
      } else {
        await bulkUpsertOffDays(
          range.map((d) => ({
            date: d,
            label: label.trim(),
            skip_meals: skipMeals,
            skip_workouts: skipWorkouts,
          })),
        );
      }
      await load();
      setEndDate('');
      setLabel('');
      setMsg({
        type: 'ok',
        text: range.length === 1 ? `Dia lliure desat (${range[0]}).` : `S'han desat ${range.length} dies lliures.`,
      });
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : 'Error desant dies lliures' });
    } finally {
      setBusy(false);
    }
  };

  const handleQuickDay = async (dateStr: string, quickLabel: string) => {
    setBusy(true);
    setMsg(null);
    try {
      await upsertOffDay(dateStr, { label: quickLabel, skip_meals: true, skip_workouts: true });
      await load();
      setMsg({ type: 'ok', text: `Dia ${dateStr} marcat com a lliure.` });
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : 'Error afegint dia lliure' });
    } finally {
      setBusy(false);
    }
  };

  const handleChristmasPreset = async () => {
    setBusy(true);
    setMsg(null);
    try {
      const preset = getChristmasPresetDates(today);
      await bulkUpsertOffDays(
        preset.map((p) => ({
          date: p.date,
          label: p.label,
          skip_meals: true,
          skip_workouts: true,
        })),
      );
      await load();
      setMsg({
        type: 'ok',
        text: 'Festes de Nadal afegides (24, 25, 26, 31 des., 1 i 6 gen.).',
      });
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : 'Error aplicant festius de Nadal' });
    } finally {
      setBusy(false);
    }
  };

  const handleDelete = async (dateStr: string) => {
    setBusy(true);
    setMsg(null);
    try {
      await deleteOffDay(dateStr);
      await load();
    } catch (err) {
      setMsg({ type: 'err', text: err instanceof Error ? err.message : 'Error eliminant dia lliure' });
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-3 rounded-xl border border-slate-800 bg-slate-950/60 p-3.5">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <div className="flex items-center gap-1.5 text-sm font-semibold text-white">
            <CalendarOff className="h-4 w-4 text-amber-400" aria-hidden="true" />
            <h3>Dies lliures / sense report (festius, celebracions...)</h3>
          </div>
          <p className="mt-0.5 text-xs text-slate-400">
            En aquests dies no hi ha recordatoris ni penalitzacions (ni es trenca la ratxa). Si registres àpats o entrenes, compta com a <strong className="text-amber-300">extra (+XP / +RC)</strong>.
          </p>
        </div>

        <div className="flex flex-wrap gap-1.5">
          <button
            type="button"
            disabled={busy}
            onClick={() => void handleQuickDay(today, 'Dia lliure')}
            className="min-h-[32px] rounded-lg border border-slate-700 bg-slate-900 px-2.5 text-[11px] font-medium text-slate-200 hover:border-amber-500/40 disabled:opacity-50"
          >
            + Avui
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => void handleQuickDay(addDaysISO(today, 1), 'Dia lliure')}
            className="min-h-[32px] rounded-lg border border-slate-700 bg-slate-900 px-2.5 text-[11px] font-medium text-slate-200 hover:border-amber-500/40 disabled:opacity-50"
          >
            + Demà
          </button>
          <button
            type="button"
            disabled={busy}
            onClick={() => void handleChristmasPreset()}
            className="inline-flex min-h-[32px] items-center gap-1 rounded-lg border border-amber-500/40 bg-amber-500/15 px-2.5 text-[11px] font-semibold text-amber-200 hover:bg-amber-500/25 disabled:opacity-50"
          >
            <Sparkles className="h-3 w-3" aria-hidden="true" />
            <span>Festes de Nadal</span>
          </button>
        </div>
      </div>

      <form onSubmit={handleAdd} className="space-y-2.5 border-t border-slate-800/80 pt-3">
        <div className="grid gap-2 sm:grid-cols-3">
          <div>
            <label htmlFor="off-start" className="mb-1 block text-[11px] text-slate-400">Data inici</label>
            <input
              id="off-start"
              type="date"
              required
              value={startDate}
              onChange={(e) => setStartDate(e.target.value)}
              className="min-h-[38px] w-full rounded-xl border border-slate-700 bg-slate-900 px-2.5 text-xs text-white"
            />
          </div>
          <div>
            <label htmlFor="off-end" className="mb-1 block text-[11px] text-slate-400">Data fi (opcional)</label>
            <input
              id="off-end"
              type="date"
              min={startDate}
              value={endDate}
              onChange={(e) => setEndDate(e.target.value)}
              className="min-h-[38px] w-full rounded-xl border border-slate-700 bg-slate-900 px-2.5 text-xs text-white"
            />
          </div>
          <div>
            <label htmlFor="off-label" className="mb-1 block text-[11px] text-slate-400">Etiqueta (opcional)</label>
            <input
              id="off-label"
              type="text"
              maxLength={80}
              value={label}
              onChange={(e) => setLabel(e.target.value)}
              placeholder="Ex: Nadal, Cap d'Any..."
              className="min-h-[38px] w-full rounded-xl border border-slate-700 bg-slate-900 px-2.5 text-xs text-white placeholder:text-slate-500"
            />
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-4 text-xs text-slate-200">
            <label className="flex cursor-pointer items-center gap-1.5">
              <input
                type="checkbox"
                checked={skipMeals}
                onChange={(e) => setSkipMeals(e.target.checked)}
                className="h-4 w-4 accent-amber-400"
              />
              <span>Sense report de menjar</span>
            </label>
            <label className="flex cursor-pointer items-center gap-1.5">
              <input
                type="checkbox"
                checked={skipWorkouts}
                onChange={(e) => setSkipWorkouts(e.target.checked)}
                className="h-4 w-4 accent-amber-400"
              />
              <span>Sense report d&apos;entrenament</span>
            </label>
          </div>

          <button
            type="submit"
            disabled={busy || (!skipMeals && !skipWorkouts)}
            className="inline-flex min-h-[36px] items-center gap-1 rounded-xl bg-amber-500/90 px-3.5 text-xs font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
          >
            <Plus className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Afegir</span>
          </button>
        </div>
      </form>

      {msg && (
        <p
          role="status"
          className={`rounded-lg px-2.5 py-1.5 text-[11px] ${
            msg.type === 'ok'
              ? 'bg-emerald-500/10 text-emerald-300'
              : 'bg-rose-500/10 text-rose-300'
          }`}
        >
          {msg.text}
        </p>
      )}

      {loading ? (
        <p className="text-[11px] text-slate-500">Carregant dies lliures...</p>
      ) : days.length === 0 ? (
        <p className="text-[11px] text-slate-500">No tens cap dia lliure programat encara.</p>
      ) : (
        <ul className="max-h-56 space-y-1.5 overflow-y-auto pr-1">
          {days.map((d) => (
            <li
              key={d.date}
              className="flex items-center justify-between gap-2 rounded-xl border border-slate-800/80 bg-slate-900/70 px-3 py-2 text-xs"
            >
              <div className="flex min-w-0 flex-wrap items-center gap-2">
                <span className="font-semibold tabular-nums text-white">{d.date}</span>
                {d.label && <span className="truncate text-amber-200">{d.label}</span>}
                <div className="flex items-center gap-1">
                  {d.skip_meals && (
                    <span className="rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-medium text-amber-300">
                      Menjar
                    </span>
                  )}
                  {d.skip_workouts && (
                    <span className="rounded-full bg-sky-500/15 px-2 py-0.5 text-[10px] font-medium text-sky-300">
                      Entreno
                    </span>
                  )}
                </div>
              </div>
              <button
                type="button"
                disabled={busy}
                onClick={() => void handleDelete(d.date)}
                aria-label={`Eliminar dia lliure ${d.date}`}
                className="flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-slate-400 hover:bg-rose-500/15 hover:text-rose-300 disabled:opacity-50"
              >
                <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
