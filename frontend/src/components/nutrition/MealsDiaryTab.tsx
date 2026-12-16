import { useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import { Camera, History, Pencil, Plus, RotateCcw, Sparkles, Trash2 } from 'lucide-react';
import { analyzeMeal } from '../../api/nutrition';
import { AuthImage } from '../AuthImage';
import type {
  AnalyzeMealResponse,
  CreateMealPayload,
  Meal,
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
  const [aiPreviewUrl, setAiPreviewUrl] = useState<string | null>(null);
  const [aiText, setAiText] = useState('');
  const [analyzing, setAnalyzing] = useState(false);
  const [aiError, setAiError] = useState<string | null>(null);
  const [aiResult, setAiResult] = useState<AnalyzeMealResponse | null>(null);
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

  const handleAIFileChange = (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0] ?? null;
    setAiFile(file);
    if (aiPreviewUrl) URL.revokeObjectURL(aiPreviewUrl);
    setAiPreviewUrl(file ? URL.createObjectURL(file) : null);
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
      setAiConfirmDesc(res.analysis.meal_summary);
      setAiConfirmKcal(String(res.analysis.totals.kcal));
      setAiConfirmProt(String(res.analysis.totals.protein_g));
      setAiConfirmCarbs(String(res.analysis.totals.carbs_g));
      setAiConfirmFat(String(res.analysis.totals.fat_g));
    } catch (err) {
      setAiError(err instanceof Error ? err.message : 'Error analitzant amb Gemini');
    } finally {
      setAnalyzing(false);
    }
  };

  const handleConfirmAISave = async (e: FormEvent) => {
    e.preventDefault();
    if (!aiResult) return;
    setSubmitting(true);
    try {
      await onCreateMeal({
        eaten_at: buildEatenAtRFC3339(selectedDate, aiConfirmTime),
        meal_type: aiConfirmType,
        user_description: aiConfirmDesc.trim() || aiResult.analysis.meal_summary,
        photo_key: aiResult.photo_key,
        kcal: Number(aiConfirmKcal) || 0,
        protein_g: Number(aiConfirmProt) || 0,
        carbs_g: Number(aiConfirmCarbs) || 0,
        fat_g: Number(aiConfirmFat) || 0,
        ai_raw_json: aiResult.raw_json,
        is_verified: true,
      });
      setAiResult(null);
      setAiFile(null);
      if (aiPreviewUrl) URL.revokeObjectURL(aiPreviewUrl);
      setAiPreviewUrl(null);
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

      {/* Gemini AI Meal Analyzer */}
      {showAIForm && (
        <section className="space-y-3 rounded-2xl border border-emerald-500/40 bg-slate-900/80 p-4">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold text-white">Analitzar àpat amb Gemini</h2>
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
              <div>
                <label htmlFor="ai-meal-photo" className="mb-1 block text-xs text-slate-400">
                  Foto del plat (opcional si poses text)
                </label>
                <input
                  id="ai-meal-photo"
                  type="file"
                  accept="image/*"
                  capture="environment"
                  onChange={handleAIFileChange}
                  className="block w-full text-xs text-slate-300 file:mr-3 file:rounded-xl file:border-0 file:bg-slate-800 file:px-3 file:py-2 file:text-xs file:font-semibold file:text-slate-100 hover:file:bg-slate-700"
                />
                {aiPreviewUrl && (
                  <img
                    src={aiPreviewUrl}
                    alt="Previsualització de l'àpat"
                    className="mt-2 max-h-48 w-full rounded-xl object-cover"
                  />
                )}
              </div>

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
                disabled={analyzing || (!aiFile && !aiText.trim())}
                className="min-h-[44px] w-full rounded-xl bg-emerald-500 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
              >
                {analyzing ? 'Analitzant amb Gemini...' : 'Analitzar amb Gemini'}
              </button>
            </form>
          ) : (
            <form onSubmit={handleConfirmAISave} className="space-y-3">
              <div className="flex items-start justify-between gap-2 rounded-xl bg-slate-950/70 p-3">
                <div>
                  <span
                    className={`inline-block rounded-full px-2 py-0.5 text-[10px] font-semibold uppercase ${
                      aiResult.analysis.confidence === 'high'
                        ? 'bg-emerald-500/20 text-emerald-300'
                        : aiResult.analysis.confidence === 'medium'
                          ? 'bg-sky-500/20 text-sky-300'
                          : 'bg-amber-500/20 text-amber-300'
                    }`}
                  >
                    Confiança: {aiResult.analysis.confidence}
                  </span>
                  {aiResult.analysis.notes && (
                    <p className="mt-1.5 text-xs text-slate-300">{aiResult.analysis.notes}</p>
                  )}
                </div>
                {aiResult.photo_url && (
                  <AuthImage
                    src={aiResult.photo_url}
                    alt="Foto analitzada"
                    className="h-14 w-14 shrink-0 rounded-lg object-cover"
                  />
                )}
              </div>

              {aiResult.analysis.items.length > 0 && (
                <ul className="space-y-1 rounded-xl border border-slate-800 bg-slate-950/40 p-2.5 text-xs text-slate-300">
                  {aiResult.analysis.items.map((it, idx) => (
                    <li key={idx} className="flex justify-between gap-2">
                      <span>{it.name} ({it.estimated_grams}g)</span>
                      <span className="shrink-0 tabular-nums text-slate-400">{it.kcal} kcal</span>
                    </li>
                  ))}
                </ul>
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
