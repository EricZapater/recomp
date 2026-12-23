import { useCallback, useEffect, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { Camera, CheckCircle2, CloudUpload, Ruler, Scale, Sparkles, Trash2 } from 'lucide-react';
import {
  analyzeBodyProgress,
  deleteBodyMetric,
  fetchBodyMetrics,
  importBodyMetricsFromHevy,
  syncBodyMetricToHevy,
  upsertBodyMetric,
} from '../api/body';
import { BodyMeasurementsMap } from '../components/progress/BodyMeasurementsMap';
import { TrendCharts } from '../components/progress/TrendCharts';
import { VisualComparator } from '../components/progress/VisualComparator';
import { PhotoInput } from '../components/PhotoInput';
import type {
  BodyAnalyzeResponse,
  BodyMetric,
  BodyMetricsResponse,
  BodyProviderAnalysis,
  BodyTapeMeasurements,
} from '../types/api';
import { getTodayLocalISO } from '../utils/dates';

type TabKey = 'charts' | 'body' | 'compare' | 'history';

function formatMeasurementChips(m: BodyMetric): string[] {
  const t = m.measurements;
  if (!t) return [];
  const chips: string[] = [];
  if (t.lean_mass_kg != null) chips.push(`Massa magra ${t.lean_mass_kg} kg`);
  if (t.neck_cm != null) chips.push(`Coll ${t.neck_cm} cm`);
  if (t.shoulder_cm != null) chips.push(`Espatlles ${t.shoulder_cm} cm`);
  if (t.chest_cm != null) chips.push(`Pit ${t.chest_cm} cm`);
  if (t.right_bicep_cm != null || t.left_bicep_cm != null) {
    chips.push(`Bíceps ${t.right_bicep_cm ?? '—'}/${t.left_bicep_cm ?? '—'} cm`);
  }
  if (t.right_forearm_cm != null || t.left_forearm_cm != null) {
    chips.push(`Avant. ${t.right_forearm_cm ?? '—'}/${t.left_forearm_cm ?? '—'} cm`);
  }
  if (t.abdomen_cm != null) chips.push(`Abdomen ${t.abdomen_cm} cm`);
  if (t.hips_cm != null) chips.push(`Malucs ${t.hips_cm} cm`);
  if (t.right_thigh_cm != null || t.left_thigh_cm != null) {
    chips.push(`Cuixa ${t.right_thigh_cm ?? '—'}/${t.left_thigh_cm ?? '—'} cm`);
  }
  if (t.right_calf_cm != null || t.left_calf_cm != null) {
    chips.push(`Bessó ${t.right_calf_cm ?? '—'}/${t.left_calf_cm ?? '—'} cm`);
  }
  return chips;
}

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
  const [frontPhotoProcessing, setFrontPhotoProcessing] = useState(false);
  const [sidePhotoProcessing, setSidePhotoProcessing] = useState(false);
  const [analyzing, setAnalyzing] = useState(false);
  const [latestAnalysis, setLatestAnalysis] = useState<BodyAnalyzeResponse | null>(null);
  const [selectedProvider, setSelectedProvider] = useState<string>('gemini');
  const [savingChoice, setSavingChoice] = useState(false);
  const [syncingHevyDate, setSyncingHevyDate] = useState<string | null>(null);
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

  const handleSaveMeasurements = async (payload: {
    date: string;
    weight_kg: number | null;
    body_fat_est_pct: number | null;
    waist_cm: number | null;
    measurements: BodyTapeMeasurements;
    sync_to_hevy: boolean;
  }) => {
    setFeedback(null);
    try {
      const saved = await upsertBodyMetric(payload.date, {
        weight_kg: payload.weight_kg,
        body_fat_est_pct: payload.body_fat_est_pct,
        waist_cm: payload.waist_cm,
        measurements: payload.measurements,
        sync_to_hevy: payload.sync_to_hevy,
      });
      await load();
      if (saved.hevy_sync_error) {
        setFeedback({
          type: 'err',
          text: `Mesures desades localment per ${payload.date}, però Hevy ha retornat un error: ${saved.hevy_sync_error}`,
        });
      } else if (payload.sync_to_hevy && saved.hevy_synced_at) {
        setFeedback({
          type: 'ok',
          text: `Mesures desades per ${payload.date} i sincronitzades amb Hevy.`,
        });
      } else {
        setFeedback({
          type: 'ok',
          text: `Mesures corporals desades per ${payload.date}.`,
        });
      }
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error desant mesures' });
    }
  };

  const handleImportFromHevy = async () => {
    setFeedback(null);
    try {
      const res = await importBodyMetricsFromHevy();
      await load();
      setFeedback({
        type: 'ok',
        text:
          res.imported > 0
            ? `S'han importat ${res.imported} registres de mesures des d'Hevy.`
            : "Hevy no té mesures noves per importar.",
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : "Error important mesures d'Hevy" });
    }
  };

  const handlePushDateToHevy = async (dateStr: string) => {
    setSyncingHevyDate(dateStr);
    setFeedback(null);
    try {
      await syncBodyMetricToHevy(dateStr);
      await load();
      setFeedback({ type: 'ok', text: `Mesures de ${dateStr} pujades a Hevy.` });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error pujant mesures a Hevy' });
    } finally {
      setSyncingHevyDate(null);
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
            Fes o puja foto frontal i/o lateral (s&apos;optimitzen a 1024px abans de pujar i es desen al teu bucket privat).
          </p>

          <div className="grid gap-3 sm:grid-cols-2">
            <PhotoInput
              label="Foto frontal"
              file={frontFile}
              onChange={setFrontFile}
              onProcessingChange={setFrontPhotoProcessing}
              disabled={analyzing}
              previewClassName="max-h-40"
            />
            <PhotoInput
              label="Foto lateral"
              file={sideFile}
              onChange={setSideFile}
              onProcessingChange={setSidePhotoProcessing}
              disabled={analyzing}
              previewClassName="max-h-40"
            />
          </div>

          <button
            type="submit"
            disabled={analyzing || frontPhotoProcessing || sidePhotoProcessing || (!frontFile && !sideFile)}
            className="min-h-[44px] w-full rounded-xl bg-emerald-500 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
          >
            {analyzing ? 'Acordant valoració corporal entre IAs...' : 'Analitzar composició corporal'}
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

          {latestAnalysis.consensus ? (
            (() => {
              const consensus = latestAnalysis.consensus;
              const an = latestAnalysis.analysis;
              const providerCount = consensus.providers.length;
              const singleLabel =
                consensus.providers[0] === 'cloudflare' ? 'Cloudflare AI' : 'Gemini';
              const badgeCls =
                providerCount >= 2
                  ? consensus.agreed
                    ? 'bg-emerald-500/15 text-emerald-300 ring-1 ring-emerald-500/30'
                    : 'bg-amber-500/15 text-amber-300 ring-1 ring-amber-500/30'
                  : 'bg-sky-500/15 text-sky-300 ring-1 ring-sky-500/30';
              const badgeText =
                providerCount >= 2
                  ? consensus.agreed
                    ? `Acord IA (${consensus.iterations}/${consensus.max_iterations} rondes)`
                    : `Consens reconciliat (${consensus.iterations}/${consensus.max_iterations})`
                  : `${singleLabel} (1 IA)`;

              return (
                <div className="space-y-3 rounded-xl border border-emerald-500/50 bg-slate-950/90 p-3.5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className={`inline-block rounded-full px-2 py-0.5 text-[10px] font-semibold ${badgeCls}`}>
                        {badgeText}
                      </span>
                      <span className="text-sm font-bold text-white">
                        {an.estimated_body_fat_pct}% ({an.body_fat_range})
                      </span>
                    </div>
                    <Link
                      to={latestAnalysis.consensus_log_id ? `/ai-logs?log=${latestAnalysis.consensus_log_id}` : '/ai-logs'}
                      className="text-[11px] font-medium text-emerald-400 hover:text-emerald-300"
                    >
                      Veure log →
                    </Link>
                  </div>

                  <pre className="whitespace-pre-wrap font-sans text-xs leading-relaxed text-slate-200">
                    {an.report_markdown}
                  </pre>

                  {consensus.rounds && consensus.rounds.length > 0 && (
                    <details className="rounded-lg border border-slate-800 bg-slate-900/60 p-2.5 text-[11px]">
                      <summary className="cursor-pointer font-semibold text-slate-300 hover:text-white">
                        Veure procés d&apos;acord entre IAs ({consensus.rounds.length}{' '}
                        {consensus.rounds.length === 1 ? 'ronda' : 'rondes'})
                      </summary>
                      <div className="mt-2.5 space-y-2">
                        {consensus.rounds.map((round) => (
                          <div key={round.iteration} className="space-y-1.5 border-t border-slate-800 pt-2 first:border-t-0 first:pt-0">
                            <div className="flex items-center justify-between gap-2">
                              <span className="font-semibold text-slate-200">Ronda {round.iteration}</span>
                              <span
                                className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                                  round.agreed ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-400'
                                }`}
                              >
                                {round.agreed ? 'Convergit' : 'En revisió'}
                              </span>
                            </div>
                            {round.summary && <p className="text-[10px] text-slate-400">{round.summary}</p>}
                            <div className="space-y-1.5">
                              {round.proposals.map((prop) => (
                                <div key={`${round.iteration}-${prop.provider}`} className="rounded-lg bg-slate-950/70 p-2">
                                  <div className="flex items-center justify-between gap-2">
                                    <span
                                      className={`rounded-full px-1.5 py-0.5 text-[10px] font-semibold ${
                                        prop.provider === 'cloudflare'
                                          ? 'bg-amber-500/15 text-amber-300'
                                          : 'bg-sky-500/15 text-sky-300'
                                      }`}
                                    >
                                      {prop.label}
                                    </span>
                                    {prop.error ? (
                                      <span className="text-[10px] text-rose-300">Error</span>
                                    ) : (
                                      <span className="text-[10px] font-medium text-slate-200">
                                        {prop.estimated_body_fat_pct}% ({prop.body_fat_range})
                                      </span>
                                    )}
                                  </div>
                                  {prop.error ? (
                                    <p className="mt-1 text-[10px] text-rose-200">{prop.error}</p>
                                  ) : prop.consensus_comment ? (
                                    <p className="mt-1 text-[10px] italic text-slate-300">{prop.consensus_comment}</p>
                                  ) : null}
                                </div>
                              ))}
                            </div>
                          </div>
                        ))}
                      </div>
                    </details>
                  )}
                </div>
              );
            })()
          ) : (
            (() => {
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
            })()
          )}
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
      <div role="tablist" className="grid grid-cols-4 gap-1.5 rounded-2xl border border-slate-800 bg-slate-900/50 p-1">
        {(
          [
            { key: 'charts', label: 'Gràfics' },
            { key: 'body', label: 'Mesures' },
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
            className={`min-h-[38px] rounded-xl px-1.5 text-xs font-semibold transition ${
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
      ) : tab === 'body' ? (
        <BodyMeasurementsMap
          date={recDate}
          onDateChange={setRecDate}
          metrics={data.metrics}
          hevyConfigured={Boolean(data.hevy_configured)}
          onSave={handleSaveMeasurements}
          onImportHevy={handleImportFromHevy}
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
            data.metrics.map((m) => {
              const chips = formatMeasurementChips(m);
              const hasNumeric =
                m.weight_kg != null || m.waist_cm != null || m.body_fat_est_pct != null || chips.length > 0;
              return (
                <article key={m.id} className="rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <p className="text-sm font-semibold text-white">{m.recorded_at}</p>
                        {m.hevy_synced_at && (
                          <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-medium text-emerald-300">
                            <CheckCircle2 className="h-2.5 w-2.5" aria-hidden="true" />
                            Hevy
                          </span>
                        )}
                      </div>
                      <p className="mt-0.5 text-xs tabular-nums text-slate-300">
                        {m.weight_kg != null ? `${m.weight_kg} kg` : '—'}
                        {m.waist_cm != null ? ` · Cintura ${m.waist_cm} cm` : ''}
                        {m.body_fat_est_pct != null ? ` · Greix ${m.body_fat_est_pct}%` : ''}
                        {m.body_fat_range ? ` (${m.body_fat_range})` : ''}
                      </p>
                      {chips.length > 0 && (
                        <div className="mt-2 flex flex-wrap gap-1.5">
                          {chips.map((c) => (
                            <span
                              key={c}
                              className="rounded-lg border border-slate-800 bg-slate-950/80 px-2 py-0.5 text-[10px] tabular-nums text-slate-300"
                            >
                              {c}
                            </span>
                          ))}
                        </div>
                      )}
                      {m.notes && <p className="mt-1 text-xs text-slate-400">{m.notes}</p>}
                    </div>

                    <div className="flex shrink-0 items-center gap-1.5">
                      <button
                        type="button"
                        onClick={() => {
                          setRecDate(m.recorded_at);
                          setTab('body');
                        }}
                        aria-label={`Editar mesures de ${m.recorded_at}`}
                        title="Editar mesures al mapa corporal"
                        className="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-700 bg-slate-900 text-slate-300 hover:border-emerald-500/40 hover:text-emerald-300"
                      >
                        <Ruler className="h-3.5 w-3.5" aria-hidden="true" />
                      </button>
                      {data.hevy_configured && hasNumeric && (
                        <button
                          type="button"
                          disabled={syncingHevyDate === m.recorded_at}
                          onClick={() => void handlePushDateToHevy(m.recorded_at)}
                          aria-label={`Pujar mesures de ${m.recorded_at} a Hevy`}
                          title="Pujar a Hevy"
                          className="flex h-9 w-9 items-center justify-center rounded-lg border border-sky-500/30 bg-sky-500/10 text-sky-300 hover:bg-sky-500/20 disabled:opacity-50"
                        >
                          <CloudUpload className="h-3.5 w-3.5" aria-hidden="true" />
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => void handleDeleteMetric(m.recorded_at)}
                        aria-label={`Eliminar registre de ${m.recorded_at}`}
                        className="flex h-9 w-9 items-center justify-center rounded-lg border border-rose-500/30 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20"
                      >
                        <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                      </button>
                    </div>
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
              );
            })
          )}
        </div>
      )}
    </div>
  );
}
