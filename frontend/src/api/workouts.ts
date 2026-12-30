import { apiFetch } from './client';
import type {
  CreateManualWorkoutPayload,
  DailyActivity,
  DayOfWeek,
  HealthConnectTokenResponse,
  HealthIngestResult,
  HevyDiscoveryResponse,
  HevyRoutineSummary,
  ImportHevyRoutineAssignment,
  SaveWorkoutPlanConfigPayload,
  SyncAllResult,
  SyncCorosResult,
  SyncGarminResult,
  SyncHevyResult,
  UpsertDailyActivityPayload,
  UpsertPlanDayPayload,
  Workout,
  WorkoutCategory,
  WorkoutPlanDay,
  WorkoutSource,
} from '../types/api';

export function syncAllIntegrations(days?: number): Promise<SyncAllResult> {
  return apiFetch('/api/sync/all', {
    method: 'POST',
    body: JSON.stringify(days ? { days } : {}),
  });
}

export function syncHevy(days?: number): Promise<SyncHevyResult> {
  return apiFetch('/api/sync/hevy', {
    method: 'POST',
    body: JSON.stringify(days ? { days } : {}),
  });
}

export function syncGarmin(days = 3): Promise<SyncGarminResult> {
  return apiFetch('/api/sync/garmin', {
    method: 'POST',
    body: JSON.stringify({ days }),
  });
}

export function submitGarminMFA(mfaCode: string): Promise<SyncGarminResult> {
  return apiFetch('/api/sync/garmin/mfa', {
    method: 'POST',
    body: JSON.stringify({ mfa_code: mfaCode }),
  });
}

export async function listWorkouts(days = 30, source: WorkoutSource | 'all' = 'all'): Promise<Workout[]> {
  const params = new URLSearchParams({ days: String(days) });
  if (source !== 'all') params.set('source', source);
  const res = await apiFetch<{ workouts: Workout[] }>(`/api/workouts?${params.toString()}`);
  return res.workouts;
}

export async function listDailyActivity(days = 14): Promise<DailyActivity[]> {
  const res = await apiFetch<{ activity: DailyActivity[] }>(`/api/daily-activity?days=${days}`);
  return res.activity;
}

export async function listWorkoutPlan(): Promise<WorkoutPlanDay[]> {
  const res = await apiFetch<{ plan: WorkoutPlanDay[] }>('/api/workout-plan');
  return res.plan;
}

export function upsertWorkoutPlanDay(day: DayOfWeek, payload: UpsertPlanDayPayload): Promise<WorkoutPlanDay> {
  return apiFetch(`/api/workout-plan/${day}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function deleteWorkoutPlanDay(day: DayOfWeek): Promise<{ ok: boolean }> {
  return apiFetch(`/api/workout-plan/${day}`, {
    method: 'DELETE',
  });
}

export async function fetchHevyRoutines(): Promise<HevyRoutineSummary[]> {
  const res = await apiFetch<{ routines: HevyRoutineSummary[] }>('/api/workouts/hevy-routines');
  return res.routines;
}

export async function importHevyRoutines(assignments: ImportHevyRoutineAssignment[]): Promise<WorkoutPlanDay[]> {
  const res = await apiFetch<{ plan: WorkoutPlanDay[] }>('/api/workouts/hevy-routines/import', {
    method: 'POST',
    body: JSON.stringify({ assignments }),
  });
  return res.plan;
}

export function discoverHevySources(): Promise<HevyDiscoveryResponse> {
  return apiFetch('/api/workouts/hevy-sources');
}

export function getWorkoutPlanConfig(): Promise<HevyDiscoveryResponse> {
  return apiFetch('/api/workout-plan/config');
}

export function saveWorkoutPlanConfig(payload: SaveWorkoutPlanConfigPayload): Promise<HevyDiscoveryResponse> {
  return apiFetch('/api/workout-plan/config', {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function selectRotationSession(payload: { routine_id?: string; advance?: boolean }): Promise<HevyDiscoveryResponse> {
  return apiFetch('/api/workout-plan/rotation/select', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function startCorosOAuth(): Promise<{ authorize_url: string }> {
  return apiFetch('/api/integrations/coros/connect', { method: 'POST' });
}

export function disconnectCoros(): Promise<{ ok: boolean }> {
  return apiFetch('/api/integrations/coros', { method: 'DELETE' });
}

export function syncCoros(days = 7): Promise<SyncCorosResult> {
  return apiFetch('/api/sync/coros', {
    method: 'POST',
    body: JSON.stringify({ days }),
  });
}

export function fetchHealthConnectToken(): Promise<HealthConnectTokenResponse> {
  return apiFetch('/api/integrations/health-connect/token');
}

export function regenerateHealthConnectToken(): Promise<HealthConnectTokenResponse> {
  return apiFetch('/api/integrations/health-connect/token', { method: 'POST' });
}

export function revokeHealthConnectToken(): Promise<{ ok: boolean }> {
  return apiFetch('/api/integrations/health-connect/token', { method: 'DELETE' });
}

export function importHealthConnectFile(file: File): Promise<HealthIngestResult> {
  const form = new FormData();
  form.append('file', file);
  return apiFetch('/api/sync/health-connect/import', {
    method: 'POST',
    body: form,
  });
}

export function createManualWorkout(payload: CreateManualWorkoutPayload): Promise<Workout> {
  return apiFetch('/api/workouts/manual', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function deleteManualWorkout(id: number): Promise<{ ok: boolean }> {
  return apiFetch(`/api/workouts/${id}`, {
    method: 'DELETE',
  });
}

export function updateWorkoutCategory(id: number, category: WorkoutCategory): Promise<Workout> {
  return apiFetch(`/api/workouts/${id}/category`, {
    method: 'PATCH',
    body: JSON.stringify({ category }),
  });
}

export function upsertDailyActivity(date: string, payload: UpsertDailyActivityPayload): Promise<DailyActivity> {
  return apiFetch(`/api/daily-activity/${encodeURIComponent(date)}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}
