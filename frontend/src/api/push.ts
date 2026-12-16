import { apiFetch } from './client';

export interface PushStatus {
  vapid_configured: boolean;
  subscriptions_count: number;
}

export interface PushSubscribePayload {
  endpoint: string;
  keys: {
    p256dh: string;
    auth: string;
  };
}

export async function fetchVapidKey(): Promise<string> {
  const res = await apiFetch<{ public_key: string }>('/api/push/vapid-key');
  return res.public_key;
}

export function fetchPushStatus(): Promise<PushStatus> {
  return apiFetch<PushStatus>('/api/push/status');
}

export function subscribePush(payload: PushSubscribePayload): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>('/api/push/subscribe', {
    method: 'POST',
    body: JSON.stringify(payload),
  });
}

export function unsubscribePush(endpoint: string): Promise<{ ok: boolean }> {
  return apiFetch<{ ok: boolean }>('/api/push/subscribe', {
    method: 'DELETE',
    body: JSON.stringify({ endpoint }),
  });
}

export function sendTestPush(): Promise<{ sent: number; failed: number }> {
  return apiFetch<{ sent: number; failed: number }>('/api/push/test', {
    method: 'POST',
  });
}
