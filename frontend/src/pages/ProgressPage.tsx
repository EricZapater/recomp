import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { Camera, Scale, Sparkles, Trash2 } from 'lucide-react';
import {
  analyzeBodyProgress,
  deleteBodyMetric,
  fetchBodyMetrics,
  upsertBodyMetric,
} from '../api/body';
import { TrendCharts } from '../components/progress/TrendCharts';
import { VisualComparator } from '../components/progress/VisualComparator';
import type { BodyAnalyzeResponse, BodyMetricsResponse, BodyProviderAnalysis } from '../types/api';
import { getTodayLocalISO } from '../utils/dates';

type TabKey = 'charts' | 'compare' | 'history';

const MODE_LABELS: Record<BodyAnalyzeResponse['mode'], string> = {
  day0: 'Mode Dia 0 (Baseline)',
  short: 'Evolució curta (<4 setmanes)',
  full: 'Comparativa completa (Dia 0 + ~4w + Actual)',
};

export function ProgressPage() {
  const [tab, setTab] = useState<TabKey>('charts');
  const [data, setData] = useState<BodyMetricsResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  // Quick weigh-in / waist form
  const [recDate, setRecDate] = useState(() => getTodayLocalISO());
  const [weightKg, setWeightKg] = useState('');
  const [waistCm, setWaistCm] = useState('');
  const [notes, setNotes] = useState('');
  const [savingQuick, setSavingQuick] = useState(false);

  // Visual AI review section
  const [showAIReview, setShowAIReview] = useState(false);
  const [frontFile, setFrontFile] = useState<File | null>(null);
  const [sideFile, setSideFile] = useState<File | null>(null);
  const [analyzing, setAnalyzing] = useState(false);
  const [latestAnalysis, setLatestAnalysis] = useState<BodyAnalyzeResponse | null>(null);
  const [selectedProvider, setSelectedProvider] = useState<string>('gemini');
  const [savingChoice, setSavingChoice] = useState(false);
  const [expandedReportDate, setExpandedReportDate] = useState<string | null>(null);

  const load = useCallback(async () => {
    const res = await fetchBodyMetrics(90);
    setData(res);
  }, []);

  useEffect(() => {
    let active = true;
    setLoading(true);
    load()
      .catch((err) => {
        if (active) {
          setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error carregant seguiment corporal' });
        }
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [load]);

  const handleQuickSave = async (e: FormEvent) => {
    e.preventDefault();
    setSavingQuick(true);
    setFeedback(null);
    try {
      await upsertBodyMetric(recDate, {
        weight_kg: weightKg.trim() ? Number(weightKg) : null,
        waist_cm: waistCm.trim() ? Number(waistCm) : null,
        notes: notes.trim() || null,
      });
      await load();
      setWeightKg('');
      setWaistCm('');
      setNotes('');
      setFeedback({ type: 'ok', text: `Mètrica desada per ${recDate}.` });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error desant mètrica' });
    } finally {
      setSavingQuick(false);
    }
  };

  const handleVisualAnalyze = async (e: FormEvent) => {
    e.preventDefault();
    setAnalyzing(true);
    setFeedback(null);
    try {
      const fd = new FormData();
      fd.append('recorded_at', recDate);
      if (weightKg.trim()) fd.append('weight_kg', weightKg.trim());
      if (waistCm.trim()) fd.append('waist_cm', waistCm.trim());
      if (notes.trim()) fd.append('notes', notes.trim());
      if (frontFile) fd.append('front_photo', frontFile);
      if (sideFile) fd.append('side_photo', sideFile);

      const res = await analyzeBodyProgress(fd);
      setLatestAnalysis(res);
      setSelectedProvider(res.provider || 'gemini');
      setFrontFile(null);
      setSideFile(null);
      await load();
      setFeedback({
        type: 'ok',
        text: `Revisió visual completada (${MODE_LABELS[res.mode]}): ${res.analysis.estimated_body_fat_pct}% (${res.analysis.body_fat_range}).`,
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error en l\'anàlisi visual' });
    } finally {
      setAnalyzing(false);
    }
  };

  const handleUseProviderBodyEstimate = async (pr: BodyProviderAnalysis) => {
    if (!latestAnalysis || !pr.analysis) return;
    setSavingChoice(true);
    setFeedback(null);
    try {
      await upsertBodyMetric(latestAnalysis.metric.recorded_at, {
        body_fat_est_pct: pr.analysis.estimated_body_fat_pct,
        body_fat_range: pr.analysis.body_fat_range,
      });
      setSelectedProvider(pr.provider);
      await load();
      setFeedback({
        type: 'ok',
        text: `Estimació de ${pr.label} (${pr.analysis.estimated_body_fat_pct}%) desada com a principal.`,
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error actualitzant estimació' });
    } finally {
      setSavingChoice(false);
    }
  };

  const handleDeleteMetric = async (dateStr: string) => {
    if (!window.confirm(`Eliminar el registre corporal de ${dateStr}?`)) return;
    setFeedback(null);
    try {
      await deleteBodyMetric(dateStr);
      await load();
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error eliminant registre' });
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-semibold text-white">Seguiment Corporal</h1>
        <button
          type="button"
          onClick={() => setShowAIReview((v) => !v)}
          className={`inline-flex min-h-[40px] items-center gap-1.5 rounded-xl px-3 text-xs font-semibold transition ${
            showAIReview
              ? 'bg-emerald-500 text-slate-950'
              : 'border border-emerald-500/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/25'
          }`}
        >
          <Camera className="h-4 w-4" aria-hidden="true" />
          <span>Revisió visual IA</span>
        </button>
      </div>

      {/* Quick weigh-in / waist form */}
      <form onSubmit={handleQuickSave} className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
        <div className="flex items-center gap-2 text-sm font-semibold text-white">
          <Scale className="h-4 w-4 text-emerald-400" aria-hidden="true" />
          <h2>Registre ràpid (pesatge / cintura)</h2>
        </div>

        <div className="grid grid-cols-3 gap-2.5">
          <div>
            <label htmlFor="bm-date" className="mb-1 block text-xs text-slate-400">Data</label>
            <input
              id="bm-date"
              type="date"
              required
              value={recDate}
              onChange={(e) => setRecDate(e.target.value)}
              className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-2.5 text-xs text-white"
            />
          </div>
          <div>
            <label htmlFor="bm-weight" className="mb-1 block text-xs text-slate-400">Pes (kg)</label>
            <input
              id="bm-weight"
              type="number"
              step="0.1"
              value={weightKg}
              onChange={(e) => setWeightKg(e.target.value)}
              placeholder="112.4"
              className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="bm-waist" className="mb-1 block text-xs text-slate-400">Cintura (cm)</label>
            <input
              id="bm-waist"
              type="number"
              step="0.5"
              value={waistCm}
              onChange={(e) => setWaistCm(e.target.value)}
              placeholder="106.0"
              className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
        </div>

        <div className="flex gap-2">
          <input
            type="text"
            value={notes}
            onChange={(e) => setNotes(e.target.value)}
            placeholder="Notes opcionals (ex: en dejú)"
            className="min-h-[40px] flex-1 rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white placeholder:text-slate-500"
          />
          <button
            type="submit"
            disabled={savingQuick || (!weightKg.trim() && !waistCm.trim() && !notes.trim())}
            className="min-h-[40px] rounded-xl bg-emerald-500 px-4 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
          >
            {savingQuick ? 'Desant...' : 'Desar'}
          </button>
        </div>
      </form>

      {/* Visual AI Review Form */}
      {showAIReview && (
        <form onSubmit={handleVisualAnalyze} className="space-y-3 rounded-2xl border border-emerald-500/40 bg-slate-900/80 p-4">
          <div className="flex items-center gap-2 text-sm font-semibold text-white">
            <Sparkles className="h-4 w-4 text-emerald-400" aria-hidden="true" />
            <h2>Revisió visual amb IA ({recDate})</h2>
          </div>
          <p className="text-xs text-slate-400">
            Puja foto frontal i/o lateral (es redimensionen a 1024px i es desen al teu bucket privat).
          </p>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="bp-front" className="mb-1 block text-xs text-slate-400">Foto frontal</label>
              <input
                id="bp-front"
                type="file"
                accept="image/*"
                onChange={(e) => setFrontFile(e.target.files?.[0] ?? null)}
                className="block w-full text-xs text-slate-300 file:mr-2 file:rounded-xl file:border-0 file:bg-slate-800 file:px-3 file:py-2 file:text-xs file:font-semibold file:text-slate-100"
              />
            </div>
            <div>
              <label htmlFor="bp-side" className="mb-1 block text-xs text-slate-400">Foto lateral</label>
              <input
                id="bp-side"
                type="file"
                accept="image/*"
                onChange={(e) => setSideFile(e.target.files?.[0] ?? null)}
                className="block w-full text-xs text-slate-300 file:mr-2 file:rounded-xl file:border-0 file:bg-slate-800 file:px-3 file:py-2 file:text-xs file:font-semibold file:text-slate-100"
              />
            </div>
          </div>

          <button
            type="submit"
            disabled={analyzing || (!frontFile && !sideFile)}
            className="min-h-[44px] w-full rounded-xl bg-emerald-500 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
          >
            {analyzing ? 'Pujant i analitzant amb IA...' : 'Analitzar composició corporal'}
          </button>
        </form>
      )}

      {latestAnalysis && (
        <section className="space-y-3 rounded-2xl border border-emerald-500/30 bg-emerald-500/5 p-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="rounded-full bg-emerald-500/20 px-2.5 py-0.5 text-xs font-semibold text-emerald-300">
              {MODE_LABELS[latestAnalysis.mode]}
            </span>
          </div>

          {(() => {
            const providerResults: BodyProviderAnalysis[] =
              latestAnalysis.results && latestAnalysis.results.length > 0
                ? latestAnalysis.results
                : [
                    {
                      provider: latestAnalysis.provider || 'gemini',
                      label: latestAnalysis.provider === 'cloudflare' ? 'Cloudflare AI' : 'Gemini',
                      analysis: latestAnalysis.analysis,
                    },
                  ];
            const validCount = providerResults.filter((r) => Boolean(r.analysis)).length;

            return (
              <div className="space-y-3">
                {providerResults.map((pr) => {
                  const isCF = pr.provider === 'cloudflare';
                  const badgeCls = isCF
                    ? 'bg-amber-500/15 text-amber-300 ring-1 ring-amber-500/30'
                    : 'bg-sky-500/15 text-sky-300 ring-1 ring-sky-500/30';
                  const isSelected = selectedProvider === pr.provider;

                  if (pr.error || !pr.analysis) {
                    return (
                      <div
                        key={pr.provider}
                        className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-200"
                      >
                        <span className={`inline-block rounded-full px-2 py-0.5 text-[10px] font-semibold ${badgeCls}`}>
                          {pr.label}
                        </span>
                        <p className="mt-1.5">{pr.error || 'Sense resposta'}</p>
                      </div>
                    );
                  }

                  return (
                    <div
                      key={pr.provider}
                      className={`space-y-2 rounded-xl border p-3.5 ${
                        isSelected
                          ? 'border-emerald-500/50 bg-slate-950/90'
                          : 'border-slate-800 bg-slate-950/60'
                      }`}
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex items-center gap-2">
                          <span className={`inline-block rounded-full px-2 py-0.5 text-[10px] font-semibold ${badgeCls}`}>
                            {pr.label}
                          </span>
                          <span className="text-sm font-bold text-white">
                            {pr.analysis.estimated_body_fat_pct}% ({pr.analysis.body_fat_range})
                          </span>
                        </div>
                        {validCount >= 2 && (
                          <button
                            type="button"
                            disabled={savingChoice}
                            onClick={() => void handleUseProviderBodyEstimate(pr)}
                            className={`rounded-lg px-2.5 py-1 text-[11px] font-semibold transition disabled:opacity-50 ${
                              isSelected
                                ? 'bg-emerald-500 text-slate-950'
                                : 'border border-slate-700 bg-slate-900 text-slate-200 hover:border-emerald-500/50'
                            }`}
                          >
                            {isSelected ? 'Principal' : 'Desar aquesta com a principal'}
                          </button>
                        )}
                      </div>
                      <pre className="whitespace-pre-wrap font-sans text-xs leading-relaxed text-slate-200">
                        {pr.analysis.report_markdown}
                      </pre>
                    </div>
                  );
                })}
              </div>
            );
          })()}
        </section>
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
            { key: 'charts', label: 'Gràfics' },
            { key: 'compare', label: 'Comparador' },
            { key: 'history', label: `Registres (${data?.metrics.length ?? 0})` },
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
        <div className="h-48 animate-pulse rounded-2xl bg-slate-900" />
      ) : !data ? null : tab === 'charts' ? (
        <TrendCharts
          trends={data.trends}
          milestones={data.milestones}
          initialWeightKg={data.initial_weight_kg}
        />
      ) : tab === 'compare' ? (
        <VisualComparator metrics={data.metrics} />
      ) : (
        <div className="space-y-2.5">
          {data.metrics.length === 0 ? (
            <div className="rounded-2xl border border-dashed border-slate-800 p-6 text-center text-xs text-slate-400">
              Encara no hi ha cap registre corporal.
            </div>
          ) : (
            data.metrics.map((m) => (
              <article key={m.id} className="rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <p className="text-sm font-semibold text-white">{m.recorded_at}</p>
                    <p className="mt-0.5 text-xs tabular-nums text-slate-300">
                      {m.weight_kg != null ? `${m.weight_kg} kg` : '—'}
                      {m.waist_cm != null ? ` · Cintura ${m.waist_cm} cm` : ''}
                      {m.body_fat_est_pct != null ? ` · Greix ${m.body_fat_est_pct}%` : ''}
                      {m.body_fat_range ? ` (${m.body_fat_range})` : ''}
                    </p>
                    {m.notes && <p className="mt-1 text-xs text-slate-400">{m.notes}</p>}
                  </div>

                  <button
                    type="button"
                    onClick={() => void handleDeleteMetric(m.recorded_at)}
                    aria-label={`Eliminar registre de ${m.recorded_at}`}
                    className="flex h-9 w-9 items-center justify-center rounded-lg border border-rose-500/30 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20"
                  >
                    <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                  </button>
                </div>

                {m.ai_visual_analysis && (
                  <div className="mt-2 border-t border-slate-800/80 pt-2">
                    <button
                      type="button"
                      onClick={() =>
                        setExpandedReportDate((cur) => (cur === m.recorded_at ? null : m.recorded_at))
                      }
                      className="text-xs font-medium text-emerald-400 hover:text-emerald-300"
                    >
                      {expandedReportDate === m.recorded_at ? 'Amagar informe IA' : 'Veure informe IA'}
                    </button>
                    {expandedReportDate === m.recorded_at && (
                      <pre className="mt-2 whitespace-pre-wrap font-sans text-xs leading-relaxed text-slate-300">
                        {m.ai_visual_analysis}
                      </pre>
                    )}
                  </div>
                )}
              </article>
            ))
          )}
        </div>
      )}
    </div>
  );
}
