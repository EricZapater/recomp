import { useRef, useState, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import {
  AlertCircle,
  Camera,
  ChevronDown,
  ChevronUp,
  Database,
  History,
  Loader2,
  Pencil,
  Plus,
  RotateCcw,
  Sparkles,
  Trash2,
} from 'lucide-react';
import { createFood, quickLogMeal, triggerMealAnalysis } from '../../api/nutrition';
import { AuthImage } from '../AuthImage';
import { PhotoInput } from '../PhotoInput';
import type {
  CreateMealPayload,
  FoodSource,
  Meal,
  MealAnalysisItem,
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
  onAsyncMealLogged: () => Promise<void>;
  onRetryMealAnalysis: (id: number) => Promise<void>;
  onUpdateMeal: (id: number, payload: UpdateMealPayload) => Promise<void>;
  onDeleteMeal: (id: number) => Promise<void>;
  onFoodSaved: () => Promise<void>;
  onDismissFoodSuggestion: (mealId: number, itemIndex: number) => Promise<void>;
  onSwitchToTemplates: () => void;
}

function getOriginBadge(item: MealAnalysisItem): { label: string; className: string } {
  switch (item.source) {
    case 'bedca':
      return {
        label: 'BEDCA',
        className: 'bg-emerald-500/15 text-emerald-300 ring-emerald-500/30',
      };
    case 'usda':
      return {
        label: item.from_local_db ? 'USDA (BBDD)' : 'USDA',
        className: 'bg-sky-500/15 text-sky-300 ring-sky-500/30',
      };
    case 'ai_inferred':
      return {
        label: item.from_local_db ? 'Inferit IA (BBDD)' : 'Inferit IA',
        className: 'bg-amber-500/15 text-amber-300 ring-amber-500/30',
      };
    case 'manual':
      return {
        label: 'Manual',
        className: 'bg-violet-500/15 text-violet-300 ring-violet-500/30',
      };
    default:
      if (item.usda_fdc_id) {
        return {
          label: 'USDA',
          className: 'bg-sky-500/15 text-sky-300 ring-sky-500/30',
        };
      }
      return {
        label: 'Inferit IA',
        className: 'bg-amber-500/15 text-amber-300 ring-amber-500/30',
      };
  }
}

function round1(val: number): number {
  return Math.round(val * 10) / 10;
}

export function MealsDiaryTab({
  selectedDate,
  meals,
  recentMeals,
  onCreateMeal,
  onAsyncMealLogged,
  onRetryMealAnalysis,
  onUpdateMeal,
  onDeleteMeal,
  onFoodSaved,
  onDismissFoodSuggestion,
  onSwitchToTemplates,
}: MealsDiaryTabProps) {
  const [showAIForm, setShowAIForm] = useState(false);
  const [showManualForm, setShowManualForm] = useState(false);
  const [showRecent, setShowRecent] = useState(false);

  // Async AI analyzer state
  const [aiFile, setAiFile] = useState<File | null>(null);
  const [aiPhotoProcessing, setAiPhotoProcessing] = useState(false);
  const [aiText, setAiText] = useState('');
  const [aiMealType, setAiMealType] = useState<MealType>(() => suggestMealTypeForNow());
  const [aiTime, setAiTime] = useState(() => currentTimeHHMM());
  const [analyzing, setAnalyzing] = useState(false);
  const [aiError, setAiError] = useState<string | null>(null);
  const [retryingId, setRetryingId] = useState<number | null>(null);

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

  // Expanded ingredients & add-to-local-DB modal state
  const [expandedMealIds, setExpandedMealIds] = useState<Record<number, boolean>>({});
  const [dismissingKey, setDismissingKey] = useState<string | null>(null);
  const foodDialogRef = useRef<HTMLDialogElement | null>(null);
  const [foodTarget, setFoodTarget] = useState<{
    mealId: number;
    itemIndex: number;
    item: MealAnalysisItem;
  } | null>(null);
  const [foodNameEs, setFoodNameEs] = useState('');
  const [foodNameEn, setFoodNameEn] = useState('');
  const [foodSource, setFoodSource] = useState<Exclude<FoodSource, 'bedca'>>('ai_inferred');
  const [foodKcal, setFoodKcal] = useState('0');
  const [foodProtein, setFoodProtein] = useState('0');
  const [foodCarbs, setFoodCarbs] = useState('0');
  const [foodFat, setFoodFat] = useState('0');
  const [savingFood, setSavingFood] = useState(false);
  const [foodError, setFoodError] = useState<string | null>(null);

  const toggleExpandedMeal = (mealId: number) => {
    setExpandedMealIds((prev) => ({ ...prev, [mealId]: !prev[mealId] }));
  };

  const openAddFoodDialog = (mealId: number, itemIndex: number, item: MealAnalysisItem) => {
    const grams = item.estimated_grams > 0 ? item.estimated_grams : 100;
    const per100 = item.per_100g ?? {
      kcal: round1((item.kcal * 100) / grams),
      protein_g: round1((item.protein_g * 100) / grams),
      carbs_g: round1((item.carbs_g * 100) / grams),
      fat_g: round1((item.fat_g * 100) / grams),
    };
    const defaultSource: Exclude<FoodSource, 'bedca'> =
      item.source === 'usda' || item.source === 'manual' || item.source === 'ai_inferred'
        ? item.source
        : item.usda_fdc_id
          ? 'usda'
          : 'ai_inferred';

    setFoodTarget({ mealId, itemIndex, item });
    setFoodNameEs(item.name || item.matched_name || '');
    setFoodNameEn(item.usda_description || item.usda_query || '');
    setFoodSource(defaultSource);
    setFoodKcal(String(round1(per100.kcal)));
    setFoodProtein(String(round1(per100.protein_g)));
    setFoodCarbs(String(round1(per100.carbs_g)));
    setFoodFat(String(round1(per100.fat_g)));
    setFoodError(null);
    foodDialogRef.current?.showModal();
  };

  const handleSaveFoodSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!foodTarget) return;
    setSavingFood(true);
    setFoodError(null);
    try {
      await createFood({
        name_es: foodNameEs.trim(),
        name_en: foodNameEn.trim(),
        source: foodSource,
        usda_fdc_id: foodTarget.item.usda_fdc_id ?? null,
        kcal_per_100g: Number(foodKcal) || 0,
        protein_per_100g: Number(foodProtein) || 0,
        carbs_per_100g: Number(foodCarbs) || 0,
        fat_per_100g: Number(foodFat) || 0,
        meal_id: foodTarget.mealId,
        item_index: foodTarget.itemIndex,
      });
      foodDialogRef.current?.close();
      setFoodTarget(null);
      await onFoodSaved();
    } catch (err) {
      setFoodError(err instanceof Error ? err.message : "Error desant l'aliment a la BBDD");
    } finally {
      setSavingFood(false);
    }
  };

  const handleDismissClick = async (mealId: number, itemIndex: number) => {
    const key = `${mealId}-${itemIndex}`;
    setDismissingKey(key);
    try {
      await onDismissFoodSuggestion(mealId, itemIndex);
    } finally {
      setDismissingKey(null);
    }
  };

  const handleQuickAISubmit = async (e: FormEvent) => {
    e.preventDefault();
    setAiError(null);
    setAnalyzing(true);
    try {
      const fd = new FormData();
      if (aiFile) fd.append('image', aiFile);
      if (aiText.trim()) fd.append('description', aiText.trim());
      fd.append('meal_type', aiMealType);
      fd.append('eaten_at', buildEatenAtRFC3339(selectedDate, aiTime));

      const created = await quickLogMeal(fd);
      await triggerMealAnalysis(created.id).catch(() => undefined);

      setAiFile(null);
      setAiText('');
      setAiMealType(suggestMealTypeForNow());
      setAiTime(currentTimeHHMM());
      setShowAIForm(false);
      await onAsyncMealLogged();
    } catch (err) {
      setAiError(err instanceof Error ? err.message : "Error registrant l'àpat");
    } finally {
      setAnalyzing(false);
    }
  };

  const handleRetryClick = async (id: number) => {
    setRetryingId(id);
    try {
      await onRetryMealAnalysis(id);
    } finally {
      setRetryingId(null);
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

      {/* Async AI Meal Logger */}
      {showAIForm && (
        <section className="space-y-3 rounded-2xl border border-emerald-500/40 bg-slate-900/80 p-4">
          <div>
            <h2 className="text-sm font-semibold text-white">Registrar i analitzar àpat amb IA</h2>
            <p className="mt-0.5 text-[11px] text-slate-400">
              L&apos;àpat es desa a l&apos;instant i les IAs + BBDD BEDCA calculen els macros en segon pla (sense esperar ni timeouts).
            </p>
          </div>

          {aiError && (
            <div role="alert" className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
              {aiError}
            </div>
          )}

          <form onSubmit={handleQuickAISubmit} className="space-y-3">
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label htmlFor="ai-meal-type" className="mb-1 block text-xs text-slate-400">Tipus d&apos;àpat</label>
                <select
                  id="ai-meal-type"
                  value={aiMealType}
                  onChange={(e) => setAiMealType(e.target.value as MealType)}
                  disabled={analyzing}
                  className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
                >
                  {MEAL_TYPE_ORDER.map((mt) => (
                    <option key={mt} value={mt}>{MEAL_TYPE_LABELS[mt]}</option>
                  ))}
                </select>
              </div>
              <div>
                <label htmlFor="ai-meal-time" className="mb-1 block text-xs text-slate-400">Hora</label>
                <input
                  id="ai-meal-time"
                  type="time"
                  required
                  value={aiTime}
                  onChange={(e) => setAiTime(e.target.value)}
                  disabled={analyzing}
                  className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
                />
              </div>
            </div>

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
                disabled={analyzing}
                placeholder="Ex: 180g arròs cuit, 220g pollastre planxa, verdura saltada"
                className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white placeholder:text-slate-500"
              />
            </div>

            <button
              type="submit"
              disabled={analyzing || aiPhotoProcessing || (!aiFile && !aiText.trim())}
              className="min-h-[44px] w-full rounded-xl bg-emerald-500 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
            >
              {analyzing ? 'Registrant àpat...' : 'Registrar i analitzar en segon pla'}
            </button>
          </form>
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
                  {group.map((m) => {
                    const status = m.analysis_status ?? 'completed';
                    const isPending = status === 'pending';
                    const isProcessing = status === 'processing';
                    const isFailed = status === 'failed';
                    const isActiveAnalysis = isPending || isProcessing;
                    const analysisItems = m.analysis_items ?? [];
                    const hasItems = analysisItems.length > 0;
                    const isExpanded = !!expandedMealIds[m.id];
                    const suggestedItems = analysisItems
                      .map((item, idx) => ({ item, idx }))
                      .filter(({ item }) => item.suggest_add_to_db === true);

                    return (
                      <li key={m.id} className="space-y-2 py-2.5">
                        <div className="flex items-start justify-between gap-3">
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

                              <div className="mt-1 flex flex-wrap items-center gap-1.5">
                                {isPending && (
                                  <span className="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-semibold text-amber-300 ring-1 ring-amber-500/30">
                                    <Loader2 className="h-3 w-3 animate-spin" aria-hidden="true" />
                                    Pendent d&apos;anàlisi IA
                                  </span>
                                )}
                                {isProcessing && (
                                  <span className="inline-flex items-center gap-1 rounded-full bg-sky-500/15 px-2 py-0.5 text-[10px] font-semibold text-sky-300 ring-1 ring-sky-500/30">
                                    <Loader2 className="h-3 w-3 animate-spin" aria-hidden="true" />
                                    Analitzant amb IA i BBDD BEDCA...
                                  </span>
                                )}
                                {isFailed && (
                                  <span className="inline-flex items-center gap-1 rounded-full bg-rose-500/15 px-2 py-0.5 text-[10px] font-semibold text-rose-300 ring-1 ring-rose-500/30">
                                    <AlertCircle className="h-3 w-3" aria-hidden="true" />
                                    Error anàlisi (reintent automàtic)
                                  </span>
                                )}
                                {status === 'completed' && m.analysis_log_id && (
                                  <Link
                                    to={`/ai-logs?log=${m.analysis_log_id}`}
                                    className="inline-flex items-center rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-semibold text-emerald-300 ring-1 ring-emerald-500/30 hover:bg-emerald-500/25"
                                  >
                                    Log IA
                                  </Link>
                                )}
                                {hasItems && (
                                  <button
                                    type="button"
                                    onClick={() => toggleExpandedMeal(m.id)}
                                    className="inline-flex items-center gap-1 rounded-full bg-slate-800 px-2 py-0.5 text-[10px] font-semibold text-slate-300 ring-1 ring-slate-700 hover:bg-slate-700/80"
                                  >
                                    {isExpanded ? (
                                      <ChevronUp className="h-3 w-3" aria-hidden="true" />
                                    ) : (
                                      <ChevronDown className="h-3 w-3" aria-hidden="true" />
                                    )}
                                    Ingredients ({analysisItems.length})
                                  </button>
                                )}
                              </div>

                              {isFailed && m.analysis_error && (
                                <p className="mt-1 line-clamp-2 text-[11px] text-rose-200/90">
                                  {m.analysis_error}
                                </p>
                              )}

                              <p className="mt-0.5 text-xs tabular-nums text-slate-400">
                                {toLocalTimeHHMM(m.eaten_at)} ·{' '}
                                {isActiveAnalysis ? (
                                  <span className="italic text-slate-400">Calculant macros amb IA i BBDD BEDCA...</span>
                                ) : (
                                  <>
                                    <strong className="text-slate-200">{m.kcal} kcal</strong> · P {m.protein_g}g · C{' '}
                                    {m.carbs_g}g · G {m.fat_g}g
                                  </>
                                )}
                              </p>
                            </div>
                          </div>

                          <div className="flex shrink-0 items-center gap-1.5">
                            {(isFailed || isPending) && (
                              <button
                                type="button"
                                disabled={retryingId === m.id}
                                onClick={() => void handleRetryClick(m.id)}
                                aria-label="Reintentar anàlisi IA"
                                title="Reintentar anàlisi IA"
                                className="flex h-9 w-9 items-center justify-center rounded-lg border border-amber-500/40 bg-amber-500/15 text-amber-300 hover:bg-amber-500/25 disabled:opacity-50"
                              >
                                {retryingId === m.id ? (
                                  <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                                ) : (
                                  <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
                                )}
                              </button>
                            )}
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
                        </div>

                        {suggestedItems.length > 0 && (
                          <div className="space-y-1.5">
                            {suggestedItems.map(({ item, idx }) => {
                              const originText = item.source === 'usda' ? 'USDA' : 'Inferit IA';
                              const dismissKey = `${m.id}-${idx}`;
                              return (
                                <div
                                  key={dismissKey}
                                  className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-amber-500/35 bg-amber-500/10 px-3 py-2 text-[11px] text-amber-100"
                                >
                                  <div className="flex min-w-0 items-center gap-1.5">
                                    <Database className="h-3.5 w-3.5 shrink-0 text-amber-300" aria-hidden="true" />
                                    <span className="min-w-0">
                                      «<strong>{item.name}</strong>» no era a la BBDD ({originText}) — Vols afegir-lo a la BBDD?
                                    </span>
                                  </div>
                                  <div className="flex shrink-0 items-center gap-1.5">
                                    <button
                                      type="button"
                                      onClick={() => openAddFoodDialog(m.id, idx, item)}
                                      className="min-h-[30px] rounded-lg bg-amber-400 px-2.5 text-[11px] font-semibold text-slate-950 hover:bg-amber-300"
                                    >
                                      Afegir a la BBDD
                                    </button>
                                    <button
                                      type="button"
                                      disabled={dismissingKey === dismissKey}
                                      onClick={() => void handleDismissClick(m.id, idx)}
                                      className="min-h-[30px] rounded-lg border border-amber-500/40 px-2.5 text-[11px] font-medium text-amber-200 hover:bg-amber-500/20 disabled:opacity-50"
                                    >
                                      No
                                    </button>
                                  </div>
                                </div>
                              );
                            })}
                          </div>
                        )}

                        {hasItems && isExpanded && (
                          <ul className="space-y-1.5 rounded-xl border border-slate-800 bg-slate-950/60 p-2.5">
                            {analysisItems.map((item, idx) => {
                              const badge = getOriginBadge(item);
                              const matched = item.matched_name && item.matched_name !== item.name
                                ? item.matched_name
                                : null;
                              return (
                                <li
                                  key={`${m.id}-item-${idx}`}
                                  className="flex flex-wrap items-start justify-between gap-2 border-b border-slate-800/70 pb-1.5 last:border-b-0 last:pb-0"
                                >
                                  <div className="min-w-0">
                                    <div className="flex flex-wrap items-center gap-1.5">
                                      <span className="text-xs font-medium text-slate-200">{item.name}</span>
                                      <span className="text-[11px] tabular-nums text-slate-400">
                                        {round1(item.estimated_grams)}g
                                      </span>
                                      <span
                                        className={`inline-flex items-center rounded-full px-1.5 py-0.5 text-[10px] font-semibold ring-1 ${badge.className}`}
                                      >
                                        {badge.label}
                                      </span>
                                    </div>
                                    {matched && (
                                      <p className="mt-0.5 text-[10px] text-slate-400">
                                        Coincidència: {matched}
                                      </p>
                                    )}
                                  </div>
                                  <p className="shrink-0 text-[11px] tabular-nums text-slate-300">
                                    <strong>{Math.round(item.kcal)}</strong> kcal · P {round1(item.protein_g)}g · C{' '}
                                    {round1(item.carbs_g)}g · G {round1(item.fat_g)}g
                                  </p>
                                </li>
                              );
                            })}
                          </ul>
                        )}
                      </li>
                    );
                  })}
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

      {/* Native Add Food to Local DB Dialog */}
      <dialog
        ref={foodDialogRef}
        className="m-auto w-full max-w-md rounded-2xl border border-slate-700 bg-slate-900 p-5 text-slate-100 backdrop:bg-black/70"
      >
        <form onSubmit={handleSaveFoodSubmit} className="space-y-3.5">
          <div>
            <h3 className="text-base font-semibold text-white">Afegir aliment a la BBDD</h3>
            <p className="mt-0.5 text-xs text-slate-400">
              Els valors són per cada 100g. L&apos;àpat quedarà enllaçat amb aquest aliment.
            </p>
          </div>

          {foodError && (
            <div role="alert" className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
              {foodError}
            </div>
          )}

          <div>
            <label htmlFor="food-name-es" className="mb-1 block text-xs text-slate-400">Nom (ES / CA)</label>
            <input
              id="food-name-es"
              type="text"
              required
              value={foodNameEs}
              onChange={(e) => setFoodNameEs(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>

          <div>
            <label htmlFor="food-name-en" className="mb-1 block text-xs text-slate-400">Nom en anglès (opcional)</label>
            <input
              id="food-name-en"
              type="text"
              value={foodNameEn}
              onChange={(e) => setFoodNameEn(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>

          <div>
            <label htmlFor="food-source" className="mb-1 block text-xs text-slate-400">Origen</label>
            <select
              id="food-source"
              value={foodSource}
              onChange={(e) => setFoodSource(e.target.value as Exclude<FoodSource, 'bedca'>)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            >
              <option value="usda">USDA</option>
              <option value="ai_inferred">Inferit IA</option>
              <option value="manual">Manual</option>
            </select>
          </div>

          <div className="grid grid-cols-2 gap-2.5">
            <div>
              <label htmlFor="food-kcal" className="mb-1 block text-xs text-slate-400">kcal / 100g</label>
              <input
                id="food-kcal"
                type="number"
                step="0.1"
                min={0}
                required
                value={foodKcal}
                onChange={(e) => setFoodKcal(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="food-prot" className="mb-1 block text-xs text-slate-400">Proteïna (g / 100g)</label>
              <input
                id="food-prot"
                type="number"
                step="0.1"
                min={0}
                required
                value={foodProtein}
                onChange={(e) => setFoodProtein(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="food-carbs" className="mb-1 block text-xs text-slate-400">Hidrats (g / 100g)</label>
              <input
                id="food-carbs"
                type="number"
                step="0.1"
                min={0}
                required
                value={foodCarbs}
                onChange={(e) => setFoodCarbs(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="food-fat" className="mb-1 block text-xs text-slate-400">Greixos (g / 100g)</label>
              <input
                id="food-fat"
                type="number"
                step="0.1"
                min={0}
                required
                value={foodFat}
                onChange={(e) => setFoodFat(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
          </div>

          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={() => foodDialogRef.current?.close()}
              className="min-h-[40px] rounded-xl border border-slate-700 px-3.5 text-sm text-slate-300"
            >
              Cancel·lar
            </button>
            <button
              type="submit"
              disabled={savingFood || !foodNameEs.trim()}
              className="min-h-[40px] rounded-xl bg-emerald-500 px-4 text-sm font-semibold text-slate-950 disabled:opacity-50"
            >
              {savingFood ? 'Desant...' : 'Desar a la BBDD'}
            </button>
          </div>
        </form>
      </dialog>
    </div>
  );
}
