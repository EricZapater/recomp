import type { MealType } from '../types/api';

export const MEAL_TYPE_LABELS: Record<MealType, string> = {
  breakfast: 'Esmorzar',
  lunch: 'Dinar',
  snack: 'Berenar',
  dinner: 'Sopar',
  other: 'Altres',
};

export const MEAL_TYPE_ORDER: MealType[] = ['breakfast', 'lunch', 'snack', 'dinner', 'other'];

export function getTodayLocalISO(): string {
  const now = new Date();
  const y = now.getFullYear();
  const m = String(now.getMonth() + 1).padStart(2, '0');
  const d = String(now.getDate()).padStart(2, '0');
  return `${y}-${m}-${d}`;
}

export function shiftISODate(dateStr: string, deltaDays: number): string {
  const [y, m, d] = dateStr.split('-').map(Number);
  const dt = new Date(y, m - 1, d + deltaDays);
  const yy = dt.getFullYear();
  const mm = String(dt.getMonth() + 1).padStart(2, '0');
  const dd = String(dt.getDate()).padStart(2, '0');
  return `${yy}-${mm}-${dd}`;
}

export function formatDateCatalan(dateStr: string): string {
  const [y, m, d] = dateStr.split('-').map(Number);
  const dt = new Date(y, m - 1, d);
  const today = getTodayLocalISO();
  if (dateStr === today) {
    return `Avui · ${dt.toLocaleDateString('ca-ES', { day: 'numeric', month: 'short' })}`;
  }
  if (dateStr === shiftISODate(today, -1)) {
    return `Ahir · ${dt.toLocaleDateString('ca-ES', { day: 'numeric', month: 'short' })}`;
  }
  return dt.toLocaleDateString('ca-ES', { weekday: 'short', day: 'numeric', month: 'short' });
}

export function currentTimeHHMM(): string {
  const now = new Date();
  return `${String(now.getHours()).padStart(2, '0')}:${String(now.getMinutes()).padStart(2, '0')}`;
}

export function toLocalTimeHHMM(isoTimestamp: string): string {
  const dt = new Date(isoTimestamp);
  return `${String(dt.getHours()).padStart(2, '0')}:${String(dt.getMinutes()).padStart(2, '0')}`;
}

export function buildEatenAtRFC3339(dateStr: string, timeHHMM: string): string {
  const [y, m, d] = dateStr.split('-').map(Number);
  const [hh, mm] = (timeHHMM || '12:00').split(':').map(Number);
  const dt = new Date(y, m - 1, d, hh || 0, mm || 0, 0);
  return dt.toISOString();
}

export function suggestMealTypeForNow(): MealType {
  const h = new Date().getHours();
  if (h < 11) return 'breakfast';
  if (h <= 15) return 'lunch';
  if (h <= 19) return 'snack';
  return 'dinner';
}
