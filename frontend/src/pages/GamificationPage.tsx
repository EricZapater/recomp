import { useCallback, useEffect, useState, type FormEvent } from 'react';
import {
  AlertTriangle,
  Backpack,
  BookOpen,
  Check,
  Coins,
  Compass,
  Crown,
  Dices,
  Flame,
  Heart,
  Loader2,
  Lock,
  MapPin,
  Pencil,
  ScrollText,
  Shield,
  Skull,
  Sparkles,
  Swords,
  Tent,
  Users,
  X,
} from 'lucide-react';
import { fetchRPGState, playRPGTurn, updateRPGHero } from '../api/gamification';
import type { RPGOption, RPGStateResponse } from '../types/api';

type RPGTab = 'adventure' | 'company' | 'chronicle';

const SCENE_META: Record<string, { label: string; className: string; icon: typeof Compass }> = {
  exploration: {
    label: 'Exploració',
    className: 'bg-sky-500/15 text-sky-300 ring-sky-500/30',
    icon: Compass,
  },
  council: {
    label: 'Consell',
    className: 'bg-amber-500/15 text-amber-300 ring-amber-500/30',
    icon: Crown,
  },
  combat: {
    label: 'Combat',
    className: 'bg-rose-500/15 text-rose-300 ring-rose-500/30',
    icon: Swords,
  },
  camp: {
    label: 'Campament',
    className: 'bg-emerald-500/15 text-emerald-300 ring-emerald-500/30',
    icon: Tent,
  },
  boss: {
    label: 'Boss de Capítol',
    className: 'bg-purple-500/20 text-purple-200 ring-purple-400/40',
    icon: Skull,
  },
};

const RISK_META: Record<string, { label: string; className: string }> = {
  low: { label: 'Risc baix', className: 'text-emerald-300 bg-emerald-500/10 ring-emerald-500/25' },
  medium: { label: 'Risc mitjà', className: 'text-amber-300 bg-amber-500/10 ring-amber-500/25' },
  high: { label: 'Risc alt', className: 'text-rose-300 bg-rose-500/10 ring-rose-500/25' },
};

const STAT_LABELS: Record<string, string> = {
  STR: 'Força',
  END: 'Resist.',
  VIT: 'Vital.',
  REC: 'Recup.',
  INT: 'Estrat.',
};

const FACTION_NAMES: Record<string, string> = {
  wolf_clan: 'Llop de Gel',
  golden_crow: "Corb d'Or",
  silver_lance: "Llança d'Argent",
};

function standingColor(rep: number): string {
  if (rep >= 85) return 'text-emerald-300';
  if (rep >= 65) return 'text-sky-300';
  if (rep >= 45) return 'text-slate-300';
  if (rep >= 30) return 'text-amber-300';
  return 'text-rose-300';
}

function barColor(rep: number): string {
  if (rep >= 85) return 'bg-emerald-400';
  if (rep >= 65) return 'bg-sky-400';
  if (rep >= 45) return 'bg-amber-300/80';
  if (rep >= 30) return 'bg-orange-400';
  return 'bg-rose-500';
}

export function GamificationPage() {
  const [state, setState] = useState<RPGStateResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [tab, setTab] = useState<RPGTab>('adventure');
  const [playingId, setPlayingId] = useState<string | null>(null);

  const [editingHero, setEditingHero] = useState(false);
  const [heroNameInput, setHeroNameInput] = useState('');
  const [heroTitleInput, setHeroTitleInput] = useState('');
  const [savingHero, setSavingHero] = useState(false);

  const loadState = useCallback(async (withSpinner = false) => {
    if (withSpinner) setLoading(true);
    setError(null);
    try {
      const res = await fetchRPGState();
      setState(res);
      setHeroNameInput(res.campaign?.hero_name ?? '');
      setHeroTitleInput(res.campaign?.hero_title ?? '');
    } catch (err) {
      setError(err instanceof Error ? err.message : "No s'ha pogut carregar l'aventura RPG");
    } finally {
      if (withSpinner) setLoading(false);
    }
  }, []);

  useEffect(() => {
    let active = true;
    setLoading(true);
    fetchRPGState()
      .then((res) => {
        if (!active) return;
        setState(res);
        setHeroNameInput(res.campaign.hero_name);
        setHeroTitleInput(res.campaign.hero_title);
      })
      .catch((err) => {
        if (!active) return;
        setError(err instanceof Error ? err.message : "No s'ha pogut carregar l'aventura RPG");
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  const handlePlayOption = async (opt: RPGOption) => {
    if (opt.locked || playingId) return;
    setPlayingId(opt.id);
    setError(null);
    try {
      const updated = await playRPGTurn(opt.id);
      setState(updated);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'No s\'ha pogut resoldre la jugada');
    } finally {
      setPlayingId(null);
    }
  };

  const handleSaveHero = async (e: FormEvent) => {
    e.preventDefault();
    if (!heroNameInput.trim()) return;
    setSavingHero(true);
    setError(null);
    try {
      await updateRPGHero(heroNameInput.trim(), heroTitleInput.trim());
      await loadState();
      setEditingHero(false);
    } catch (err) {
      setError(err instanceof Error ? err.message : "No s'ha pogut actualitzar l'heroi");
    } finally {
      setSavingHero(false);
    }
  };

  if (loading) {
    return (
      <div className="space-y-4">
        <div className="flex flex-col items-center justify-center gap-3 rounded-2xl border border-amber-500/25 bg-slate-900/80 px-6 py-14 text-center">
          <Loader2 className="h-7 w-7 animate-spin text-amber-300" aria-hidden="true" />
          <div>
            <p className="text-sm font-semibold text-amber-100">
              El Dungeon Master està preparant el torn d&apos;avui...
            </p>
            <p className="mt-1 text-xs text-slate-400">
              Calculant Punts d&apos;Acció d&apos;ahir i obrint la crònica.
            </p>
          </div>
        </div>
      </div>
    );
  }

  if (!state || !state.campaign || !state.today_turn || !state.profile || !state.level) {
    return (
      <div className="rounded-2xl border border-rose-500/40 bg-rose-500/10 p-5 text-sm text-rose-100">
        <p className="font-semibold">Error carregant la campanya RPG</p>
        {error && <p className="mt-1 text-xs text-rose-200/90">{error}</p>}
        <button
          type="button"
          onClick={() => void loadState(true)}
          className="mt-3 min-h-[38px] rounded-xl bg-rose-500/20 px-3 text-xs font-semibold text-rose-100 hover:bg-rose-500/30"
        >
          Reintentar
        </button>
      </div>
    );
  }

  const { campaign, profile, level, today_turn: turn } = state;
  const chapters = state.chapters ?? [];
  const chronicle = state.chronicle ?? [];
  const apBreakdown = turn.ap_breakdown ?? [];
  const options = turn.options ?? [];
  const factions = campaign.factions ?? [];
  const companions = campaign.companions ?? [];
  const inventory = campaign.inventory ?? [];
  const scars = campaign.scars ?? [];
  const hpPct = Math.max(0, Math.min(100, Math.round((campaign.hp / Math.max(1, campaign.max_hp)) * 100)));
  const currentChapter = chapters.find((ch) => ch.number === turn.chapter_number) ?? chapters[0];
  const sceneMeta = SCENE_META[turn.scene_type] ?? SCENE_META.exploration;
  const SceneIcon = sceneMeta.icon;
  const isPlayed = Boolean(turn.played_at);

  const statsRow = [
    { key: 'STR', val: profile.str, color: 'text-rose-300' },
    { key: 'END', val: profile.end, color: 'text-sky-300' },
    { key: 'VIT', val: profile.vit, color: 'text-emerald-300' },
    { key: 'REC', val: profile.rec, color: 'text-violet-300' },
    { key: 'INT', val: profile.int, color: 'text-amber-300' },
  ];

  const narrativeParagraphs = (turn.narrative ?? '')
    .split(/\n+/)
    .map((p) => p.trim())
    .filter(Boolean);

  return (
    <div className="space-y-4">
      {/* Hero Banner */}
      <section className="rounded-2xl border border-amber-500/25 bg-gradient-to-br from-slate-900 via-slate-900 to-amber-950/25 p-4 shadow-lg">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wider text-amber-300 ring-1 ring-amber-500/30">
                <Crown className="h-3 w-3" aria-hidden="true" />
                Saga {campaign.saga_number} · Cap. {campaign.chapter_number}/4
              </span>
              <span className="rounded-full bg-slate-800 px-2 py-0.5 text-[10px] font-semibold text-slate-300">
                Niv. {level.level} · {level.rank}
              </span>
            </div>

            {editingHero ? (
              <form onSubmit={handleSaveHero} className="mt-2.5 flex flex-wrap items-center gap-2">
                <input
                  type="text"
                  value={heroNameInput}
                  onChange={(e) => setHeroNameInput(e.target.value)}
                  maxLength={40}
                  required
                  placeholder="Nom de l'heroi"
                  className="min-h-[38px] flex-1 min-w-[140px] rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
                />
                <input
                  type="text"
                  value={heroTitleInput}
                  onChange={(e) => setHeroTitleInput(e.target.value)}
                  maxLength={50}
                  placeholder="Títol"
                  className="min-h-[38px] flex-1 min-w-[140px] rounded-xl border border-slate-700 bg-slate-950 px-3 text-xs text-slate-200"
                />
                <button
                  type="submit"
                  disabled={savingHero}
                  className="flex h-9 w-9 items-center justify-center rounded-xl bg-amber-400 text-slate-950 hover:bg-amber-300 disabled:opacity-50"
                  aria-label="Desar nom"
                >
                  <Check className="h-4 w-4" aria-hidden="true" />
                </button>
                <button
                  type="button"
                  onClick={() => setEditingHero(false)}
                  className="flex h-9 w-9 items-center justify-center rounded-xl border border-slate-700 bg-slate-950 text-slate-300"
                  aria-label="Cancel·lar"
                >
                  <X className="h-4 w-4" aria-hidden="true" />
                </button>
              </form>
            ) : (
              <div className="mt-1.5 flex items-center gap-2">
                <h1 className="truncate text-lg font-bold tracking-tight text-white">
                  {campaign.hero_name}
                </h1>
                <button
                  type="button"
                  onClick={() => setEditingHero(true)}
                  aria-label="Editar nom de l'heroi"
                  className="rounded-lg p-1 text-slate-400 hover:bg-slate-800 hover:text-amber-300"
                >
                  <Pencil className="h-3.5 w-3.5" aria-hidden="true" />
                </button>
              </div>
            )}
            {!editingHero && (
              <p className="text-xs text-amber-200/80">{campaign.hero_title}</p>
            )}
          </div>

          <div className="flex shrink-0 items-center gap-2">
            <div className="rounded-xl border border-amber-500/35 bg-amber-500/15 px-3 py-1.5 text-center">
              <p className="text-[10px] font-semibold uppercase tracking-wide text-amber-300/90">
                PA avui
              </p>
              <p className="text-xl font-extrabold leading-tight tabular-nums text-amber-200">
                {turn.ap_earned}
              </p>
            </div>
            <div className="rounded-xl border border-slate-700 bg-slate-950/80 px-2.5 py-1.5 text-center">
              <p className="flex items-center justify-center gap-1 text-[10px] font-semibold uppercase text-slate-400">
                <Coins className="h-3 w-3 text-amber-400" aria-hidden="true" /> Or
              </p>
              <p className="text-base font-bold leading-tight tabular-nums text-slate-100">
                {campaign.gold}
              </p>
            </div>
          </div>
        </div>

        {/* HP Bar */}
        <div className="mt-3 space-y-1">
          <div className="flex items-center justify-between text-xs tabular-nums">
            <span className="inline-flex items-center gap-1 font-medium text-rose-200">
              <Heart className="h-3.5 w-3.5 text-rose-400" aria-hidden="true" /> Salut
            </span>
            <span className="text-slate-300">
              <strong className="text-white">{campaign.hp}</strong> / {campaign.max_hp} HP
            </span>
          </div>
          <div className="h-2.5 w-full overflow-hidden rounded-full bg-slate-800">
            <div
              className={`h-full rounded-full transition-all duration-300 ${
                hpPct > 55 ? 'bg-emerald-400' : hpPct > 30 ? 'bg-amber-400' : 'bg-rose-500'
              }`}
              style={{ width: `${hpPct}%` }}
            />
          </div>
        </div>

        {/* 5 Real-Habit Attributes */}
        <div className="mt-3 grid grid-cols-5 gap-1.5">
          {statsRow.map((s) => (
            <div
              key={s.key}
              className="rounded-xl border border-slate-800/90 bg-slate-950/70 px-1.5 py-1.5 text-center"
            >
              <p className={`text-[10px] font-bold tracking-wider ${s.color}`}>{s.key}</p>
              <p className="text-sm font-bold tabular-nums text-white">{s.val}</p>
              <p className="truncate text-[9px] text-slate-500">{STAT_LABELS[s.key]}</p>
            </div>
          ))}
        </div>
      </section>

      {error && (
        <div role="alert" className="rounded-xl border border-rose-500/40 bg-rose-500/10 px-4 py-2.5 text-xs text-rose-200">
          {error}
        </div>
      )}

      {/* Sub-tabs */}
      <div role="tablist" className="grid grid-cols-3 gap-1.5 rounded-2xl border border-slate-800 bg-slate-900/60 p-1">
        {(
          [
            { key: 'adventure', label: 'Aventura', icon: Swords },
            { key: 'company', label: 'Companyia', icon: Users },
            { key: 'chronicle', label: 'Crònica', icon: BookOpen },
          ] as const
        ).map((item) => {
          const Icon = item.icon;
          return (
            <button
              key={item.key}
              role="tab"
              type="button"
              aria-selected={tab === item.key}
              onClick={() => setTab(item.key)}
              className={`flex min-h-[40px] items-center justify-center gap-1.5 rounded-xl px-2 text-xs font-semibold transition ${
                tab === item.key
                  ? 'bg-slate-800 text-amber-200 shadow'
                  : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              <Icon className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{item.label}</span>
            </button>
          );
        })}
      </div>

      {/* TAB 1: AVENTURA */}
      {tab === 'adventure' && (
        <div className="space-y-4">
          {/* Yesterday -> AP breakdown */}
          <section className="rounded-2xl border border-slate-800 bg-slate-900/70 p-3.5">
            <div className="flex items-center justify-between gap-2">
              <p className="text-xs font-semibold text-slate-200">
                Balanç d&apos;ahir ({turn.source_date}) →{' '}
                <span className="text-amber-300">{turn.ap_earned} PA</span> avui
              </p>
              <span className="text-[10px] text-slate-500">1 jugada / dia</span>
            </div>
            <div className="mt-2 flex flex-wrap gap-1.5">
              {apBreakdown.map((src) => (
                <span
                  key={src.code}
                  title={src.detail}
                  className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-medium ring-1 ${
                    src.met
                      ? 'bg-emerald-500/15 text-emerald-200 ring-emerald-500/30'
                      : 'bg-slate-950 text-slate-500 ring-slate-800'
                  }`}
                >
                  <span>{src.met ? '✓' : '·'}</span>
                  <span>{src.label}</span>
                  {src.ap > 0 && <strong className="text-amber-300">+{src.ap}</strong>}
                </span>
              ))}
            </div>
          </section>

          {/* Current Scene Card */}
          <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/80 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-1.5">
                <span
                  className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-semibold ring-1 ${sceneMeta.className}`}
                >
                  <SceneIcon className="h-3 w-3" aria-hidden="true" />
                  {sceneMeta.label}
                </span>
                <span className="inline-flex items-center gap-1 text-[11px] text-slate-400">
                  <MapPin className="h-3 w-3 text-slate-500" aria-hidden="true" />
                  {turn.location}
                </span>
              </div>
              <span className="text-[10px] font-semibold uppercase tracking-wide text-slate-400">
                {currentChapter ? `${currentChapter.title} · ` : ''}Escena {turn.scene_number}/6
              </span>
            </div>

            <h2 className="text-lg font-bold tracking-tight text-white">{turn.title}</h2>

            {turn.yesterday_hook && (
              <p className="rounded-xl border border-amber-500/25 bg-amber-500/10 px-3 py-2 text-xs italic text-amber-100/95">
                {turn.yesterday_hook}
              </p>
            )}

            <div className="space-y-2.5 text-sm leading-relaxed text-slate-200">
              {narrativeParagraphs.map((para, idx) => (
                <p key={idx}>{para}</p>
              ))}
            </div>

            {turn.enemy && (
              <div className="flex items-center justify-between gap-3 rounded-xl border border-rose-500/35 bg-rose-500/10 px-3 py-2.5">
                <div className="flex items-center gap-2 min-w-0">
                  <Skull className="h-4 w-4 shrink-0 text-rose-400" aria-hidden="true" />
                  <div className="min-w-0">
                    <p className="truncate text-xs font-bold text-rose-200">{turn.enemy.name}</p>
                    <p className="truncate text-[11px] text-rose-200/80">{turn.enemy.threat}</p>
                  </div>
                </div>
                <span className="shrink-0 rounded-full bg-rose-500/20 px-2 py-0.5 text-[10px] font-semibold tabular-nums text-rose-200">
                  Amenaça {turn.enemy.hp}
                </span>
              </div>
            )}
          </section>

          {/* Resolution Card (if played) OR Options (A/B/C/D) */}
          {isPlayed ? (
            <section
              className={`space-y-3 rounded-2xl border p-4 ${
                turn.outcome === 'critical'
                  ? 'border-amber-400/50 bg-amber-500/10'
                  : turn.outcome === 'success'
                    ? 'border-emerald-500/40 bg-emerald-500/10'
                    : 'border-rose-500/40 bg-rose-500/10'
              }`}
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <Dices className="h-4 w-4 text-amber-300" aria-hidden="true" />
                  <span className="text-sm font-bold text-white">
                    {turn.outcome === 'critical'
                      ? 'Èxit Crític!'
                      : turn.outcome === 'success'
                        ? 'Jugada Superada'
                        : 'Complicació en la Marxa'}
                  </span>
                </div>
                <span className="rounded-full bg-slate-950/70 px-2.5 py-0.5 text-[11px] font-semibold tabular-nums text-slate-200">
                  Opció {turn.chosen_option_id} · d20 ({turn.roll_d20}){' '}
                  {(turn.stat_bonus ?? 0) >= 0 ? `+${turn.stat_bonus}` : turn.stat_bonus} ={' '}
                  <strong className="text-amber-300">{turn.total_roll}</strong> vs CD {turn.difficulty}
                </span>
              </div>

              {turn.resolution_narrative && (
                <p className="text-sm leading-relaxed text-slate-100">{turn.resolution_narrative}</p>
              )}

              {turn.state_deltas && (
                <div className="flex flex-wrap gap-1.5 text-[11px] font-semibold">
                  {turn.state_deltas.hp_delta !== 0 && (
                    <span
                      className={`rounded-full px-2 py-0.5 ring-1 ${
                        turn.state_deltas.hp_delta > 0
                          ? 'bg-emerald-500/20 text-emerald-200 ring-emerald-500/30'
                          : 'bg-rose-500/20 text-rose-200 ring-rose-500/30'
                      }`}
                    >
                      {turn.state_deltas.hp_delta > 0 ? '+' : ''}
                      {turn.state_deltas.hp_delta} HP
                    </span>
                  )}
                  {turn.state_deltas.gold_delta > 0 && (
                    <span className="rounded-full bg-amber-500/20 px-2 py-0.5 text-amber-200 ring-1 ring-amber-500/30">
                      +{turn.state_deltas.gold_delta} Or
                    </span>
                  )}
                  {turn.state_deltas.faction_name && turn.state_deltas.faction_delta && (
                    <span
                      className={`rounded-full px-2 py-0.5 ring-1 ${
                        turn.state_deltas.faction_delta > 0
                          ? 'bg-sky-500/20 text-sky-200 ring-sky-500/30'
                          : 'bg-rose-500/20 text-rose-200 ring-rose-500/30'
                      }`}
                    >
                      {turn.state_deltas.faction_name}{' '}
                      {turn.state_deltas.faction_delta > 0 ? '+' : ''}
                      {turn.state_deltas.faction_delta}
                    </span>
                  )}
                  {turn.state_deltas.item_gained && (
                    <span className="rounded-full bg-purple-500/20 px-2 py-0.5 text-purple-200 ring-1 ring-purple-500/30">
                      Relíquia: {turn.state_deltas.item_gained}
                    </span>
                  )}
                  {turn.state_deltas.scar_added && (
                    <span className="rounded-full bg-rose-500/25 px-2 py-0.5 text-rose-200 ring-1 ring-rose-500/40">
                      Ferida: {turn.state_deltas.scar_added}
                    </span>
                  )}
                  {turn.state_deltas.scar_healed && (
                    <span className="rounded-full bg-emerald-500/20 px-2 py-0.5 text-emerald-200 ring-1 ring-emerald-500/30">
                      Curada: {turn.state_deltas.scar_healed}
                    </span>
                  )}
                  {turn.state_deltas.chapter_completed && (
                    <span className="rounded-full bg-amber-400/25 px-2 py-0.5 text-amber-100 ring-1 ring-amber-400/50">
                      Capítol completat!
                    </span>
                  )}
                  {turn.state_deltas.saga_completed && (
                    <span className="rounded-full bg-purple-400/30 px-2 py-0.5 text-white ring-1 ring-purple-300/60">
                      Saga completada!
                    </span>
                  )}
                </div>
              )}

              <p className="text-xs text-slate-300/90">
                Demà s&apos;obrirà la següent escena amb els Punts d&apos;Acció que guanyis avui.
              </p>
            </section>
          ) : (
            <section className="space-y-2.5">
              <div className="flex items-center justify-between px-1">
                <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-400">
                  Tria la teva jugada d&apos;avui
                </h3>
                <span className="text-[11px] text-slate-500">
                  {turn.ai_provider === 'fallback' ? 'Crònica base' : `DM: ${turn.ai_provider}`}
                </span>
              </div>

              <div className="space-y-2.5">
                {options.map((opt) => {
                  const risk = RISK_META[opt.risk] ?? RISK_META.medium;
                  const isBusy = playingId === opt.id;
                  const disabled = opt.locked || Boolean(playingId);
                  return (
                    <button
                      key={opt.id}
                      type="button"
                      disabled={disabled}
                      onClick={() => void handlePlayOption(opt)}
                      className={`w-full rounded-2xl border p-3.5 text-left transition ${
                        opt.locked
                          ? 'cursor-not-allowed border-slate-800/80 bg-slate-950/60 opacity-65'
                          : 'border-slate-700 bg-slate-900/90 hover:border-amber-400/60 hover:bg-slate-800/90 active:scale-[0.99]'
                      }`}
                    >
                      <div className="flex items-start justify-between gap-2.5">
                        <div className="flex min-w-0 items-start gap-2.5">
                          <span
                            className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-xs font-extrabold ${
                              opt.locked
                                ? 'bg-slate-800 text-slate-500'
                                : 'bg-amber-500/20 text-amber-300 ring-1 ring-amber-500/35'
                            }`}
                          >
                            {isBusy ? (
                              <Loader2 className="h-3.5 w-3.5 animate-spin" aria-hidden="true" />
                            ) : opt.locked ? (
                              <Lock className="h-3.5 w-3.5" aria-hidden="true" />
                            ) : (
                              opt.id
                            )}
                          </span>
                          <div className="min-w-0">
                            <p className="text-sm font-semibold text-white">{opt.label}</p>
                            <p className="mt-0.5 text-xs text-slate-300">{opt.description}</p>
                          </div>
                        </div>

                        <span
                          className={`shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-bold tabular-nums ring-1 ${
                            opt.locked
                              ? 'bg-slate-900 text-slate-500 ring-slate-700'
                              : 'bg-amber-500/15 text-amber-200 ring-amber-500/35'
                          }`}
                        >
                          {opt.cost_ap} PA
                        </span>
                      </div>

                      <div className="mt-2.5 flex flex-wrap items-center gap-1.5 text-[10px] font-semibold">
                        <span className="rounded-full bg-slate-800 px-2 py-0.5 text-slate-200">
                          {opt.stat} · {opt.estimated_success_pct}% èxit
                        </span>
                        <span className={`rounded-full px-2 py-0.5 ring-1 ${risk.className}`}>
                          {risk.label}
                        </span>
                        {opt.faction_id && FACTION_NAMES[opt.faction_id] && (
                          <span className="rounded-full bg-sky-500/10 px-2 py-0.5 text-sky-300 ring-1 ring-sky-500/25">
                            {FACTION_NAMES[opt.faction_id]}
                          </span>
                        )}
                        {opt.reward_hint && (
                          <span className="text-slate-400">· {opt.reward_hint}</span>
                        )}
                        {opt.locked && (
                          <span className="ml-auto text-rose-300">
                            Necessites {opt.cost_ap} PA
                          </span>
                        )}
                      </div>
                    </button>
                  );
                })}
              </div>
            </section>
          )}
        </div>
      )}

      {/* TAB 2: COMPANYIA I FACCIONS */}
      {tab === 'company' && (
        <div className="space-y-4">
          {/* Factions */}
          <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/75 p-4">
            <h2 className="flex items-center gap-2 text-sm font-semibold text-white">
              <Shield className="h-4 w-4 text-amber-400" aria-hidden="true" />
              Reputació amb les Cases i Ordes
            </h2>
            <div className="space-y-3">
              {factions.map((f) => (
                <div key={f.id} className="space-y-1.5 rounded-xl border border-slate-800 bg-slate-950/60 p-3">
                  <div className="flex items-baseline justify-between gap-2">
                    <div>
                      <p className="text-sm font-semibold text-white">{f.name}</p>
                      <p className="text-[11px] text-slate-400">{f.sigil}</p>
                    </div>
                    <span className={`text-xs font-bold tabular-nums ${standingColor(f.reputation)}`}>
                      {f.standing} · {f.reputation}/100
                    </span>
                  </div>
                  <div className="h-2 w-full overflow-hidden rounded-full bg-slate-800">
                    <div
                      className={`h-full rounded-full transition-all ${barColor(f.reputation)}`}
                      style={{ width: `${Math.max(0, Math.min(100, f.reputation))}%` }}
                    />
                  </div>
                  <p className="text-[11px] text-slate-400">{f.description}</p>
                </div>
              ))}
            </div>
          </section>

          {/* Companions */}
          <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/75 p-4">
            <h2 className="flex items-center gap-2 text-sm font-semibold text-white">
              <Users className="h-4 w-4 text-sky-400" aria-hidden="true" />
              La Companyia
            </h2>
            <div className="grid gap-2.5 sm:grid-cols-3">
              {companions.map((comp) => (
                <div key={comp.id} className="rounded-xl border border-slate-800 bg-slate-950/60 p-3">
                  <div className="flex items-center justify-between gap-1">
                    <p className="text-sm font-semibold text-white">{comp.name}</p>
                    <span className="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] font-bold text-amber-300">
                      {comp.stat}
                    </span>
                  </div>
                  <p className="text-[11px] text-sky-300/90">{comp.role}</p>
                  <p className="mt-1.5 text-[11px] leading-relaxed text-slate-400">{comp.bio}</p>
                </div>
              ))}
            </div>
          </section>

          {/* Inventory & Scars */}
          <div className="grid gap-4 sm:grid-cols-2">
            <section className="space-y-2.5 rounded-2xl border border-slate-800 bg-slate-900/75 p-4">
              <h2 className="flex items-center gap-2 text-sm font-semibold text-white">
                <Backpack className="h-4 w-4 text-emerald-400" aria-hidden="true" />
                Relíquies i Equip ({inventory.length})
              </h2>
              {inventory.length === 0 ? (
                <p className="text-xs text-slate-400">Encara no portes relíquies addicionals.</p>
              ) : (
                <ul className="space-y-2">
                  {inventory.map((it, idx) => (
                    <li
                      key={`${it.name}-${idx}`}
                      className="flex items-start justify-between gap-2 rounded-xl border border-slate-800 bg-slate-950/60 px-3 py-2"
                    >
                      <div className="min-w-0">
                        <p className="truncate text-xs font-semibold text-slate-100">{it.name}</p>
                        <p className="truncate text-[10px] text-slate-500">{it.origin}</p>
                      </div>
                      <span className="shrink-0 rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-bold text-emerald-300">
                        +{it.bonus} {it.stat_bonus}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </section>

            <section className="space-y-2.5 rounded-2xl border border-slate-800 bg-slate-900/75 p-4">
              <h2 className="flex items-center gap-2 text-sm font-semibold text-white">
                <AlertTriangle className="h-4 w-4 text-rose-400" aria-hidden="true" />
                Ferides i Cicatrius ({scars.length})
              </h2>
              {scars.length === 0 ? (
                <p className="flex items-center gap-1.5 text-xs text-emerald-300/90">
                  <Sparkles className="h-3.5 w-3.5" aria-hidden="true" /> Sense ferides actives.
                </p>
              ) : (
                <ul className="space-y-2">
                  {scars.map((sc, idx) => (
                    <li
                      key={`${sc.name}-${idx}`}
                      className="flex items-start justify-between gap-2 rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2"
                    >
                      <div className="min-w-0">
                        <p className="truncate text-xs font-semibold text-rose-100">{sc.name}</p>
                        <p className="text-[10px] text-rose-200/80">{sc.description}</p>
                      </div>
                      <span className="shrink-0 rounded-full bg-rose-500/20 px-2 py-0.5 text-[10px] font-bold text-rose-200">
                        -1 {sc.stat_penalty}
                      </span>
                    </li>
                  ))}
                </ul>
              )}
            </section>
          </div>
        </div>
      )}

      {/* TAB 3: CRÒNICA */}
      {tab === 'chronicle' && (
        <div className="space-y-4">
          {/* Saga Map */}
          <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/75 p-4">
            <h2 className="flex items-center gap-2 text-sm font-semibold text-white">
              <Flame className="h-4 w-4 text-amber-400" aria-hidden="true" />
              Mapa de la Saga {campaign.saga_number}: La Corona de Cendra i Gel
            </h2>
            <div className="grid gap-2 sm:grid-cols-2">
              {chapters.map((ch) => (
                <div
                  key={ch.number}
                  className={`rounded-xl border p-3 ${
                    ch.status === 'current'
                      ? 'border-amber-400/50 bg-amber-500/10'
                      : ch.status === 'completed'
                        ? 'border-emerald-500/35 bg-emerald-500/10'
                        : 'border-slate-800 bg-slate-950/60 opacity-75'
                  }`}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-[10px] font-bold uppercase tracking-wider text-slate-400">
                      Capítol {ch.number}
                    </span>
                    <span
                      className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                        ch.status === 'current'
                          ? 'bg-amber-500/20 text-amber-200'
                          : ch.status === 'completed'
                            ? 'bg-emerald-500/20 text-emerald-200'
                            : 'bg-slate-800 text-slate-400'
                      }`}
                    >
                      {ch.status === 'current'
                        ? `Escena ${campaign.scene_number}/${ch.scenes_total}`
                        : ch.status === 'completed'
                          ? 'Completat'
                          : 'Pendent'}
                    </span>
                  </div>
                  <p className="mt-1 text-sm font-bold text-white">{ch.title}</p>
                  <p className="text-[11px] text-slate-400">
                    {ch.region} · Boss: {ch.boss}
                  </p>
                </div>
              ))}
            </div>
          </section>

          {/* Past Turns History */}
          <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/75 p-4">
            <h2 className="flex items-center gap-2 text-sm font-semibold text-white">
              <ScrollText className="h-4 w-4 text-slate-300" aria-hidden="true" />
              Historial de gestes ({chronicle.length})
            </h2>
            {chronicle.length === 0 ? (
              <p className="text-xs text-slate-400">
                Encara no has jugat cap torn. Torna a «Aventura» i escriu la primera pàgina!
              </p>
            ) : (
              <ul className="space-y-2.5">
                {chronicle.map((t) => (
                  <li
                    key={t.id}
                    className="space-y-1.5 rounded-xl border border-slate-800 bg-slate-950/60 p-3"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <p className="text-xs font-bold text-white">
                        Cap. {t.chapter_number}.{t.scene_number} · {t.title}
                      </p>
                      <span
                        className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                          t.outcome === 'critical'
                            ? 'bg-amber-500/20 text-amber-200'
                            : t.outcome === 'success'
                              ? 'bg-emerald-500/20 text-emerald-200'
                              : 'bg-rose-500/20 text-rose-200'
                        }`}
                      >
                        {t.outcome === 'critical'
                          ? 'Crític'
                          : t.outcome === 'success'
                            ? 'Èxit'
                            : 'Complicació'}
                      </span>
                    </div>
                    <p className="text-[11px] text-slate-400">
                      {t.turn_date} · {t.location} · Opció {t.chosen_option_id} (d20: {t.roll_d20} →{' '}
                      {t.total_roll} vs {t.difficulty})
                    </p>
                    {t.resolution_narrative && (
                      <p className="text-xs leading-relaxed text-slate-300">
                        {t.resolution_narrative}
                      </p>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>
      )}
    </div>
  );
}
