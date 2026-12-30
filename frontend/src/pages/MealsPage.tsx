import { useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
import {
  createCarbEquivalent,
  createMeal,
  createMealTemplate,
  deleteCarbEquivalent,
  deleteMeal,
  deleteMealTemplate,
  dismissMealFoodSuggestion,
  listCarbEquivalents,
  listMealsByDate,
  listMealTemplates,
  listRecentMeals,
  triggerMealAnalysis,
  updateCarbEquivalent,
  updateMeal,
  updateMealTemplate,
} from '../api/nutrition';
import { listOffDays } from '../api/offDays';
import { fetchSettings, importDefaults } from '../api/settings';
import { DateNavigator } from '../components/DateNavigator';
import { MealsDiaryTab } from '../components/nutrition/MealsDiaryTab';
import { NutritionPlanTab } from '../components/nutrition/NutritionPlanTab';
import type {
  ApplyNutritionPlanResult,
  CarbEquivalent,
  CarbPayload,
  CreateMealPayload,
  MacroTotals,
  Meal,
  MealTemplate,
  OffDay,
  RecentMeal,
  TemplatePayload,
  UpdateMealPayload,
  UserSettings,
} from '../types/api';
import { buildEatenAtRFC3339, currentTimeHHMM, getTodayLocalISO } from '../utils/dates';

type TabKey = 'diary' | 'plan';

export function MealsPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const selectedDate = searchParams.get('date') || getTodayLocalISO();
  const initialTab: TabKey = searchParams.get('tab') === 'plan' ? 'plan' : 'diary';

  const [tab, setTab] = useState<TabKey>(initialTab);
  const [settings, setSettings] = useState<UserSettings | null>(null);
  const [meals, setMeals] = useState<Meal[]>([]);
  const [totals, setTotals] = useState<MacroTotals>({ kcal: 0, protein_g: 0, carbs_g: 0, fat_g: 0 });
  const [recentMeals, setRecentMeals] = useState<RecentMeal[]>([]);
  const [templates, setTemplates] = useState<MealTemplate[]>([]);
  const [equivalents, setEquivalents] = useState<CarbEquivalent[]>([]);
  const [offDay, setOffDay] = useState<OffDay | null>(null);
  const [loading, setLoading] = useState(true);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  const handleDateChange = (nextDate: string) => {
    setSearchParams({ date: nextDate });
  };

  const loadDayData = useCallback(async (dateStr: string) => {
    const [dailyRes, recentRes, offRes] = await Promise.all([
      listMealsByDate(dateStr),
      listRecentMeals(15, 20),
      listOffDays(dateStr, dateStr).catch(() => [] as OffDay[]),
    ]);
    setMeals(dailyRes.meals);
    setTotals(dailyRes.totals);
    setRecentMeals(recentRes);
    setOffDay(offRes[0] ?? null);
  }, []);

  const loadReferences = useCallback(async () => {
    const [s, tpls, carbs] = await Promise.all([
      fetchSettings(),
      listMealTemplates('all', false),
      listCarbEquivalents(),
    ]);
    setSettings(s);
    setTemplates(tpls);
    setEquivalents(carbs);
  }, []);

  useEffect(() => {
    let active = true;
    setLoading(true);
    Promise.all([loadDayData(selectedDate), loadReferences()])
      .catch((err) => {
        if (!active) return;
        setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error carregant nutrició' });
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [selectedDate, loadDayData, loadReferences]);

  useEffect(() => {
    const hasActivePending = meals.some(
      (m) => m.analysis_status === 'pending' || m.analysis_status === 'processing',
    );
    const hasFailedToday =
      selectedDate === getTodayLocalISO() &&
      meals.some((m) => m.analysis_status === 'failed');

    if (!hasActivePending && !hasFailedToday) {
      return;
    }

    const intervalMs = hasActivePending ? 4000 : 15000;
    const timer = window.setInterval(() => {
      if (document.visibilityState !== 'visible') return;
      listMealsByDate(selectedDate)
        .then((dailyRes) => {
          setMeals(dailyRes.meals);
          setTotals(dailyRes.totals);
        })
        .catch(() => {
          // ignore transient polling errors
        });
    }, intervalMs);

    return () => {
      window.clearInterval(timer);
    };
  }, [meals, selectedDate]);

  const handleCreateMeal = async (payload: CreateMealPayload) => {
    setFeedback(null);
    await createMeal(payload);
    await loadDayData(selectedDate);
    setFeedback({ type: 'ok', text: 'Àpat registrat correctament.' });
  };

  const handleAsyncMealLogged = async () => {
    setFeedback(null);
    await loadDayData(selectedDate);
    setFeedback({
      type: 'ok',
      text: "Àpat registrat! S'està analitzant amb IA i BBDD BEDCA en segon pla...",
    });
  };

  const handleRetryMealAnalysis = async (id: number) => {
    setFeedback(null);
    try {
      await triggerMealAnalysis(id);
      await loadDayData(selectedDate);
      setFeedback({
        type: 'ok',
        text: 'Reintentant anàlisi IA i BBDD BEDCA en segon pla...',
      });
    } catch (err) {
      setFeedback({
        type: 'err',
        text: err instanceof Error ? err.message : "No s'ha pogut reintentar l'anàlisi",
      });
    }
  };

  const handleFoodSaved = async () => {
    setFeedback(null);
    await loadDayData(selectedDate);
    setFeedback({ type: 'ok', text: 'Aliment afegit a la BBDD local.' });
  };

  const handleDismissFoodSuggestion = async (mealId: number, itemIndex: number) => {
    setFeedback(null);
    try {
      await dismissMealFoodSuggestion(mealId, itemIndex);
      await loadDayData(selectedDate);
    } catch (err) {
      setFeedback({
        type: 'err',
        text: err instanceof Error ? err.message : "No s'ha pogut descartar la suggerència",
      });
    }
  };

  const handleUpdateMeal = async (id: number, payload: UpdateMealPayload) => {
    setFeedback(null);
    await updateMeal(id, payload);
    await loadDayData(selectedDate);
    setFeedback({ type: 'ok', text: 'Àpat actualitzat.' });
  };

  const handleDeleteMeal = async (id: number) => {
    setFeedback(null);
    await deleteMeal(id);
    await loadDayData(selectedDate);
  };

  const handleLogTemplate = async (tpl: MealTemplate) => {
    setFeedback(null);
    await createMeal({
      eaten_at: buildEatenAtRFC3339(selectedDate, currentTimeHHMM()),
      meal_type: tpl.meal_type,
      template_id: tpl.id,
    });
    await loadDayData(selectedDate);
    setFeedback({ type: 'ok', text: `"${tpl.name}" afegit al diari.` });
    setTab('diary');
  };

  const handleCreateTemplate = async (payload: TemplatePayload) => {
    await createMealTemplate(payload);
    setTemplates(await listMealTemplates('all', false));
    setFeedback({ type: 'ok', text: 'Plantilla creada.' });
  };

  const handleUpdateTemplate = async (id: number, payload: TemplatePayload) => {
    await updateMealTemplate(id, payload);
    setTemplates(await listMealTemplates('all', false));
    setFeedback({ type: 'ok', text: 'Plantilla actualitzada.' });
  };

  const handleDeleteTemplate = async (id: number) => {
    await deleteMealTemplate(id);
    setTemplates(await listMealTemplates('all', false));
  };

  const handleCreateCarb = async (payload: CarbPayload) => {
    await createCarbEquivalent(payload);
    setEquivalents(await listCarbEquivalents());
    setFeedback({ type: 'ok', text: 'Equivalència afegida.' });
  };

  const handleUpdateCarb = async (id: number, payload: CarbPayload) => {
    await updateCarbEquivalent(id, payload);
    setEquivalents(await listCarbEquivalents());
    setFeedback({ type: 'ok', text: 'Equivalència actualitzada.' });
  };

  const handleDeleteCarb = async (id: number) => {
    await deleteCarbEquivalent(id);
    setEquivalents(await listCarbEquivalents());
  };

  const handleImportNutritionDefaults = async () => {
    setFeedback(null);
    const res = await importDefaults({ meals: true, carbs: true, workouts: false, replace: false });
    await loadReferences();
    setFeedback({
      type: 'ok',
      text: `Importades ${res.meals_inserted} plantilles i ${res.carbs_inserted} equivalències.`,
    });
  };

  const handleNutritionPlanImported = async (res: ApplyNutritionPlanResult) => {
    await loadReferences();
    setFeedback({
      type: 'ok',
      text: `Pauta aplicada: ${res.templates_inserted} plantilles i ${res.carbs_inserted} equivalències importades${res.settings_updated ? ' (objectius/pautes actualitzats)' : ''}.`,
    });
  };

  const remKcal = (settings?.kcal_target ?? 2100) - totals.kcal;
  const remProt = Math.round(((settings?.protein_g_target ?? 180) - totals.protein_g) * 10) / 10;
  const remCarbs = Math.round(((settings?.carbs_g_target ?? 185) - totals.carbs_g) * 10) / 10;
  const remFat = Math.round(((settings?.fat_g_target ?? 70) - totals.fat_g) * 10) / 10;

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-semibold text-white">Nutrició</h1>
        <span className="text-xs tabular-nums text-slate-400">
          {totals.kcal} / {settings?.kcal_target ?? 2100} kcal
        </span>
      </div>

      <DateNavigator date={selectedDate} onChange={handleDateChange} />

      {offDay?.skip_meals && (
        <div className="rounded-2xl border border-amber-500/40 bg-amber-500/10 px-4 py-2.5 text-xs text-amber-100">
          <strong className="text-amber-200">
            {offDay.label ? `Dia lliure (${offDay.label}):` : 'Dia lliure:'}
          </strong>{' '}
          no cal reportar àpats avui ni hi ha penalitzacions. Si registres menjar, compta com a extra (+15 XP).
        </div>
      )}

      {/* Compact remaining macros bar */}
      <div className="grid grid-cols-4 gap-2 rounded-2xl border border-slate-800 bg-slate-900/70 p-3 text-center tabular-nums">
        <div>
          <p className="text-[10px] uppercase text-slate-400">Restant</p>
          <p className={`text-sm font-bold ${remKcal < 0 ? 'text-amber-300' : 'text-white'}`}>
            {remKcal} <span className="text-[10px] font-normal">kcal</span>
          </p>
        </div>
        <div>
          <p className="text-[10px] uppercase text-slate-400">Prot</p>
          <p className={`text-sm font-bold ${remProt < 0 ? 'text-amber-300' : 'text-emerald-300'}`}>{remProt}g</p>
        </div>
        <div>
          <p className="text-[10px] uppercase text-slate-400">Carbs</p>
          <p className={`text-sm font-bold ${remCarbs < 0 ? 'text-amber-300' : 'text-sky-300'}`}>{remCarbs}g</p>
        </div>
        <div>
          <p className="text-[10px] uppercase text-slate-400">Greix</p>
          <p className={`text-sm font-bold ${remFat < 0 ? 'text-amber-300' : 'text-violet-300'}`}>{remFat}g</p>
        </div>
      </div>

      {/* Sub-tabs */}
      <div role="tablist" className="grid grid-cols-2 gap-1.5 rounded-2xl border border-slate-800 bg-slate-900/50 p-1">
        {(
          [
            { key: 'diary', label: 'Diari' },
            { key: 'plan', label: `Pauta (${templates.length})` },
          ] as const
        ).map((item) => (
          <button
            key={item.key}
            role="tab"
            type="button"
            aria-selected={tab === item.key}
            onClick={() => setTab(item.key)}
            className={`min-h-[38px] rounded-xl px-2 text-xs font-semibold transition ${
              tab === item.key
                ? 'bg-slate-800 text-white shadow'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            {item.label}
          </button>
        ))}
      </div>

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

      {loading ? (
        <div className="h-44 animate-pulse rounded-2xl bg-slate-900" />
      ) : tab === 'diary' ? (
        <MealsDiaryTab
          selectedDate={selectedDate}
          meals={meals}
          recentMeals={recentMeals}
          onCreateMeal={handleCreateMeal}
          onAsyncMealLogged={handleAsyncMealLogged}
          onRetryMealAnalysis={handleRetryMealAnalysis}
          onUpdateMeal={handleUpdateMeal}
          onDeleteMeal={handleDeleteMeal}
          onFoodSaved={handleFoodSaved}
          onDismissFoodSuggestion={handleDismissFoodSuggestion}
          onSwitchToTemplates={() => setTab('plan')}
        />
      ) : (
        <NutritionPlanTab
          settings={settings}
          templates={templates}
          equivalents={equivalents}
          onSettingsUpdated={(updated) => setSettings(updated)}
          onLogTemplate={handleLogTemplate}
          onCreateTemplate={handleCreateTemplate}
          onUpdateTemplate={handleUpdateTemplate}
          onDeleteTemplate={handleDeleteTemplate}
          onCreateCarb={handleCreateCarb}
          onUpdateCarb={handleUpdateCarb}
          onDeleteCarb={handleDeleteCarb}
          onImportDefaults={handleImportNutritionDefaults}
          onPlanImported={handleNutritionPlanImported}
        />
      )}
    </div>
  );
}
