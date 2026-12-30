import { useCallback, useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { Bot, Loader2, MessageSquarePlus, RotateCcw, ScrollText, Send, Trash2, Wrench } from 'lucide-react';
import {
  createChatSession,
  deleteChatSession,
  listChatMessages,
  listChatSessions,
  streamChatMessage,
} from '../api/chat';
import type { ChatMessage, ChatSession, ChatToolCall } from '../types/api';

const QUICK_CHIPS = [
  'Què sopo avui?',
  'Com va la setmana?',
  'Com porto els entrenaments aquesta setmana?',
  'Com va el meu progrés corporal?',
];

interface ProviderStreamState {
  label: string;
  text: string;
  tools: ChatToolCall[];
  activeToolLabel: string | null;
}

interface ProviderErrorState {
  label: string;
  error: string;
  content: string;
}

function providerBadgeStyle(provider?: string): { label: string; cls: string } {
  if (provider === 'consensus') {
    return {
      label: 'Consens IA',
      cls: 'bg-emerald-500/15 text-emerald-300 ring-1 ring-emerald-500/30',
    };
  }
  if (provider === 'cloudflare') {
    return {
      label: 'Cloudflare AI',
      cls: 'bg-amber-500/15 text-amber-300 ring-1 ring-amber-500/30',
    };
  }
  return {
    label: 'Gemini',
    cls: 'bg-sky-500/15 text-sky-300 ring-1 ring-sky-500/30',
  };
}

export function CoachPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const requestedSession = searchParams.get('session');
  const initialSessionRef = useRef<string | null>(requestedSession);

  const [sessions, setSessions] = useState<ChatSession[]>([]);
  const [activeSessionId, setActiveSessionId] = useState<string | null>(null);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [loading, setLoading] = useState(true);
  const [input, setInput] = useState('');
  const [streaming, setStreaming] = useState(false);
  const [streamingByProvider, setStreamingByProvider] = useState<Record<string, ProviderStreamState>>({});
  const [providerErrors, setProviderErrors] = useState<Record<string, ProviderErrorState>>({});
  const [error, setError] = useState<string | null>(null);
  const [failedMessage, setFailedMessage] = useState<string | null>(null);

  const bottomRef = useRef<HTMLDivElement | null>(null);

  const clearSessionParam = () => {
    if (searchParams.has('session')) {
      const next = new URLSearchParams(searchParams);
      next.delete('session');
      setSearchParams(next, { replace: true });
    }
  };

  const scrollToBottom = () => {
    bottomRef.current?.scrollIntoView({ behavior: 'smooth' });
  };

  useEffect(() => {
    scrollToBottom();
  }, [messages, streamingByProvider, providerErrors]);

  const loadMessages = useCallback(async (sid: string) => {
    const msgs = await listChatMessages(sid);
    setMessages(msgs);
  }, []);

  useEffect(() => {
    let active = true;
    setLoading(true);
    listChatSessions()
      .then(async (list) => {
        if (!active) return;
        let current = list;
        if (current.length === 0) {
          const created = await createChatSession('Nova conversa');
          current = [created];
        }
        if (!active) return;
        const targetId = initialSessionRef.current;
        const chosen =
          targetId && current.some((s) => s.id === targetId) ? targetId : current[0].id;
        setSessions(current);
        setActiveSessionId(chosen);
        await loadMessages(chosen);
      })
      .catch((err) => {
        if (active) setError(err instanceof Error ? err.message : 'Error carregant Coach');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [loadMessages]);

  useEffect(() => {
    if (loading || streaming || !requestedSession || requestedSession === activeSessionId) {
      return;
    }
    let active = true;
    const syncToRequested = async () => {
      const existing = sessions.some((s) => s.id === requestedSession);
      if (!existing) {
        const refreshed = await listChatSessions();
        if (!active) return;
        setSessions(refreshed);
        if (!refreshed.some((s) => s.id === requestedSession)) {
          return;
        }
      }
      if (!active) return;
      setActiveSessionId(requestedSession);
      setError(null);
      setFailedMessage(null);
      setProviderErrors({});
      await loadMessages(requestedSession);
    };
    void syncToRequested().catch((err) => {
      if (active) setError(err instanceof Error ? err.message : 'Error carregant conversa');
    });
    return () => {
      active = false;
    };
  }, [requestedSession, activeSessionId, loading, streaming, sessions, loadMessages]);

  const handleSelectSession = async (sid: string) => {
    if (streaming || sid === activeSessionId) return;
    clearSessionParam();
    setActiveSessionId(sid);
    setError(null);
    setFailedMessage(null);
    setProviderErrors({});
    try {
      await loadMessages(sid);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error carregant conversa');
    }
  };

  const handleNewSession = async () => {
    if (streaming) return;
    clearSessionParam();
    setError(null);
    setFailedMessage(null);
    setProviderErrors({});
    try {
      const created = await createChatSession('Nova conversa');
      setSessions((prev) => [created, ...prev]);
      setActiveSessionId(created.id);
      setMessages([]);
    } catch (err) {
      setError(err instanceof Error ? err.message : "No s'ha pogut crear conversa");
    }
  };

  const handleDeleteSession = async () => {
    if (!activeSessionId || streaming) return;
    clearSessionParam();
    setError(null);
    setFailedMessage(null);
    setProviderErrors({});
    try {
      await deleteChatSession(activeSessionId);
      const remaining = sessions.filter((s) => s.id !== activeSessionId);
      if (remaining.length === 0) {
        const created = await createChatSession('Nova conversa');
        setSessions([created]);
        setActiveSessionId(created.id);
        setMessages([]);
      } else {
        setSessions(remaining);
        setActiveSessionId(remaining[0].id);
        await loadMessages(remaining[0].id);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error eliminant conversa');
    }
  };

  const sendText = async (rawText: string, options?: { retry?: boolean; provider?: string }) => {
    const content = rawText.trim();
    if (!content || !activeSessionId || streaming) return;
    const isRetry = Boolean(options?.retry);
    const targetProvider = options?.provider;

    setError(null);
    setFailedMessage(null);
    if (targetProvider) {
      setProviderErrors((prev) => {
        const next = { ...prev };
        delete next[targetProvider];
        return next;
      });
    } else {
      setProviderErrors({});
    }

    if (!isRetry) {
      setInput('');
    }
    setStreaming(true);
    setStreamingByProvider({});

    setMessages((prev) => {
      if (isRetry) {
        // Skip adding duplicate optimistic user message if already present near the end
        for (let i = prev.length - 1; i >= 0; i -= 1) {
          const m = prev[i];
          if (m.role === 'user' && m.content.trim() === content) {
            return prev;
          }
          if (m.role === 'user') break;
        }
      }
      const optimisticUserMsg: ChatMessage = {
        id: Date.now(),
        session_id: activeSessionId,
        user_id: '',
        role: 'user',
        content,
        created_at: new Date().toISOString(),
      };
      return [...prev, optimisticUserMsg];
    });

    try {
      await streamChatMessage(
        activeSessionId,
        content,
        {
          onProviderStart: (ev) => {
            setStreamingByProvider((prev) => ({
              ...prev,
              [ev.provider]: {
                label: ev.provider_label,
                text: '',
                tools: [],
                activeToolLabel: null,
              },
            }));
          },
          onToolStart: (ev) => {
            setStreamingByProvider((prev) => {
              const cur = prev[ev.provider] ?? {
                label: ev.provider_label,
                text: '',
                tools: [],
                activeToolLabel: null,
              };
              return {
                ...prev,
                [ev.provider]: { ...cur, activeToolLabel: ev.label },
              };
            });
          },
          onToolEnd: (ev) => {
            setStreamingByProvider((prev) => {
              const cur = prev[ev.provider] ?? {
                label: ev.provider_label,
                text: '',
                tools: [],
                activeToolLabel: null,
              };
              return {
                ...prev,
                [ev.provider]: {
                  ...cur,
                  activeToolLabel: null,
                  tools: [...cur.tools, { name: ev.name, label: ev.label, ok: ev.ok }],
                },
              };
            });
          },
          onDelta: (ev) => {
            setStreamingByProvider((prev) => {
              const cur = prev[ev.provider] ?? {
                label: ev.provider_label,
                text: '',
                tools: [],
                activeToolLabel: null,
              };
              return {
                ...prev,
                [ev.provider]: { ...cur, text: cur.text + ev.text },
              };
            });
          },
          onProviderDone: (ev) => {
            setMessages((prev) => {
              if (prev.some((m) => m.id === ev.message.id)) return prev;
              return [...prev, ev.message];
            });
            setSessions((prev) =>
              prev.map((s) => (s.id === activeSessionId ? { ...s, title: ev.session_title } : s)),
            );
            setStreamingByProvider((prev) => {
              const next = { ...prev };
              delete next[ev.provider];
              return next;
            });
          },
          onProviderError: (ev) => {
            setStreamingByProvider((prev) => {
              const next = { ...prev };
              delete next[ev.provider];
              return next;
            });
            setProviderErrors((prev) => ({
              ...prev,
              [ev.provider]: { label: ev.provider_label, error: ev.error, content },
            }));
          },
          onDone: (ev) => {
            if (ev.session_title) {
              setSessions((prev) =>
                prev.map((s) => (s.id === activeSessionId ? { ...s, title: ev.session_title } : s)),
              );
            }
            const doneList = ev.messages ?? (ev.message ? [ev.message] : []);
            if (doneList.length > 0) {
              setMessages((prev) => {
                const next = [...prev];
                for (const dm of doneList) {
                  if (!next.some((m) => m.id === dm.id)) {
                    next.push(dm);
                  }
                }
                return next;
              });
            }
            setStreamingByProvider({});
            setFailedMessage(null);
          },
          onError: (msg) => {
            setError(msg);
            setFailedMessage(content);
            setStreamingByProvider({});
          },
        },
        { retry: isRetry, provider: targetProvider },
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error comunicant amb el Coach');
      setFailedMessage(content);
    } finally {
      setStreaming(false);
      setStreamingByProvider({});
    }
  };

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault();
    void sendText(input);
  };

  const handleKeyDown = (e: KeyboardEvent<HTMLTextAreaElement>) => {
    if (e.key === 'Enter' && !e.shiftKey) {
      e.preventDefault();
      void sendText(input);
    }
  };

  const streamingEntries = Object.entries(streamingByProvider);
  const errorEntries = Object.entries(providerErrors);

  return (
    <div className="flex h-[calc(100dvh-10.5rem)] flex-col gap-3 sm:h-[calc(100dvh-8rem)]">
      {/* Header: session selector & actions */}
      <div className="flex items-center gap-2">
        <select
          aria-label="Conversa activa"
          value={activeSessionId ?? ''}
          onChange={(e) => void handleSelectSession(e.target.value)}
          disabled={streaming || loading}
          className="min-h-[40px] min-w-0 flex-1 rounded-xl border border-slate-700 bg-slate-900 px-3 text-sm text-white"
        >
          {sessions.map((s) => (
            <option key={s.id} value={s.id}>
              {s.title}
            </option>
          ))}
        </select>

        <Link
          to="/ai-logs"
          aria-label="Logs debat IA"
          title="Logs debat IA"
          className="inline-flex min-h-[40px] shrink-0 items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-2.5 text-xs font-medium text-slate-300 hover:bg-slate-800 hover:text-white"
        >
          <ScrollText className="h-4 w-4" aria-hidden="true" />
          <span className="hidden sm:inline">Debat</span>
        </Link>

        <button
          type="button"
          onClick={() => void handleNewSession()}
          disabled={streaming}
          aria-label="Nova conversa"
          className="inline-flex min-h-[40px] shrink-0 items-center gap-1.5 rounded-xl bg-emerald-500/15 px-3 text-xs font-semibold text-emerald-300 hover:bg-emerald-500/25 disabled:opacity-40"
        >
          <MessageSquarePlus className="h-4 w-4" aria-hidden="true" />
          <span className="hidden sm:inline">Nova</span>
        </button>

        <button
          type="button"
          onClick={() => void handleDeleteSession()}
          disabled={streaming || !activeSessionId}
          aria-label="Eliminar conversa"
          className="flex h-[40px] w-[40px] shrink-0 items-center justify-center rounded-xl border border-rose-500/30 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20 disabled:opacity-40"
        >
          <Trash2 className="h-4 w-4" aria-hidden="true" />
        </button>
      </div>

      {/* Quick chips */}
      <div className="flex gap-1.5 overflow-x-auto pb-1">
        {QUICK_CHIPS.map((chip) => (
          <button
            key={chip}
            type="button"
            disabled={streaming}
            onClick={() => void sendText(chip)}
            className="shrink-0 rounded-full border border-slate-700 bg-slate-900/90 px-3 py-1.5 text-xs font-medium text-slate-200 transition hover:border-emerald-500/50 hover:text-emerald-300 disabled:opacity-40"
          >
            {chip}
          </button>
        ))}
      </div>

      {error && (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-rose-500/40 bg-rose-500/10 px-3.5 py-2 text-xs text-rose-200"
        >
          <span className="min-w-0 flex-1">{error}</span>
          {(failedMessage || messages[messages.length - 1]?.role === 'user') && (
            <button
              type="button"
              disabled={streaming}
              onClick={() => {
                const retryContent =
                  failedMessage ?? messages[messages.length - 1]?.content ?? '';
                if (retryContent.trim()) {
                  void sendText(retryContent, { retry: true });
                }
              }}
              className="inline-flex min-h-[32px] shrink-0 items-center gap-1.5 rounded-lg border border-rose-400/50 bg-rose-500/20 px-2.5 py-1 text-xs font-semibold text-rose-100 hover:bg-rose-500/30 disabled:opacity-40"
            >
              <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Reenviar</span>
            </button>
          )}
        </div>
      )}

      {/* Messages thread */}
      <div className="flex-1 space-y-3 overflow-y-auto rounded-2xl border border-slate-800 bg-slate-900/40 p-3.5">
        {loading ? (
          <div className="flex h-full items-center justify-center text-xs text-slate-400">
            Carregant converses...
          </div>
        ) : messages.length === 0 && !streaming ? (
          <div className="flex h-full flex-col items-center justify-center px-4 text-center">
            <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-emerald-500/15 text-emerald-400">
              <Bot className="h-6 w-6" aria-hidden="true" />
            </div>
            <p className="mt-3 text-sm font-semibold text-white">Coach tècnic de recomposició</p>
            <p className="mt-1 max-w-sm text-xs text-slate-400">
              Consulto les teves dades reals d&apos;àpats, entrenaments, rutina, passos i evolució corporal abans de respondre.
            </p>
          </div>
        ) : (
          <>
            {messages.map((m, idx) => {
              const isUser = m.role === 'user';
              const isUnansweredLastUser = isUser && idx === messages.length - 1 && !streaming;
              const badge = !isUser ? providerBadgeStyle(m.provider) : null;
              return (
                <div key={m.id} className={`flex flex-col ${isUser ? 'items-end' : 'items-start'}`}>
                  <div
                    className={`max-w-[92%] rounded-2xl px-3.5 py-2.5 text-sm ${
                      isUser
                        ? 'bg-emerald-500 text-slate-950 font-medium'
                        : 'border border-slate-800 bg-slate-950/80 text-slate-100'
                    }`}
                  >
                    {badge && (
                      <div className="mb-1.5 flex flex-wrap items-center gap-1.5">
                        <span className={`inline-flex items-center rounded-full px-2 py-0.5 text-[10px] font-semibold ${badge.cls}`}>
                          {badge.label}
                        </span>
                        {m.tool_calls &&
                          m.tool_calls.map((tc, tcIdx) => (
                            <span
                              key={`${tc.name}-${tcIdx}`}
                              className="inline-flex items-center gap-1 rounded-full bg-slate-800/90 px-2 py-0.5 text-[10px] text-emerald-300"
                            >
                              <Wrench className="h-2.5 w-2.5" aria-hidden="true" />
                              {tc.name}
                            </span>
                          ))}
                      </div>
                    )}
                    <div className="whitespace-pre-wrap leading-relaxed">{m.content}</div>
                  </div>
                  {isUnansweredLastUser && (
                    <button
                      type="button"
                      onClick={() => void sendText(m.content, { retry: true })}
                      className="mt-1 inline-flex items-center gap-1 rounded-lg px-2 py-1 text-[11px] font-medium text-slate-400 transition hover:bg-slate-800 hover:text-emerald-300"
                    >
                      <RotateCcw className="h-3 w-3" aria-hidden="true" />
                      <span>Reenviar</span>
                    </button>
                  )}
                </div>
              );
            })}

            {streaming && streamingEntries.length === 0 && (
              <div className="flex justify-start">
                <div className="rounded-2xl border border-slate-800 bg-slate-950/80 px-3.5 py-2.5 text-xs text-slate-400">
                  <div className="inline-flex items-center gap-1.5">
                    <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                    <span>Connectant amb la IA...</span>
                  </div>
                </div>
              </div>
            )}

            {streamingEntries.map(([prov, st]) => {
              const badge = providerBadgeStyle(prov);
              return (
                <div key={`stream-${prov}`} className="flex justify-start">
                  <div className="w-full max-w-[92%] rounded-2xl border border-slate-800 bg-slate-950/80 px-3.5 py-2.5 text-sm text-slate-100">
                    <div className="mb-1.5 flex flex-wrap items-center gap-1.5">
                      <span className={`inline-flex items-center rounded-full px-2 py-0.5 text-[10px] font-semibold ${badge.cls}`}>
                        {st.label || badge.label}
                      </span>
                      {st.tools.map((tc, idx) => (
                        <span
                          key={`${tc.name}-${idx}`}
                          className="inline-flex items-center gap-1 rounded-full bg-slate-800 px-2 py-0.5 text-[10px] text-emerald-300"
                        >
                          <Wrench className="h-2.5 w-2.5" aria-hidden="true" />
                          {tc.name}
                        </span>
                      ))}
                    </div>

                    {st.activeToolLabel && (
                      <div className="mb-2 inline-flex items-center gap-1.5 text-xs text-emerald-300">
                        <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                        <span>{st.activeToolLabel}</span>
                      </div>
                    )}

                    {st.text ? (
                      <div className="whitespace-pre-wrap leading-relaxed">{st.text}</div>
                    ) : !st.activeToolLabel ? (
                      <div className="inline-flex items-center gap-1.5 text-xs text-slate-400">
                        <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                        <span>Pensant...</span>
                      </div>
                    ) : null}
                  </div>
                </div>
              );
            })}

            {errorEntries.map(([prov, errInfo]) => {
              const badge = providerBadgeStyle(prov);
              return (
                <div key={`err-${prov}`} className="flex justify-start">
                  <div className="w-full max-w-[92%] rounded-2xl border border-rose-500/40 bg-rose-500/10 px-3.5 py-2.5 text-xs text-rose-200">
                    <div className="mb-1.5 flex items-center justify-between gap-2">
                      <span className={`inline-flex items-center rounded-full px-2 py-0.5 text-[10px] font-semibold ${badge.cls}`}>
                        {errInfo.label}
                      </span>
                      <button
                        type="button"
                        disabled={streaming}
                        onClick={() => void sendText(errInfo.content, { retry: true, provider: prov })}
                        className="inline-flex items-center gap-1 rounded-lg border border-rose-400/50 bg-rose-500/20 px-2.5 py-1 text-[11px] font-semibold text-rose-100 hover:bg-rose-500/30 disabled:opacity-40"
                      >
                        <RotateCcw className="h-3 w-3" aria-hidden="true" />
                        <span>Reenviar a {errInfo.label}</span>
                      </button>
                    </div>
                    <p>{errInfo.error}</p>
                  </div>
                </div>
              );
            })}
          </>
        )}
        <div ref={bottomRef} />
      </div>

      {/* Input composer */}
      <form onSubmit={handleSubmit} className="flex items-end gap-2">
        <textarea
          rows={1}
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={handleKeyDown}
          disabled={streaming || !activeSessionId}
          placeholder="Pregunta al Coach (ex: Què sopo avui?)..."
          className="max-h-32 min-h-[44px] flex-1 resize-none rounded-2xl border border-slate-700 bg-slate-900 px-3.5 py-2.5 text-sm text-white placeholder:text-slate-500 focus:border-emerald-500 focus:outline-none"
        />
        <button
          type="submit"
          disabled={streaming || !input.trim() || !activeSessionId}
          aria-label="Enviar missatge"
          className="flex h-[44px] w-[44px] shrink-0 items-center justify-center rounded-2xl bg-emerald-500 text-slate-950 transition hover:bg-emerald-400 disabled:opacity-40"
        >
          <Send className="h-4 w-4" aria-hidden="true" />
        </button>
      </form>
    </div>
  );
}
