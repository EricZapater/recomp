import { useRef, useState, type FormEvent } from 'react';
import { Download, Pencil, Plus, Trash2 } from 'lucide-react';
import type { CarbEquivalent, CarbPayload } from '../../types/api';

interface CarbEquivalentsTabProps {
  equivalents: CarbEquivalent[];
  onCreate: (payload: CarbPayload) => Promise<void>;
  onUpdate: (id: number, payload: CarbPayload) => Promise<void>;
  onDelete: (id: number) => Promise<void>;
  onImportDefaults: () => Promise<void>;
}

export function CarbEquivalentsTab({
  equivalents,
  onCreate,
  onUpdate,
  onDelete,
  onImportDefaults,
}: CarbEquivalentsTabProps) {
  const [showCreate, setShowCreate] = useState(false);
  const [importing, setImporting] = useState(false);

  const dialogRef = useRef<HTMLDialogElement | null>(null);
  const [editing, setEditing] = useState<CarbEquivalent | null>(null);
  const [food, setFood] = useState('');
  const [rawG, setRawG] = useState('');
  const [cookedG, setCookedG] = useState('');
  const [visual, setVisual] = useState('');
  const [saving, setSaving] = useState(false);

  const reset = () => {
    setFood('');
    setRawG('');
    setCookedG('');
    setVisual('');
  };

  const openEdit = (eq: CarbEquivalent) => {
    setEditing(eq);
    setFood(eq.food);
    setRawG(eq.raw_g != null ? String(eq.raw_g) : '');
    setCookedG(eq.cooked_g);
    setVisual(eq.visual ?? '');
    dialogRef.current?.showModal();
  };

  const handleSave = async (e: FormEvent, isEdit: boolean) => {
    e.preventDefault();
    setSaving(true);
    try {
      const payload: CarbPayload = {
        food: food.trim(),
        raw_g: rawG.trim() ? Number(rawG) : null,
        cooked_g: cookedG.trim(),
        visual: visual.trim() || null,
        sort_order: isEdit ? editing?.sort_order ?? 0 : equivalents.length + 1,
      };
      if (isEdit && editing) {
        await onUpdate(editing.id, payload);
        dialogRef.current?.close();
        setEditing(null);
      } else {
        await onCreate(payload);
        setShowCreate(false);
      }
      reset();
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

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between">
        <p className="text-xs text-slate-400">Guia ràpida de racions d&apos;hidrats en pes cuit.</p>
        <button
          type="button"
          onClick={() => {
            reset();
            setShowCreate((v) => !v);
          }}
          className="inline-flex min-h-[38px] items-center gap-1 rounded-xl bg-emerald-500/15 px-3 text-xs font-semibold text-emerald-300 hover:bg-emerald-500/25"
        >
          <Plus className="h-3.5 w-3.5" aria-hidden="true" />
          <span>Afegir</span>
        </button>
      </div>

      {showCreate && (
        <form onSubmit={(e) => void handleSave(e, false)} className="space-y-3 rounded-2xl border border-emerald-500/30 bg-slate-900/80 p-4">
          <h2 className="text-sm font-semibold text-white">Nova equivalència</h2>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="carb-food" className="mb-1 block text-xs text-slate-400">Aliment</label>
              <input id="carb-food" type="text" required value={food} onChange={(e) => setFood(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
            <div>
              <label htmlFor="carb-cooked" className="mb-1 block text-xs text-slate-400">Pes cuit (ex: 175-190 g)</label>
              <input id="carb-cooked" type="text" required value={cookedG} onChange={(e) => setCookedG(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
            <div>
              <label htmlFor="carb-raw" className="mb-1 block text-xs text-slate-400">Pes cru (g, opcional)</label>
              <input id="carb-raw" type="number" min={0} value={rawG} onChange={(e) => setRawG(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
            <div>
              <label htmlFor="carb-vis" className="mb-1 block text-xs text-slate-400">Referència visual</label>
              <input id="carb-vis" type="text" value={visual} onChange={(e) => setVisual(e.target.value)} placeholder="Ex: 1 tassa plena" className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
          </div>
          <button
            type="submit"
            disabled={saving}
            className="min-h-[42px] rounded-xl bg-emerald-500 px-4 text-sm font-semibold text-slate-950 disabled:opacity-50"
          >
            {saving ? 'Desant...' : 'Desar'}
          </button>
        </form>
      )}

      {equivalents.length === 0 ? (
        <div className="rounded-2xl border border-dashed border-slate-800 bg-slate-900/40 p-6 text-center">
          <p className="text-sm font-medium text-white">Sense equivalències configurades</p>
          <button
            type="button"
            disabled={importing}
            onClick={() => void handleImport()}
            className="mt-4 inline-flex min-h-[42px] items-center gap-2 rounded-xl bg-emerald-500 px-4 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
          >
            <Download className="h-4 w-4" aria-hidden="true" />
            <span>{importing ? 'Important...' : 'Importar equivalències base'}</span>
          </button>
        </div>
      ) : (
        <div className="space-y-2.5">
          {equivalents.map((eq) => (
            <div key={eq.id} className="flex items-center justify-between gap-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
              <div className="min-w-0">
                <p className="font-semibold text-white">{eq.food}</p>
                <p className="mt-0.5 text-xs text-emerald-300">
                  Cuit: <strong>{eq.cooked_g} g</strong>
                  {eq.raw_g != null && <span className="ml-2 text-slate-400">(cru: {eq.raw_g} g)</span>}
                </p>
                {eq.visual && <p className="mt-0.5 text-xs text-slate-400">{eq.visual}</p>}
              </div>

              <div className="flex shrink-0 items-center gap-1.5">
                <button
                  type="button"
                  onClick={() => openEdit(eq)}
                  aria-label={`Editar ${eq.food}`}
                  className="flex h-9 w-9 items-center justify-center rounded-lg border border-slate-700 bg-slate-950 text-slate-300 hover:bg-slate-800"
                >
                  <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                </button>
                <button
                  type="button"
                  onClick={() => void onDelete(eq.id)}
                  aria-label={`Eliminar ${eq.food}`}
                  className="flex h-9 w-9 items-center justify-center rounded-lg border border-rose-500/30 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20"
                >
                  <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      <dialog
        ref={dialogRef}
        className="m-auto w-full max-w-md rounded-2xl border border-slate-700 bg-slate-900 p-5 text-slate-100 backdrop:bg-black/70"
      >
        <form onSubmit={(e) => void handleSave(e, true)} className="space-y-3.5">
          <h3 className="text-base font-semibold text-white">Editar equivalència</h3>
          <div>
            <label htmlFor="ed-carb-food" className="mb-1 block text-xs text-slate-400">Aliment</label>
            <input id="ed-carb-food" type="text" required value={food} onChange={(e) => setFood(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
          </div>
          <div className="grid grid-cols-2 gap-3">
            <div>
              <label htmlFor="ed-carb-raw" className="mb-1 block text-xs text-slate-400">Pes cru (g)</label>
              <input id="ed-carb-raw" type="number" min={0} value={rawG} onChange={(e) => setRawG(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
            <div>
              <label htmlFor="ed-carb-cooked" className="mb-1 block text-xs text-slate-400">Pes cuit</label>
              <input id="ed-carb-cooked" type="text" required value={cookedG} onChange={(e) => setCookedG(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
            </div>
          </div>
          <div>
            <label htmlFor="ed-carb-vis" className="mb-1 block text-xs text-slate-400">Referència visual</label>
            <input id="ed-carb-vis" type="text" value={visual} onChange={(e) => setVisual(e.target.value)} className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white" />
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
