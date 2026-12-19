import { useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { Camera, History, Pencil, Plus, RotateCcw, Sparkles, Trash2 } from 'lucide-react';
import { analyzeMeal } from '../../api/nutrition';
import { AuthImage } from '../AuthImage';
import { PhotoInput } from '../PhotoInput';
import type {
  AnalyzeMealResponse,
  CreateMealPayload,
  Meal,
  MealProviderAnalysis,
  MealType,
  RecentMeal,
  UpdateMealPayload,
} from '../../types/api';
import {
  buildEatenAtRFC3339,
  currentTimeHHMM,
  MEAL_TYPE_LABELS,
  MEAL_TYPE_ORDER,
  suggestMealTypeForNow,
  toLocalTimeHHMM,
} from '../../utils/dates';

interface MealsDiaryTabProps {
  selectedDate: string;
  meals: Meal[];
  recentMeals: RecentMeal[];
  onCreateMeal: (payload: CreateMealPayload) => Promise<void>;
  onUpdateMeal: (id: number, payload: UpdateMealPayload) => Promise<void>;
  onDeleteMeal: (id: number) => Promise<void>;
  onSwitchToTemplates: () => void;
}

export function MealsDiaryTab({
  selectedDate,
  meals,
  recentMeals,
  onCreateMeal,
  onUpdateMeal,
  onDeleteMeal,
  onSwitchToTemplates,
}: MealsDiaryTabProps) {
  const [showAIForm, setShowAIForm] = useState(false);
  const [showManualForm, setShowManualForm] = useState(false);
  const [showRecent, setShowRecent] = useState(false);

  // AI analyzer state
  const [aiFile, setAiFile] = useState<File | null>(null);
  const [aiPhotoProcessing, setAiPhotoProcessing] = useState(false);
  const [aiText, setAiText] = useState('');
  const [analyzing, setAnalyzing] = useState(false);
  const [aiError, setAiError] = useState<string | null>(null);
  const [aiResult, setAiResult] = useState<AnalyzeMealResponse | null>(null);
  const [selectedAIProvider, setSelectedAIProvider] = useState<string>('gemini');
  const [aiConfirmType, setAiConfirmType] = useState<MealType>(() => suggestMealTypeForNow());
  const [aiConfirmTime, setAiConfirmTime] = useState(() => currentTimeHHMM());
  const [aiConfirmDesc, setAiConfirmDesc] = useState('');
  const [aiConfirmKcal, setAiConfirmKcal] = useState('');
  const [aiConfirmProt, setAiConfirmProt] = useState('');
  const [aiConfirmCarbs, setAiConfirmCarbs] = useState('');
  const [aiConfirmFat, setAiConfirmFat] = useState('');

  // Manual form state
  const [mealType, setMealType] = useState<MealType>(() => suggestMealTypeForNow());
  const [timeStr, setTimeStr] = useState(() => currentTimeHHMM());
  const [description, setDescription] = useState('');
  const [kcal, setKcal] = useState('');
  const [protein, setProtein] = useState('');
  const [carbs, setCarbs] = useState('');
  const [fat, setFat] = useState('');
  const [submitting, setSubmitting] = useState(false);

  // Edit modal state
  const editDialogRef = useRef<HTMLDialogElement | null>(null);
  const [editing, setEditing] = useState<Meal | null>(null);
  const [editMealType, setEditMealType] = useState<MealType>('lunch');
  const [editTime, setEditTime] = useState('12:00');
  const [editDesc, setEditDesc] = useState('');
  const [editKcal, setEditKcal] = useState('0');
  const [editProtein, setEditProtein] = useState('0');
  const [editCarbs, setEditCarbs] = useState('0');
  const [editFat, setEditFat] = useState('0');
  const [savingEdit, setSavingEdit] = useState(false);

  const applyMealEstimation = (providerKey: string, analysis: AnalyzeMealResponse['analysis']) => {
    setSelectedAIProvider(providerKey);
    setAiConfirmDesc(analysis.meal_summary);
    setAiConfirmKcal(String(analysis.totals.kcal));
    setAiConfirmProt(String(analysis.totals.protein_g));
    setAiConfirmCarbs(String(analysis.totals.carbs_g));
    setAiConfirmFat(String(analysis.totals.fat_g));
  };

  const applyAverageEstimation = (validResults: MealProviderAnalysis[]) => {
    if (validResults.length === 0) return;
    const count = validResults.length;
    let sumKcal = 0;
    let sumProt = 0;
    let sumCarbs = 0;
    let sumFat = 0;
    for (const r of validResults) {
      if (!r.analysis) continue;
      sumKcal += r.analysis.totals.kcal;
      sumProt += r.analysis.totals.protein_g;
      sumCarbs += r.analysis.totals.carbs_g;
      sumFat += r.analysis.totals.fat_g;
    }
    setSelectedAIProvider('average');
    setAiConfirmDesc(validResults[0].analysis?.meal_summary ?? '');
    setAiConfirmKcal(String(Math.round(sumKcal / count)));
    setAiConfirmProt(String(Math.round((sumProt / count) * 10) / 10));
    setAiConfirmCarbs(String(Math.round((sumCarbs / count) * 10) / 10));
    setAiConfirmFat(String(Math.round((sumFat / count) * 10) / 10));
  };

  const handleAnalyzeSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setAiError(null);
    setAnalyzing(true);
    try {
      const fd = new FormData();
      if (aiFile) fd.append('image', aiFile);
      if (aiText.trim()) fd.append('description', aiText.trim());
      fd.append('meal_type', suggestMealTypeForNow());

      const res = await analyzeMeal(fd);
      setAiResult(res);
      setAiConfirmType(res.suggested_meal_type);
      setAiConfirmTime(currentTimeHHMM());
      applyMealEstimation(res.provider || 'gemini', res.analysis);
    } catch (err) {
      setAiError(err instanceof Error ? err.message : 'Error analitzant amb la IA');
    } finally {
      setAnalyzing(false);
    }
  };

  const handleConfirmAISave = async (e: FormEvent) => {
    e.preventDefault();
    if (!aiResult) return;
    setSubmitting(true);
    try {
      const chosenResult = aiResult.results?.find((r) => r.provider === selectedAIProvider);
      const rawJSON = chosenResult?.raw_json ?? aiResult.raw_json;
      await onCreateMeal({
        eaten_at: buildEatenAtRFC3339(selectedDate, aiConfirmTime),
        meal_type: aiConfirmType,
        user_description: aiConfirmDesc.trim() || aiResult.analysis.meal_summary,
        photo_key: aiResult.photo_key,
        kcal: Number(aiConfirmKcal) || 0,
        protein_g: Number(aiConfirmProt) || 0,
        carbs_g: Number(aiConfirmCarbs) || 0,
        fat_g: Number(aiConfirmFat) || 0,
        ai_raw_json: rawJSON,
        is_verified: true,
      });
      setAiResult(null);
      setAiFile(null);
      setAiText('');
      setShowAIForm(false);
    } finally {
      setSubmitting(false);
    }
  };

  const handleManualSubmit = async (e: FormEvent) => {
    e.preventDefault();
    setSubmitting(true);
    try {
      await onCreateMeal({
        eaten_at: buildEatenAtRFC3339(selectedDate, timeStr),
        meal_type: mealType,
        user_description: description.trim() || MEAL_TYPE_LABELS[mealType],
        kcal: Number(kcal) || 0,
        protein_g: Number(protein) || 0,
        carbs_g: Number(carbs) || 0,
        fat_g: Number(fat) || 0,
        is_verified: true,
      });
      setDescription('');
      setKcal('');
      setProtein('');
      setCarbs('');
      setFat('');
      setShowManualForm(false);
    } finally {
      setSubmitting(false);
    }
  };

  const handleCloneRecent = async (rm: RecentMeal) => {
    setSubmitting(true);
    try {
      await onCreateMeal({
        eaten_at: buildEatenAtRFC3339(selectedDate, currentTimeHHMM()),
        meal_type: rm.meal_type,
        template_id: rm.template_id ?? undefined,
        user_description: rm.user_description ?? MEAL_TYPE_LABELS[rm.meal_type],
        kcal: rm.kcal,
        protein_g: rm.protein_g,
        carbs_g: rm.carbs_g,
        fat_g: rm.fat_g,
        is_verified: true,
      });
      setShowRecent(false);
    } finally {
      setSubmitting(false);
    }
  };

  const openEditDialog = (m: Meal) => {
    setEditing(m);
    setEditMealType(m.meal_type);
    setEditTime(toLocalTimeHHMM(m.eaten_at));
    setEditDesc(m.user_description ?? '');
    setEditKcal(String(m.kcal));
    setEditProtein(String(m.protein_g));
    setEditCarbs(String(m.carbs_g));
    setEditFat(String(m.fat_g));
    editDialogRef.current?.showModal();
  };

  const handleEditSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!editing) return;
    setSavingEdit(true);
    try {
      await onUpdateMeal(editing.id, {
        eaten_at: buildEatenAtRFC3339(selectedDate, editTime),
        meal_type: editMealType,
        user_description: editDesc.trim(),
        kcal: Number(editKcal) || 0,
        protein_g: Number(editProtein) || 0,
        carbs_g: Number(editCarbs) || 0,
        fat_g: Number(editFat) || 0,
        is_verified: true,
      });
      editDialogRef.current?.close();
      setEditing(null);
    } finally {
      setSavingEdit(false);
    }
  };

  return (
    <div className="space-y-4">
      {/* Quick actions */}
      <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
        <button
          type="button"
          onClick={() => {
            setShowAIForm((v) => !v);
            setShowManualForm(false);
            setShowRecent(false);
          }}
          className={`flex min-h-[44px] items-center justify-center gap-1.5 rounded-xl px-2.5 text-xs font-semibold transition ${
            showAIForm
              ? 'bg-emerald-500 text-slate-950'
              : 'border border-emerald-500/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/25'
          }`}
        >
          <Camera className="h-4 w-4" aria-hidden="true" />
          <span>Foto / IA</span>
        </button>

        <button
          type="button"
          onClick={() => {
            setShowManualForm((v) => !v);
            setShowAIForm(false);
            setShowRecent(false);
          }}
          className={`flex min-h-[44px] items-center justify-center gap-1.5 rounded-xl px-2.5 text-xs font-semibold transition ${
            showManualForm
              ? 'bg-emerald-500 text-slate-950'
              : 'border border-slate-700 bg-slate-900 text-slate-200 hover:bg-slate-800'
          }`}
        >
          <Plus className="h-4 w-4" aria-hidden="true" />
          <span>Manual</span>
        </button>

        <button
          type="button"
          onClick={onSwitchToTemplates}
          className="flex min-h-[44px] items-center justify-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-2.5 text-xs font-semibold text-slate-200 transition hover:bg-slate-800"
        >
          <Sparkles className="h-4 w-4 text-emerald-400" aria-hidden="true" />
          <span>Plantilla</span>
        </button>

        <button
          type="button"
          onClick={() => {
            setShowRecent((v) => !v);
            setShowAIForm(false);
            setShowManualForm(false);
          }}
          className={`flex min-h-[44px] items-center justify-center gap-1.5 rounded-xl px-2.5 text-xs font-semibold transition ${
            showRecent
              ? 'bg-sky-500 text-slate-950'
              : 'border border-slate-700 bg-slate-900 text-slate-200 hover:bg-slate-800'
          }`}
        >
          <History className="h-4 w-4" aria-hidden="true" />
          <span>Recents ({recentMeals.length})</span>
        </button>
      </div>

      {/* AI Meal Analyzer */}
      {showAIForm && (
        <section className="space-y-3 rounded-2xl border border-emerald-500/40 bg-slate-900/80 p-4">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold text-white">Analitzar àpat amb IA</h2>
            {aiResult && (
              <button
                type="button"
                onClick={() => setAiResult(null)}
                className="text-xs text-slate-400 hover:text-white"
              >
                Tornar a analitzar
              </button>
            )}
          </div>

          {aiError && (
            <div role="alert" className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
              {aiError}
            </div>
          )}

          {!aiResult ? (
            <form onSubmit={handleAnalyzeSubmit} className="space-y-3">
              <PhotoInput
                label="Foto del plat (opcional si poses text)"
                file={aiFile}
                onChange={setAiFile}
                onProcessingChange={setAiPhotoProcessing}
                disabled={analyzing}
              />

              <div>
                <label htmlFor="ai-meal-desc" className="mb-1 block text-xs text-slate-400">
                  Descripció o gramatges (opcional si puges foto)
                </label>
                <textarea
                  id="ai-meal-desc"
                  rows={2}
                  value={aiText}
                  onChange={(e) => setAiText(e.target.value)}
                  placeholder="Ex: 180g arròs cuit, 220g pollastre planxa, verdura saltada"
                  className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white placeholder:text-slate-500"
                />
              </div>

              <button
                type="submit"
                disabled={analyzing || aiPhotoProcessing || (!aiFile && !aiText.trim())}
                className="min-h-[44px] w-full rounded-xl bg-emerald-500 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
              >
                {analyzing ? 'Acordant composició (IAs) i validant a USDA...' : 'Analitzar amb IA'}
              </button>
            </form>
          ) : (
            <form onSubmit={handleConfirmAISave} className="space-y-3">
              {aiResult.photo_url && (
                <div className="flex items-center gap-3 rounded-xl bg-slate-950/70 p-2.5">
                  <AuthImage
                    src={aiResult.photo_url}
                    alt="Foto analitzada"
                    className="h-14 w-14 shrink-0 rounded-lg object-cover"
                  />
                  <div className="text-xs text-slate-300">
                    Revisa o tria l&apos;estimació que vulguis desar abans de confirmar.
                  </div>
                </div>
              )}

              {aiResult.consensus || aiResult.usda_validation ? (
                (() => {
                  const consensus = aiResult.consensus;
                  const usda = aiResult.usda_validation;
                  const an = aiResult.analysis;
                  const providerCount = consensus?.providers.length ?? 0;
                  const singleProviderName =
                    consensus?.providers[0] === 'cloudflare'
                      ? 'Cloudflare AI'
                      : consensus?.providers[0] === 'gemini'
                        ? 'Gemini'
                        : aiResult.provider || 'IA';

                  const consensusBadgeCls =
                    providerCount >= 2
                      ? consensus?.agreed
                        ? 'bg-emerald-500/15 text-emerald-300 ring-1 ring-emerald-500/30'
                        : 'bg-amber-500/15 text-amber-300 ring-1 ring-amber-500/30'
                      : 'bg-sky-500/15 text-sky-300 ring-1 ring-sky-500/30';

                  const consensusBadgeText =
                    providerCount >= 2
                      ? consensus?.agreed
                        ? `Acord IA (${consensus.iterations}/${consensus.max_iterations} rondes)`
                        : `Consens reconciliat (${consensus?.iterations ?? 1}/${consensus?.max_iterations ?? 3})`
                      : `${singleProviderName} (1 IA)`;

                  const usdaValidated = usda?.validated_items ?? 0;
                  const usdaTotal = usda?.total_items ?? an.items.length;
                  const usdaBadgeCls =
                    usdaTotal > 0 && usdaValidated === usdaTotal
                      ? 'bg-emerald-500/15 text-emerald-300 ring-1 ring-emerald-500/30'
                      : usdaValidated > 0
                        ? 'bg-amber-500/15 text-amber-300 ring-1 ring-amber-500/30'
                        : 'bg-slate-800 text-slate-300 ring-1 ring-slate-700';

                  return (
                    <div className="space-y-3 rounded-xl border border-emerald-500/50 bg-slate-950/85 p-3.5">
                      <div className="flex flex-wrap items-center gap-1.5">
                        {consensus && (
                          <span className={`inline-block rounded-full px-2 py-0.5 text-[10px] font-semibold ${consensusBadgeCls}`}>
                            {consensusBadgeText}
                          </span>
                        )}
                        {usda && (
                          <span className={`inline-block rounded-full px-2 py-0.5 text-[10px] font-semibold ${usdaBadgeCls}`}>
                            USDA validat ({usdaValidated}/{usdaTotal})
                          </span>
                        )}
                        <span
                          className={`inline-block rounded-full px-2 py-0.5 text-[10px] font-semibold uppercase ${
                            an.confidence === 'high'
                              ? 'bg-emerald-500/20 text-emerald-300'
                              : an.confidence === 'medium'
                                ? 'bg-sky-500/20 text-sky-300'
                                : 'bg-amber-500/20 text-amber-300'
                          }`}
                        >
                          {an.confidence}
                        </span>
                      </div>

                      <div className="space-y-1">
                        <p className="text-sm font-medium text-white">{an.meal_summary}</p>
                        <p className="text-sm font-semibold tabular-nums text-emerald-300">
                          {an.totals.kcal} kcal · {an.totals.protein_g}g P · {an.totals.carbs_g}g C · {an.totals.fat_g}g G
                        </p>
                        {an.notes && <p className="text-[11px] text-slate-400">{an.notes}</p>}
                      </div>

                      {usda?.warning && (
                        <div className="rounded-lg border border-amber-500/40 bg-amber-500/10 px-2.5 py-1.5 text-[11px] text-amber-200">
                          Avís USDA: {usda.warning}
                        </div>
                      )}

                      {an.items.length > 0 && (
                        <ul className="divide-y divide-slate-800/70 border-t border-slate-800/80 pt-1">
                          {an.items.map((it, idx) => (
                            <li key={idx} className="space-y-0.5 py-2 text-[11px]">
                              <div className="flex items-start justify-between gap-2">
                                <span className="font-medium text-slate-200">
                                  {it.name}{' '}
                                  <span className="font-normal text-slate-400">({it.estimated_grams}g)</span>
                                </span>
                                <span className="shrink-0 tabular-nums text-slate-300">
                                  {it.kcal} kcal · {it.protein_g}P · {it.carbs_g}C · {it.fat_g}G
                                </span>
                              </div>
                              <div className="text-[10px]">
                                {it.source === 'usda' ? (
                                  <span className="text-emerald-400">
                                    USDA · {it.usda_description || it.usda_query}
                                  </span>
                                ) : (
                                  <span className="text-amber-300">Estimat IA</span>
                                )}
                              </div>
                            </li>
                          ))}
                        </ul>
                      )}

                      {consensus && consensus.rounds && consensus.rounds.length > 0 && (
                        <details className="rounded-lg border border-slate-800 bg-slate-900/60 p-2.5 text-[11px]">
                          <summary className="cursor-pointer font-semibold text-slate-300 hover:text-white">
                            Veure procés d&apos;acord entre IAs ({consensus.rounds.length}{' '}
                            {consensus.rounds.length === 1 ? 'ronda' : 'rondes'})
                          </summary>
                          <div className="mt-2.5 space-y-2.5">
                            {consensus.rounds.map((round) => (
                              <div key={round.iteration} className="space-y-1.5 border-t border-slate-800 pt-2 first:border-t-0 first:pt-0">
                                <div className="flex items-center justify-between gap-2">
                                  <span className="font-semibold text-slate-200">Ronda {round.iteration}</span>
                                  <span
                                    className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                                      round.agreed
                                        ? 'bg-emerald-500/15 text-emerald-300'
                                        : 'bg-slate-800 text-slate-400'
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
                                          className={`inline-block rounded-full px-1.5 py-0.5 text-[10px] font-semibold ${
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
                                          <span className={`text-[10px] ${prop.agreed ? 'text-emerald-400' : 'text-slate-400'}`}>
                                            {prop.agreed ? 'D\'acord' : 'Proposta'}
                                          </span>
                                        )}
                                      </div>
                                      {prop.error ? (
                                        <p className="mt-1 text-[10px] text-rose-200">{prop.error}</p>
                                      ) : (
                                        <>
                                          {prop.consensus_comment && (
                                            <p className="mt-1 text-[10px] italic text-slate-300">{prop.consensus_comment}</p>
                                          )}
                                          {prop.items && prop.items.length > 0 && (
                                            <p className="mt-1 text-[10px] text-slate-400">
                                              {prop.items.map((it) => `${it.name} ${it.estimated_grams}g`).join(' · ')}
                                            </p>
                                          )}
                                        </>
                                      )}
                                    </div>
                                  ))}
                                </div>
                              </div>
                            ))}
                          </div>
                        </details>
                      )}

                      <div className="flex justify-end">
                        <Link
                          to={aiResult.consensus_log_id ? `/ai-logs?log=${aiResult.consensus_log_id}` : '/ai-logs'}
                          className="text-[11px] font-medium text-emerald-400 hover:text-emerald-300"
                        >
                          Veure log complet de consens →
                        </Link>
                      </div>
                    </div>
                  );
                })()
              ) : (
                (() => {
                  const providerResults: MealProviderAnalysis[] =
                    aiResult.results && aiResult.results.length > 0
                      ? aiResult.results
                      : [
                          {
                            provider: aiResult.provider || 'gemini',
                            label: aiResult.provider === 'cloudflare' ? 'Cloudflare AI' : 'Gemini',
                            analysis: aiResult.analysis,
                            raw_json: aiResult.raw_json,
                          },
                        ];
                  const validResults = providerResults.filter((r) => Boolean(r.analysis));

                  return (
                    <div className="space-y-2.5">
                      {validResults.length >= 2 && (
                        <div className="flex justify-end">
                          <button
                            type="button"
                            onClick={() => applyAverageEstimation(validResults)}
                            className={`rounded-xl px-3 py-1.5 text-xs font-semibold transition ${
                              selectedAIProvider === 'average'
                                ? 'bg-emerald-500 text-slate-950'
                                : 'border border-emerald-500/40 bg-emerald-500/15 text-emerald-300 hover:bg-emerald-500/25'
                            }`}
                          >
                            Usar mitjana ({validResults.length} IAs)
                          </button>
                        </div>
                      )}

                      {providerResults.map((pr) => {
                        const isCF = pr.provider === 'cloudflare';
                        const badgeCls = isCF
                          ? 'bg-amber-500/15 text-amber-300 ring-1 ring-amber-500/30'
                          : 'bg-sky-500/15 text-sky-300 ring-1 ring-sky-500/30';
                        const isSelected = selectedAIProvider === pr.provider;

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

                        const an = pr.analysis;
                        return (
                          <div
                            key={pr.provider}
                            className={`space-y-2 rounded-xl border p-3 ${
                              isSelected
                                ? 'border-emerald-500/60 bg-slate-950/90'
                                : 'border-slate-800 bg-slate-950/50'
                            }`}
                          >
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <div className="flex items-center gap-1.5">
                                <span className={`inline-block rounded-full px-2 py-0.5 text-[10px] font-semibold ${badgeCls}`}>
                                  {pr.label}
                                </span>
                                <span
                                  className={`inline-block rounded-full px-2 py-0.5 text-[10px] font-semibold uppercase ${
                                    an.confidence === 'high'
                                      ? 'bg-emerald-500/20 text-emerald-300'
                                      : an.confidence === 'medium'
                                        ? 'bg-sky-500/20 text-sky-300'
                                        : 'bg-amber-500/20 text-amber-300'
                                  }`}
                                >
                                  {an.confidence}
                                </span>
                              </div>
                              <button
                                type="button"
                                onClick={() => applyMealEstimation(pr.provider, an)}
                                className={`rounded-lg px-2.5 py-1 text-[11px] font-semibold transition ${
                                  isSelected
                                    ? 'bg-emerald-500 text-slate-950'
                                    : 'border border-slate-700 bg-slate-900 text-slate-200 hover:border-emerald-500/50'
                                }`}
                              >
                                {isSelected ? 'Seleccionada' : 'Usar aquesta estimació'}
                              </button>
                            </div>

                            <p className="text-xs font-medium text-white">{an.meal_summary}</p>
                            <p className="text-xs tabular-nums text-emerald-300">
                              {an.totals.kcal} kcal · {an.totals.protein_g}g P · {an.totals.carbs_g}g C · {an.totals.fat_g}g G
                            </p>
                            {an.notes && <p className="text-[11px] text-slate-400">{an.notes}</p>}

                            {an.items.length > 0 && (
                              <ul className="space-y-1 border-t border-slate-800/80 pt-2 text-[11px] text-slate-300">
                                {an.items.map((it, idx) => (
                                  <li key={idx} className="flex justify-between gap-2">
                                    <span>{it.name} ({it.estimated_grams}g)</span>
                                    <span className="shrink-0 tabular-nums text-slate-400">{it.kcal} kcal</span>
                                  </li>
                                ))}
                              </ul>
                            )}
                          </div>
                        );
                      })}
                    </div>
                  );
                })()
              )}

              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label htmlFor="aic-type" className="mb-1 block text-xs text-slate-400">Tipus</label>
                  <select
                    id="aic-type"
                    value={aiConfirmType}
                    onChange={(e) => setAiConfirmType(e.target.value as MealType)}
                    className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
                  >
                    {MEAL_TYPE_ORDER.map((mt) => (
                      <option key={mt} value={mt}>{MEAL_TYPE_LABELS[mt]}</option>
                    ))}
                  </select>
                </div>
                <div>
                  <label htmlFor="aic-time" className="mb-1 block text-xs text-slate-400">Hora</label>
                  <input
                    id="aic-time"
                    type="time"
                    required
                    value={aiConfirmTime}
                    onChange={(e) => setAiConfirmTime(e.target.value)}
                    className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
                  />
                </div>
              </div>

              <div>
                <label htmlFor="aic-desc" className="mb-1 block text-xs text-slate-400">Descripció</label>
                <input
                  id="aic-desc"
                  type="text"
                  required
                  value={aiConfirmDesc}
                  onChange={(e) => setAiConfirmDesc(e.target.value)}
                  className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
                />
              </div>

              <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
                <div>
                  <label htmlFor="aic-kcal" className="mb-1 block text-xs text-slate-400">Kcal</label>
                  <input id="aic-kcal" type="number" min={0} required value={aiConfirmKcal} onChange={(e) => setAiConfirmKcal(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
                </div>
                <div>
                  <label htmlFor="aic-prot" className="mb-1 block text-xs text-slate-400">Prot (g)</label>
                  <input id="aic-prot" type="number" step="0.1" min={0} required value={aiConfirmProt} onChange={(e) => setAiConfirmProt(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
                </div>
                <div>
                  <label htmlFor="aic-carbs" className="mb-1 block text-xs text-slate-400">Carbs (g)</label>
                  <input id="aic-carbs" type="number" step="0.1" min={0} required value={aiConfirmCarbs} onChange={(e) => setAiConfirmCarbs(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
                </div>
                <div>
                  <label htmlFor="aic-fat" className="mb-1 block text-xs text-slate-400">Greix (g)</label>
                  <input id="aic-fat" type="number" step="0.1" min={0} required value={aiConfirmFat} onChange={(e) => setAiConfirmFat(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
                </div>
              </div>

              <button
                type="submit"
                disabled={submitting}
                className="min-h-[44px] w-full rounded-xl bg-emerald-500 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
              >
                {submitting ? 'Desant...' : 'Confirmar i desar àpat'}
              </button>
            </form>
          )}
        </section>
      )}

      {/* Recent meals (15 days) */}
      {showRecent && (
        <section className="space-y-2.5 rounded-2xl border border-sky-500/30 bg-slate-900/80 p-4">
          <h2 className="text-sm font-semibold text-white">Repetir àpat recent (últims 15 dies)</h2>
          {recentMeals.length === 0 ? (
            <p className="text-xs text-slate-400">Encara no hi ha àpats recents dels últims 15 dies.</p>
          ) : (
            <ul className="divide-y divide-slate-800">
              {recentMeals.map((rm, idx) => (
                <li key={`${rm.meal_type}-${rm.kcal}-${idx}`} className="flex items-center justify-between gap-3 py-2.5">
                  <div className="min-w-0">
                    <div className="flex items-center gap-1.5">
                      <span className="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-medium text-slate-300">
                        {MEAL_TYPE_LABELS[rm.meal_type]}
                      </span>
                      <span className="text-[11px] text-slate-500">
                        {rm.times_logged}x
                      </span>
                    </div>
                    <p className="mt-0.5 truncate text-sm text-slate-200">
                      {rm.user_description || MEAL_TYPE_LABELS[rm.meal_type]}
                    </p>
                    <p className="text-[11px] tabular-nums text-slate-400">
                      {rm.kcal} kcal · P {rm.protein_g}g · C {rm.carbs_g}g · G {rm.fat_g}g
                    </p>
                  </div>

                  <button
                    type="button"
                    disabled={submitting}
                    onClick={() => void handleCloneRecent(rm)}
                    className="inline-flex min-h-[38px] shrink-0 items-center gap-1 rounded-xl bg-sky-500/20 px-3 text-xs font-semibold text-sky-300 hover:bg-sky-500/30 disabled:opacity-50"
                  >
                    <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                    <span>Repetir</span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}

      {/* Manual log form */}
      {showManualForm && (
        <form onSubmit={handleManualSubmit} className="space-y-3 rounded-2xl border border-emerald-500/30 bg-slate-900/80 p-4">
          <h2 className="text-sm font-semibold text-white">Nou registre manual</h2>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label htmlFor="manual-type" className="mb-1 block text-xs text-slate-400">Tipus d&apos;àpat</label>
              <select
                id="manual-type"
                value={mealType}
                onChange={(e) => setMealType(e.target.value as MealType)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              >
                {MEAL_TYPE_ORDER.map((mt) => (
                  <option key={mt} value={mt}>{MEAL_TYPE_LABELS[mt]}</option>
                ))}
              </select>
            </div>
            <div>
              <label htmlFor="manual-time" className="mb-1 block text-xs text-slate-400">Hora</label>
              <input
                id="manual-time"
                type="time"
                required
                value={timeStr}
                onChange={(e) => setTimeStr(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
          </div>

          <div>
            <label htmlFor="manual-desc" className="mb-1 block text-xs text-slate-400">Descripció</label>
            <input
              id="manual-desc"
              type="text"
              required
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Ex: 200g pit de pollastre + 180g arròs cuit + bròquil"
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white placeholder:text-slate-500"
            />
          </div>

          <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
            <div>
              <label htmlFor="manual-kcal" className="mb-1 block text-xs text-slate-400">Calories</label>
              <input
                id="manual-kcal"
                type="number"
                min={0}
                required
                value={kcal}
                onChange={(e) => setKcal(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="manual-prot" className="mb-1 block text-xs text-slate-400">Proteïna (g)</label>
              <input
                id="manual-prot"
                type="number"
                step="0.1"
                min={0}
                required
                value={protein}
                onChange={(e) => setProtein(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="manual-carbs" className="mb-1 block text-xs text-slate-400">Hidrats (g)</label>
              <input
                id="manual-carbs"
                type="number"
                step="0.1"
                min={0}
                required
                value={carbs}
                onChange={(e) => setCarbs(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="manual-fat" className="mb-1 block text-xs text-slate-400">Greixos (g)</label>
              <input
                id="manual-fat"
                type="number"
                step="0.1"
                min={0}
                required
                value={fat}
                onChange={(e) => setFat(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
          </div>

          <button
            type="submit"
            disabled={submitting}
            className="min-h-[44px] w-full rounded-xl bg-emerald-500 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
          >
            {submitting ? 'Desant...' : 'Desar àpat'}
          </button>
        </form>
      )}

      {/* Daily meals grouped by meal_type */}
      {meals.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/30 p-6 text-center">
          <p className="text-sm text-slate-400">No hi ha àpats registrats en aquesta data.</p>
          <p className="mt-1 text-xs text-slate-500">
            Fes servir &quot;Manual&quot;, &quot;Plantilla&quot; en 1 toc o &quot;Recents&quot; per registrar ràpid.
          </p>
        </div>
      ) : (
        <div className="space-y-3">
          {MEAL_TYPE_ORDER.map((mt) => {
            const group = meals.filter((m) => m.meal_type === mt);
            if (group.length === 0) return null;
            const groupKcal = group.reduce((acc, m) => acc + m.kcal, 0);

            return (
              <section key={mt} className="rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
                <div className="mb-2 flex items-center justify-between">
                  <h3 className="text-xs font-semibold uppercase tracking-wider text-emerald-400">
                    {MEAL_TYPE_LABELS[mt]}
                  </h3>
                  <span className="text-xs font-medium tabular-nums text-slate-400">{groupKcal} kcal</span>
                </div>

                <ul className="divide-y divide-slate-800/80">
                  {group.map((m) => (
                    <li key={m.id} className="flex items-start justify-between gap-3 py-2.5">
                      <div className="flex min-w-0 items-start gap-2.5">
                        {m.photo_url && (
                          <AuthImage
                            src={m.photo_url}
                            alt="Foto de l'àpat"
                            className="h-11 w-11 shrink-0 rounded-lg object-cover"
                          />
                        )}
                        <div className="min-w-0">
                          <p className="text-sm font-medium text-slate-100">
                            {m.user_description || MEAL_TYPE_LABELS[m.meal_type]}
                          </p>
                          <p className="mt-0.5 text-xs tabular-nums text-slate-400">
                            {toLocalTimeHHMM(m.eaten_at)} · <strong className="text-slate-200">{m.kcal} kcal</strong> · P{' '}
                            {m.protein_g}g · C {m.carbs_g}g · G {m.fat_g}g
                          </p>
                        </div>
                      </div>

                      <div className="flex shrink-0 items-center gap-1.5">
                        <button
                          type="button"
                          onClick={() => openEditDialog(m)}
                          aria-label="Editar àpat"
                          className="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-700 bg-slate-950 text-slate-300 hover:bg-slate-800"
                        >
                          <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                        </button>
                        <button
                          type="button"
                          onClick={() => void onDeleteMeal(m.id)}
                          aria-label="Eliminar àpat"
                          className="flex h-9 w-9 items-center justify-center rounded-lg border border-rose-500/30 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20"
                        >
                          <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                        </button>
                      </div>
                    </li>
                  ))}
                </ul>
              </section>
            );
          })}
        </div>
      )}

      {/* Native Edit Meal Dialog */}
      <dialog
        ref={editDialogRef}
        className="m-auto w-full max-w-md rounded-2xl border border-slate-700 bg-slate-900 p-5 text-slate-100 backdrop:bg-black/70"
      >
        <form onSubmit={handleEditSubmit} className="space-y-3.5">
          <h3 className="text-base font-semibold text-white">Editar àpat</h3>

          <div className="grid grid-cols-2 gap-3">
            <div>
              <label htmlFor="edit-m-type" className="mb-1 block text-xs text-slate-400">Tipus</label>
              <select
                id="edit-m-type"
                value={editMealType}
                onChange={(e) => setEditMealType(e.target.value as MealType)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              >
                {MEAL_TYPE_ORDER.map((mt) => (
                  <option key={mt} value={mt}>{MEAL_TYPE_LABELS[mt]}</option>
                ))}
              </select>
            </div>
            <div>
              <label htmlFor="edit-m-time" className="mb-1 block text-xs text-slate-400">Hora</label>
              <input
                id="edit-m-time"
                type="time"
                required
                value={editTime}
                onChange={(e) => setEditTime(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
          </div>

          <div>
            <label htmlFor="edit-m-desc" className="mb-1 block text-xs text-slate-400">Descripció</label>
            <input
              id="edit-m-desc"
              type="text"
              required
              value={editDesc}
              onChange={(e) => setEditDesc(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>

          <div className="grid grid-cols-2 gap-2.5">
            <div>
              <label htmlFor="edit-m-kcal" className="mb-1 block text-xs text-slate-400">Calories</label>
              <input
                id="edit-m-kcal"
                type="number"
                min={0}
                required
                value={editKcal}
                onChange={(e) => setEditKcal(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="edit-m-prot" className="mb-1 block text-xs text-slate-400">Proteïna (g)</label>
              <input
                id="edit-m-prot"
                type="number"
                step="0.1"
                min={0}
                required
                value={editProtein}
                onChange={(e) => setEditProtein(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="edit-m-carbs" className="mb-1 block text-xs text-slate-400">Hidrats (g)</label>
              <input
                id="edit-m-carbs"
                type="number"
                step="0.1"
                min={0}
                required
                value={editCarbs}
                onChange={(e) => setEditCarbs(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="edit-m-fat" className="mb-1 block text-xs text-slate-400">Greixos (g)</label>
              <input
                id="edit-m-fat"
                type="number"
                step="0.1"
                min={0}
                required
                value={editFat}
                onChange={(e) => setEditFat(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
          </div>

          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={() => editDialogRef.current?.close()}
              className="min-h-[40px] rounded-xl border border-slate-700 px-3.5 text-sm text-slate-300"
            >
              Cancel·lar
            </button>
            <button
              type="submit"
              disabled={savingEdit}
              className="min-h-[40px] rounded-xl bg-emerald-500 px-4 text-sm font-semibold text-slate-950 disabled:opacity-50"
            >
              {savingEdit ? 'Desant...' : 'Desar'}
            </button>
          </div>
        </form>
      </dialog>
    </div>
  );
}
