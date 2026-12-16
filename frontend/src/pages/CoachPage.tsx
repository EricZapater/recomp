import { useCallback, useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react';
import { Bot, Loader2, MessageSquarePlus, RotateCcw, Send, Trash2, Wrench } from 'lucide-react';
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
  'Què toca entrenar avui?',
  'Com va el meu progrés corporal?',
];

export function CoachPage() {
  const [sessions, setSessions] = useState<ChatSession[]>([]);
  const [activeSessionId, setActiveSessionId] = useState<string | null>(null);
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [loading, setLoading] = useState(true);
  const [input, setInput] = useState('');
  const [streaming, setStreaming] = useState(false);
  const [streamingText, setStreamingText] = useState('');
  const [streamingTools, setStreamingTools] = useState<ChatToolCall[]>([]);
  const [activeToolLabel, setActiveToolLabel] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [failedMessage, setFailedMessage] = useState<string | null>(null);

  const bottomRef = useRef<HTMLDivElement | null>(null);

  const scrollToBottom = () => {
    bottomRef.current?.scrollIntoView({ behavior: 'smooth' });
  };

  useEffect(() => {
    scrollToBottom();
  }, [messages, streamingText, activeToolLabel]);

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
        setSessions(current);
        setActiveSessionId(current[0].id);
        await loadMessages(current[0].id);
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

  const handleSelectSession = async (sid: string) => {
    if (streaming || sid === activeSessionId) return;
    setActiveSessionId(sid);
    setError(null);
    setFailedMessage(null);
    try {
      await loadMessages(sid);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error carregant conversa');
    }
  };

  const handleNewSession = async () => {
    if (streaming) return;
    setError(null);
    setFailedMessage(null);
    try {
      const created = await createChatSession('Nova conversa');
      setSessions((prev) => [created, ...prev]);
      setActiveSessionId(created.id);
      setMessages([]);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'No s\'ha pogut crear conversa');
    }
  };

  const handleDeleteSession = async () => {
    if (!activeSessionId || streaming) return;
    setError(null);
    setFailedMessage(null);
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

  const sendText = async (rawText: string, options?: { retry?: boolean }) => {
    const content = rawText.trim();
    if (!content || !activeSessionId || streaming) return;
    const isRetry = Boolean(options?.retry);

    setError(null);
    setFailedMessage(null);
    if (!isRetry) {
      setInput('');
    }
    setStreaming(true);
    setStreamingText('');
    setStreamingTools([]);
    setActiveToolLabel(null);

    setMessages((prev) => {
      const last = prev[prev.length - 1];
      if (isRetry && last && last.role === 'user' && last.content.trim() === content) {
        return prev;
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
          onToolStart: (ev) => {
            setActiveToolLabel(ev.label);
          },
          onToolEnd: (ev) => {
            setActiveToolLabel(null);
            setStreamingTools((prev) => [...prev, { name: ev.name, label: ev.label, ok: ev.ok }]);
          },
          onDelta: (txt) => {
            setStreamingText((prev) => prev + txt);
          },
          onDone: (ev) => {
            setMessages((prev) => [...prev, ev.message]);
            setSessions((prev) =>
              prev.map((s) => (s.id === activeSessionId ? { ...s, title: ev.session_title } : s)),
            );
            setStreamingText('');
            setStreamingTools([]);
            setActiveToolLabel(null);
            setFailedMessage(null);
          },
          onError: (msg) => {
            setError(msg);
            setFailedMessage(content);
          },
        },
        { retry: isRetry },
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error comunicant amb el Coach');
      setFailedMessage(content);
    } finally {
      setStreaming(false);
      setActiveToolLabel(null);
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
              return (
                <div key={m.id} className={`flex flex-col ${isUser ? 'items-end' : 'items-start'}`}>
                  <div
                    className={`max-w-[88%] rounded-2xl px-3.5 py-2.5 text-sm ${
                      isUser
                        ? 'bg-emerald-500 text-slate-950 font-medium'
                        : 'border border-slate-800 bg-slate-950/80 text-slate-100'
                    }`}
                  >
                    {!isUser && m.tool_calls && m.tool_calls.length > 0 && (
                      <div className="mb-2 flex flex-wrap gap-1">
                        {m.tool_calls.map((tc, tcIdx) => (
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

            {streaming && (
              <div className="flex justify-start">
                <div className="max-w-[88%] rounded-2xl border border-slate-800 bg-slate-950/80 px-3.5 py-2.5 text-sm text-slate-100">
                  {streamingTools.length > 0 && (
                    <div className="mb-2 flex flex-wrap gap-1">
                      {streamingTools.map((tc, idx) => (
                        <span
                          key={`${tc.name}-${idx}`}
                          className="inline-flex items-center gap-1 rounded-full bg-slate-800 px-2 py-0.5 text-[10px] text-emerald-300"
                        >
                          <Wrench className="h-2.5 w-2.5" aria-hidden="true" />
                          {tc.name}
                        </span>
                      ))}
                    </div>
                  )}

                  {activeToolLabel && (
                    <div className="mb-2 inline-flex items-center gap-1.5 text-xs text-emerald-300">
                      <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                      <span>{activeToolLabel}</span>
                    </div>
                  )}

                  {streamingText ? (
                    <div className="whitespace-pre-wrap leading-relaxed">{streamingText}</div>
                  ) : !activeToolLabel ? (
                    <div className="inline-flex items-center gap-1.5 text-xs text-slate-400">
                      <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                      <span>Pensant...</span>
                    </div>
                  ) : null}
                </div>
              </div>
            )}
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
