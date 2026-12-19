import { apiFetch } from './client';
import type {
  AIConsensusLog,
  AIConsensusLogsResponse,
  AIConsensusTaskType,
} from '../types/api';

export function listAIConsensusLogs(
  taskType: AIConsensusTaskType | '' = '',
  limit = 30,
  offset = 0,
): Promise<AIConsensusLogsResponse> {
  const params = new URLSearchParams();
  if (taskType) params.set('task_type', taskType);
  params.set('limit', String(limit));
  params.set('offset', String(offset));
  return apiFetch(`/api/ai/consensus-logs?${params.toString()}`);
}

export function getAIConsensusLog(id: number): Promise<AIConsensusLog> {
  return apiFetch(`/api/ai/consensus-logs/${id}`);
}

export function deleteAIConsensusLog(id: number): Promise<{ ok: boolean }> {
  return apiFetch(`/api/ai/consensus-logs/${id}`, {
    method: 'DELETE',
  });
}
