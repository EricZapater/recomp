import { useState } from 'react';
import { Eye, Palette, RotateCcw, Sparkles } from 'lucide-react';
import {
  computeAvatarLoadout,
  EVOLUTION_PREVIEW_PRESETS,
  HAIR_COLORS,
  HAIR_STYLES,
  SKIN_TONES,
  type AvatarAppearance,
  type AvatarStatsInput,
} from './avatarEvolution';
import { RpgHeroAvatar } from './RpgHeroAvatar';

interface RpgHeroCardProps {
  stats: AvatarStatsInput;
  appearance: AvatarAppearance;
  onChangeAppearance: (next: AvatarAppearance) => void;
}

export function RpgHeroCard({ stats, appearance, onChangeAppearance }: RpgHeroCardProps) {
  const [previewId, setPreviewId] = useState<string | null>(null);
  const [showPreviewBar, setShowPreviewBar] = useState(false);
  const [showCustomizer, setShowCustomizer] = useState(false);

  const previewPreset = previewId
    ? EVOLUTION_PREVIEW_PRESETS.find((p) => p.id === previewId) ?? null
    : null;
  const activeStats = previewPreset ? previewPreset.stats : stats;
  const loadout = computeAvatarLoadout(activeStats);

  return (
    <section className="space-y-4 rounded-2xl border border-emerald-500/30 bg-gradient-to-br from-slate-900 via-slate-900 to-emerald-950/25 p-4">
      <div className="grid gap-4 sm:grid-cols-[220px_1fr] sm:items-center">
        {/* Left: Avatar showcase */}
        <div className="relative flex flex-col items-center rounded-2xl border border-slate-800/80 bg-slate-950/60 px-2 pb-3 pt-2">
          {previewPreset && (
            <span className="mb-1 rounded-full bg-amber-500/20 px-2.5 py-0.5 text-[10px] font-semibold text-amber-300 ring-1 ring-amber-500/40">
              Previsualització · {previewPreset.shortLabel}
            </span>
          )}
          <RpgHeroAvatar stats={activeStats} appearance={appearance} />
          <div className="mt-1 text-center">
            <p className="text-xs font-bold text-white">
              {activeStats.rank} · <span className="text-emerald-300">{loadout.physiqueName}</span>
            </p>
            <p className="text-[11px] text-slate-400">{activeStats.archetypeName}</p>
          </div>
        </div>

        {/* Right: Loadout & Next Unlocks */}
        <div className="space-y-3.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-1.5">
              <Sparkles className="h-4 w-4 text-emerald-400" aria-hidden="true" />
              <h2 className="text-sm font-semibold text-white">El teu Heroi RPG</h2>
            </div>

            <div className="flex flex-wrap items-center gap-1.5">
              <button
                type="button"
                onClick={() => {
                  setShowPreviewBar((v) => !v);
                  setShowCustomizer(false);
                }}
                className={`inline-flex min-h-[32px] items-center gap-1 rounded-lg px-2.5 text-[11px] font-semibold transition ${
                  showPreviewBar || previewPreset
                    ? 'bg-amber-500/20 text-amber-300 ring-1 ring-amber-500/40'
                    : 'border border-slate-700 bg-slate-950 text-slate-300 hover:bg-slate-800'
                }`}
              >
                <Eye className="h-3.5 w-3.5" aria-hidden="true" />
                <span>Evolució</span>
              </button>
              <button
                type="button"
                onClick={() => {
                  setShowCustomizer((v) => !v);
                  setShowPreviewBar(false);
                }}
                className={`inline-flex min-h-[32px] items-center gap-1 rounded-lg px-2.5 text-[11px] font-semibold transition ${
                  showCustomizer
                    ? 'bg-emerald-500/20 text-emerald-300 ring-1 ring-emerald-500/40'
                    : 'border border-slate-700 bg-slate-950 text-slate-300 hover:bg-slate-800'
                }`}
              >
                <Palette className="h-3.5 w-3.5" aria-hidden="true" />
                <span>Personalitzar</span>
              </button>
            </div>
          </div>

          {/* Equipped Gear Grid */}
          <div className="grid grid-cols-2 gap-2">
            {loadout.equippedItems.map((item) => (
              <div
                key={item.slot}
                className={`rounded-xl border px-2.5 py-2 text-[11px] ${item.badgeClass}`}
              >
                <p className="text-[10px] uppercase tracking-wide opacity-75">{item.slot}</p>
                <p className="truncate font-semibold">{item.name}</p>
              </div>
            ))}
          </div>

          {/* Next Visual Unlocks */}
          {loadout.nextUnlocks.length > 0 && !previewPreset && (
            <div className="space-y-2 rounded-xl border border-slate-800/80 bg-slate-950/50 p-3">
              <p className="text-[11px] font-semibold text-slate-300">Pròxims desbloquejos visuals</p>
              <div className="space-y-2">
                {loadout.nextUnlocks.map((u) => (
                  <div key={u.label} className="space-y-1">
                    <div className="flex items-center justify-between gap-2 text-[11px]">
                      <span className="truncate text-slate-200">{u.label}</span>
                      <span className="shrink-0 tabular-nums text-emerald-300">
                        {u.requirement} ({u.progressPct}%)
                      </span>
                    </div>
                    <div className="h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                      <div
                        className="h-full rounded-full bg-emerald-400 transition-all duration-300"
                        style={{ width: `${u.progressPct}%` }}
                      />
                    </div>
                  </div>
                ))}
              </div>
            </div>
          )}
        </div>
      </div>

      {/* Preview Evolution Bar */}
      {showPreviewBar && (
        <div className="space-y-2 rounded-xl border border-amber-500/30 bg-slate-950/80 p-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-xs font-medium text-amber-200">
              Mira com evolucionarà el teu heroi a cada rang:
            </p>
            {previewPreset && (
              <button
                type="button"
                onClick={() => setPreviewId(null)}
                className="inline-flex items-center gap-1 rounded-lg bg-emerald-500/20 px-2.5 py-1 text-[11px] font-semibold text-emerald-300 hover:bg-emerald-500/30"
              >
                <RotateCcw className="h-3 w-3" aria-hidden="true" />
                Tornar al meu heroi real
              </button>
            )}
          </div>
          <div className="grid grid-cols-3 gap-1.5 sm:grid-cols-6">
            {EVOLUTION_PREVIEW_PRESETS.map((preset) => {
              const active = previewId === preset.id;
              return (
                <button
                  key={preset.id}
                  type="button"
                  onClick={() => setPreviewId(preset.id)}
                  className={`min-h-[34px] rounded-lg px-2 text-xs font-semibold transition ${
                    active
                      ? 'bg-amber-400 text-slate-950'
                      : 'border border-slate-700 bg-slate-900 text-slate-300 hover:border-amber-500/50 hover:text-white'
                  }`}
                >
                  {preset.shortLabel}
                </button>
              );
            })}
          </div>
        </div>
      )}

      {/* Customizer Bar */}
      {showCustomizer && (
        <div className="grid gap-3 rounded-xl border border-emerald-500/30 bg-slate-950/80 p-3 sm:grid-cols-3">
          <div className="space-y-1.5">
            <p className="text-[11px] font-medium text-slate-300">To de pell</p>
            <div className="flex flex-wrap gap-2">
              {SKIN_TONES.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  title={t.label}
                  aria-label={`Pell ${t.label}`}
                  onClick={() => onChangeAppearance({ ...appearance, skinId: t.id })}
                  className={`h-7 w-7 rounded-full border-2 transition ${
                    appearance.skinId === t.id ? 'scale-110 border-emerald-400' : 'border-slate-700'
                  }`}
                  style={{ backgroundColor: t.fill }}
                />
              ))}
            </div>
          </div>

          <div className="space-y-1.5">
            <p className="text-[11px] font-medium text-slate-300">Pentinat</p>
            <div className="flex flex-wrap gap-1.5">
              {HAIR_STYLES.map((h) => (
                <button
                  key={h.id}
                  type="button"
                  onClick={() => onChangeAppearance({ ...appearance, hairStyle: h.id })}
                  className={`rounded-lg px-2 py-1 text-[11px] font-semibold transition ${
                    appearance.hairStyle === h.id
                      ? 'bg-emerald-500 text-slate-950'
                      : 'border border-slate-700 bg-slate-900 text-slate-300 hover:text-white'
                  }`}
                >
                  {h.label}
                </button>
              ))}
            </div>
          </div>

          <div className="space-y-1.5">
            <p className="text-[11px] font-medium text-slate-300">Color de cabell</p>
            <div className="flex flex-wrap gap-2">
              {HAIR_COLORS.map((hc) => (
                <button
                  key={hc.id}
                  type="button"
                  title={hc.label}
                  aria-label={`Cabell ${hc.label}`}
                  onClick={() => onChangeAppearance({ ...appearance, hairColorId: hc.id })}
                  className={`h-7 w-7 rounded-full border-2 transition ${
                    appearance.hairColorId === hc.id ? 'scale-110 border-emerald-400' : 'border-slate-700'
                  }`}
                  style={{ backgroundColor: hc.fill }}
                />
              ))}
            </div>
          </div>
        </div>
      )}
    </section>
  );
}
