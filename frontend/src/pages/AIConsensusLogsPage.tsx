import { useCallback, useEffect, useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { ArrowLeft, ChevronDown, ChevronUp, Clock, Trash2 } from 'lucide-react';
import {
  deleteAIConsensusLog,
  getAIConsensusLog,
  listAIConsensusLogs,
} from '../api/aiLogs';
import type {
  AIConsensusLog,
  AIConsensusLogListItem,
  AIConsensusTaskType,
  BodyConsensusRound,
  CoachConsensusRound,
  MealConsensusRound,
  PlanConsensusRound,
} from '../types/api';

const TASK_LABELS: Record<AIConsensusTaskType, string> = {
  meal: 'Àpat',
  body: 'Corporal',
  nutrition_plan: 'Pauta',
  coach: 'Coach',
};

const TASK_BADGE_CLS: Record<AIConsensusTaskType, string> = {
  meal: 'bg-emerald-500/15 text-emerald-300 ring-1 ring-emerald-500/30',
  body: 'bg-sky-500/15 text-sky-300 ring-1 ring-sky-500/30',
  nutrition_plan: 'bg-violet-500/15 text-violet-300 ring-1 ring-violet-500/30',
  coach: 'bg-indigo-500/15 text-indigo-300 ring-1 ring-indigo-500/30',
};

const FILTERS: Array<{ key: AIConsensusTaskType | ''; label: string }> = [
  { key: '', label: 'Tots' },
  { key: 'coach', label: 'Coach' },
  { key: 'meal', label: 'Àpats' },
  { key: 'body', label: 'Corporal' },
  { key: 'nutrition_plan', label: 'Pauta nutri' },
];

function providerBadge(p: string): { label: string; cls: string } {
  if (p === 'cloudflare') {
    return { label: 'Cloudflare AI', cls: 'bg-amber-500/15 text-amber-300 ring-1 ring-amber-500/30' };
  }
  return { label: 'Gemini', cls: 'bg-sky-500/15 text-sky-300 ring-1 ring-sky-500/30' };
}

function formatDateTime(iso: string): string {
  try {
    return new Intl.DateTimeFormat('ca-ES', {
      day: '2-digit',
      month: '2-digit',
      year: 'numeric',
      hour: '2-digit',
      minute: '2-digit',
    }).format(new Date(iso));
  } catch {
    return iso;
  }
}

export function AIConsensusLogsPage() {
  const [searchParams] = useSearchParams();
  const initialLogId = Number(searchParams.get('log')) || null;

  const [filter, setFilter] = useState<AIConsensusTaskType | ''>('');
  const [logs, setLogs] = useState<AIConsensusLogListItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [expandedId, setExpandedId] = useState<number | null>(initialLogId);
  const [detailsCache, setDetailsCache] = useState<Record<number, AIConsensusLog>>({});
  const [loadingDetailId, setLoadingDetailId] = useState<number | null>(null);

  const loadList = useCallback(async (taskFilter: AIConsensusTaskType | '') => {
    setLoading(true);
    setError(null);
    try {
      const res = await listAIConsensusLogs(taskFilter, 50, 0);
      setLogs(res.logs ?? []);
      setTotal(res.total ?? 0);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error carregant logs de consens');
    } finally {
      setLoading(false);
    }
  }, []);

  const loadDetail = useCallback(async (id: number) => {
    if (detailsCache[id]) return;
    setLoadingDetailId(id);
    try {
      const detail = await getAIConsensusLog(id);
      setDetailsCache((prev) => ({ ...prev, [id]: detail }));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error carregant detall del log');
    } finally {
      setLoadingDetailId((cur) => (cur === id ? null : cur));
    }
  }, [detailsCache]);

  useEffect(() => {
    void loadList(filter);
  }, [filter, loadList]);

  useEffect(() => {
    if (initialLogId && expandedId === initialLogId) {
      void loadDetail(initialLogId);
    }
  }, [initialLogId, expandedId, loadDetail]);

  const toggleExpand = (id: number) => {
    if (expandedId === id) {
      setExpandedId(null);
      return;
    }
    setExpandedId(id);
    void loadDetail(id);
  };

  const handleDelete = async (id: number) => {
    if (!window.confirm('Eliminar aquest log de consens?')) return;
    setError(null);
    try {
      await deleteAIConsensusLog(id);
      setLogs((prev) => prev.filter((item) => item.id !== id));
      setTotal((t) => Math.max(0, t - 1));
      if (expandedId === id) setExpandedId(null);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error eliminant log de consens');
    }
  };

  const renderRoundProposalDetails = (taskType: AIConsensusTaskType, prop: Record<string, unknown>) => {
    if (prop.error) {
      return <p className="mt-1 text-[11px] text-rose-200">{String(prop.error)}</p>;
    }

    if (taskType === 'meal') {
      const items = Array.isArray(prop.items) ? (prop.items as Array<{ name: string; estimated_grams: number }>) : [];
      if (items.length === 0) return null;
      return (
        <p className="mt-1 text-[11px] text-slate-400">
          {items.map((it) => `${it.name} ${it.estimated_grams}g`).join(' · ')}
        </p>
      );
    }

    if (taskType === 'body') {
      const pct = prop.estimated_body_fat_pct;
      const range = prop.body_fat_range;
      return (
        <p className="mt-1 text-[11px] font-medium text-sky-300">
          Greix estimat: {String(pct ?? '—')}%{range ? ` (${String(range)})` : ''}
        </p>
      );
    }

    if (taskType === 'coach') {
      const msg = typeof prop.final_message === 'string' ? prop.final_message : '';
      const pts = Array.isArray(prop.key_points) ? (prop.key_points as string[]) : [];
      return (
        <div className="mt-1.5 space-y-1">
          {pts.length > 0 && (
            <p className="text-[11px] text-indigo-300">
              Claus: {pts.join(' · ')}
            </p>
          )}
          {msg && (
            <p className="line-clamp-4 whitespace-pre-wrap text-[11px] text-slate-300">
              {msg}
            </p>
          )}
        </div>
      );
    }

    const kcal = prop.kcal_target;
    const prot = prop.protein_g_target;
    const carbs = prop.carbs_g_target;
    const fat = prop.fat_g_target;
    const tpls = prop.templates_count;
    const eqs = prop.carbs_count;
    return (
      <p className="mt-1 text-[11px] text-violet-300">
        {String(kcal ?? 0)} kcal · {String(prot ?? 0)}P · {String(carbs ?? 0)}C · {String(fat ?? 0)}G · {String(tpls ?? 0)} plantilles · {String(eqs ?? 0)} equiv.
      </p>
    );
  };

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2.5">
          <Link
            to="/settings"
            aria-label="Tornar a Ajustos"
            className="flex h-9 w-9 items-center justify-center rounded-xl border border-slate-800 bg-slate-900 text-slate-300 hover:bg-slate-800 hover:text-white"
          >
            <ArrowLeft className="h-4 w-4" aria-hidden="true" />
          </Link>
          <div>
            <h1 className="text-xl font-semibold text-white">Logs de consens IA</h1>
            <p className="text-xs text-slate-400">
              Historial privat de negociacions entre IAs ({total} registres)
            </p>
          </div>
        </div>
      </div>

      {/* Filter tabs */}
      <div role="tablist" className="grid grid-cols-3 gap-1.5 rounded-2xl border border-slate-800 bg-slate-900/50 p-1 sm:grid-cols-5">
        {FILTERS.map((f) => (
          <button
            key={f.key || 'all'}
            role="tab"
            type="button"
            aria-selected={filter === f.key}
            onClick={() => setFilter(f.key)}
            className={`min-h-[38px] rounded-xl px-2 text-xs font-semibold transition ${
              filter === f.key ? 'bg-slate-800 text-white shadow' : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            {f.label}
          </button>
        ))}
      </div>

      {error && (
        <div role="alert" className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-2.5 text-xs text-rose-200">
          {error}
        </div>
      )}

      {loading ? (
        <div className="space-y-2.5">
          <div className="h-24 animate-pulse rounded-2xl bg-slate-900" />
          <div className="h-24 animate-pulse rounded-2xl bg-slate-900" />
        </div>
      ) : logs.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/30 p-6 text-center text-xs text-slate-400">
          Encara no hi ha logs de consens registrats per aquest filtre.
        </div>
      ) : (
        <div className="space-y-3">
          {logs.map((item) => {
            const isExpanded = expandedId === item.id;
            const detail = detailsCache[item.id];
            const isLoadingDetail = loadingDetailId === item.id;
            const usdaMeta = item.metadata?.usda_validation;
            const multiProvider = item.providers.length >= 2;

            const agreementText = multiProvider
              ? item.agreed
                ? `Acord ${item.iterations}/${item.max_iterations}`
                : `Reconciliat ${item.iterations}/${item.max_iterations}`
              : '1 IA';

            const agreementCls = multiProvider
              ? item.agreed
                ? 'bg-emerald-500/15 text-emerald-300 ring-1 ring-emerald-500/30'
                : 'bg-amber-500/15 text-amber-300 ring-1 ring-amber-500/30'
              : 'bg-slate-800 text-slate-300 ring-1 ring-slate-700';

            return (
              <article key={item.id} className="rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0 space-y-1.5">
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${TASK_BADGE_CLS[item.task_type]}`}>
                        {TASK_LABELS[item.task_type]}
                      </span>
                      <span className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${agreementCls}`}>
                        {agreementText}
                      </span>
                      {item.providers.map((p) => {
                        const b = providerBadge(p);
                        return (
                          <span key={p} className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${b.cls}`}>
                            {b.label}
                          </span>
                        );
                      })}
                    </div>

                    {item.input_summary && (
                      <p className="text-xs font-medium text-slate-100">{item.input_summary}</p>
                    )}
                    {item.result_summary && (
                      <p className="text-xs tabular-nums text-emerald-300">{item.result_summary}</p>
                    )}

                    <div className="flex flex-wrap items-center gap-2 text-[11px] text-slate-400">
                      <span>{formatDateTime(item.created_at)}</span>
                      <span className="inline-flex items-center gap-1 tabular-nums">
                        <Clock className="h-3 w-3" aria-hidden="true" />
                        {(item.duration_ms / 1000).toFixed(1)}s
                      </span>
                      {item.metadata?.has_pdf && (
                        <span className="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-300">PDF</span>
                      )}
                    </div>
                  </div>

                  <div className="flex shrink-0 items-center gap-1.5">
                    <button
                      type="button"
                      onClick={() => toggleExpand(item.id)}
                      aria-label={isExpanded ? 'Amagar detall' : 'Veure detall'}
                      className="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-700 bg-slate-950 text-slate-300 hover:bg-slate-800"
                    >
                      {isExpanded ? <ChevronUp className="h-4 w-4" /> : <ChevronDown className="h-4 w-4" />}
                    </button>
                    <button
                      type="button"
                      onClick={() => void handleDelete(item.id)}
                      aria-label="Eliminar log de consens"
                      className="flex h-9 w-9 items-center justify-center rounded-lg border border-rose-500/30 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20"
                    >
                      <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                    </button>
                  </div>
                </div>

                {isExpanded && (
                  <div className="mt-3 space-y-3 border-t border-slate-800 pt-3">
                    {usdaMeta && (
                      <div className="rounded-xl border border-slate-800 bg-slate-950/70 px-3 py-2 text-[11px] text-slate-300">
                        {((usdaMeta.bedca_items ?? 0) + (usdaMeta.local_custom_items ?? 0) + (usdaMeta.usda_items ?? 0) + (usdaMeta.ai_inferred_items ?? 0)) > 0 ? (
                          <div className="flex flex-wrap items-center gap-2">
                            <span className="font-semibold text-emerald-300">
                              BEDCA: {usdaMeta.bedca_items ?? 0}
                            </span>
                            {(usdaMeta.local_custom_items ?? 0) > 0 && (
                              <span className="font-semibold text-violet-300">
                                Propis: {usdaMeta.local_custom_items}
                              </span>
                            )}
                            {(usdaMeta.usda_items ?? 0) > 0 && (
                              <span className="font-semibold text-sky-300">
                                USDA: {usdaMeta.usda_items}
                              </span>
                            )}
                            {(usdaMeta.ai_inferred_items ?? 0) > 0 && (
                              <span className="font-semibold text-amber-300">
                                Inferit IA: {usdaMeta.ai_inferred_items}
                              </span>
                            )}
                          </div>
                        ) : (
                          <>
                            <span className="font-semibold text-emerald-300">
                              USDA validat: {usdaMeta.validated_items}/{usdaMeta.total_items}
                            </span>
                            {usdaMeta.fallback_items > 0 && (
                              <span className="ml-2 text-amber-300">
                                ({usdaMeta.fallback_items} estimats IA)
                              </span>
                            )}
                          </>
                        )}
                        {usdaMeta.warning && (
                          <p className="mt-1 text-amber-200">Avís: {usdaMeta.warning}</p>
                        )}
                      </div>
                    )}

                    {isLoadingDetail ? (
                      <div className="h-16 animate-pulse rounded-xl bg-slate-950" />
                    ) : detail ? (
                      <>
                        <div className="space-y-2.5">
                          {(detail.rounds as Array<MealConsensusRound | BodyConsensusRound | PlanConsensusRound | CoachConsensusRound>).map((round) => (
                            <div key={round.iteration} className="space-y-2 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
                              <div className="flex items-center justify-between gap-2">
                                <span className="text-xs font-semibold text-white">Ronda {round.iteration}</span>
                                <span
                                  className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                                    round.agreed ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-400'
                                  }`}
                                >
                                  {round.agreed ? 'Convergit' : 'En revisió'}
                                </span>
                              </div>
                              {round.summary && <p className="text-[11px] text-slate-400">{round.summary}</p>}
                              <div className="space-y-1.5">
                                {round.proposals.map((prop, idx) => {
                                  const b = providerBadge(prop.provider);
                                  return (
                                    <div key={`${round.iteration}-${prop.provider}-${idx}`} className="rounded-lg bg-slate-900/90 p-2.5">
                                      <div className="flex flex-wrap items-center justify-between gap-2">
                                        <div className="flex items-center gap-1.5">
                                          <span className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${b.cls}`}>
                                            {prop.label || b.label}
                                          </span>
                                          {prop.model && (
                                            <span className="text-[10px] text-slate-500">{prop.model}</span>
                                          )}
                                        </div>
                                        {prop.error ? (
                                          <span className="text-[10px] text-rose-300">Error</span>
                                        ) : (
                                          <span className={`text-[10px] font-medium ${prop.agreed ? 'text-emerald-400' : 'text-slate-400'}`}>
                                            {prop.agreed ? "D'acord" : 'Proposta'}
                                          </span>
                                        )}
                                      </div>
                                      {prop.consensus_comment && (
                                        <p className="mt-1 text-[11px] italic text-slate-200">{prop.consensus_comment}</p>
                                      )}
                                      {renderRoundProposalDetails(detail.task_type, prop as unknown as Record<string, unknown>)}
                                    </div>
                                  );
                                })}
                              </div>
                            </div>
                          ))}
                        </div>

                        <details className="rounded-xl border border-slate-800 bg-slate-950/70 p-3 text-[11px]">
                          <summary className="cursor-pointer font-semibold text-slate-300 hover:text-white">
                            Veure resultat final (JSON)
                          </summary>
                          <pre className="mt-2 max-h-64 overflow-auto whitespace-pre-wrap break-all rounded-lg bg-slate-900 p-2.5 font-mono text-[10px] text-slate-300">
                            {JSON.stringify(detail.final_result, null, 2)}
                          </pre>
                        </details>
                      </>
                    ) : null}
                  </div>
                )}
              </article>
            );
          })}
        </div>
      )}
    </div>
  );
}
