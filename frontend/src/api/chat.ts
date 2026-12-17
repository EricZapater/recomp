import { apiFetch, apiFetchResponse } from './client';
import type { ChatMessage, ChatSession } from '../types/api';

export async function listChatSessions(): Promise<ChatSession[]> {
  const res = await apiFetch<{ sessions: ChatSession[] }>('/api/chat/sessions');
  return res.sessions;
}

export function createChatSession(title = 'Nova conversa'): Promise<ChatSession> {
  return apiFetch('/api/chat/sessions', {
    method: 'POST',
    body: JSON.stringify({ title }),
  });
}

export function deleteChatSession(sessionId: string): Promise<{ ok: boolean }> {
  return apiFetch(`/api/chat/sessions/${encodeURIComponent(sessionId)}`, {
    method: 'DELETE',
  });
}

export async function listChatMessages(sessionId: string): Promise<ChatMessage[]> {
  const res = await apiFetch<{ messages: ChatMessage[] }>(
    `/api/chat/sessions/${encodeURIComponent(sessionId)}/messages`,
  );
  return res.messages;
}

export interface MorningBriefingResponse {
  session: ChatSession;
  messages: ChatMessage[];
  sync_notes: string[];
  errors?: string[];
}

export function triggerMorningBriefing(sendPush = true): Promise<MorningBriefingResponse> {
  return apiFetch('/api/chat/morning-briefing', {
    method: 'POST',
    body: JSON.stringify({ send_push: sendPush }),
  });
}

export interface ProviderEventBase {
  provider: string;
  provider_label: string;
}

export interface StreamChatCallbacks {
  onProviderStart?: (ev: ProviderEventBase) => void;
  onToolStart?: (ev: ProviderEventBase & { name: string; label: string }) => void;
  onToolEnd?: (ev: ProviderEventBase & { name: string; label: string; ok: boolean }) => void;
  onDelta?: (ev: ProviderEventBase & { text: string }) => void;
  onProviderDone?: (ev: ProviderEventBase & { message: ChatMessage; session_title: string }) => void;
  onProviderError?: (ev: ProviderEventBase & { error: string }) => void;
  onDone?: (ev: { session_title: string; messages?: ChatMessage[]; message?: ChatMessage }) => void;
  onError?: (message: string) => void;
}

export async function streamChatMessage(
  sessionId: string,
  content: string,
  callbacks: StreamChatCallbacks,
  options?: { retry?: boolean; provider?: string },
): Promise<void> {
  const resp = await apiFetchResponse(`/api/chat/sessions/${encodeURIComponent(sessionId)}/messages`, {
    method: 'POST',
    headers: { Accept: 'text/event-stream' },
    body: JSON.stringify({
      content,
      retry: Boolean(options?.retry),
      provider: options?.provider ?? '',
    }),
  });

  if (!resp.body) {
    throw new Error('El navegador no suporta streaming SSE');
  }

  const reader = resp.body.getReader();
  const decoder = new TextDecoder('utf-8');
  let buffer = '';

  const dispatchEvent = (rawBlock: string) => {
    const lines = rawBlock.split(/\r?\n/);
    let eventName = 'message';
    const dataLines: string[] = [];

    for (const line of lines) {
      if (line.startsWith('event:')) {
        eventName = line.slice(6).trim();
      } else if (line.startsWith('data:')) {
        dataLines.push(line.slice(5).trim());
      }
    }
    if (dataLines.length === 0) return;

    const rawData = dataLines.join('\n');
    let parsed: Record<string, unknown> = {};
    try {
      parsed = JSON.parse(rawData) as Record<string, unknown>;
    } catch {
      return;
    }

    const provider = typeof parsed.provider === 'string' ? parsed.provider : 'gemini';
    const providerLabel =
      typeof parsed.provider_label === 'string'
        ? parsed.provider_label
        : provider === 'cloudflare'
          ? 'Cloudflare AI'
          : 'Gemini';

    if (eventName === 'provider_start') {
      callbacks.onProviderStart?.({ provider, provider_label: providerLabel });
    } else if (eventName === 'tool_start') {
      callbacks.onToolStart?.({
        provider,
        provider_label: providerLabel,
        name: String(parsed.name ?? ''),
        label: String(parsed.label ?? ''),
      });
    } else if (eventName === 'tool_end') {
      callbacks.onToolEnd?.({
        provider,
        provider_label: providerLabel,
        name: String(parsed.name ?? ''),
        label: String(parsed.label ?? ''),
        ok: Boolean(parsed.ok),
      });
    } else if (eventName === 'delta') {
      const txt = typeof parsed.text === 'string' ? parsed.text : '';
      if (txt) {
        callbacks.onDelta?.({ provider, provider_label: providerLabel, text: txt });
      }
    } else if (eventName === 'provider_done') {
      callbacks.onProviderDone?.({
        provider,
        provider_label: providerLabel,
        message: parsed.message as ChatMessage,
        session_title: String(parsed.session_title ?? ''),
      });
    } else if (eventName === 'provider_error') {
      callbacks.onProviderError?.({
        provider,
        provider_label: providerLabel,
        error: typeof parsed.error === 'string' ? parsed.error : 'Error del proveïdor IA',
      });
    } else if (eventName === 'done') {
      callbacks.onDone?.(parsed as { session_title: string; messages?: ChatMessage[]; message?: ChatMessage });
    } else if (eventName === 'error') {
      const msg = typeof parsed.error === 'string' ? parsed.error : 'Error del Coach IA';
      callbacks.onError?.(msg);
    }
  };

  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });

    let sepIdx = buffer.search(/\r?\n\r?\n/);
    while (sepIdx !== -1) {
      const block = buffer.slice(0, sepIdx);
      const matchLen = buffer.slice(sepIdx).match(/^\r?\n\r?\n/)?.[0].length ?? 2;
      buffer = buffer.slice(sepIdx + matchLen);
      if (block.trim()) {
        dispatchEvent(block);
      }
      sepIdx = buffer.search(/\r?\n\r?\n/);
    }
  }

  if (buffer.trim()) {
    dispatchEvent(buffer);
  }
}
