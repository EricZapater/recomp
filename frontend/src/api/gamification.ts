import { apiFetch } from './client';
import type {
  GamificationOverview,
  LeaderboardResponse,
  Reward,
  RewardPayload,
} from '../types/api';

export function fetchGamificationOverview(): Promise<GamificationOverview> {
  return apiFetch('/api/gamification');
}

export function fetchLeaderboard(): Promise<LeaderboardResponse> {
  return apiFetch('/api/gamification/leaderboard');
}

export function updateLeaderboardPrefs(optIn: boolean, alias: string): Promise<LeaderboardResponse> {
  return apiFetch('/api/gamification/leaderboard/preferences', {
    method: 'PUT',
    body: JSON.stringify({ opt_in: optIn, alias }),
  });
}

export function recalculateGamification(): Promise<GamificationOverview> {
  return apiFetch('/api/gamification/recalculate', {
    method: 'POST',
  });
}

export function activateFlexDay(): Promise<GamificationOverview> {
  return apiFetch('/api/gamification/flex-day', {
    method: 'POST',
  });
}

export function createReward(payload: RewardPayload): Promise<Reward> {
  return apiFetch('/api/gamification/rewards', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function updateReward(id: number, payload: RewardPayload): Promise<Reward> {
  return apiFetch(`/api/gamification/rewards/${id}`, {
    method: 'PUT',
    body: JSON.stringify(payload),
  });
}

export function deleteReward(id: number): Promise<{ ok: boolean }> {
  return apiFetch(`/api/gamification/rewards/${id}`, {
    method: 'DELETE',
  });
}

export function redeemReward(id: number): Promise<GamificationOverview> {
  return apiFetch(`/api/gamification/rewards/${id}/redeem`, {
    method: 'POST',
  });
}
