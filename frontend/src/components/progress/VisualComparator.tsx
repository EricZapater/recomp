import { useEffect, useState } from 'react';
import { Eye, EyeOff } from 'lucide-react';
import type { BodyMetric } from '../../types/api';
import { AuthImage } from '../AuthImage';

interface VisualComparatorProps {
  metrics: BodyMetric[];
}

export function VisualComparator({ metrics }: VisualComparatorProps) {
  const withPhotos = metrics
    .filter((m) => Boolean(m.front_photo_url || m.side_photo_url))
    .slice()
    .sort((a, b) => a.recorded_at.localeCompare(b.recorded_at));

  const [leftDate, setLeftDate] = useState('');
  const [rightDate, setRightDate] = useState('');
  const [angle, setAngle] = useState<'front' | 'side'>('front');
  const [revealed, setRevealed] = useState(false);

  useEffect(() => {
    if (withPhotos.length === 0) return;
    if (!leftDate || !withPhotos.some((m) => m.recorded_at === leftDate)) {
      setLeftDate(withPhotos[0].recorded_at);
    }
    if (!rightDate || !withPhotos.some((m) => m.recorded_at === rightDate)) {
      setRightDate(withPhotos[withPhotos.length - 1].recorded_at);
    }
  }, [withPhotos, leftDate, rightDate]);

  if (withPhotos.length === 0) {
    return (
      <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/30 p-6 text-center">
        <p className="text-sm text-slate-400">Encara no tens fotos corporals pujades.</p>
        <p className="mt-1 text-xs text-slate-500">
          Utilitza &quot;Revisió visual amb Gemini&quot; a dalt per pujar les fotos del Dia 0.
        </p>
      </div>
    );
  }

  const leftMetric = withPhotos.find((m) => m.recorded_at === leftDate) ?? withPhotos[0];
  const rightMetric = withPhotos.find((m) => m.recorded_at === rightDate) ?? withPhotos[withPhotos.length - 1];

  const getUrl = (m: BodyMetric) => (angle === 'front' ? m.front_photo_url : m.side_photo_url);

  return (
    <section className="space-y-4 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-950 p-1">
          <button
            type="button"
            onClick={() => setAngle('front')}
            className={`rounded-lg px-3 py-1 text-xs font-medium transition ${
              angle === 'front' ? 'bg-slate-800 text-white' : 'text-slate-400'
            }`}
          >
            Frontal
          </button>
          <button
            type="button"
            onClick={() => setAngle('side')}
            className={`rounded-lg px-3 py-1 text-xs font-medium transition ${
              angle === 'side' ? 'bg-slate-800 text-white' : 'text-slate-400'
            }`}
          >
            Lateral
          </button>
        </div>

        <button
          type="button"
          onClick={() => setRevealed((v) => !v)}
          className={`inline-flex min-h-[38px] items-center gap-1.5 rounded-xl px-3 text-xs font-semibold transition ${
            revealed
              ? 'border border-amber-500/40 bg-amber-500/15 text-amber-200'
              : 'bg-emerald-500/20 text-emerald-300 hover:bg-emerald-500/30'
          }`}
        >
          {revealed ? <EyeOff className="h-3.5 w-3.5" /> : <Eye className="h-3.5 w-3.5" />}
          <span>{revealed ? 'Amagar fotos' : 'Mostrar fotos'}</span>
        </button>
      </div>

      <div className="grid grid-cols-2 gap-3">
        {[
          { label: 'Abans', metric: leftMetric, value: leftDate, onChange: setLeftDate },
          { label: 'Després', metric: rightMetric, value: rightDate, onChange: setRightDate },
        ].map((col) => {
          const url = getUrl(col.metric);
          return (
            <div key={col.label} className="space-y-2">
              <label className="block text-[11px] font-medium text-slate-400">
                {col.label}
                <select
                  value={col.value}
                  onChange={(e) => col.onChange(e.target.value)}
                  className="mt-1 min-h-[36px] w-full rounded-xl border border-slate-700 bg-slate-950 px-2 text-xs text-white"
                >
                  {withPhotos.map((m) => (
                    <option key={m.recorded_at} value={m.recorded_at}>
                      {m.recorded_at} {m.weight_kg != null ? `(${m.weight_kg}kg)` : ''}
                    </option>
                  ))}
                </select>
              </label>

              <div className="relative aspect-[3/4] overflow-hidden rounded-xl border border-slate-800 bg-slate-950">
                {url ? (
                  <>
                    <AuthImage
                      src={url}
                      alt={`${col.label} (${col.metric.recorded_at})`}
                      className={`h-full w-full object-cover transition duration-300 ${
                        revealed ? 'blur-0' : 'scale-105 blur-2xl'
                      }`}
                    />
                    {!revealed && (
                      <button
                        type="button"
                        onClick={() => setRevealed(true)}
                        className="absolute inset-0 flex flex-col items-center justify-center bg-slate-950/35 text-xs font-medium text-white"
                      >
                        <Eye className="mb-1 h-5 w-5" aria-hidden="true" />
                        <span>Toca per veure</span>
                      </button>
                    )}
                  </>
                ) : (
                  <div className="flex h-full items-center justify-center p-3 text-center text-xs text-slate-500">
                    Sense foto {angle === 'front' ? 'frontal' : 'lateral'}
                  </div>
                )}
              </div>
              <p className="text-center text-[11px] text-slate-400">
                {col.metric.weight_kg != null ? `${col.metric.weight_kg} kg` : '—'}
                {col.metric.waist_cm != null ? ` · ${col.metric.waist_cm} cm` : ''}
                {col.metric.body_fat_est_pct != null ? ` · ${col.metric.body_fat_est_pct}%` : ''}
              </p>
            </div>
          );
        })}
      </div>
    </section>
  );
}
