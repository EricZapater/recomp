import { ChevronLeft, ChevronRight } from 'lucide-react';
import { formatDateCatalan, getTodayLocalISO, shiftISODate } from '../utils/dates';

interface DateNavigatorProps {
  date: string;
  onChange: (nextDate: string) => void;
}

export function DateNavigator({ date, onChange }: DateNavigatorProps) {
  const today = getTodayLocalISO();
  const isToday = date === today;

  return (
    <div className="flex items-center justify-between gap-2 rounded-2xl border border-slate-800 bg-slate-900/70 px-2 py-1.5">
      <button
        type="button"
        onClick={() => onChange(shiftISODate(date, -1))}
        aria-label="Dia anterior"
        className="flex h-10 w-10 items-center justify-center rounded-xl text-slate-300 transition hover:bg-slate-800 hover:text-white"
      >
        <ChevronLeft className="h-5 w-5" aria-hidden="true" />
      </button>

      <div className="flex items-center gap-2">
        <span className="text-sm font-semibold capitalize text-white">{formatDateCatalan(date)}</span>
        {!isToday && (
          <button
            type="button"
            onClick={() => onChange(today)}
            className="rounded-lg bg-emerald-500/15 px-2 py-0.5 text-xs font-medium text-emerald-300 hover:bg-emerald-500/25"
          >
            Avui
          </button>
        )}
      </div>

      <button
        type="button"
        onClick={() => onChange(shiftISODate(date, 1))}
        aria-label="Dia següent"
        className="flex h-10 w-10 items-center justify-center rounded-xl text-slate-300 transition hover:bg-slate-800 hover:text-white"
      >
        <ChevronRight className="h-5 w-5" aria-hidden="true" />
      </button>
    </div>
  );
}
