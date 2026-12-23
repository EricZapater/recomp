import { apiFetch } from './client';
import type {
  BodyAnalyzeResponse,
  BodyMetric,
  BodyMetricsResponse,
  BodyTapeMeasurements,
  HevyBodyImportResult,
} from '../types/api';

export function fetchBodyMetrics(limit = 90): Promise<BodyMetricsResponse> {
  return apiFetch(`/api/body-metrics?limit=${limit}`);
}

export function upsertBodyMetric(
  dateStr: string,
  payload: {
    weight_kg?: number | null;
    waist_cm?: number | null;
    body_fat_est_pct?: number | null;
    body_fat_range?: string | null;
    measurements?: BodyTapeMeasurements;
    replace_measurements?: boolean;
    notes?: string | null;
    sync_to_hevy?: boolean;
  },
): Promise<BodyMetric> {
  return apiFetch(`/api/body-metrics/${encodeURIComponent(dateStr)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function syncBodyMetricToHevy(dateStr: string): Promise<BodyMetric> {
  return apiFetch(`/api/body-metrics/${encodeURIComponent(dateStr)}/sync-hevy`, {
    method: 'POST',
  });
}

export function importBodyMetricsFromHevy(): Promise<HevyBodyImportResult> {
  return apiFetch('/api/body-metrics/import-hevy', {
    method: 'POST',
  });
}

export function deleteBodyMetric(dateStr: string): Promise<{ ok: boolean }> {
  return apiFetch(`/api/body-metrics/${encodeURIComponent(dateStr)}`, {
    method: 'DELETE',
  });
}

export function deleteBodyPhoto(dateStr: string, side: 'front' | 'side'): Promise<{ ok: boolean }> {
  return apiFetch(`/api/body-metrics/${encodeURIComponent(dateStr)}/photo/${side}`, {
    method: 'DELETE',
  });
}

export function analyzeBodyProgress(formData: FormData): Promise<BodyAnalyzeResponse> {
  return apiFetch('/api/body-metrics/analyze', {
    method: 'POST',
    body: formData,
  });
}
