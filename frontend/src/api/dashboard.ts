import { apiFetch } from './client';
import type { DashboardData } from '../types/api';

export function fetchDashboard(date?: string): Promise<DashboardData> {
  const qs = date ? `?date=${encodeURIComponent(date)}` : '';
  return apiFetch(`/api/dashboard${qs}`);
}
