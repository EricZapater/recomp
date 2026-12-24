import { apiFetch } from './client';
import type { OffDay } from '../types/api';

export interface UpsertOffDayPayload {
  date?: string;
  label?: string;
  skip_meals: boolean;
  skip_workouts: boolean;
}

export function listOffDays(from?: string, to?: string): Promise<OffDay[]> {
  const qs = new URLSearchParams();
  if (from) qs.set('from', from);
  if (to) qs.set('to', to);
  const q = qs.toString();
  return apiFetch(`/api/off-days${q ? `?${q}` : ''}`);
}

export function upsertOffDay(dateStr: string, payload: UpsertOffDayPayload): Promise<OffDay> {
  return apiFetch(`/api/off-days/${encodeURIComponent(dateStr)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function bulkUpsertOffDays(days: UpsertOffDayPayload[]): Promise<OffDay[]> {
  return apiFetch('/api/off-days/bulk', {
    method: 'POST',
    body: JSON.stringify({ days }),
  });
}

export function deleteOffDay(dateStr: string): Promise<{ ok: boolean }> {
  return apiFetch(`/api/off-days/${encodeURIComponent(dateStr)}`, {
    method: 'DELETE',
  });
}
