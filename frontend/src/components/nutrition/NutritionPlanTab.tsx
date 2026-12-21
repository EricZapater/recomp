import { useEffect, useState, type ChangeEvent, type FormEvent } from 'react';
import { Check, Loader2, Sparkles } from 'lucide-react';
import { applyNutritionPlan, parseNutritionPlan } from '../../api/nutrition';
import { updateNutritionPlanSettings } from '../../api/settings';
import { compressImageForUpload, formatFileSize } from '../../utils/image';
import { CarbEquivalentsTab } from './CarbEquivalentsTab';
import { MealTemplatesTab } from './MealTemplatesTab';
import type {
  ApplyNutritionPlanResult,
  CarbEquivalent,
  CarbPayload,
  MealTemplate,
  ParsedNutritionPlan,
  TemplatePayload,
  UserSettings,
} from '../../types/api';

const PRESETS = [
  { key: 'recomp', label: 'Recomposició', p: 180, c: 185, f: 70 },
  { key: 'cut', label: 'Dèficit', p: 180, c: 120, f: 60 },
  { key: 'maint', label: 'Manteniment', p: 175, c: 265, f: 70 },
  { key: 'bulk', label: 'Volum', p: 180, c: 325, f: 70 },
] as const;

const RULE_CHIPS = [
  'Proteïna ≥ 1.8g/kg',
  'Sopar baix en hidrats',
  '1 àpat lliure/setmana',
  '3L aigua/dia',
] as const;

interface NutritionPlanTabProps {
  settings: UserSettings | null;
  templates: MealTemplate[];
  equivalents: CarbEquivalent[];
  onSettingsUpdated: (updated: UserSettings) => void;
  onLogTemplate: (tpl: MealTemplate) => Promise<void>;
  onCreateTemplate: (payload: TemplatePayload) => Promise<void>;
  onUpdateTemplate: (id: number, payload: TemplatePayload) => Promise<void>;
  onDeleteTemplate: (id: number) => Promise<void>;
  onCreateCarb: (payload: CarbPayload) => Promise<void>;
  onUpdateCarb: (id: number, payload: CarbPayload) => Promise<void>;
  onDeleteCarb: (id: number) => Promise<void>;
  onImportDefaults: () => Promise<void>;
  onPlanImported: (res: ApplyNutritionPlanResult) => Promise<void>;
}

export function NutritionPlanTab({
  settings,
  templates,
  equivalents,
  onSettingsUpdated,
  onLogTemplate,
  onCreateTemplate,
  onUpdateTemplate,
  onDeleteTemplate,
  onCreateCarb,
  onUpdateCarb,
  onDeleteCarb,
  onImportDefaults,
  onPlanImported,
}: NutritionPlanTabProps) {
  const [preset, setPreset] = useState<string>('recomp');
  const [protein, setProtein] = useState<number>(180);
  const [carbs, setCarbs] = useState<number>(185);
  const [fat, setFat] = useState<number>(70);
  const [notes, setNotes] = useState<string>('');
  const [dayModeEnabled, setDayModeEnabled] = useState(false);
  const [trainKcalDelta, setTrainKcalDelta] = useState(250);
  const [trainCarbsDelta, setTrainCarbsDelta] = useState(60);
  const [savingTargets, setSavingTargets] = useState(false);
  const [saveFeedback, setSaveFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  // Inline 1-step plan importer / AI adjuster
  const [importMode, setImportMode] = useState<'pdf' | 'text' | 'coach'>('pdf');
  const [files, setFiles] = useState<File[]>([]);
  const [preparingFiles, setPreparingFiles] = useState(false);
  const [rawText, setRawText] = useState('');
  const [coachPrompt, setCoachPrompt] = useState('Vull baixar 150 kcal traient hidrats al sopar');
  const [parsing, setParsing] = useState(false);
  const [applying, setApplying] = useState(false);
  const [importError, setImportError] = useState<string | null>(null);
  const [parsedPlan, setParsedPlan] = useState<ParsedNutritionPlan | null>(null);
  const [replaceTemplates, setReplaceTemplates] = useState(true);
  const [replaceCarbs, setReplaceCarbs] = useState(false);
  const [updateTargets, setUpdateTargets] = useState(true);
  const [updateNotes, setUpdateNotes] = useState(true);

  useEffect(() => {
    if (!settings) return;
    setProtein(settings.protein_g_target || 180);
    setCarbs(settings.carbs_g_target || 185);
    setFat(settings.fat_g_target || 70);
    setNotes(settings.nutritionist_notes ?? '');
    const dt = settings.nutrition_day_targets;
    setPreset(dt?.preset || '');
    setDayModeEnabled(Boolean(dt?.enabled));
    setTrainKcalDelta(dt?.training_kcal_delta ?? 250);
    setTrainCarbsDelta(dt?.training_carbs_delta ?? 60);
  }, [settings]);

  const calcKcal = protein * 4 + carbs * 4 + fat * 9;
  const pPct = calcKcal > 0 ? Math.round(((protein * 4) / calcKcal) * 100) : 0;
  const cPct = calcKcal > 0 ? Math.round(((carbs * 4) / calcKcal) * 100) : 0;
  const fPct = Math.max(0, 100 - pPct - cPct);

  const handleSelectPreset = (p: (typeof PRESETS)[number]) => {
    setPreset(p.key);
    setProtein(p.p);
    setCarbs(p.c);
    setFat(p.f);
    setSaveFeedback(null);
  };

  const handleToggleRuleChip = (chip: string) => {
    setNotes((prev) => {
      const trimmed = prev.trim();
      if (trimmed.toLowerCase().includes(chip.toLowerCase())) {
        return trimmed
          .split('\n')
          .filter((line) => !line.toLowerCase().includes(chip.toLowerCase()))
          .join('\n')
          .trim();
      }
      return trimmed ? `${trimmed}\n- ${chip}` : `- ${chip}`;
    });
    setSaveFeedback(null);
  };

  const handleSaveTargets = async () => {
    setSavingTargets(true);
    setSaveFeedback(null);
    try {
      const updated = await updateNutritionPlanSettings({
        kcal_target: calcKcal,
        protein_g_target: protein,
        carbs_g_target: carbs,
        fat_g_target: fat,
        nutritionist_notes: notes.trim(),
        nutrition_day_targets: {
          enabled: dayModeEnabled,
          preset,
          training_kcal_delta: dayModeEnabled ? Number(trainKcalDelta) || 0 : 0,
          training_carbs_delta: dayModeEnabled ? Number(trainCarbsDelta) || 0 : 0,
          training_protein_delta: 0,
          training_fat_delta: 0,
        },
      });
      onSettingsUpdated(updated);
      setSaveFeedback({ type: 'ok', text: 'Pauta i objectius desats correctament.' });
    } catch (err) {
      setSaveFeedback({
        type: 'err',
        text: err instanceof Error ? err.message : 'Error desant la pauta',
      });
    } finally {
      setSavingTargets(false);
    }
  };

  const handleFilesSelected = async (e: ChangeEvent<HTMLInputElement>) => {
    const picked = Array.from(e.target.files ?? []).slice(0, 5);
    e.target.value = '';
    if (picked.length === 0) return;

    setPreparingFiles(true);
    setImportError(null);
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
      setImportError(err instanceof Error ? err.message : 'Error preparant fitxers');
    } finally {
      setPreparingFiles(false);
    }
  };

  const handleParsePlan = async (e: FormEvent) => {
    e.preventDefault();
    setParsing(true);
    setImportError(null);
    try {
      const fd = new FormData();
      if (importMode === 'pdf') {
        for (const f of files) fd.append('files', f);
        if (rawText.trim()) fd.append('text', rawText.trim());
      } else if (importMode === 'text') {
        fd.append('text', rawText.trim());
      } else {
        const ctxText = `Pauta actual: ${calcKcal} kcal (P ${protein}g, C ${carbs}g, G ${fat}g). Notes actuals: ${notes || 'cap'}. Plantilles actuals: ${templates.map((t) => `${t.meal_type}: ${t.name} (${t.kcal} kcal)`).join('; ')}.\nCanvi sol·licitat per l'usuari: ${coachPrompt.trim()}`;
        fd.append('text', ctxText);
      }

      const res = await parseNutritionPlan(fd);
      setParsedPlan(res.plan);
      setUpdateTargets(res.plan.kcal_target >= 800);
      setUpdateNotes(Boolean(res.plan.nutritionist_notes.trim()));
    } catch (err) {
      setImportError(err instanceof Error ? err.message : 'Error processant la pauta amb IA');
    } finally {
      setParsing(false);
    }
  };

  const handleApplyParsed = async () => {
    if (!parsedPlan) return;
    setApplying(true);
    setImportError(null);
    try {
      const res = await applyNutritionPlan({
        plan: parsedPlan,
        replace_templates: replaceTemplates,
        replace_carbs: replaceCarbs,
        update_targets: updateTargets,
        update_notes: updateNotes,
      });
      await onPlanImported(res);
      setParsedPlan(null);
      setFiles([]);
      setRawText('');
    } catch (err) {
      setImportError(err instanceof Error ? err.message : 'Error aplicant la nova pauta');
    } finally {
      setApplying(false);
    }
  };

  const canParse =
    importMode === 'pdf'
      ? files.length > 0 || rawText.trim().length > 0
      : importMode === 'text'
        ? rawText.trim().length > 0
        : coachPrompt.trim().length > 0;

  return (
    <div className="space-y-5">
      {/* 1. Perfil, Macros, Dia entreno/descans i Normes del nutri */}
      <section className="space-y-4 rounded-2xl border border-slate-800 bg-slate-900/70 p-4 sm:p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-sm font-semibold text-white">Perfil i objectius diaris</h2>
            <p className="text-xs text-slate-400">
              Tot unificat: macros, presets, normes del nutricionista i opcional entreno vs descans.
            </p>
          </div>
          <label className="inline-flex items-center gap-2 rounded-xl border border-slate-700 bg-slate-950/70 px-3 py-1.5 text-xs text-slate-200">
            <input
              type="checkbox"
              checked={dayModeEnabled}
              onChange={(e) => {
                setDayModeEnabled(e.target.checked);
                setSaveFeedback(null);
              }}
              className="h-4 w-4 accent-emerald-500"
            />
            <span>Diferenciar entreno vs descans</span>
          </label>
        </div>

        {/* Presets */}
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          {PRESETS.map((p) => {
            const pKcal = p.p * 4 + p.c * 4 + p.f * 9;
            const active = preset === p.key;
            return (
              <button
                key={p.key}
                type="button"
                onClick={() => handleSelectPreset(p)}
                className={`rounded-xl border px-3 py-2 text-left text-xs transition ${
                  active
                    ? 'border-emerald-500 bg-emerald-500/15 text-emerald-200'
                    : 'border-slate-800 bg-slate-950/60 text-slate-300 hover:border-slate-600'
                }`}
              >
                <div className="font-semibold">{p.label}</div>
                <div className="mt-0.5 text-[11px] tabular-nums opacity-80">{pKcal} kcal</div>
              </button>
            );
          })}
        </div>

        {/* Training vs rest delta */}
        {dayModeEnabled && (
          <div className="grid grid-cols-1 gap-3 rounded-xl border border-slate-800 bg-slate-950/70 p-3.5 sm:grid-cols-2">
            <div className="space-y-2">
              <div className="flex items-center justify-between text-xs">
                <span className="font-semibold text-sky-300">Dia d&apos;entreno</span>
                <span className="tabular-nums text-slate-200">
                  {calcKcal + (Number(trainKcalDelta) || 0)} kcal · C {carbs + (Number(trainCarbsDelta) || 0)}g
                </span>
              </div>
              <div className="grid grid-cols-2 gap-2">
                <label className="text-[11px] text-slate-400">
                  Extra kcal
                  <input
                    type="number"
                    value={trainKcalDelta}
                    onChange={(e) => setTrainKcalDelta(Number(e.target.value))}
                    className="mt-1 min-h-[36px] w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 text-xs text-white"
                  />
                </label>
                <label className="text-[11px] text-slate-400">
                  Extra hidrats (g)
                  <input
                    type="number"
                    value={trainCarbsDelta}
                    onChange={(e) => setTrainCarbsDelta(Number(e.target.value))}
                    className="mt-1 min-h-[36px] w-full rounded-lg border border-slate-700 bg-slate-900 px-2.5 text-xs text-white"
                  />
                </label>
              </div>
            </div>
            <div className="flex flex-col justify-center space-y-1 sm:border-l sm:border-slate-800 sm:pl-4">
              <span className="text-xs font-semibold text-emerald-300">Dia de descans (base)</span>
              <p className="text-sm font-bold tabular-nums text-white">
                {calcKcal} kcal · P {protein}g · C {carbs}g · G {fat}g
              </p>
            </div>
          </div>
        )}

        {/* Live Macro Bar + Sliders */}
        <div className="space-y-3">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <div>
              <span className="text-2xl font-bold tabular-nums text-white">{calcKcal}</span>
              <span className="ml-1.5 text-xs text-slate-400">kcal totals (4P + 4C + 9G)</span>
            </div>
            <span className="text-xs tabular-nums text-slate-400">
              {pPct}% P · {cPct}% C · {fPct}% G
            </span>
          </div>

          <div className="flex h-3 w-full overflow-hidden rounded-full bg-slate-800">
            <div className="h-full bg-emerald-400 transition-all" style={{ width: `${pPct}%` }} />
            <div className="h-full bg-sky-400 transition-all" style={{ width: `${cPct}%` }} />
            <div className="h-full bg-violet-400 transition-all" style={{ width: `${fPct}%` }} />
          </div>

          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            <label className="space-y-1.5 text-xs">
              <span className="flex justify-between font-semibold text-emerald-300">
                <span>Proteïna</span>
                <span className="tabular-nums">{protein} g</span>
              </span>
              <input
                type="range"
                min={80}
                max={260}
                step={5}
                value={protein}
                onChange={(e) => {
                  setProtein(Number(e.target.value));
                  setPreset('');
                  setSaveFeedback(null);
                }}
                className="w-full accent-emerald-400"
              />
            </label>

            <label className="space-y-1.5 text-xs">
              <span className="flex justify-between font-semibold text-sky-300">
                <span>Hidrats</span>
                <span className="tabular-nums">{carbs} g</span>
              </span>
              <input
                type="range"
                min={40}
                max={450}
                step={5}
                value={carbs}
                onChange={(e) => {
                  setCarbs(Number(e.target.value));
                  setPreset('');
                  setSaveFeedback(null);
                }}
                className="w-full accent-sky-400"
              />
            </label>

            <label className="space-y-1.5 text-xs">
              <span className="flex justify-between font-semibold text-violet-300">
                <span>Greixos</span>
                <span className="tabular-nums">{fat} g</span>
              </span>
              <input
                type="range"
                min={35}
                max={150}
                step={5}
                value={fat}
                onChange={(e) => {
                  setFat(Number(e.target.value));
                  setPreset('');
                  setSaveFeedback(null);
                }}
                className="w-full accent-violet-400"
              />
            </label>
          </div>
        </div>

        {/* Nutritionist rules inline */}
        <div className="space-y-2 border-t border-slate-800 pt-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <label htmlFor="pauta-notes" className="text-xs font-semibold text-slate-200">
              Normes del nutricionista (usades pel Coach IA)
            </label>
          </div>
          <div className="flex flex-wrap gap-1.5">
            {RULE_CHIPS.map((chip) => {
              const active = notes.toLowerCase().includes(chip.toLowerCase());
              return (
                <button
                  key={chip}
                  type="button"
                  onClick={() => handleToggleRuleChip(chip)}
                  className={`rounded-full border px-2.5 py-1 text-[11px] font-medium transition ${
                    active
                      ? 'border-emerald-500/40 bg-emerald-500/15 text-emerald-300'
                      : 'border-slate-700 bg-slate-950 text-slate-300 hover:border-slate-500'
                  }`}
                >
                  {chip}
                </button>
              );
            })}
          </div>
          <textarea
            id="pauta-notes"
            rows={3}
            value={notes}
            onChange={(e) => {
              setNotes(e.target.value);
              setSaveFeedback(null);
            }}
            placeholder="Ex: Prioritzar proteïna magra a cada àpat, 1 àpat lliure per setmana..."
            className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder:text-slate-500"
          />
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2">
          {saveFeedback ? (
            <span
              className={`text-xs font-medium ${
                saveFeedback.type === 'ok' ? 'text-emerald-300' : 'text-rose-300'
              }`}
            >
              {saveFeedback.text}
            </span>
          ) : (
            <span />
          )}
          <button
            type="button"
            disabled={savingTargets}
            onClick={() => void handleSaveTargets()}
            className="inline-flex min-h-[40px] items-center gap-1.5 rounded-xl bg-emerald-500 px-4 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
          >
            {savingTargets ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Check className="h-3.5 w-3.5" />}
            <span>{savingTargets ? 'Desant...' : 'Desar pauta i objectius'}</span>
          </button>
        </div>
      </section>

      {/* 2. Canviar / Importar Pauta (1 sol pas) */}
      <section className="space-y-3.5 rounded-2xl border border-sky-500/30 bg-slate-900/70 p-4 sm:p-5">
        <div>
          <div className="flex items-center gap-2">
            <Sparkles className="h-4 w-4 text-sky-400" aria-hidden="true" />
            <h2 className="text-sm font-semibold text-white">Canviar o importar pauta (1 sol pas)</h2>
          </div>
          <p className="mt-0.5 text-xs text-slate-400">
            Puja un PDF/foto del nutri, enganxa text o demana un ajust ràpid amb previsualització Abans → Després.
          </p>
        </div>

        {importError && (
          <div role="alert" className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
            {importError}
          </div>
        )}

        <div className="inline-flex flex-wrap gap-1 rounded-xl border border-slate-800 bg-slate-950 p-1">
          {(
            [
              { key: 'pdf', label: 'PDF / Foto' },
              { key: 'text', label: 'Text lliure' },
              { key: 'coach', label: 'Ajustar amb IA' },
            ] as const
          ).map((m) => (
            <button
              key={m.key}
              type="button"
              onClick={() => {
                setImportMode(m.key);
                setParsedPlan(null);
                setImportError(null);
              }}
              className={`rounded-lg px-3 py-1.5 text-xs font-semibold transition ${
                importMode === m.key ? 'bg-sky-500 text-slate-950' : 'text-slate-400 hover:text-white'
              }`}
            >
              {m.label}
            </button>
          ))}
        </div>

        <form onSubmit={handleParsePlan} className="space-y-3">
          {importMode === 'pdf' && (
            <div className="space-y-2">
              <input
                type="file"
                multiple
                accept="application/pdf,image/*"
                onChange={(e) => void handleFilesSelected(e)}
                className="block w-full text-xs text-slate-300 file:mr-3 file:rounded-xl file:border-0 file:bg-slate-800 file:px-3 file:py-2 file:text-xs file:font-semibold file:text-slate-100 hover:file:bg-slate-700"
              />
              {files.length > 0 && (
                <ul className="space-y-1 text-xs text-slate-300">
                  {files.map((f, i) => (
                    <li key={`${f.name}-${i}`} className="flex items-center justify-between rounded-lg bg-slate-950/80 px-2.5 py-1.5">
                      <span className="truncate">{f.name}</span>
                      <span className="ml-2 shrink-0 tabular-nums text-slate-400">{formatFileSize(f.size)}</span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )}

          {importMode === 'text' && (
            <textarea
              rows={3}
              value={rawText}
              onChange={(e) => setRawText(e.target.value)}
              placeholder="Enganxa aquí el text de la dieta o resum del nutricionista..."
              className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-xs text-white placeholder:text-slate-500"
            />
          )}

          {importMode === 'coach' && (
            <div className="space-y-2">
              <div className="flex flex-wrap gap-1.5">
                {[
                  'Baixar 150 kcal traient hidrats al sopar',
                  'Pujar la proteïna a 190g mantenint calories',
                ].map((sample) => (
                  <button
                    key={sample}
                    type="button"
                    onClick={() => setCoachPrompt(sample)}
                    className="rounded-full border border-slate-700 bg-slate-950 px-2.5 py-1 text-[11px] text-slate-300 hover:border-sky-500/40"
                  >
                    «{sample}»
                  </button>
                ))}
              </div>
              <input
                type="text"
                value={coachPrompt}
                onChange={(e) => setCoachPrompt(e.target.value)}
                className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-xs text-white"
              />
            </div>
          )}

          <div className="flex justify-end">
            <button
              type="submit"
              disabled={parsing || preparingFiles || !canParse}
              className="inline-flex min-h-[40px] items-center gap-1.5 rounded-xl bg-sky-500 px-4 text-xs font-semibold text-slate-950 hover:bg-sky-400 disabled:opacity-50"
            >
              {parsing ? <Loader2 className="h-3.5 w-3.5 animate-spin" /> : <Sparkles className="h-3.5 w-3.5" />}
              <span>{parsing ? 'Analitzant pauta...' : 'Previsualitzar canvis (Abans → Després)'}</span>
            </button>
          </div>
        </form>

        {/* Diff preview */}
        {parsedPlan && (
          <div className="space-y-3 rounded-xl border border-emerald-500/40 bg-slate-950/90 p-3.5">
            <h3 className="text-xs font-semibold uppercase tracking-wider text-emerald-300">
              Previsualització Abans → Després
            </h3>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs tabular-nums">
                <thead>
                  <tr className="border-b border-slate-800 text-slate-400">
                    <th className="py-1.5 pr-3">Concepte</th>
                    <th className="py-1.5 px-3">Actual</th>
                    <th className="py-1.5 px-3">Nou</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800/80">
                  <tr>
                    <td className="py-1.5 pr-3 font-medium text-slate-200">Calories</td>
                    <td className="py-1.5 px-3 text-slate-400">{calcKcal} kcal</td>
                    <td className="py-1.5 px-3 font-semibold text-white">{parsedPlan.kcal_target} kcal</td>
                  </tr>
                  <tr>
                    <td className="py-1.5 pr-3 font-medium text-slate-200">Proteïna / Hidrats / Greixos</td>
                    <td className="py-1.5 px-3 text-slate-400">
                      {protein}P · {carbs}C · {fat}G
                    </td>
                    <td className="py-1.5 px-3 font-semibold text-white">
                      {parsedPlan.protein_g_target}P · {parsedPlan.carbs_g_target}C · {parsedPlan.fat_g_target}G
                    </td>
                  </tr>
                  <tr>
                    <td className="py-1.5 pr-3 font-medium text-slate-200">Plantilles</td>
                    <td className="py-1.5 px-3 text-slate-400">{templates.length}</td>
                    <td className="py-1.5 px-3 font-semibold text-white">{parsedPlan.meal_templates.length}</td>
                  </tr>
                  <tr>
                    <td className="py-1.5 pr-3 font-medium text-slate-200">Equivalències</td>
                    <td className="py-1.5 px-3 text-slate-400">{equivalents.length}</td>
                    <td className="py-1.5 px-3 font-semibold text-white">{parsedPlan.carb_equivalents.length}</td>
                  </tr>
                </tbody>
              </table>
            </div>

            <div className="grid grid-cols-1 gap-2 text-xs sm:grid-cols-2">
              <label className="inline-flex items-center gap-2 text-slate-300">
                <input
                  type="checkbox"
                  checked={updateTargets}
                  onChange={(e) => setUpdateTargets(e.target.checked)}
                  className="h-4 w-4 accent-emerald-500"
                />
                <span>Actualitzar objectius diaris</span>
              </label>
              <label className="inline-flex items-center gap-2 text-slate-300">
                <input
                  type="checkbox"
                  checked={updateNotes}
                  onChange={(e) => setUpdateNotes(e.target.checked)}
                  className="h-4 w-4 accent-emerald-500"
                />
                <span>Actualitzar normes del nutri</span>
              </label>
              <label className="inline-flex items-center gap-2 text-slate-300">
                <input
                  type="checkbox"
                  checked={replaceTemplates}
                  onChange={(e) => setReplaceTemplates(e.target.checked)}
                  className="h-4 w-4 accent-emerald-500"
                />
                <span>Substituir plantilles anteriors</span>
              </label>
              <label className="inline-flex items-center gap-2 text-slate-300">
                <input
                  type="checkbox"
                  checked={replaceCarbs}
                  onChange={(e) => setReplaceCarbs(e.target.checked)}
                  className="h-4 w-4 accent-emerald-500"
                />
                <span>Substituir equivalències</span>
              </label>
            </div>

            <div className="flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setParsedPlan(null)}
                className="min-h-[38px] rounded-xl border border-slate-700 px-3 text-xs text-slate-300"
              >
                Cancel·lar
              </button>
              <button
                type="button"
                disabled={applying}
                onClick={() => void handleApplyParsed()}
                className="min-h-[38px] rounded-xl bg-emerald-500 px-4 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
              >
                {applying ? 'Aplicant...' : 'Aplicar nova pauta'}
              </button>
            </div>
          </div>
        )}
      </section>

      {/* 3. Plantilles d'àpats */}
      <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/50 p-4">
        <h2 className="text-sm font-semibold text-white">Plantilles d&apos;àpats ({templates.length})</h2>
        <MealTemplatesTab
          templates={templates}
          onLogTemplate={onLogTemplate}
          onCreateTemplate={onCreateTemplate}
          onUpdateTemplate={onUpdateTemplate}
          onDeleteTemplate={onDeleteTemplate}
          onImportDefaults={onImportDefaults}
          onPlanImported={onPlanImported}
        />
      </section>

      {/* 4. Equivalències de carbohidrats */}
      <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/50 p-4">
        <h2 className="text-sm font-semibold text-white">Equivalències de carbohidrats ({equivalents.length})</h2>
        <CarbEquivalentsTab
          equivalents={equivalents}
          onCreate={onCreateCarb}
          onUpdate={onUpdateCarb}
          onDelete={onDeleteCarb}
          onImportDefaults={onImportDefaults}
        />
      </section>
    </div>
  );
}
