import { useRef, useState, type FormEvent } from 'react';
import { Download, Pencil, Plus, Sparkles, Trash2 } from 'lucide-react';
import type { ApplyNutritionPlanResult, MealTemplate, MealType, TemplatePayload } from '../../types/api';
import { MEAL_TYPE_LABELS, MEAL_TYPE_ORDER } from '../../utils/dates';
import { NutritionPlanImportModal } from './NutritionPlanImportModal';

interface MealTemplatesTabProps {
  templates: MealTemplate[];
  onLogTemplate: (tpl: MealTemplate) => Promise<void>;
  onCreateTemplate: (payload: TemplatePayload) => Promise<void>;
  onUpdateTemplate: (id: number, payload: TemplatePayload) => Promise<void>;
  onDeleteTemplate: (id: number) => Promise<void>;
  onImportDefaults: () => Promise<void>;
  onPlanImported: (res: ApplyNutritionPlanResult) => Promise<void>;
}

export function MealTemplatesTab({
  templates,
  onLogTemplate,
  onCreateTemplate,
  onUpdateTemplate,
  onDeleteTemplate,
  onImportDefaults,
  onPlanImported,
}: MealTemplatesTabProps) {
  const [showCreate, setShowCreate] = useState(false);
  const [showAIImport, setShowAIImport] = useState(false);
  const [busyId, setBusyId] = useState<number | null>(null);
  const [importing, setImporting] = useState(false);

  // Create/Edit form state
  const dialogRef = useRef<HTMLDialogElement | null>(null);
  const [editing, setEditing] = useState<MealTemplate | null>(null);
  const [mealType, setMealType] = useState<MealType>('breakfast');
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [kcal, setKcal] = useState('');
  const [protein, setProtein] = useState('');
  const [carbs, setCarbs] = useState('');
  const [fat, setFat] = useState('');
  const [saving, setSaving] = useState(false);

  const resetForm = () => {
    setMealType('breakfast');
    setName('');
    setDescription('');
    setKcal('');
    setProtein('');
    setCarbs('');
    setFat('');
  };

  const openEdit = (tpl: MealTemplate) => {
    setEditing(tpl);
    setMealType(tpl.meal_type);
    setName(tpl.name);
    setDescription(tpl.description);
    setKcal(String(tpl.kcal));
    setProtein(String(tpl.protein_g));
    setCarbs(String(tpl.carbs_g));
    setFat(String(tpl.fat_g));
    dialogRef.current?.showModal();
  };

  const handleSave = async (e: FormEvent, isEdit: boolean) => {
    e.preventDefault();
    setSaving(true);
    try {
      const payload: TemplatePayload = {
        meal_type: mealType,
        name: name.trim(),
        description: description.trim(),
        components: isEdit ? editing?.components ?? null : null,
        kcal: Number(kcal) || 0,
        protein_g: Number(protein) || 0,
        carbs_g: Number(carbs) || 0,
        fat_g: Number(fat) || 0,
        sort_order: isEdit ? editing?.sort_order ?? 0 : templates.length + 1,
        is_active: true,
      };
      if (isEdit && editing) {
        await onUpdateTemplate(editing.id, payload);
        dialogRef.current?.close();
        setEditing(null);
      } else {
        await onCreateTemplate(payload);
        setShowCreate(false);
      }
      resetForm();
    } finally {
      setSaving(false);
    }
  };

  const handleImport = async () => {
    setImporting(true);
    try {
      await onImportDefaults();
    } finally {
      setImporting(false);
    }
  };

  const handleLog = async (tpl: MealTemplate) => {
    setBusyId(tpl.id);
    try {
      await onLogTemplate(tpl);
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="text-xs text-slate-400">Menú modular editable. Prem + per registrar en 1 toc.</p>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => setShowAIImport(true)}
            className="inline-flex min-h-[38px] items-center gap-1 rounded-xl border border-sky-500/40 bg-sky-500/15 px-3 text-xs font-semibold text-sky-300 hover:bg-sky-500/25"
          >
            <Sparkles className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Importar pauta (IA)</span>
          </button>
          <button
            type="button"
            onClick={() => {
              resetForm();
              setShowCreate((v) => !v);
            }}
            className="inline-flex min-h-[38px] items-center gap-1 rounded-xl bg-emerald-500/15 px-3 text-xs font-semibold text-emerald-300 hover:bg-emerald-500/25"
          >
            <Plus className="h-3.5 w-3.5" aria-hidden="true" />
            <span>Nova plantilla</span>
          </button>
        </div>
      </div>

      <NutritionPlanImportModal
        open={showAIImport}
        onClose={() => setShowAIImport(false)}
        onApplied={onPlanImported}
      />

      {showCreate && (
        <form onSubmit={(e) => void handleSave(e, false)} className="space-y-3 rounded-2xl border border-emerald-500/30 bg-slate-900/80 p-4">
          <h2 className="text-sm font-semibold text-white">Crear plantilla</h2>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="tpl-type" className="mb-1 block text-xs text-slate-400">Tipus</label>
              <select
                id="tpl-type"
                value={mealType}
                onChange={(e) => setMealType(e.target.value as MealType)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              >
                {MEAL_TYPE_ORDER.map((mt) => (
                  <option key={mt} value={mt}>{MEAL_TYPE_LABELS[mt]}</option>
                ))}
              </select>
            </div>
            <div>
              <label htmlFor="tpl-name" className="mb-1 block text-xs text-slate-400">Nom</label>
              <input
                id="tpl-name"
                type="text"
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="Ex: Batut ràpid"
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
          </div>

          <div>
            <label htmlFor="tpl-desc" className="mb-1 block text-xs text-slate-400">Ingredients / descripció</label>
            <textarea
              id="tpl-desc"
              rows={2}
              required
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>

          <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4">
            <div>
              <label htmlFor="tpl-kcal" className="mb-1 block text-xs text-slate-400">Kcal</label>
              <input id="tpl-kcal" type="number" min={0} required value={kcal} onChange={(e) => setKcal(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
            <div>
              <label htmlFor="tpl-p" className="mb-1 block text-xs text-slate-400">Proteïna (g)</label>
              <input id="tpl-p" type="number" step="0.1" min={0} required value={protein} onChange={(e) => setProtein(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
            <div>
              <label htmlFor="tpl-c" className="mb-1 block text-xs text-slate-400">Hidrats (g)</label>
              <input id="tpl-c" type="number" step="0.1" min={0} required value={carbs} onChange={(e) => setCarbs(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
            <div>
              <label htmlFor="tpl-f" className="mb-1 block text-xs text-slate-400">Greixos (g)</label>
              <input id="tpl-f" type="number" step="0.1" min={0} required value={fat} onChange={(e) => setFat(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
          </div>

          <button
            type="submit"
            disabled={saving}
            className="min-h-[42px] rounded-xl bg-emerald-500 px-4 text-sm font-semibold text-slate-950 disabled:opacity-50"
          >
            {saving ? 'Desant...' : 'Crear plantilla'}
          </button>
        </form>
      )}

      {templates.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/40 p-6 text-center">
          <p className="text-sm font-medium text-white">Encara no tens plantilles d&apos;àpats</p>
          <p className="mt-1 text-xs text-slate-400">
            Pots crear-ne de personalitzades o importar el menú modular base en un clic.
          </p>
          <button
            type="button"
            disabled={importing}
            onClick={() => void handleImport()}
            className="mt-4 inline-flex min-h-[42px] items-center gap-2 rounded-xl bg-emerald-500 px-4 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
          >
            <Download className="h-4 w-4" aria-hidden="true" />
            <span>{importing ? 'Important...' : 'Importar menú base'}</span>
          </button>
        </div>
      ) : (
        <div className="space-y-4">
          {MEAL_TYPE_ORDER.map((mt) => {
            const group = templates.filter((t) => t.meal_type === mt);
            if (group.length === 0) return null;

            return (
              <section key={mt} className="space-y-2">
                <h3 className="text-xs font-semibold uppercase tracking-wider text-emerald-400">
                  {MEAL_TYPE_LABELS[mt]}
                </h3>
                <div className="space-y-2.5">
                  {group.map((tpl) => (
                    <article key={tpl.id} className="rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
                      <div className="flex items-start justify-between gap-3">
                        <div className="min-w-0">
                          <h4 className="font-semibold text-white">{tpl.name}</h4>
                          <p className="mt-1 text-xs text-slate-300">{tpl.description}</p>
                          <p className="mt-1.5 text-xs font-medium tabular-nums text-emerald-300">
                            {tpl.kcal} kcal · P {tpl.protein_g}g · C {tpl.carbs_g}g · G {tpl.fat_g}g
                          </p>
                        </div>

                        <button
                          type="button"
                          disabled={busyId === tpl.id}
                          onClick={() => void handleLog(tpl)}
                          className="inline-flex min-h-[40px] shrink-0 items-center gap-1 rounded-xl bg-emerald-500 px-3 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
                        >
                          <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                          <span>{busyId === tpl.id ? '...' : 'Registrar'}</span>
                        </button>
                      </div>

                      {tpl.components && (
                        <div className="mt-3 grid gap-2 border-t border-slate-800 pt-3 text-[11px] text-slate-300 sm:grid-cols-3">
                          <div>
                            <p className="font-semibold text-slate-400">Proteïnes</p>
                            <ul className="mt-1 list-disc pl-4 space-y-0.5">
                              {tpl.components.proteins?.map((p) => <li key={p}>{p}</li>)}
                            </ul>
                          </div>
                          <div>
                            <p className="font-semibold text-slate-400">Hidrats (pes cuit)</p>
                            <ul className="mt-1 list-disc pl-4 space-y-0.5">
                              {tpl.components.carbs_cooked?.map((c) => <li key={c}>{c}</li>)}
                            </ul>
                          </div>
                          <div>
                            <p className="font-semibold text-slate-400">Verdures</p>
                            <ul className="mt-1 list-disc pl-4 space-y-0.5">
                              {tpl.components.vegetables?.map((v) => <li key={v}>{v}</li>)}
                            </ul>
                          </div>
                        </div>
                      )}

                      <div className="mt-3 flex justify-end gap-2 border-t border-slate-800/70 pt-2.5">
                        <button
                          type="button"
                          onClick={() => openEdit(tpl)}
                          className="inline-flex min-h-[34px] items-center gap-1 rounded-lg border border-slate-700 px-2.5 text-xs text-slate-300 hover:bg-slate-800"
                        >
                          <Pencil className="h-3 w-3" aria-hidden="true" />
                          <span>Editar</span>
                        </button>
                        <button
                          type="button"
                          onClick={() => void onDeleteTemplate(tpl.id)}
                          className="inline-flex min-h-[34px] items-center gap-1 rounded-lg border border-rose-500/30 bg-rose-500/10 px-2.5 text-xs text-rose-300 hover:bg-rose-500/20"
                        >
                          <Trash2 className="h-3 w-3" aria-hidden="true" />
                          <span>Eliminar</span>
                        </button>
                      </div>
                    </article>
                  ))}
                </div>
              </section>
            );
          })}
        </div>
      )}

      <dialog
        ref={dialogRef}
        className="m-auto w-full max-w-md rounded-2xl border border-slate-700 bg-slate-900 p-5 text-slate-100 backdrop:bg-black/70"
      >
        <form onSubmit={(e) => void handleSave(e, true)} className="space-y-3.5">
          <h3 className="text-base font-semibold text-white">Editar plantilla</h3>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label htmlFor="ed-tpl-type" className="mb-1 block text-xs text-slate-400">Tipus</label>
              <select
                id="ed-tpl-type"
                value={mealType}
                onChange={(e) => setMealType(e.target.value as MealType)}
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              >
                {MEAL_TYPE_ORDER.map((mt) => (
                  <option key={mt} value={mt}>{MEAL_TYPE_LABELS[mt]}</option>
                ))}
              </select>
            </div>
            <div>
              <label htmlFor="ed-tpl-name" className="mb-1 block text-xs text-slate-400">Nom</label>
              <input
                id="ed-tpl-name"
                type="text"
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
          </div>

          <div>
            <label htmlFor="ed-tpl-desc" className="mb-1 block text-xs text-slate-400">Descripció</label>
            <textarea
              id="ed-tpl-desc"
              rows={2}
              required
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
            />
          </div>

          <div className="grid grid-cols-2 gap-2.5">
            <div>
              <label htmlFor="ed-tpl-kcal" className="mb-1 block text-xs text-slate-400">Kcal</label>
              <input id="ed-tpl-kcal" type="number" min={0} required value={kcal} onChange={(e) => setKcal(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
            <div>
              <label htmlFor="ed-tpl-p" className="mb-1 block text-xs text-slate-400">Proteïna (g)</label>
              <input id="ed-tpl-p" type="number" step="0.1" min={0} required value={protein} onChange={(e) => setProtein(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
            <div>
              <label htmlFor="ed-tpl-c" className="mb-1 block text-xs text-slate-400">Hidrats (g)</label>
              <input id="ed-tpl-c" type="number" step="0.1" min={0} required value={carbs} onChange={(e) => setCarbs(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
            <div>
              <label htmlFor="ed-tpl-f" className="mb-1 block text-xs text-slate-400">Greixos (g)</label>
              <input id="ed-tpl-f" type="number" step="0.1" min={0} required value={fat} onChange={(e) => setFat(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
          </div>

          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={() => dialogRef.current?.close()}
              className="min-h-[40px] rounded-xl border border-slate-700 px-3.5 text-sm text-slate-300"
            >
              Cancel·lar
            </button>
            <button
              type="submit"
              disabled={saving}
              className="min-h-[40px] rounded-xl bg-emerald-500 px-4 text-sm font-semibold text-slate-950 disabled:opacity-50"
            >
              {saving ? 'Desant...' : 'Desar'}
            </button>
          </div>
        </form>
      </dialog>
    </div>
  );
}
