import { useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import { Link } from 'react-router-dom';
import { FileUp, Loader2, Sparkles, Trash2, X } from 'lucide-react';
import { applyNutritionPlan, parseNutritionPlan } from '../../api/nutrition';
import type {
  ApplyNutritionPlanResult,
  MealType,
  ParsedNutritionPlan,
  PlanConsensusSummary,
} from '../../types/api';
import { MEAL_TYPE_LABELS, MEAL_TYPE_ORDER } from '../../utils/dates';
import { compressImageForUpload, formatFileSize } from '../../utils/image';

interface NutritionPlanImportModalProps {
  open: boolean;
  onClose: () => void;
  onApplied: (res: ApplyNutritionPlanResult) => Promise<void>;
}

export function NutritionPlanImportModal({
  open,
  onClose,
  onApplied,
}: NutritionPlanImportModalProps) {
  const dialogRef = useRef<HTMLDialogElement | null>(null);

  const [files, setFiles] = useState<File[]>([]);
  const [preparingFiles, setPreparingFiles] = useState(false);
  const [rawText, setRawText] = useState('');
  const [parsing, setParsing] = useState(false);
  const [applying, setApplying] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [plan, setPlan] = useState<ParsedNutritionPlan | null>(null);
  const [providerLabel, setProviderLabel] = useState('');
  const [consensus, setConsensus] = useState<PlanConsensusSummary | null>(null);
  const [consensusLogId, setConsensusLogId] = useState<number | null>(null);
  const [updateTargets, setUpdateTargets] = useState(true);
  const [updateNotes, setUpdateNotes] = useState(true);
  const [replaceTemplates, setReplaceTemplates] = useState(false);
  const [replaceCarbs, setReplaceCarbs] = useState(false);

  useEffect(() => {
    const dlg = dialogRef.current;
    if (!dlg) return;
    if (open && !dlg.open) {
      dlg.showModal();
    } else if (!open && dlg.open) {
      dlg.close();
    }
  }, [open]);

  const handleClose = () => {
    setError(null);
    onClose();
  };

  const handleFilesSelected = async (e: ChangeEvent<HTMLInputElement>) => {
    const picked = Array.from(e.target.files ?? []).slice(0, 5);
    e.target.value = '';
    if (picked.length === 0) return;

    setPreparingFiles(true);
    setError(null);
    try {
      const processed: File[] = [];
      for (const f of picked) {
        if (f.type === 'application/pdf' || /\.pdf$/i.test(f.name)) {
          processed.push(f);
        } else {
          processed.push(await compressImageForUpload(f));
        }
      }
      setFiles(processed);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error preparant fitxers');
    } finally {
      setPreparingFiles(false);
    }
  };

  const handleParse = async (e: FormEvent) => {
    e.preventDefault();
    setParsing(true);
    setError(null);
    try {
      const fd = new FormData();
      if (rawText.trim()) fd.append('text', rawText.trim());
      for (const f of files) {
        fd.append('files', f);
      }
      const res = await parseNutritionPlan(fd);
      setPlan(res.plan);
      setConsensus(res.consensus ?? null);
      setConsensusLogId(res.consensus_log_id ?? null);
      setProviderLabel(
        res.provider === 'consensus'
          ? 'Consens IA'
          : res.provider === 'cloudflare'
            ? 'Cloudflare AI'
            : 'Gemini',
      );
      setUpdateTargets(res.plan.kcal_target >= 800);
      setUpdateNotes(Boolean(res.plan.nutritionist_notes.trim()));
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error analitzant la pauta nutricional');
    } finally {
      setParsing(false);
    }
  };

  const handleApply = async (e: FormEvent) => {
    e.preventDefault();
    if (!plan) return;
    setApplying(true);
    setError(null);
    try {
      const res = await applyNutritionPlan({
        plan,
        replace_templates: replaceTemplates,
        replace_carbs: replaceCarbs,
        update_targets: updateTargets,
        update_notes: updateNotes,
      });
      await onApplied(res);
      setPlan(null);
      setConsensus(null);
      setConsensusLogId(null);
      setFiles([]);
      setRawText('');
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Error desant la pauta nutricional');
    } finally {
      setApplying(false);
    }
  };

  return (
    <dialog
      ref={dialogRef}
      onClose={handleClose}
      className="m-auto w-full max-w-xl rounded-2xl border border-slate-700 bg-slate-900 p-5 text-slate-100 backdrop:bg-black/75"
    >
      <div className="mb-3 flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Sparkles className="h-4 w-4 text-emerald-400" aria-hidden="true" />
          <h3 className="text-base font-semibold text-white">Importar pauta de nutricionista (IA)</h3>
        </div>
        <button
          type="button"
          onClick={handleClose}
          aria-label="Tancar"
          className="flex h-8 w-8 items-center justify-center rounded-lg text-slate-400 hover:bg-slate-800 hover:text-white"
        >
          <X className="h-4 w-4" aria-hidden="true" />
        </button>
      </div>

      {error && (
        <div role="alert" className="mb-3 rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
          {error}
        </div>
      )}

      {!plan ? (
        <form onSubmit={handleParse} className="space-y-3.5">
          <p className="text-xs text-slate-400">
            Puja el PDF o captures de la dieta del teu nutricionista (fins a 5 fitxers) i/o enganxa el text. La IA n&apos;extraurà els àpats, macros, equivalències i normes per al Coach.
          </p>

          <div>
            <label htmlFor="np-files" className="mb-1 block text-xs text-slate-300">
              PDF o imatges de la dieta
            </label>
            <input
              id="np-files"
              type="file"
              multiple
              accept="application/pdf,image/*"
              onChange={(e) => void handleFilesSelected(e)}
              className="block w-full text-xs text-slate-300 file:mr-3 file:rounded-xl file:border-0 file:bg-slate-800 file:px-3 file:py-2 file:text-xs file:font-semibold file:text-slate-100 hover:file:bg-slate-700"
            />
            {files.length > 0 && (
              <ul className="mt-2 space-y-1 text-xs text-slate-300">
                {files.map((f, idx) => (
                  <li key={`${f.name}-${idx}`} className="flex items-center justify-between rounded-lg bg-slate-950/70 px-2.5 py-1.5">
                    <span className="truncate">{f.name}</span>
                    <span className="ml-2 shrink-0 text-[11px] tabular-nums text-slate-400">{formatFileSize(f.size)}</span>
                  </li>
                ))}
              </ul>
            )}
          </div>

          <div>
            <label htmlFor="np-text" className="mb-1 block text-xs text-slate-300">
              Text de la pauta (opcional si puges fitxers)
            </label>
            <textarea
              id="np-text"
              rows={5}
              value={rawText}
              onChange={(e) => setRawText(e.target.value)}
              placeholder="Enganxa aquí el menú, gramatges, objectius o restriccions del nutricionista..."
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder:text-slate-500"
            />
          </div>

          <button
            type="submit"
            disabled={parsing || preparingFiles || (files.length === 0 && !rawText.trim())}
            className="inline-flex min-h-[44px] w-full items-center justify-center gap-2 rounded-xl bg-emerald-500 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
          >
            {parsing || preparingFiles ? (
              <Loader2 className="h-4 w-4 animate-spin" aria-hidden="true" />
            ) : (
              <FileUp className="h-4 w-4" aria-hidden="true" />
            )}
            <span>
              {preparingFiles
                ? 'Preparant fitxers...'
                : parsing
                  ? 'Acordant extracció de la pauta entre IAs...'
                  : 'Analitzar pauta amb IA'}
            </span>
          </button>
        </form>
      ) : (
        <form onSubmit={handleApply} className="max-h-[75dvh] space-y-4 overflow-y-auto pr-1">
          <div className="space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-400">
              <span>Revisa les dades extretes ({providerLabel}) abans de desar-les:</span>
              <button
                type="button"
                onClick={() => {
                  setPlan(null);
                  setConsensus(null);
                  setConsensusLogId(null);
                }}
                className="font-medium text-emerald-400 hover:text-emerald-300"
              >
                Tornar enrere
              </button>
            </div>

            {consensus && (
              <div className="space-y-2 rounded-xl border border-slate-800 bg-slate-950/70 p-2.5 text-[11px]">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span
                      className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                        consensus.providers.length >= 2
                          ? consensus.agreed
                            ? 'bg-emerald-500/15 text-emerald-300 ring-1 ring-emerald-500/30'
                            : 'bg-amber-500/15 text-amber-300 ring-1 ring-amber-500/30'
                          : 'bg-sky-500/15 text-sky-300 ring-1 ring-sky-500/30'
                      }`}
                    >
                      {consensus.providers.length >= 2
                        ? consensus.agreed
                          ? `Acord IA (${consensus.iterations}/${consensus.max_iterations} rondes)`
                          : `Consens reconciliat (${consensus.iterations}/${consensus.max_iterations})`
                        : `${providerLabel} (1 IA)`}
                    </span>
                    {consensus.has_pdf && (
                      <span className="rounded-full bg-slate-800 px-2 py-0.5 text-[10px] text-slate-300">
                        PDF
                      </span>
                    )}
                  </div>
                  <Link
                    to={consensusLogId ? `/ai-logs?log=${consensusLogId}` : '/ai-logs'}
                    onClick={handleClose}
                    className="text-[11px] font-medium text-emerald-400 hover:text-emerald-300"
                  >
                    Veure log →
                  </Link>
                </div>

                {consensus.rounds && consensus.rounds.length > 0 && (
                  <details className="pt-0.5">
                    <summary className="cursor-pointer font-medium text-slate-300 hover:text-white">
                      Veure procés d&apos;acord entre IAs ({consensus.rounds.length}{' '}
                      {consensus.rounds.length === 1 ? 'ronda' : 'rondes'})
                    </summary>
                    <div className="mt-2 space-y-1.5">
                      {consensus.rounds.map((round) => (
                        <div key={round.iteration} className="space-y-1 rounded-lg bg-slate-900/80 p-2">
                          <div className="flex items-center justify-between gap-2">
                            <span className="font-semibold text-slate-200">Ronda {round.iteration}</span>
                            <span className={round.agreed ? 'text-emerald-400' : 'text-slate-400'}>
                              {round.agreed ? 'Convergit' : 'En revisió'}
                            </span>
                          </div>
                          {round.summary && <p className="text-[10px] text-slate-400">{round.summary}</p>}
                          {round.proposals.map((prop) => (
                            <div key={`${round.iteration}-${prop.provider}`} className="rounded bg-slate-950/70 px-2 py-1 text-[10px]">
                              <span className="font-semibold text-slate-200">{prop.label}:</span>{' '}
                              {prop.error ? (
                                <span className="text-rose-300">{prop.error}</span>
                              ) : (
                                <>
                                  <span className="text-slate-300">
                                    {prop.kcal_target} kcal · {prop.templates_count} plantilles · {prop.carbs_count} equiv.
                                  </span>
                                  {prop.consensus_comment && (
                                    <p className="mt-0.5 italic text-slate-400">{prop.consensus_comment}</p>
                                  )}
                                </>
                              )}
                            </div>
                          ))}
                        </div>
                      ))}
                    </div>
                  </details>
                )}
              </div>
            )}
          </div>

          {/* Targets */}
          <div className="space-y-2 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
            <p className="text-xs font-semibold text-white">Objectius diaris detectats</p>
            <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
              <div>
                <label className="mb-0.5 block text-[10px] text-slate-400">Kcal</label>
                <input
                  type="number"
                  value={plan.kcal_target}
                  onChange={(e) => setPlan({ ...plan, kcal_target: Number(e.target.value) || 0 })}
                  className="min-h-[36px] w-full rounded-lg border border-slate-700 bg-slate-900 px-2 text-xs text-white"
                />
              </div>
              <div>
                <label className="mb-0.5 block text-[10px] text-slate-400">Prot (g)</label>
                <input
                  type="number"
                  value={plan.protein_g_target}
                  onChange={(e) => setPlan({ ...plan, protein_g_target: Number(e.target.value) || 0 })}
                  className="min-h-[36px] w-full rounded-lg border border-slate-700 bg-slate-900 px-2 text-xs text-white"
                />
              </div>
              <div>
                <label className="mb-0.5 block text-[10px] text-slate-400">Carbs (g)</label>
                <input
                  type="number"
                  value={plan.carbs_g_target}
                  onChange={(e) => setPlan({ ...plan, carbs_g_target: Number(e.target.value) || 0 })}
                  className="min-h-[36px] w-full rounded-lg border border-slate-700 bg-slate-900 px-2 text-xs text-white"
                />
              </div>
              <div>
                <label className="mb-0.5 block text-[10px] text-slate-400">Greix (g)</label>
                <input
                  type="number"
                  value={plan.fat_g_target}
                  onChange={(e) => setPlan({ ...plan, fat_g_target: Number(e.target.value) || 0 })}
                  className="min-h-[36px] w-full rounded-lg border border-slate-700 bg-slate-900 px-2 text-xs text-white"
                />
              </div>
            </div>
          </div>

          {/* Nutritionist Notes */}
          <div>
            <label className="mb-1 block text-xs text-slate-300">Pautes / restriccions del nutricionista (Coach)</label>
            <textarea
              rows={2}
              value={plan.nutritionist_notes}
              onChange={(e) => setPlan({ ...plan, nutritionist_notes: e.target.value })}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white"
            />
          </div>

          {/* Templates */}
          <div className="space-y-2">
            <p className="text-xs font-semibold text-white">
              Plantilles d&apos;àpats extretes ({plan.meal_templates.length})
            </p>
            <div className="space-y-2">
              {plan.meal_templates.map((tpl, idx) => (
                <div key={idx} className="space-y-1.5 rounded-xl border border-slate-800 bg-slate-950/70 p-2.5 text-xs">
                  <div className="flex items-center gap-2">
                    <select
                      value={tpl.meal_type}
                      onChange={(e) => {
                        const next = [...plan.meal_templates];
                        next[idx] = { ...tpl, meal_type: e.target.value as MealType };
                        setPlan({ ...plan, meal_templates: next });
                      }}
                      className="rounded-lg border border-slate-700 bg-slate-900 px-2 py-1 text-[11px] text-white"
                    >
                      {MEAL_TYPE_ORDER.map((mt) => (
                        <option key={mt} value={mt}>{MEAL_TYPE_LABELS[mt]}</option>
                      ))}
                    </select>
                    <input
                      type="text"
                      value={tpl.name}
                      onChange={(e) => {
                        const next = [...plan.meal_templates];
                        next[idx] = { ...tpl, name: e.target.value };
                        setPlan({ ...plan, meal_templates: next });
                      }}
                      className="min-w-0 flex-1 rounded-lg border border-slate-700 bg-slate-900 px-2 py-1 text-xs font-medium text-white"
                    />
                    <button
                      type="button"
                      aria-label="Treure plantilla"
                      onClick={() => {
                        setPlan({
                          ...plan,
                          meal_templates: plan.meal_templates.filter((_, i) => i !== idx),
                        });
                      }}
                      className="rounded p-1 text-rose-300 hover:bg-rose-500/20"
                    >
                      <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                    </button>
                  </div>
                  <input
                    type="text"
                    value={tpl.description}
                    onChange={(e) => {
                      const next = [...plan.meal_templates];
                      next[idx] = { ...tpl, description: e.target.value };
                      setPlan({ ...plan, meal_templates: next });
                    }}
                    className="w-full rounded-lg border border-slate-800 bg-slate-900/70 px-2 py-1 text-[11px] text-slate-300"
                  />
                  <p className="text-[11px] tabular-nums text-emerald-300">
                    {tpl.kcal} kcal · P {tpl.protein_g}g · C {tpl.carbs_g}g · G {tpl.fat_g}g
                  </p>
                </div>
              ))}
            </div>
          </div>

          {plan.carb_equivalents.length > 0 && (
            <div className="space-y-1.5">
              <p className="text-xs font-semibold text-white">
                Equivalències detectades ({plan.carb_equivalents.length})
              </p>
              <ul className="space-y-1 text-[11px] text-slate-300">
                {plan.carb_equivalents.map((ce, idx) => (
                  <li key={idx} className="flex items-center justify-between rounded-lg bg-slate-950/70 px-2.5 py-1.5">
                    <span>
                      <strong>{ce.food}</strong> · {ce.cooked_g} {ce.raw_g > 0 ? `(cru ${ce.raw_g}g)` : ''}
                    </span>
                    <button
                      type="button"
                      onClick={() =>
                        setPlan({
                          ...plan,
                          carb_equivalents: plan.carb_equivalents.filter((_, i) => i !== idx),
                        })
                      }
                      className="text-rose-300 hover:text-rose-200"
                    >
                      Treure
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          )}

          {/* Options */}
          <div className="space-y-2 rounded-xl border border-slate-800 bg-slate-950/50 p-3 text-xs text-slate-200">
            <label className="flex cursor-pointer items-center gap-2">
              <input type="checkbox" checked={updateTargets} onChange={(e) => setUpdateTargets(e.target.checked)} className="h-4 w-4 accent-emerald-500" />
              <span>Actualitzar els meus objectius diaris (si són vàlids)</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input type="checkbox" checked={updateNotes} onChange={(e) => setUpdateNotes(e.target.checked)} className="h-4 w-4 accent-emerald-500" />
              <span>Desar les pautes del nutricionista per al Coach IA</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input type="checkbox" checked={replaceTemplates} onChange={(e) => setReplaceTemplates(e.target.checked)} className="h-4 w-4 accent-emerald-500" />
              <span>Substituir totes les meves plantilles existents</span>
            </label>
            {plan.carb_equivalents.length > 0 && (
              <label className="flex cursor-pointer items-center gap-2">
                <input type="checkbox" checked={replaceCarbs} onChange={(e) => setReplaceCarbs(e.target.checked)} className="h-4 w-4 accent-emerald-500" />
                <span>Substituir les equivalències existents</span>
              </label>
            )}
          </div>

          <button
            type="submit"
            disabled={applying}
            className="min-h-[44px] w-full rounded-xl bg-emerald-500 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
          >
            {applying ? 'Desant pauta...' : 'Aplicar al meu perfil'}
          </button>
        </form>
      )}
    </dialog>
  );
}
