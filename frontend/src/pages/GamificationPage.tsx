import { useCallback, useEffect, useState, type FormEvent } from 'react';
import {
  AlertTriangle,
  Award,
  CheckCircle2,
  Coins,
  Flame,
  Gift,
  Medal,
  Plus,
  RefreshCw,
  Shield,
  Sparkles,
  Target,
  Trash2,
  Trophy,
  Users,
} from 'lucide-react';
import {
  activateFlexDay,
  createReward,
  deleteReward,
  fetchGamificationOverview,
  fetchLeaderboard,
  recalculateGamification,
  redeemReward,
  updateLeaderboardPrefs,
} from '../api/gamification';
import {
  loadAvatarAppearance,
  saveAvatarAppearance,
  type AvatarAppearance,
} from '../components/gamification/avatarEvolution';
import { RpgHeroCard } from '../components/gamification/RpgHeroCard';
import { StatsRadarChart } from '../components/gamification/StatsRadarChart';
import { useAuthStore } from '../store/authStore';
import type { GamificationOverview, LeaderboardResponse, LedgerEntry, Reward } from '../types/api';

type TabKey = 'overview' | 'missions' | 'shop' | 'ranking' | 'ledger';

const STAT_META = [
  { key: 'str', code: 'STR', label: 'Força', barClass: 'bg-rose-400', badgeClass: 'text-rose-300' },
  { key: 'end', code: 'END', label: 'Resistència', barClass: 'bg-sky-400', badgeClass: 'text-sky-300' },
  { key: 'vit', code: 'VIT', label: 'Forma / Disciplina', barClass: 'bg-emerald-400', badgeClass: 'text-emerald-300' },
  { key: 'rec', code: 'REC', label: 'Recuperació', barClass: 'bg-violet-400', badgeClass: 'text-violet-300' },
  { key: 'int', code: 'INT', label: 'Intel·ligència', barClass: 'bg-amber-400', badgeClass: 'text-amber-300' },
] as const;

function formatSigned(val: number, suffix = ''): string {
  if (val > 0) return `+${val}${suffix}`;
  return `${val}${suffix}`;
}

function ledgerStatBadges(e: LedgerEntry): { label: string; positive: boolean }[] {
  const out: { label: string; positive: boolean }[] = [];
  if (e.xp_delta !== 0) out.push({ label: `${formatSigned(e.xp_delta, ' XP')}`, positive: e.xp_delta > 0 });
  if (e.rc_delta !== 0) out.push({ label: `${formatSigned(e.rc_delta, ' RC')}`, positive: e.rc_delta > 0 });
  if (e.str_delta !== 0) out.push({ label: `${formatSigned(e.str_delta, ' STR')}`, positive: e.str_delta > 0 });
  if (e.end_delta !== 0) out.push({ label: `${formatSigned(e.end_delta, ' END')}`, positive: e.end_delta > 0 });
  if (e.vit_delta !== 0) out.push({ label: `${formatSigned(e.vit_delta, ' VIT')}`, positive: e.vit_delta > 0 });
  if (e.rec_delta !== 0) out.push({ label: `${formatSigned(e.rec_delta, ' REC')}`, positive: e.rec_delta > 0 });
  if (e.int_delta !== 0) out.push({ label: `${formatSigned(e.int_delta, ' INT')}`, positive: e.int_delta > 0 });
  return out;
}

export function GamificationPage() {
  const user = useAuthStore((s) => s.user);
  const [tab, setTab] = useState<TabKey>('overview');
  const [appearance, setAppearance] = useState<AvatarAppearance>(() => loadAvatarAppearance(user?.id));
  const [data, setData] = useState<GamificationOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  // New custom reward form
  const [showNewReward, setShowNewReward] = useState(false);
  const [rwTitle, setRwTitle] = useState('');
  const [rwDesc, setRwDesc] = useState('');
  const [rwCost, setRwCost] = useState('150');
  const [rwFlex, setRwFlex] = useState(false);

  // Leaderboard state
  const [leaderboard, setLeaderboard] = useState<LeaderboardResponse | null>(null);
  const [lbMode, setLbMode] = useState<'weekly' | 'global'>('weekly');
  const [lbOptIn, setLbOptIn] = useState(false);
  const [lbAlias, setLbAlias] = useState('');
  const [lbLoading, setLbLoading] = useState(false);

  const load = useCallback(async () => {
    const res = await fetchGamificationOverview();
    setData(res);
  }, []);

  const loadLeaderboard = useCallback(async () => {
    setLbLoading(true);
    try {
      const lb = await fetchLeaderboard();
      setLeaderboard(lb);
      setLbOptIn(lb.opted_in);
      setLbAlias(lb.alias);
    } finally {
      setLbLoading(false);
    }
  }, []);

  useEffect(() => {
    setAppearance(loadAvatarAppearance(user?.id));
  }, [user?.id]);

  const handleAppearanceChange = (next: AvatarAppearance) => {
    setAppearance(next);
    saveAvatarAppearance(user?.id, next);
  };

  useEffect(() => {
    let active = true;
    setLoading(true);
    load()
      .catch((err) => {
        if (active) {
          setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error carregant RPG' });
        }
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [load]);

  useEffect(() => {
    if (tab === 'ranking' && !leaderboard && !lbLoading) {
      void loadLeaderboard().catch((err) => {
        setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error carregant rànquing' });
      });
    }
  }, [tab, leaderboard, lbLoading, loadLeaderboard]);

  const handleSaveLeaderboardPrefs = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setFeedback(null);
    try {
      const updated = await updateLeaderboardPrefs(lbOptIn, lbAlias.trim());
      setLeaderboard(updated);
      setLbOptIn(updated.opted_in);
      setLbAlias(updated.alias);
      setFeedback({
        type: 'ok',
        text: updated.opted_in
          ? 'Ja participes al rànquing RPG!'
          : 'Has sortit del rànquing RPG públic.',
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error desant preferències' });
    } finally {
      setBusy(false);
    }
  };

  const handleActivateShield = async () => {
    if (!data || busy) return;
    if (!window.confirm('Vols gastar 1 Escut per activar un Dia Flexible avui?')) return;
    setBusy(true);
    setFeedback(null);
    try {
      const updated = await activateFlexDay();
      setData(updated);
      setFeedback({ type: 'ok', text: 'Dia Flexible activat per avui! Sense penalitzacions a Forma/Disciplina.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'No s\'ha pogut activar l\'Escut' });
    } finally {
      setBusy(false);
    }
  };

  const handleRecalculate = async () => {
    if (busy) return;
    if (!window.confirm('Vols recalcular tot el teu històric RPG des del primer registre?')) return;
    setBusy(true);
    setFeedback(null);
    try {
      const updated = await recalculateGamification();
      setData(updated);
      setFeedback({ type: 'ok', text: 'Històric RPG recalculat amb totes les dades reals.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error recalculant històric' });
    } finally {
      setBusy(false);
    }
  };

  const handleCreateReward = async (e: FormEvent) => {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setFeedback(null);
    try {
      await createReward({
        title: rwTitle.trim(),
        description: rwDesc.trim(),
        cost_rc: Number(rwCost) || 100,
        grants_flex_day: rwFlex,
        icon: rwFlex ? 'utensils' : 'gift',
      });
      await load();
      setRwTitle('');
      setRwDesc('');
      setRwCost('150');
      setRwFlex(false);
      setShowNewReward(false);
      setFeedback({ type: 'ok', text: 'Recompensa afegida a la botiga.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error creant recompensa' });
    } finally {
      setBusy(false);
    }
  };

  const handleRedeem = async (rw: Reward) => {
    if (busy) return;
    if (!window.confirm(`Bescanviar "${rw.title}" per ${rw.cost_rc} RC?`)) return;
    setBusy(true);
    setFeedback(null);
    try {
      const updated = await redeemReward(rw.id);
      setData(updated);
      setFeedback({
        type: 'ok',
        text: rw.grants_flex_day
          ? `Bescanviat "${rw.title}"! Dia Flexible activat per avui.`
          : `Bescanviat "${rw.title}"! Gaudeix-ne.`,
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'No s\'ha pogut bescanviar' });
    } finally {
      setBusy(false);
    }
  };

  const handleDeleteReward = async (rw: Reward) => {
    if (busy) return;
    if (!window.confirm(`Eliminar "${rw.title}" de la botiga?`)) return;
    setBusy(true);
    setFeedback(null);
    try {
      await deleteReward(rw.id);
      await load();
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error eliminant recompensa' });
    } finally {
      setBusy(false);
    }
  };

  if (loading && !data) {
    return (
      <div className="space-y-4">
        <div className="h-40 animate-pulse rounded-2xl bg-slate-900" />
        <div className="h-64 animate-pulse rounded-2xl bg-slate-900" />
      </div>
    );
  }

  if (!data) {
    return (
      <div className="rounded-xl border border-rose-500/40 bg-rose-500/10 p-4 text-sm text-rose-200">
        {feedback?.text ?? 'No s\'han pogut carregar les dades RPG.'}
      </div>
    );
  }

  const { profile, level_progress, archetype, bottleneck, missions, achievements, rewards, ledger, today_preview, flex_day_today } = data;
  const unlockedCount = achievements.filter((a) => a.unlocked).length;

  return (
    <div className="space-y-4">
      {/* Header */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Trophy className="h-5 w-5 text-emerald-400" aria-hidden="true" />
          <h1 className="text-xl font-semibold text-white">Progrés RPG</h1>
        </div>
        <button
          type="button"
          disabled={busy}
          onClick={() => void handleRecalculate()}
          className="inline-flex min-h-[36px] items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3 text-xs font-medium text-slate-300 transition hover:bg-slate-800 disabled:opacity-50"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${busy ? 'animate-spin' : ''}`} aria-hidden="true" />
          <span>Recalcular històric</span>
        </button>
      </div>

      {feedback && (
        <div
          role="status"
          className={`rounded-xl border px-4 py-2.5 text-xs ${
            feedback.type === 'ok'
              ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200'
              : 'border-rose-500/40 bg-rose-500/10 text-rose-200'
          }`}
        >
          {feedback.text}
        </div>
      )}

      {/* Hero RPG Card */}
      <section className="space-y-4 rounded-2xl border border-emerald-500/30 bg-gradient-to-br from-slate-900 via-slate-900 to-emerald-950/30 p-5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <span className="rounded-full bg-emerald-500 px-2.5 py-0.5 text-xs font-bold text-slate-950">
                Nivell {level_progress.level} · {level_progress.rank}
              </span>
              <span className="rounded-full border border-sky-500/40 bg-sky-500/15 px-2.5 py-0.5 text-xs font-semibold text-sky-300">
                {archetype.name}
              </span>
              {archetype.hybrid_bonus && (
                <span className="rounded-full border border-amber-500/40 bg-amber-500/15 px-2 py-0.5 text-[11px] font-semibold text-amber-300">
                  +15% XP Híbrid
                </span>
              )}
            </div>
            <p className="mt-2 text-xs text-slate-300">{archetype.description}</p>
          </div>

          <div className="flex items-center gap-2 rounded-xl border border-amber-500/30 bg-amber-500/10 px-3 py-2">
            <Coins className="h-4 w-4 text-amber-400" aria-hidden="true" />
            <div className="text-right tabular-nums">
              <p className="text-sm font-bold text-amber-300">{profile.rc_balance} RC</p>
              <p className="text-[10px] text-amber-200/70">Monedes</p>
            </div>
          </div>
        </div>

        {/* XP progress bar */}
        <div className="space-y-1.5">
          <div className="flex items-center justify-between text-xs tabular-nums">
            <span className="font-medium text-slate-300">Experiència ({level_progress.total_xp} XP totals)</span>
            <span className="text-emerald-300 font-semibold">
              {level_progress.current_level_xp} / {level_progress.next_level_xp} XP
            </span>
          </div>
          <div className="h-2.5 w-full overflow-hidden rounded-full bg-slate-800">
            <div
              className="h-full rounded-full bg-emerald-500 transition-all duration-300"
              style={{ width: `${level_progress.progress_pct}%` }}
            />
          </div>
        </div>

        {/* Streak & Shields bar */}
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-800/80 pt-3">
          <div className="flex flex-wrap items-center gap-3 text-xs">
            <span className="inline-flex items-center gap-1.5 font-medium text-orange-300">
              <Flame className="h-4 w-4" aria-hidden="true" />
              Ratxa: <strong className="tabular-nums">{profile.tracking_streak} dies</strong>
              <span className="text-slate-500">(rècord {profile.best_tracking_streak})</span>
            </span>
            <span className="inline-flex items-center gap-1.5 font-medium text-sky-300">
              <Shield className="h-4 w-4" aria-hidden="true" />
              Escuts: <strong className="tabular-nums">{profile.shields} / 2</strong>
            </span>
          </div>

          {flex_day_today ? (
            <span className="inline-flex items-center gap-1 rounded-xl border border-emerald-500/40 bg-emerald-500/15 px-3 py-1.5 text-xs font-semibold text-emerald-300">
              <CheckCircle2 className="h-3.5 w-3.5" aria-hidden="true" />
              Dia Flexible actiu avui
            </span>
          ) : (
            <button
              type="button"
              disabled={busy || profile.shields < 1}
              onClick={() => void handleActivateShield()}
              className="inline-flex min-h-[36px] items-center gap-1.5 rounded-xl border border-sky-500/40 bg-sky-500/15 px-3 text-xs font-semibold text-sky-300 transition hover:bg-sky-500/25 disabled:opacity-40"
            >
              <Shield className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Usar Escut (Dia Flexible avui)</span>
            </button>
          )}
        </div>
      </section>

      {/* Sub-tabs */}
      <div role="tablist" className="grid grid-cols-5 gap-1 rounded-2xl border border-slate-800 bg-slate-900/50 p-1">
        {(
          [
            { key: 'overview', label: 'Resum' },
            { key: 'missions', label: `Missions` },
            { key: 'shop', label: 'Botiga' },
            { key: 'ranking', label: 'Rànquing' },
            { key: 'ledger', label: 'Historial' },
          ] as const
        ).map((item) => (
          <button
            key={item.key}
            role="tab"
            type="button"
            aria-selected={tab === item.key}
            onClick={() => setTab(item.key)}
            className={`min-h-[38px] rounded-xl px-2 text-xs font-semibold transition ${
              tab === item.key
                ? 'bg-slate-800 text-white shadow'
                : 'text-slate-400 hover:text-slate-200'
            }`}
          >
            {item.label}
          </button>
        ))}
      </div>

      {/* TAB 1: OVERVIEW (Hero Avatar + Radar + Stats + Bottleneck + Today Preview + Trophies) */}
      {tab === 'overview' && (
        <div className="space-y-4">
          <RpgHeroCard
            stats={{
              level: level_progress.level,
              rank: level_progress.rank,
              archetypeCode: archetype.code,
              archetypeName: archetype.name,
              hybridBonus: archetype.hybrid_bonus,
              str: profile.str,
              end: profile.end,
              vit: profile.vit,
              rec: profile.rec,
              intScore: profile.int,
              streak: profile.tracking_streak,
              shields: profile.shields,
              flexDayToday: flex_day_today,
              unlockedAchievements: unlockedCount,
            }}
            appearance={appearance}
            onChangeAppearance={handleAppearanceChange}
          />

          <section className="grid gap-4 rounded-2xl border border-slate-800 bg-slate-900/60 p-4 sm:grid-cols-2 sm:items-center">
            <StatsRadarChart
              str={profile.str}
              end={profile.end}
              vit={profile.vit}
              rec={profile.rec}
              intScore={profile.int}
            />

            <div className="space-y-3">
              {STAT_META.map((st) => {
                const val = profile[st.key];
                return (
                  <div key={st.key} className="space-y-1">
                    <div className="flex items-center justify-between text-xs">
                      <span className="font-medium text-slate-200">
                        <strong className={st.badgeClass}>{st.code}</strong> · {st.label}
                      </span>
                      <span className="font-bold tabular-nums text-white">{val} / 100</span>
                    </div>
                    <div className="h-2 w-full overflow-hidden rounded-full bg-slate-800">
                      <div
                        className={`h-full rounded-full transition-all duration-300 ${st.barClass}`}
                        style={{ width: `${val}%` }}
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          </section>

          {/* Bottleneck Callout */}
          <section className="flex items-start gap-3 rounded-2xl border border-amber-500/30 bg-amber-500/10 p-4">
            <AlertTriangle className="mt-0.5 h-5 w-5 shrink-0 text-amber-400" aria-hidden="true" />
            <div>
              <h2 className="text-sm font-semibold text-amber-200">
                Coll d&apos;ampolla actual: {bottleneck.label} ({bottleneck.score}/100)
              </h2>
              <p className="mt-1 text-xs text-amber-100/85">{bottleneck.hint}</p>
            </div>
          </section>

          {/* Today Live Preview */}
          <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <Sparkles className="h-4 w-4 text-emerald-400" aria-hidden="true" />
                <h2 className="text-sm font-semibold text-white">Previsió d&apos;avui ({today_preview.date})</h2>
                {today_preview.off_day && (
                  <span className="rounded-full bg-amber-500/20 px-2 py-0.5 text-[10px] font-semibold text-amber-200">
                    {today_preview.off_day.label ? `Dia lliure: ${today_preview.off_day.label}` : 'Dia lliure'}
                  </span>
                )}
              </div>
              <span className="rounded-full bg-slate-800 px-2.5 py-0.5 text-xs font-semibold tabular-nums text-emerald-300">
                {formatSigned(today_preview.xp_delta, ' XP')} · {formatSigned(today_preview.rc_delta, ' RC')}
              </span>
            </div>

            {today_preview.is_paused ? (
              <p className="text-xs text-slate-400">
                Mode vacances actiu: les ratxes i penalitzacions estan congelades.
              </p>
            ) : today_preview.events.length === 0 ? (
              <p className="text-xs text-slate-400">
                Encara no hi ha activitat registrada avui. Cada àpat, entrenament o pesatge sumarà punts en temps real (es consoliden a les 05:00).
              </p>
            ) : (
              <ul className="divide-y divide-slate-800/70">
                {today_preview.events.map((ev, idx) => (
                  <li key={`${ev.key_suffix}-${idx}`} className="flex items-center justify-between gap-2 py-2 text-xs">
                    <div className="min-w-0">
                      <p className="font-medium text-slate-100">{ev.title}</p>
                      <p className="truncate text-[11px] text-slate-400">{ev.description}</p>
                    </div>
                    <span className="shrink-0 font-semibold tabular-nums text-emerald-300">
                      {ev.xp_delta !== 0 ? formatSigned(ev.xp_delta, ' XP') : ''}
                    </span>
                  </li>
                ))}
              </ul>
            )}
          </section>

          {/* Trophies */}
          <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2">
                <Award className="h-4 w-4 text-emerald-400" aria-hidden="true" />
                <h2 className="text-sm font-semibold text-white">Trofeus</h2>
              </div>
              <span className="text-xs font-semibold tabular-nums text-slate-400">
                {unlockedCount} / {achievements.length} desbloquejats
              </span>
            </div>

            <div className="grid gap-2.5 sm:grid-cols-2">
              {achievements.map((ach) => (
                <div
                  key={ach.code}
                  className={`rounded-xl border p-3 transition ${
                    ach.unlocked
                      ? 'border-emerald-500/40 bg-emerald-500/10'
                      : 'border-slate-800 bg-slate-950/50 opacity-60'
                  }`}
                >
                  <div className="flex items-start justify-between gap-2">
                    <p className={`text-xs font-semibold ${ach.unlocked ? 'text-white' : 'text-slate-300'}`}>
                      {ach.title}
                    </p>
                    <span className="shrink-0 rounded-full bg-slate-900 px-2 py-0.5 text-[10px] font-semibold tabular-nums text-amber-300">
                      +{ach.reward_xp} XP · +{ach.reward_rc} RC
                    </span>
                  </div>
                  <p className="mt-1 text-[11px] text-slate-400">{ach.description}</p>
                </div>
              ))}
            </div>
          </section>
        </div>
      )}

      {/* TAB 2: WEEKLY MISSIONS */}
      {tab === 'missions' && (
        <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
          <div className="flex items-center gap-2">
            <Target className="h-4 w-4 text-emerald-400" aria-hidden="true" />
            <h2 className="text-sm font-semibold text-white">Missions de la setmana</h2>
          </div>
          <p className="text-xs text-slate-400">
            Es seleccionen automàticament cada dilluns prioritzant els teus 3 atributs més baixos.
          </p>

          <div className="space-y-3">
            {missions.map((m) => {
              const pct = Math.min(100, Math.round((m.current_value / Math.max(1, m.target_value)) * 100));
              const done = Boolean(m.completed_at) || m.current_value >= m.target_value;
              return (
                <div
                  key={m.id}
                  className={`space-y-2 rounded-xl border p-3.5 ${
                    done
                      ? 'border-emerald-500/40 bg-emerald-500/10'
                      : 'border-slate-800 bg-slate-950/70'
                  }`}
                >
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div>
                      <p className="text-sm font-semibold text-white">{m.title}</p>
                      <p className="text-xs text-slate-400">{m.description}</p>
                    </div>
                    <span className="rounded-full bg-slate-900 px-2.5 py-0.5 text-[11px] font-semibold tabular-nums text-amber-300">
                      +{m.reward_xp} XP · +{m.reward_rc} RC · +{m.stat_bonus} {m.category.toUpperCase()}
                    </span>
                  </div>

                  <div className="space-y-1">
                    <div className="flex justify-between text-[11px] tabular-nums">
                      <span className={done ? 'font-semibold text-emerald-300' : 'text-slate-400'}>
                        {done ? 'Completada!' : 'En progrés'}
                      </span>
                      <span className="font-semibold text-white">
                        {m.current_value} / {m.target_value}
                      </span>
                    </div>
                    <div className="h-2 w-full overflow-hidden rounded-full bg-slate-800">
                      <div
                        className={`h-full rounded-full transition-all duration-300 ${
                          done ? 'bg-emerald-400' : 'bg-sky-400'
                        }`}
                        style={{ width: `${pct}%` }}
                      />
                    </div>
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      )}

      {/* TAB 3: REWARDS SHOP */}
      {tab === 'shop' && (
        <div className="space-y-4">
          <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Gift className="h-4 w-4 text-amber-400" aria-hidden="true" />
                <h2 className="text-sm font-semibold text-white">Botiga de Recompenses Reals</h2>
              </div>
              <button
                type="button"
                onClick={() => setShowNewReward((v) => !v)}
                className="inline-flex min-h-[36px] items-center gap-1 rounded-xl bg-emerald-500/15 px-3 text-xs font-semibold text-emerald-300 hover:bg-emerald-500/25"
              >
                <Plus className="h-3.5 w-3.5" aria-hidden="true" />
                <span>Afegir recompensa</span>
              </button>
            </div>

            {showNewReward && (
              <form onSubmit={handleCreateReward} className="space-y-3 rounded-xl border border-emerald-500/30 bg-slate-950/70 p-3.5">
                <div className="grid gap-3 sm:grid-cols-3">
                  <div className="sm:col-span-2">
                    <label htmlFor="rw-title" className="mb-1 block text-xs text-slate-400">Nom de la recompensa</label>
                    <input
                      id="rw-title"
                      type="text"
                      required
                      value={rwTitle}
                      onChange={(e) => setRwTitle(e.target.value)}
                      placeholder="Ex: Burger artesanal divendres"
                      className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-900 px-3 text-sm text-white"
                    />
                  </div>
                  <div>
                    <label htmlFor="rw-cost" className="mb-1 block text-xs text-slate-400">Cost (RC)</label>
                    <input
                      id="rw-cost"
                      type="number"
                      min={10}
                      required
                      value={rwCost}
                      onChange={(e) => setRwCost(e.target.value)}
                      className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-900 px-3 text-sm text-white"
                    />
                  </div>
                </div>

                <div>
                  <label htmlFor="rw-desc" className="mb-1 block text-xs text-slate-400">Descripció (opcional)</label>
                  <input
                    id="rw-desc"
                    type="text"
                    value={rwDesc}
                    onChange={(e) => setRwDesc(e.target.value)}
                    placeholder="Per què et motiva aquest premi..."
                    className="min-h-[40px] w-full rounded-xl border border-slate-700 bg-slate-900 px-3 text-sm text-white"
                  />
                </div>

                <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-200">
                  <input
                    type="checkbox"
                    checked={rwFlex}
                    onChange={(e) => setRwFlex(e.target.checked)}
                    className="h-4 w-4 accent-emerald-500"
                  />
                  <span>Activa un «Dia Flexible» automàticament en bescanviar-la</span>
                </label>

                <button
                  type="submit"
                  disabled={busy}
                  className="min-h-[40px] rounded-xl bg-emerald-500 px-4 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
                >
                  Guardar recompensa
                </button>
              </form>
            )}

            <div className="space-y-2.5">
              {rewards.map((rw) => {
                const canAfford = profile.rc_balance >= rw.cost_rc;
                return (
                  <div
                    key={rw.id}
                    className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-slate-800 bg-slate-950/70 p-3.5"
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <p className="text-sm font-semibold text-white">{rw.title}</p>
                        {rw.grants_flex_day && (
                          <span className="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-semibold text-emerald-300">
                            Inclou Dia Flexible
                          </span>
                        )}
                      </div>
                      {rw.description && <p className="mt-0.5 text-xs text-slate-400">{rw.description}</p>}
                      <p className="mt-1 text-[11px] tabular-nums text-slate-500">
                        Bescanviada {rw.times_redeemed}x
                      </p>
                    </div>

                    <div className="flex items-center gap-2">
                      <button
                        type="button"
                        disabled={busy || !canAfford}
                        onClick={() => void handleRedeem(rw)}
                        className={`min-h-[40px] rounded-xl px-3.5 text-xs font-semibold tabular-nums transition ${
                          canAfford
                            ? 'bg-amber-400 text-slate-950 hover:bg-amber-300'
                            : 'border border-slate-700 bg-slate-900 text-slate-500'
                        } disabled:opacity-60`}
                      >
                        Bescanviar · {rw.cost_rc} RC
                      </button>
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => void handleDeleteReward(rw)}
                        aria-label={`Eliminar ${rw.title}`}
                        className="flex h-10 w-10 items-center justify-center rounded-xl border border-rose-500/30 bg-rose-500/10 text-rose-300 hover:bg-rose-500/20 disabled:opacity-50"
                      >
                        <Trash2 className="h-3.5 w-3.5" aria-hidden="true" />
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          </section>
        </div>
      )}

      {/* TAB 4: LEADERBOARD */}
      {tab === 'ranking' && (
        <div className="space-y-4">
          <form
            onSubmit={handleSaveLeaderboardPrefs}
            className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Users className="h-4 w-4 text-emerald-400" aria-hidden="true" />
                <h2 className="text-sm font-semibold text-white">Privacitat i àlies del rànquing</h2>
              </div>
              <span className="text-[11px] text-slate-400">
                Mai es comparteix pes, fotos ni àpats
              </span>
            </div>

            <div className="grid gap-3 sm:grid-cols-2 sm:items-end">
              <label className="flex min-h-[40px] cursor-pointer items-center gap-2.5 text-xs text-slate-200">
                <input
                  type="checkbox"
                  checked={lbOptIn}
                  onChange={(e) => setLbOptIn(e.target.checked)}
                  className="h-4 w-4 accent-emerald-500"
                />
                <span>Participar al rànquing multi-usuari</span>
              </label>

              <div className="flex gap-2">
                <input
                  type="text"
                  maxLength={60}
                  value={lbAlias}
                  onChange={(e) => setLbAlias(e.target.value)}
                  placeholder="Àlies opcional (si buit, el teu nom)"
                  className="min-h-[40px] flex-1 rounded-xl border border-slate-700 bg-slate-950 px-3 text-xs text-white"
                />
                <button
                  type="submit"
                  disabled={busy}
                  className="min-h-[40px] shrink-0 rounded-xl bg-emerald-500 px-3.5 text-xs font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
                >
                  Desar
                </button>
              </div>
            </div>
          </form>

          <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Medal className="h-4 w-4 text-amber-400" aria-hidden="true" />
                <h2 className="text-sm font-semibold text-white">
                  {lbMode === 'weekly'
                    ? `Lliga Setmanal (${leaderboard?.week_start ?? ''})`
                    : 'Classificació Global'}
                </h2>
              </div>

              <div className="inline-flex rounded-xl border border-slate-800 bg-slate-950 p-0.5 text-xs">
                <button
                  type="button"
                  onClick={() => setLbMode('weekly')}
                  className={`rounded-lg px-3 py-1.5 font-semibold transition ${
                    lbMode === 'weekly' ? 'bg-emerald-500 text-slate-950' : 'text-slate-400 hover:text-white'
                  }`}
                >
                  Setmanal
                </button>
                <button
                  type="button"
                  onClick={() => setLbMode('global')}
                  className={`rounded-lg px-3 py-1.5 font-semibold transition ${
                    lbMode === 'global' ? 'bg-emerald-500 text-slate-950' : 'text-slate-400 hover:text-white'
                  }`}
                >
                  Global
                </button>
              </div>
            </div>

            {lbLoading && !leaderboard ? (
              <div className="h-32 animate-pulse rounded-xl bg-slate-950/60" />
            ) : !leaderboard || (lbMode === 'weekly' ? leaderboard.weekly : leaderboard.global).length === 0 ? (
              <p className="rounded-xl border border-dashed border-slate-800 p-5 text-center text-xs text-slate-400">
                Encara no hi ha cap usuari participant al rànquing. Activa &laquo;Participar al rànquing&raquo; per estrenar-lo!
              </p>
            ) : (
              <div className="space-y-2.5">
                {(lbMode === 'weekly' ? leaderboard.weekly : leaderboard.global).map((row) => (
                  <div
                    key={row.user_id}
                    className={`space-y-2 rounded-xl border p-3.5 ${
                      row.is_current_user
                        ? 'border-emerald-500/50 bg-emerald-500/10'
                        : 'border-slate-800 bg-slate-950/70'
                    }`}
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex items-center gap-2.5">
                        <span
                          className={`flex h-7 w-7 items-center justify-center rounded-full text-xs font-bold tabular-nums ${
                            row.rank === 1
                              ? 'bg-amber-400 text-slate-950'
                              : row.rank === 2
                                ? 'bg-slate-300 text-slate-950'
                                : row.rank === 3
                                  ? 'bg-amber-700 text-amber-100'
                                  : 'bg-slate-800 text-slate-300'
                          }`}
                        >
                          #{row.rank}
                        </span>
                        <div>
                          <div className="flex flex-wrap items-center gap-1.5">
                            <span className="text-sm font-semibold text-white">{row.display_name}</span>
                            {row.is_current_user && (
                              <span className="rounded-full bg-emerald-500/20 px-2 py-0.5 text-[10px] font-semibold text-emerald-300">
                                Tu
                              </span>
                            )}
                            <span className="rounded-full bg-slate-800 px-2 py-0.5 text-[10px] font-medium text-sky-300">
                              Nv.{row.level} · {row.rank_title}
                            </span>
                          </div>
                          <p className="text-[11px] text-slate-400">
                            {row.archetype} · Ratxa {row.tracking_streak}d
                          </p>
                        </div>
                      </div>

                      <div className="text-right tabular-nums">
                        <p className="text-sm font-bold text-emerald-300">
                          {lbMode === 'weekly' ? `${row.weekly_xp} XP setm.` : `${row.total_xp} XP`}
                        </p>
                        <p className="text-[10px] text-slate-400">
                          {lbMode === 'weekly' ? `Total: ${row.total_xp} XP` : `Setmana: ${row.weekly_xp} XP`}
                        </p>
                      </div>
                    </div>

                    <div className="grid grid-cols-5 gap-1.5 text-center text-[10px] tabular-nums">
                      <span className="rounded bg-slate-900/90 py-1 text-rose-300">STR {row.str}</span>
                      <span className="rounded bg-slate-900/90 py-1 text-sky-300">END {row.end}</span>
                      <span className="rounded bg-slate-900/90 py-1 text-emerald-300">VIT {row.vit}</span>
                      <span className="rounded bg-slate-900/90 py-1 text-violet-300">REC {row.rec}</span>
                      <span className="rounded bg-slate-900/90 py-1 text-amber-300">INT {row.int}</span>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </section>
        </div>
      )}

      {/* TAB 5: LEDGER */}
      {tab === 'ledger' && (
        <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
          <h2 className="text-sm font-semibold text-white">Llibre diari de punts</h2>
          {ledger.length === 0 ? (
            <p className="text-xs text-slate-400">Encara no hi ha moviments consolidats al llibre.</p>
          ) : (
            <ul className="divide-y divide-slate-800/80">
              {ledger.map((entry) => {
                const badges = ledgerStatBadges(entry);
                return (
                  <li key={entry.id} className="space-y-1.5 py-2.5">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="min-w-0">
                        <span className="mr-2 rounded bg-slate-800 px-1.5 py-0.5 text-[10px] tabular-nums text-slate-400">
                          {entry.event_date}
                        </span>
                        <span className="text-xs font-semibold text-slate-100">{entry.title}</span>
                      </div>
                      <div className="flex flex-wrap gap-1">
                        {badges.map((b, i) => (
                          <span
                            key={i}
                            className={`rounded-full px-2 py-0.5 text-[10px] font-semibold tabular-nums ${
                              b.positive
                                ? 'bg-emerald-500/15 text-emerald-300'
                                : 'bg-rose-500/15 text-rose-300'
                            }`}
                          >
                            {b.label}
                          </span>
                        ))}
                      </div>
                    </div>
                    {entry.description && <p className="text-[11px] text-slate-400">{entry.description}</p>}
                  </li>
                );
              })}
            </ul>
          )}
        </section>
      )}
    </div>
  );
}
