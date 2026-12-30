import { apiFetch } from './client';
import type {
  AnalyzeMealResponse,
  ApplyNutritionPlanPayload,
  ApplyNutritionPlanResult,
  CarbEquivalent,
  CarbPayload,
  CreateFoodPayload,
  CreateMealPayload,
  DailyMealsResponse,
  FoodItem,
  FoodSource,
  Meal,
  MealTemplate,
  MealType,
  ParseNutritionPlanResponse,
  RecentMeal,
  TemplatePayload,
  UpdateMealPayload,
} from '../types/api';

export async function listMealTemplates(mealType: MealType | 'all' = 'all', includeInactive = false): Promise<MealTemplate[]> {
  const params = new URLSearchParams();
  if (mealType !== 'all') params.set('meal_type', mealType);
  if (includeInactive) params.set('include_inactive', 'true');
  const qs = params.toString() ? `?${params.toString()}` : '';
  const res = await apiFetch<{ templates: MealTemplate[] }>(`/api/meal-templates${qs}`);
  return res.templates;
}

export function createMealTemplate(payload: TemplatePayload): Promise<MealTemplate> {
  return apiFetch('/api/meal-templates', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function updateMealTemplate(id: number, payload: TemplatePayload): Promise<MealTemplate> {
  return apiFetch(`/api/meal-templates/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function deleteMealTemplate(id: number): Promise<{ ok: boolean }> {
  return apiFetch(`/api/meal-templates/${id}`, {
    method: 'DELETE',
  });
}

export async function listCarbEquivalents(): Promise<CarbEquivalent[]> {
  const res = await apiFetch<{ equivalents: CarbEquivalent[] }>('/api/carb-equivalents');
  return res.equivalents;
}

export function createCarbEquivalent(payload: CarbPayload): Promise<CarbEquivalent> {
  return apiFetch('/api/carb-equivalents', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function updateCarbEquivalent(id: number, payload: CarbPayload): Promise<CarbEquivalent> {
  return apiFetch(`/api/carb-equivalents/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function deleteCarbEquivalent(id: number): Promise<{ ok: boolean }> {
  return apiFetch(`/api/carb-equivalents/${id}`, {
    method: 'DELETE',
  });
}

export function listMealsByDate(date?: string): Promise<DailyMealsResponse> {
  const qs = date ? `?date=${encodeURIComponent(date)}` : '';
  return apiFetch(`/api/meals${qs}`);
}

export async function listRecentMeals(days = 15, limit = 20): Promise<RecentMeal[]> {
  const res = await apiFetch<{ meals: RecentMeal[] }>(`/api/meals/recent?days=${days}&limit=${limit}`);
  return res.meals;
}

export function createMeal(payload: CreateMealPayload): Promise<Meal> {
  return apiFetch('/api/meals', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function quickLogMeal(formData: FormData): Promise<Meal> {
  return apiFetch('/api/meals/quick-log', {
    method: 'POST',
    body: formData,
  });
}

export function triggerMealAnalysis(id: number): Promise<Meal> {
  return apiFetch(`/api/meals/${id}/analyze`, {
    method: 'POST',
  });
}

export function analyzeMeal(formData: FormData): Promise<AnalyzeMealResponse> {
  return apiFetch('/api/meals/analyze', {
    method: 'POST',
    body: formData,
  });
}

export function updateMeal(id: number, payload: UpdateMealPayload): Promise<Meal> {
  return apiFetch(`/api/meals/${id}`, {
    method: 'PATCH',
    body: JSON.stringify(payload),
  });
}

export function deleteMeal(id: number): Promise<{ ok: boolean }> {
  return apiFetch(`/api/meals/${id}`, {
    method: 'DELETE',
  });
}

export function parseNutritionPlan(formData: FormData): Promise<ParseNutritionPlanResponse> {
  return apiFetch('/api/nutrition/import-plan/parse', {
    method: 'POST',
    body: formData,
  });
}

export function applyNutritionPlan(payload: ApplyNutritionPlanPayload): Promise<ApplyNutritionPlanResult> {
  return apiFetch('/api/nutrition/import-plan/apply', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function listFoods(q = '', source: FoodSource | 'all' = 'all', limit = 40): Promise<FoodItem[]> {
  const params = new URLSearchParams();
  if (q.trim()) params.set('q', q.trim());
  if (source !== 'all') params.set('source', source);
  params.set('limit', String(limit));
  return apiFetch(`/api/foods?${params.toString()}`);
}

export function createFood(payload: CreateFoodPayload): Promise<FoodItem> {
  return apiFetch('/api/foods', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function deleteFood(id: number): Promise<{ ok: boolean }> {
  return apiFetch(`/api/foods/${id}`, {
    method: 'DELETE',
  });
}

export function dismissMealFoodSuggestion(mealId: number, itemIndex: number): Promise<{ ok: boolean }> {
  return apiFetch(`/api/meals/${mealId}/items/${itemIndex}/dismiss-food`, {
    method: 'POST',
  });
}
