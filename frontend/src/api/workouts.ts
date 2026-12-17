import { apiFetch } from './client';
import type {
  DailyActivity,
  DayOfWeek,
  HevyRoutineSummary,
  ImportHevyRoutineAssignment,
  SyncGarminResult,
  SyncHevyResult,
  UpsertPlanDayPayload,
  Workout,
  WorkoutPlanDay,
  WorkoutSource,
} from '../types/api';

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
