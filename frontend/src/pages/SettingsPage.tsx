import { useEffect, useRef, useState, type ChangeEvent, type FormEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import {
  Bell,
  BellOff,
  Check,
  ChevronDown,
  ChevronUp,
  Copy,
  ExternalLink,
  LogOut,
  RefreshCw,
  Send,
  Smartphone,
  Sparkles,
  Upload,
} from 'lucide-react';
import { changePassword } from '../api/auth';
import { triggerMorningBriefing } from '../api/chat';
import { fetchPushStatus, sendTestPush } from '../api/push';
import {
  fetchIntegrations,
  fetchSettings,
  importDefaults,
  updateIntegrations,
  updateSettings,
} from '../api/settings';
import {
  disconnectCoros,
  fetchHealthConnectToken,
  importHealthConnectFile,
  regenerateHealthConnectToken,
  revokeHealthConnectToken,
  startCorosOAuth,
  syncCoros,
} from '../api/workouts';
import { OffDaysManager } from '../components/OffDaysManager';
import { useAuthStore } from '../store/authStore';
import type { AIMode, HealthConnectTokenResponse, IntegrationsStatus, SyncSources, UserSettings } from '../types/api';
import {
  detectPushEnvironment,
  getActiveBrowserSubscription,
  subscribeCurrentDevice,
  unsubscribeCurrentDevice,
} from '../utils/push';

function toOptionalNum(value: string): number | null {
  const trimmed = value.trim();
  if (!trimmed) return null;
  const num = Number(trimmed);
  return Number.isFinite(num) ? num : null;
}

export function SettingsPage() {
  const navigate = useNavigate();
  const logout = useAuthStore((s) => s.logout);
  const user = useAuthStore((s) => s.user);

  const [settings, setSettings] = useState<UserSettings | null>(null);
  const [integrations, setIntegrations] = useState<IntegrationsStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [feedback, setFeedback] = useState<{ type: 'ok' | 'err'; text: string } | null>(null);

  // Form states for settings
  const [sex, setSex] = useState('');
  const [age, setAge] = useState('');
  const [heightCm, setHeightCm] = useState('');
  const [initWeight, setInitWeight] = useState('');
  const [initBodyFat, setInitBodyFat] = useState('');
  const [goalSummary, setGoalSummary] = useState('');
  const [nutritionistNotes, setNutritionistNotes] = useState('');
  const [leaderboardOptIn, setLeaderboardOptIn] = useState(false);
  const [leaderboardAlias, setLeaderboardAlias] = useState('');
  const [kcalTarget, setKcalTarget] = useState('2100');
  const [proteinTarget, setProteinTarget] = useState('180');
  const [carbsTarget, setCarbsTarget] = useState('185');
  const [fatTarget, setFatTarget] = useState('70');
  const [stepsTarget, setStepsTarget] = useState('7500');
  const [strengthTarget, setStrengthTarget] = useState('4');
  const [cardioTarget, setCardioTarget] = useState('0');
  const [timezone, setTimezone] = useState('Europe/Madrid');
  const [remindersEnabled, setRemindersEnabled] = useState(true);
  const [pausedUntil, setPausedUntil] = useState('');
  const [showCustomTimes, setShowCustomTimes] = useState(false);
  const [weighInTime, setWeighInTime] = useState('08:00');
  const [photosTime, setPhotosTime] = useState('08:30');
  const [workoutTime, setWorkoutTime] = useState('11:30');
  const [lunchTime, setLunchTime] = useState('15:30');
  const [neatTime, setNeatTime] = useState('19:30');
  const [dinnerTime, setDinnerTime] = useState('21:30');
  const [morningBriefingEnabled, setMorningBriefingEnabled] = useState(true);
  const [morningBriefingTime, setMorningBriefingTime] = useState('05:00');
  const [runningBriefing, setRunningBriefing] = useState(false);
  const [aiMode, setAiMode] = useState<AIMode>('dual');
  const [savingSettings, setSavingSettings] = useState(false);

  // Web Push & PWA state
  const [pushEnv, setPushEnv] = useState(() => detectPushEnvironment());
  const [pushSubscribedHere, setPushSubscribedHere] = useState(false);
  const [pushSubCount, setPushSubCount] = useState(0);
  const [pushWorking, setPushWorking] = useState(false);
  const [testingPush, setTestingPush] = useState(false);
  const [showIOSGuide, setShowIOSGuide] = useState(false);

  // Import defaults
  const [impMeals, setImpMeals] = useState(true);
  const [impCarbs, setImpCarbs] = useState(true);
  const [impWorkouts] = useState(false);
  const [impReplace, setImpReplace] = useState(false);
  const [importing, setImporting] = useState(false);

  // Integrations
  const [hevyKey, setHevyKey] = useState('');
  const [garminEmail, setGarminEmail] = useState('');
  const [garminPassword, setGarminPassword] = useState('');
  const [savingIntegrations, setSavingIntegrations] = useState(false);

  // COROS MCP & Google Health Connect
  const [corosBusy, setCorosBusy] = useState(false);
  const [hcTokenInfo, setHcTokenInfo] = useState<HealthConnectTokenResponse | null>(null);
  const [hcBusy, setHcBusy] = useState(false);
  const [showHCGuide, setShowHCGuide] = useState(false);
  const [hcGuideTab, setHcGuideTab] = useState<'ios' | 'android'>('ios');
  const [copiedField, setCopiedField] = useState<'url' | 'token' | null>(null);
  const hcFileInputRef = useRef<HTMLInputElement | null>(null);

  // Password change
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [savingPassword, setSavingPassword] = useState(false);

  const hydrateSettingsForm = (s: UserSettings) => {
    setSettings(s);
    setSex(s.sex ?? '');
    setAge(s.age != null ? String(s.age) : '');
    setHeightCm(s.height_cm != null ? String(s.height_cm) : '');
    setInitWeight(s.initial_weight_kg != null ? String(s.initial_weight_kg) : '');
    setInitBodyFat(s.initial_body_fat_pct != null ? String(s.initial_body_fat_pct) : '');
    setGoalSummary(s.goal_summary ?? '');
    setNutritionistNotes(s.nutritionist_notes ?? '');
    setLeaderboardOptIn(Boolean(s.leaderboard_opt_in));
    setLeaderboardAlias(s.leaderboard_alias ?? '');
    setKcalTarget(String(s.kcal_target));
    setProteinTarget(String(s.protein_g_target));
    setCarbsTarget(String(s.carbs_g_target));
    setFatTarget(String(s.fat_g_target));
    setStepsTarget(String(s.steps_target));
    setStrengthTarget(String(s.strength_sessions_target));
    setCardioTarget(String(s.cardio_sessions_target ?? 0));
    setTimezone(s.timezone || 'Europe/Madrid');
    setRemindersEnabled(s.reminders_enabled);
    setPausedUntil(s.reminders_paused_until ?? '');
    const rc = (s.reminder_config ?? {}) as Record<string, unknown>;
    setWeighInTime(typeof rc.weigh_in_time === 'string' && rc.weigh_in_time ? rc.weigh_in_time : '08:00');
    setPhotosTime(typeof rc.photos_time === 'string' && rc.photos_time ? rc.photos_time : '08:30');
    setWorkoutTime(typeof rc.workout_time === 'string' && rc.workout_time ? rc.workout_time : '11:30');
    setLunchTime(typeof rc.lunch_time === 'string' && rc.lunch_time ? rc.lunch_time : '15:30');
    setNeatTime(typeof rc.neat_time === 'string' && rc.neat_time ? rc.neat_time : '19:30');
    setDinnerTime(typeof rc.dinner_time === 'string' && rc.dinner_time ? rc.dinner_time : '21:30');
    setMorningBriefingEnabled(
      typeof rc.morning_briefing_enabled === 'boolean' ? rc.morning_briefing_enabled : true,
    );
    setMorningBriefingTime(
      typeof rc.morning_briefing_time === 'string' && rc.morning_briefing_time
        ? rc.morning_briefing_time
        : '05:00',
    );
    setAiMode(s.ai_mode || 'dual');
  };

  const refreshPushState = async () => {
    setPushEnv(detectPushEnvironment());
    try {
      const [status, browserSub] = await Promise.all([
        fetchPushStatus(),
        getActiveBrowserSubscription().catch(() => null),
      ]);
      setPushSubCount(status.subscriptions_count);
      setPushSubscribedHere(Boolean(browserSub) && status.subscriptions_count > 0);
    } catch {
      // Ignore if offline
    }
  };

  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const corosParam = params.get('coros');
    if (corosParam === 'connected') {
      setFeedback({ type: 'ok', text: 'COROS connectat correctament via MCP OAuth! Prem «Sincronitzar ara» per baixar les dades.' });
      window.history.replaceState({}, '', window.location.pathname);
    } else if (corosParam === 'error') {
      const msg = params.get('msg') || 'Error connectant amb COROS';
      setFeedback({ type: 'err', text: `Error connectant COROS: ${msg}` });
      window.history.replaceState({}, '', window.location.pathname);
    }

    let active = true;
    Promise.all([
      fetchSettings(),
      fetchIntegrations(),
      fetchHealthConnectToken().catch(() => null),
      fetchPushStatus().catch(() => null),
      getActiveBrowserSubscription().catch(() => null),
    ])
      .then(([s, integ, hcTok, pStatus, browserSub]) => {
        if (!active) return;
        hydrateSettingsForm(s);
        setIntegrations(integ);
        setGarminEmail(integ.garmin_email ?? '');
        if (hcTok) setHcTokenInfo(hcTok);
        const count = pStatus ? pStatus.subscriptions_count : 0;
        if (pStatus) setPushSubCount(count);
        setPushSubscribedHere(Boolean(browserSub) && (pStatus ? count > 0 : true));
      })
      .catch((err) => {
        if (!active) return;
        setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error carregant ajustos' });
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, []);

  const handleSaveSettings = async (e: FormEvent) => {
    e.preventDefault();
    if (!settings) return;
    setSavingSettings(true);
    setFeedback(null);
    try {
      const updated = await updateSettings({
        sex: sex.trim() || null,
        age: toOptionalNum(age),
        height_cm: toOptionalNum(heightCm),
        initial_weight_kg: toOptionalNum(initWeight),
        initial_body_fat_pct: toOptionalNum(initBodyFat),
        goal_summary: goalSummary.trim() || null,
        nutritionist_notes: nutritionistNotes.trim() || null,
        leaderboard_opt_in: leaderboardOptIn,
        leaderboard_alias: leaderboardAlias.trim() || null,
        milestones: settings.milestones,
        kcal_target: Number(kcalTarget),
        protein_g_target: Number(proteinTarget),
        carbs_g_target: Number(carbsTarget),
        fat_g_target: Number(fatTarget),
        steps_target: Number(stepsTarget),
        strength_sessions_target: Number(strengthTarget),
        cardio_sessions_target: Number(cardioTarget),
        timezone: timezone.trim() || 'Europe/Madrid',
        reminders_enabled: remindersEnabled,
        reminders_paused_until: pausedUntil.trim() || null,
        reminder_config: {
          ...(settings.reminder_config ?? {}),
          weigh_in_time: weighInTime,
          photos_time: photosTime,
          workout_time: workoutTime,
          lunch_time: lunchTime,
          neat_time: neatTime,
          dinner_time: dinnerTime,
          morning_briefing_enabled: morningBriefingEnabled,
          morning_briefing_time: morningBriefingTime,
        },
        ai_mode: aiMode,
      });
      hydrateSettingsForm(updated);
      setFeedback({ type: 'ok', text: 'Configuració i objectius desats correctament.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error desant configuració' });
    } finally {
      setSavingSettings(false);
    }
  };

  const handleImportDefaults = async (e: FormEvent) => {
    e.preventDefault();
    setImporting(true);
    setFeedback(null);
    try {
      const res = await importDefaults({
        meals: impMeals,
        carbs: impCarbs,
        workouts: impWorkouts,
        replace: impReplace,
      });
      setFeedback({
        type: 'ok',
        text: `Importació completada: ${res.meals_inserted} plantilles d'àpats, ${res.carbs_inserted} equivalències i ${res.workouts_inserted} dies de rutina.`,
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error important dades base' });
    } finally {
      setImporting(false);
    }
  };

  const handleSaveIntegrations = async (e: FormEvent) => {
    e.preventDefault();
    setSavingIntegrations(true);
    setFeedback(null);
    try {
      const updated = await updateIntegrations({
        hevy_api_key: hevyKey.trim() || undefined,
        garmin_email: garminEmail.trim() || undefined,
        garmin_password: garminPassword || undefined,
      });
      setIntegrations(updated);
      setHevyKey('');
      setGarminPassword('');
      setFeedback({ type: 'ok', text: 'Integracions actualitzades de forma segura.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error desant integracions' });
    } finally {
      setSavingIntegrations(false);
    }
  };

  const handleClearIntegration = async (target: 'hevy' | 'garmin') => {
    setSavingIntegrations(true);
    setFeedback(null);
    try {
      const updated = await updateIntegrations(
        target === 'hevy' ? { clear_hevy: true } : { clear_garmin: true },
      );
      setIntegrations(updated);
      if (target === 'garmin') {
        setGarminEmail('');
        setGarminPassword('');
      } else {
        setHevyKey('');
      }
      setFeedback({ type: 'ok', text: `Credencials de ${target === 'hevy' ? 'Hevy' : 'Garmin'} esborrades.` });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error esborrant credencials' });
    } finally {
      setSavingIntegrations(false);
    }
  };

  const handleToggleDomainSource = async (domain: keyof SyncSources, provider: string) => {
    if (!integrations) return;
    const current: SyncSources = integrations.sync_sources ?? {
      strength: ['hevy', 'garmin', 'coros', 'health_connect', 'manual'],
      cardio: ['garmin', 'coros', 'health_connect', 'manual'],
      daily_activity: ['garmin', 'coros', 'health_connect', 'manual'],
    };
    const list = current[domain] ?? [];
    const nextList = list.includes(provider)
      ? list.filter((item) => item !== provider)
      : [...list, provider];
    const nextSources: SyncSources = {
      ...current,
      [domain]: nextList,
    };
    setSavingIntegrations(true);
    setFeedback(null);
    try {
      const updated = await updateIntegrations({ sync_sources: nextSources });
      setIntegrations(updated);
      setFeedback({ type: 'ok', text: 'Orígens de sincronització actualitzats.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error actualitzant orígens' });
    } finally {
      setSavingIntegrations(false);
    }
  };

  const handleToggleIntegration = async (
    key: 'hevy_enabled' | 'garmin_enabled' | 'coros_enabled' | 'health_connect_enabled',
    nextVal: boolean,
  ) => {
    setSavingIntegrations(true);
    setFeedback(null);
    try {
      const updated = await updateIntegrations({ [key]: nextVal });
      setIntegrations(updated);
      setFeedback({
        type: 'ok',
        text: nextVal ? 'Sincronització activada per a aquesta integració.' : 'Sincronització pausada per a aquesta integració.',
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error actualitzant integració' });
    } finally {
      setSavingIntegrations(false);
    }
  };

  const handleConnectCoros = async () => {
    setCorosBusy(true);
    setFeedback(null);
    try {
      const { authorize_url } = await startCorosOAuth();
      window.location.href = authorize_url;
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'No s\'ha pogut iniciar OAuth de COROS' });
      setCorosBusy(false);
    }
  };

  const handleSyncCorosNow = async () => {
    setCorosBusy(true);
    setFeedback(null);
    try {
      const res = await syncCoros(7);
      setIntegrations(await fetchIntegrations());
      const warnNote = res.warnings && res.warnings.length > 0 ? ` (${res.warnings.join('; ')})` : '';
      setFeedback({
        type: 'ok',
        text: `COROS sincronitzat: ${res.daily_synced} dies i ${res.workouts_synced} entrenaments (${res.merged} fusionats)${warnNote}.`,
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error sincronitzant COROS' });
      setIntegrations(await fetchIntegrations().catch(() => integrations));
    } finally {
      setCorosBusy(false);
    }
  };

  const handleDisconnectCoros = async () => {
    setCorosBusy(true);
    setFeedback(null);
    try {
      await disconnectCoros();
      setIntegrations(await fetchIntegrations());
      setFeedback({ type: 'ok', text: 'COROS desconnectat.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error desconnectant COROS' });
    } finally {
      setCorosBusy(false);
    }
  };

  const handleRegenerateHCToken = async () => {
    setHcBusy(true);
    setFeedback(null);
    try {
      const res = await regenerateHealthConnectToken();
      setHcTokenInfo(res);
      setIntegrations(await fetchIntegrations());
      setFeedback({ type: 'ok', text: 'Token webhook de Health Connect generat.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error generant token' });
    } finally {
      setHcBusy(false);
    }
  };

  const handleRevokeHCToken = async () => {
    setHcBusy(true);
    setFeedback(null);
    try {
      await revokeHealthConnectToken();
      setHcTokenInfo((prev) => (prev ? { ...prev, configured: false, token: null } : null));
      setIntegrations(await fetchIntegrations());
      setFeedback({ type: 'ok', text: 'Token de Health Connect revocat.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error revocant token' });
    } finally {
      setHcBusy(false);
    }
  };

  const handleImportHCFile = async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    setHcBusy(true);
    setFeedback(null);
    try {
      const res = await importHealthConnectFile(file);
      setIntegrations(await fetchIntegrations());
      setFeedback({
        type: 'ok',
        text: `Arxiu importat (${file.name}): ${res.daily_synced} dies i ${res.workouts_synced} sessions (${res.merged} fusionades).`,
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error important arxiu de Health Connect' });
    } finally {
      setHcBusy(false);
    }
  };

  const handleCopyValue = async (field: 'url' | 'token', value: string) => {
    try {
      await navigator.clipboard.writeText(value);
      setCopiedField(field);
      setTimeout(() => setCopiedField((cur) => (cur === field ? null : cur)), 2000);
    } catch {
      setFeedback({ type: 'err', text: 'No s\'ha pogut copiar al porta-retalls' });
    }
  };

  const handlePasswordChange = async (e: FormEvent) => {
    e.preventDefault();
    setSavingPassword(true);
    setFeedback(null);
    try {
      await changePassword(currentPassword, newPassword);
      setCurrentPassword('');
      setNewPassword('');
      setFeedback({ type: 'ok', text: 'Contrasenya actualitzada.' });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error canviant contrasenya' });
    } finally {
      setSavingPassword(false);
    }
  };

  const handleToggleDevicePush = async () => {
    setPushWorking(true);
    setFeedback(null);
    try {
      if (pushSubscribedHere) {
        await unsubscribeCurrentDevice();
        setFeedback({ type: 'ok', text: 'Notificacions desactivades en aquest dispositiu.' });
      } else {
        await subscribeCurrentDevice(true);
        setFeedback({ type: 'ok', text: 'Notificacions Web Push activades en aquest dispositiu!' });
      }
      await refreshPushState();
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'Error configurant Web Push' });
    } finally {
      setPushWorking(false);
    }
  };

  const handleSendTestPush = async () => {
    setTestingPush(true);
    setFeedback(null);
    try {
      const res = await sendTestPush();
      setFeedback({
        type: 'ok',
        text: `Notificació de prova enviada (${res.sent} dispositiu${res.sent === 1 ? '' : 's'}).`,
      });
    } catch (err) {
      setFeedback({ type: 'err', text: err instanceof Error ? err.message : 'No s\'ha pogut enviar la prova' });
    } finally {
      setTestingPush(false);
    }
  };

  const handleRunMorningBriefingNow = async () => {
    setRunningBriefing(true);
    setFeedback(null);
    try {
      const res = await triggerMorningBriefing(true);
      navigate(`/coach?session=${encodeURIComponent(res.session.id)}`);
    } catch (err) {
      setFeedback({
        type: 'err',
        text: err instanceof Error ? err.message : 'Error generant el resum matinal',
      });
    } finally {
      setRunningBriefing(false);
    }
  };

  if (loading) {
    return <div className="h-48 animate-pulse rounded-2xl bg-slate-900" />;
  }

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-semibold text-white">Ajustos</h1>
          <p className="text-sm text-slate-400">{user?.email}</p>
        </div>
        <button
          type="button"
          onClick={() => void logout()}
          className="inline-flex min-h-[40px] items-center gap-2 rounded-xl border border-slate-700 bg-slate-900 px-3.5 text-sm font-medium text-slate-200 hover:bg-slate-800"
        >
          <LogOut className="h-4 w-4" aria-hidden="true" />
          <span>Sortir</span>
        </button>
      </div>

      {feedback && (
        <div
          role="status"
          className={`rounded-xl border px-4 py-3 text-sm ${
            feedback.type === 'ok'
              ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200'
              : 'border-rose-500/40 bg-rose-500/10 text-rose-200'
          }`}
        >
          {feedback.text}
        </div>
      )}

      {/* Perfil i Objectius */}
      <form onSubmit={handleSaveSettings} className="space-y-4 rounded-2xl border border-slate-800 bg-slate-900/60 p-5">
        <h2 className="text-base font-semibold text-white">Perfil físic, objectius i recordatoris</h2>

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          <div>
            <label htmlFor="set-sex" className="mb-1 block text-xs text-slate-400">Sexe</label>
            <input
              id="set-sex"
              type="text"
              value={sex}
              onChange={(e) => setSex(e.target.value)}
              placeholder="Home / Dona"
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="set-age" className="mb-1 block text-xs text-slate-400">Edat</label>
            <input
              id="set-age"
              type="number"
              value={age}
              onChange={(e) => setAge(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="set-height" className="mb-1 block text-xs text-slate-400">Alçada (cm)</label>
            <input
              id="set-height"
              type="number"
              value={heightCm}
              onChange={(e) => setHeightCm(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="set-weight" className="mb-1 block text-xs text-slate-400">Pes inicial (kg)</label>
            <input
              id="set-weight"
              type="number"
              step="0.1"
              value={initWeight}
              onChange={(e) => setInitWeight(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="set-fat-init" className="mb-1 block text-xs text-slate-400">% greix inicial</label>
            <input
              id="set-fat-init"
              type="number"
              step="0.1"
              value={initBodyFat}
              onChange={(e) => setInitBodyFat(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="set-tz" className="mb-1 block text-xs text-slate-400">Zona horària</label>
            <input
              id="set-tz"
              type="text"
              required
              value={timezone}
              onChange={(e) => setTimezone(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
        </div>

        <div>
          <label htmlFor="set-goal" className="mb-1 block text-xs text-slate-400">Resum d&apos;objectiu</label>
          <textarea
            id="set-goal"
            rows={2}
            value={goalSummary}
            onChange={(e) => setGoalSummary(e.target.value)}
            placeholder="Ex: Baixar a 95 kg mantenint massa muscular sense impacte de cursa"
            className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>

        <div>
          <label htmlFor="set-nutri-notes" className="mb-1 block text-xs text-slate-400">
            Pautes i restriccions del nutricionista (context per al Coach IA)
          </label>
          <textarea
            id="set-nutri-notes"
            rows={3}
            value={nutritionistNotes}
            onChange={(e) => setNutritionistNotes(e.target.value)}
            placeholder="Ex: Intolerància a la lactosa, sopar lleuger, 5g creatina al dia, evitar fregits..."
            className="w-full rounded-xl border border-slate-700 bg-slate-950 px-3 py-2 text-sm text-white"
          />
        </div>

        <div className="grid gap-3 rounded-xl border border-slate-800 bg-slate-950/60 p-3 sm:grid-cols-2 sm:items-end">
          <label className="flex min-h-[40px] cursor-pointer items-center gap-2.5 text-xs text-slate-200">
            <input
              type="checkbox"
              checked={leaderboardOptIn}
              onChange={(e) => setLeaderboardOptIn(e.target.checked)}
              className="h-4 w-4 accent-emerald-500"
            />
            <span>Participar al rànquing RPG (només XP, nivell i atributs)</span>
          </label>
          <div>
            <label htmlFor="set-lb-alias" className="mb-1 block text-[11px] text-slate-400">Àlies al rànquing (opcional)</label>
            <input
              id="set-lb-alias"
              type="text"
              maxLength={60}
              value={leaderboardAlias}
              onChange={(e) => setLeaderboardAlias(e.target.value)}
              placeholder="Si el deixes buit es mostra el teu nom"
              className="min-h-[38px] w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white"
            />
          </div>
        </div>

        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
          <div>
            <label htmlFor="set-kcal" className="mb-1 block text-xs text-slate-400">Calories (kcal)</label>
            <input
              id="set-kcal"
              type="number"
              required
              value={kcalTarget}
              onChange={(e) => setKcalTarget(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="set-prot" className="mb-1 block text-xs text-slate-400">Proteïna (g)</label>
            <input
              id="set-prot"
              type="number"
              required
              value={proteinTarget}
              onChange={(e) => setProteinTarget(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="set-carbs" className="mb-1 block text-xs text-slate-400">Hidrats (g)</label>
            <input
              id="set-carbs"
              type="number"
              required
              value={carbsTarget}
              onChange={(e) => setCarbsTarget(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="set-fat" className="mb-1 block text-xs text-slate-400">Greixos (g)</label>
            <input
              id="set-fat"
              type="number"
              required
              value={fatTarget}
              onChange={(e) => setFatTarget(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="set-steps" className="mb-1 block text-xs text-slate-400">Passos / dia</label>
            <input
              id="set-steps"
              type="number"
              required
              value={stepsTarget}
              onChange={(e) => setStepsTarget(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="set-strength" className="mb-1 block text-xs text-slate-400">Força / setmana (0 = cap)</label>
            <input
              id="set-strength"
              type="number"
              min={0}
              max={14}
              required
              value={strengthTarget}
              onChange={(e) => setStrengthTarget(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="set-cardio" className="mb-1 block text-xs text-slate-400">Cardio / setmana (0 = cap)</label>
            <input
              id="set-cardio"
              type="number"
              min={0}
              max={14}
              required
              value={cardioTarget}
              onChange={(e) => setCardioTarget(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
        </div>
        <p className="text-[11px] text-slate-400">
          Pots deixar força i cardio a <strong>0</strong> si només vols fer objectiu diari de passos, o combinar-los segons el teu perfil.
        </p>

        <div className="grid gap-3 border-t border-slate-800 pt-3 sm:grid-cols-2">
          <label className="flex min-h-[42px] cursor-pointer items-center gap-2.5 text-sm text-slate-200">
            <input
              type="checkbox"
              checked={remindersEnabled}
              onChange={(e) => setRemindersEnabled(e.target.checked)}
              className="h-4 w-4 accent-emerald-500"
            />
            <span>Recordatoris Push activats</span>
          </label>
          <div>
            <label htmlFor="set-paused" className="mb-1 block text-xs text-slate-400">Pausar recordatoris fins a (vacances)</label>
            <input
              id="set-paused"
              type="date"
              value={pausedUntil}
              onChange={(e) => setPausedUntil(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
        </div>

        <OffDaysManager />

          <div className="space-y-3 rounded-xl border border-slate-800 bg-slate-950/60 p-3.5">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <label className="flex cursor-pointer items-center gap-2.5 text-sm font-medium text-white">
                <input
                  type="checkbox"
                  checked={morningBriefingEnabled}
                  onChange={(e) => setMorningBriefingEnabled(e.target.checked)}
                  className="h-4 w-4 accent-emerald-500"
                />
                <span>Resum matinal del Coach (sync Hevy + Garmin i notificació push)</span>
              </label>

              <div className="flex items-center gap-2">
                <label htmlFor="rc-morning-briefing" className="text-xs text-slate-400">
                  Hora
                </label>
                <input
                  id="rc-morning-briefing"
                  type="time"
                  disabled={!morningBriefingEnabled}
                  value={morningBriefingTime}
                  onChange={(e) => setMorningBriefingTime(e.target.value)}
                  className="min-h-[38px] rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white disabled:opacity-50"
                />
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="text-xs text-slate-400">
                Crea un fil nou al Coach amb la foto d&apos;ahir, objectius globals i pla d&apos;avui.
              </p>
              <button
                type="button"
                disabled={runningBriefing}
                onClick={() => void handleRunMorningBriefingNow()}
                className="inline-flex min-h-[38px] items-center gap-1.5 rounded-xl border border-emerald-500/40 bg-emerald-500/15 px-3 text-xs font-semibold text-emerald-300 transition hover:bg-emerald-500/25 disabled:opacity-50"
              >
                <Sparkles className="h-3.5 w-3.5" aria-hidden="true" />
                <span>{runningBriefing ? 'Generant resum...' : 'Generar resum ara'}</span>
              </button>
            </div>
          </div>

          <div>
          <button
            type="button"
            onClick={() => setShowCustomTimes((v) => !v)}
            className="inline-flex items-center gap-1.5 text-xs font-medium text-emerald-300 hover:text-emerald-200"
          >
            {showCustomTimes ? <ChevronUp className="h-3.5 w-3.5" aria-hidden="true" /> : <ChevronDown className="h-3.5 w-3.5" aria-hidden="true" />}
            <span>Personalitzar horaris dels recordatoris</span>
          </button>
            {showCustomTimes && (
            <div className="mt-3 grid grid-cols-2 gap-3 rounded-xl border border-slate-800 bg-slate-950/60 p-3 sm:grid-cols-3">
              <div>
                <label htmlFor="rc-weigh" className="mb-1 block text-[11px] text-slate-400">Pesatge (Dll/Dc/Dv/Dg)</label>
                <input id="rc-weigh" type="time" value={weighInTime} onChange={(e) => setWeighInTime(e.target.value)} className="min-h-[38px] w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white" />
              </div>
              <div>
                <label htmlFor="rc-photos" className="mb-1 block text-[11px] text-slate-400">Fotos i cintura (dies 1 i 15)</label>
                <input id="rc-photos" type="time" value={photosTime} onChange={(e) => setPhotosTime(e.target.value)} className="min-h-[38px] w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white" />
              </div>
              <div>
                <label htmlFor="rc-workout" className="mb-1 block text-[11px] text-slate-400">Entreno (Dll–Dv incl. Z2)</label>
                <input id="rc-workout" type="time" value={workoutTime} onChange={(e) => setWorkoutTime(e.target.value)} className="min-h-[38px] w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white" />
              </div>
              <div>
                <label htmlFor="rc-lunch" className="mb-1 block text-[11px] text-slate-400">Dinar pendent</label>
                <input id="rc-lunch" type="time" value={lunchTime} onChange={(e) => setLunchTime(e.target.value)} className="min-h-[38px] w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white" />
              </div>
              <div>
                <label htmlFor="rc-neat" className="mb-1 block text-[11px] text-slate-400">Alerta NEAT (&lt;70% passos)</label>
                <input id="rc-neat" type="time" value={neatTime} onChange={(e) => setNeatTime(e.target.value)} className="min-h-[38px] w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white" />
              </div>
              <div>
                <label htmlFor="rc-dinner" className="mb-1 block text-[11px] text-slate-400">Sopar pendent</label>
                <input id="rc-dinner" type="time" value={dinnerTime} onChange={(e) => setDinnerTime(e.target.value)} className="min-h-[38px] w-full rounded-lg border border-slate-700 bg-slate-950 px-2.5 text-xs text-white" />
              </div>
            </div>
          )}
        </div>

        {/* Proveïdor d'IA */}
        <div className="space-y-2 border-t border-slate-800 pt-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <label htmlFor="set-ai-mode" className="text-sm font-medium text-white">
              Proveïdor d&apos;IA (plats, revisió visual i Coach)
            </label>
            <div className="flex items-center gap-1.5 text-[11px]">
              <span
                className={`rounded-full px-2 py-0.5 font-medium ${
                  settings?.ai_providers_available?.gemini
                    ? 'bg-emerald-500/15 text-emerald-300'
                    : 'bg-slate-800 text-slate-500'
                }`}
              >
                Gemini {settings?.ai_providers_available?.gemini ? 'OK' : 'off'}
              </span>
              <span
                className={`rounded-full px-2 py-0.5 font-medium ${
                  settings?.ai_providers_available?.cloudflare
                    ? 'bg-amber-500/15 text-amber-300'
                    : 'bg-slate-800 text-slate-500'
                }`}
              >
                Cloudflare AI {settings?.ai_providers_available?.cloudflare ? 'OK' : 'off'}
              </span>
            </div>
          </div>
          <select
            id="set-ai-mode"
            value={aiMode}
            onChange={(e) => setAiMode(e.target.value as AIMode)}
            className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
          >
            <option value="dual">Dual: Gemini + Cloudflare amb consens (màx. 3 rondes)</option>
            <option value="fallback">Automàtic: Gemini + fallback a Cloudflare si falla</option>
            <option value="gemini">Només Gemini</option>
            <option value="cloudflare">Només Cloudflare AI (Llama 4 Scout)</option>
          </select>
          <div className="pt-1">
            <Link
              to="/ai-logs"
              className="inline-flex min-h-[36px] items-center rounded-xl border border-slate-700 bg-slate-950 px-3 text-xs font-medium text-emerald-300 transition hover:border-emerald-500/50 hover:bg-slate-900"
            >
              Veure logs de consens IA
            </Link>
          </div>
        </div>

        <button
          type="submit"
          disabled={savingSettings}
          className="min-h-[44px] rounded-xl bg-emerald-500 px-5 text-sm font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
        >
          {savingSettings ? 'Desant...' : 'Desar configuració'}
        </button>
      </form>

      {/* Notificacions Web Push i PWA */}
      <section className="space-y-4 rounded-2xl border border-slate-800 bg-slate-900/60 p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-base font-semibold text-white">Notificacions Web Push i PWA</h2>
            <p className="text-xs text-slate-400">
              Dispositius vinculats al teu compte: <strong className="text-slate-200">{pushSubCount}</strong>
            </p>
          </div>
          <span
            className={`rounded-full px-2.5 py-1 text-xs font-medium ${
              pushSubscribedHere
                ? 'bg-emerald-500/15 text-emerald-300'
                : 'bg-slate-800 text-slate-400'
            }`}
          >
            {pushSubscribedHere ? 'Activat en aquest dispositiu' : 'No activat aquí'}
          </span>
        </div>

        {(pushEnv.isIOS && !pushEnv.isStandalone) && (
          <div className="rounded-xl border border-amber-500/40 bg-amber-500/10 p-3.5 text-xs text-amber-100">
            <div className="flex items-center gap-2 font-semibold text-amber-300">
              <Smartphone className="h-4 w-4 shrink-0" aria-hidden="true" />
              <span>Instal·la la PWA a iOS per rebre notificacions</span>
            </div>
            <ol className="mt-2 list-decimal space-y-1 pl-5 text-amber-100/90">
              <li>Obre aquesta pàgina des de <strong>Safari</strong> a l&apos;iPhone o iPad.</li>
              <li>Toca la icona de <strong>Compartir</strong> (quadrat amb fletxa cap amunt).</li>
              <li>Selecciona <strong>«Afegir a la pantalla d&apos;inici»</strong>.</li>
              <li>Obre <strong>Recomp</strong> des de la icona creada i prem «Activar en aquest dispositiu».</li>
            </ol>
          </div>
        )}

        <div className="flex flex-wrap gap-2.5">
          <button
            type="button"
            disabled={pushWorking}
            onClick={() => void handleToggleDevicePush()}
            className={`inline-flex min-h-[42px] items-center gap-2 rounded-xl px-4 text-sm font-medium transition disabled:opacity-50 ${
              pushSubscribedHere
                ? 'border border-rose-500/40 bg-rose-500/10 text-rose-200 hover:bg-rose-500/20'
                : 'bg-emerald-500 text-slate-950 font-semibold hover:bg-emerald-400'
            }`}
          >
            {pushSubscribedHere ? <BellOff className="h-4 w-4" aria-hidden="true" /> : <Bell className="h-4 w-4" aria-hidden="true" />}
            <span>
              {pushWorking
                ? 'Processant...'
                : pushSubscribedHere
                  ? 'Desactivar en aquest dispositiu'
                  : 'Activar en aquest dispositiu'}
            </span>
          </button>

          <button
            type="button"
            disabled={testingPush || pushSubCount === 0}
            onClick={() => void handleSendTestPush()}
            className="inline-flex min-h-[42px] items-center gap-2 rounded-xl border border-slate-700 bg-slate-950 px-4 text-sm font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-40"
          >
            <Send className="h-4 w-4" aria-hidden="true" />
            <span>{testingPush ? 'Enviant prova...' : 'Enviar notificació de prova'}</span>
          </button>
        </div>

        <div className="rounded-xl border border-slate-800 bg-slate-950/60 p-3 text-xs text-slate-300">
          <p className="font-medium text-slate-200">Recordatoris automàtics (segons la teva zona horària)</p>
          <ul className="mt-1.5 space-y-1 text-slate-400">
            <li>• <strong>{weighInTime}</strong> (Dll, Dc, Dv, Dg): Pesatge en dejú</li>
            <li>• <strong>{photosTime}</strong> (dies 1 i 15): Fotos de control i cintura</li>
            <li>• <strong>{workoutTime}</strong> (Dll–Dv, inclòs Dimecres Cardio Z2): Sessió d&apos;entrenament del dia</li>
            <li>• <strong>{lunchTime}</strong> / <strong>{dinnerTime}</strong>: Recordatori suau si falta dinar o sopar</li>
            <li>• <strong>{neatTime}</strong>: Alerta NEAT si portes menys del 70% dels passos</li>
          </ul>
        </div>

        {!(pushEnv.isIOS && !pushEnv.isStandalone) && (
          <div>
            <button
              type="button"
              onClick={() => setShowIOSGuide((v) => !v)}
              className="inline-flex items-center gap-1.5 text-xs text-slate-400 hover:text-slate-200"
            >
              <Smartphone className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Com instal·lar l&apos;app a iOS (iPhone/iPad)?</span>
            </button>
            {showIOSGuide && (
              <ol className="mt-2 list-decimal space-y-1 rounded-xl border border-slate-800 bg-slate-950/60 p-3 pl-7 text-xs text-slate-300">
                <li>Obre <strong>recomp.ericzapater.cat</strong> amb Safari.</li>
                <li>Prem <strong>Compartir</strong> i tria <strong>«Afegir a la pantalla d&apos;inici»</strong>.</li>
                <li>Executa la icona des del menú i activa les notificacions des d&apos;aquí.</li>
              </ol>
            )}
          </div>
        )}
      </section>

      {/* Importar dades base opcionals */}
      <form onSubmit={handleImportDefaults} className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-5">
        <h2 className="text-base font-semibold text-white">Importar dades base al teu compte</h2>
        <p className="text-xs text-slate-400">
          Arrossega les plantilles d&apos;àpats, equivalències de carbohidrats o la rutina setmanal predefinides per començar més ràpid.
        </p>

        <div className="grid gap-2 text-sm text-slate-200 sm:grid-cols-2">
          <label className="flex min-h-[36px] cursor-pointer items-center gap-2">
            <input type="checkbox" checked={impMeals} onChange={(e) => setImpMeals(e.target.checked)} className="h-4 w-4 accent-emerald-500" />
            <span>Plantilles d&apos;àpats</span>
          </label>
          <label className="flex min-h-[36px] cursor-pointer items-center gap-2">
            <input type="checkbox" checked={impCarbs} onChange={(e) => setImpCarbs(e.target.checked)} className="h-4 w-4 accent-emerald-500" />
            <span>Equivalències de carbohidrats</span>
          </label>
          <label className="flex min-h-[36px] cursor-pointer items-center gap-2 text-amber-300">
            <input type="checkbox" checked={impReplace} onChange={(e) => setImpReplace(e.target.checked)} className="h-4 w-4 accent-amber-500" />
            <span>Substituir existents</span>
          </label>
        </div>

        <button
          type="submit"
          disabled={importing}
          className="min-h-[42px] rounded-xl border border-emerald-500/40 bg-emerald-500/15 px-4 text-sm font-medium text-emerald-300 hover:bg-emerald-500/25 disabled:opacity-50"
        >
          {importing ? 'Important...' : 'Importar seleccionats'}
        </button>
      </form>

      {/* Integracions Hevy, Garmin, COROS i Health Connect */}
      <form onSubmit={handleSaveIntegrations} className="space-y-4 rounded-2xl border border-slate-800 bg-slate-900/60 p-5">
        <div>
          <h2 className="text-base font-semibold text-white">Integracions (Hevy, Garmin, COROS i Health Connect)</h2>
          <p className="mt-0.5 text-xs text-slate-400">
            Configura quins orígens alimenten cada tipus de dada (força, cardio i activitat diària). Les sessions coincidents entre fonts es fusionen automàticament.
          </p>
        </div>

        {/* Per-domain Sync Sources matrix */}
        <div className="space-y-3 rounded-xl border border-emerald-500/30 bg-slate-950/70 p-4">
          <p className="text-xs font-semibold uppercase tracking-wider text-emerald-300">
            Orígens de sincronització per categoria
          </p>
          {(
            [
              {
                key: 'strength',
                label: 'Força',
                hint: 'Sessions de força (objectiu setmanal)',
                options: [
                  { id: 'hevy', label: 'Hevy', configured: Boolean(integrations?.hevy_configured) },
                  { id: 'garmin', label: 'Garmin', configured: Boolean(integrations?.garmin_configured) },
                  { id: 'coros', label: 'COROS', configured: Boolean(integrations?.coros_configured) },
                  { id: 'health_connect', label: 'Health Connect', configured: Boolean(integrations?.health_connect_configured) },
                  { id: 'manual', label: 'Manual', configured: true },
                ],
              },
              {
                key: 'cardio',
                label: 'Cardio',
                hint: 'Sessions cardiovasculars (objectiu setmanal)',
                options: [
                  { id: 'garmin', label: 'Garmin', configured: Boolean(integrations?.garmin_configured) },
                  { id: 'coros', label: 'COROS', configured: Boolean(integrations?.coros_configured) },
                  { id: 'health_connect', label: 'Health Connect', configured: Boolean(integrations?.health_connect_configured) },
                  { id: 'manual', label: 'Manual', configured: true },
                ],
              },
              {
                key: 'daily_activity',
                label: 'Activitat diària',
                hint: 'Passos NEAT, son, kcal actives i FC en repòs',
                options: [
                  { id: 'garmin', label: 'Garmin', configured: Boolean(integrations?.garmin_configured) },
                  { id: 'coros', label: 'COROS', configured: Boolean(integrations?.coros_configured) },
                  { id: 'health_connect', label: 'Health Connect', configured: Boolean(integrations?.health_connect_configured) },
                  { id: 'manual', label: 'Manual', configured: true },
                ],
              },
            ] as const
          ).map((row) => {
            const selected = integrations?.sync_sources?.[row.key] ?? [];
            return (
              <div key={row.key} className="space-y-1.5 border-t border-slate-800/80 pt-2.5 first:border-t-0 first:pt-0">
                <div className="flex flex-wrap items-baseline justify-between gap-2">
                  <span className="text-xs font-semibold text-white">{row.label}</span>
                  <span className="text-[11px] text-slate-400">{row.hint}</span>
                </div>
                <div className="flex flex-wrap gap-1.5">
                  {row.options.map((opt) => {
                    const active = selected.includes(opt.id);
                    return (
                      <button
                        key={opt.id}
                        type="button"
                        disabled={savingIntegrations}
                        onClick={() => void handleToggleDomainSource(row.key, opt.id)}
                        className={`inline-flex min-h-[34px] items-center gap-1.5 rounded-xl border px-3 text-xs font-medium transition disabled:opacity-50 ${
                          active
                            ? 'border-emerald-500/60 bg-emerald-500/20 text-emerald-200'
                            : 'border-slate-700 bg-slate-900 text-slate-400 hover:border-slate-500 hover:text-slate-200'
                        }`}
                      >
                        <span>{opt.label}</span>
                        {!opt.configured && (
                          <span className="text-[10px] opacity-60">(no config.)</span>
                        )}
                      </button>
                    );
                  })}
                </div>
              </div>
            );
          })}
        </div>

        <div className={`space-y-3 rounded-xl border border-slate-800 bg-slate-950/60 p-4 transition ${integrations?.hevy_enabled === false ? 'opacity-65' : ''}`}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2.5">
              <span className="text-sm font-medium text-white">Hevy API</span>
              <span className={`text-xs ${integrations?.hevy_configured ? 'text-emerald-400' : 'text-slate-500'}`}>
                {integrations?.hevy_configured ? 'Configurada' : 'No configurada'}
              </span>
            </div>
            <label className="inline-flex cursor-pointer items-center gap-1.5 text-xs text-slate-200">
              <input
                type="checkbox"
                checked={integrations?.hevy_enabled ?? true}
                disabled={savingIntegrations}
                onChange={(e) => void handleToggleIntegration('hevy_enabled', e.target.checked)}
                className="h-4 w-4 accent-emerald-500"
              />
              <span>Sincronitzar</span>
            </label>
          </div>
          {integrations?.hevy_last_sync_at && (
            <p className="text-[11px] text-slate-400">
              Última sync: {new Date(integrations.hevy_last_sync_at).toLocaleString('ca-ES')}
            </p>
          )}
          {integrations?.hevy_last_error && (
            <p className="text-[11px] text-rose-400">Últim error: {integrations.hevy_last_error}</p>
          )}
          <div>
            <label htmlFor="int-hevy" className="mb-1 block text-xs text-slate-400">
              Nova clau API Hevy (deixa en blanc per mantenir l&apos;actual)
            </label>
            <input
              id="int-hevy"
              type="password"
              value={hevyKey}
              onChange={(e) => setHevyKey(e.target.value)}
              placeholder={integrations?.hevy_configured ? '••••••••••••' : 'Enganxa la clau API'}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          {integrations?.hevy_configured && (
            <button
              type="button"
              onClick={() => void handleClearIntegration('hevy')}
              className="text-xs font-medium text-rose-400 hover:text-rose-300"
            >
              Esborrar clau Hevy
            </button>
          )}
        </div>

        <div className={`space-y-3 rounded-xl border border-slate-800 bg-slate-950/60 p-4 transition ${integrations?.garmin_enabled === false ? 'opacity-65' : ''}`}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2.5">
              <span className="text-sm font-medium text-white">Garmin Connect</span>
              <span className={`text-xs ${integrations?.garmin_configured ? 'text-emerald-400' : 'text-slate-500'}`}>
                {integrations?.garmin_configured
                  ? integrations.garmin_mfa_pending
                    ? 'MFA pendent'
                    : 'Configurada'
                  : 'No configurada'}
              </span>
            </div>
            <label className="inline-flex cursor-pointer items-center gap-1.5 text-xs text-slate-200">
              <input
                type="checkbox"
                checked={integrations?.garmin_enabled ?? true}
                disabled={savingIntegrations}
                onChange={(e) => void handleToggleIntegration('garmin_enabled', e.target.checked)}
                className="h-4 w-4 accent-emerald-500"
              />
              <span>Sincronitzar</span>
            </label>
          </div>
          {integrations?.garmin_last_sync_at && (
            <p className="text-[11px] text-slate-400">
              Última sync: {new Date(integrations.garmin_last_sync_at).toLocaleString('ca-ES')}
            </p>
          )}
          {integrations?.garmin_last_error && (
            <p className="text-[11px] text-rose-400">Últim error: {integrations.garmin_last_error}</p>
          )}
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label htmlFor="int-garmin-email" className="mb-1 block text-xs text-slate-400">Correu Garmin</label>
              <input
                id="int-garmin-email"
                type="email"
                value={garminEmail}
                onChange={(e) => setGarminEmail(e.target.value)}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
            <div>
              <label htmlFor="int-garmin-pass" className="mb-1 block text-xs text-slate-400">Contrasenya Garmin</label>
              <input
                id="int-garmin-pass"
                type="password"
                value={garminPassword}
                onChange={(e) => setGarminPassword(e.target.value)}
                placeholder={integrations?.garmin_configured ? '••••••••••••' : 'Contrasenya'}
                className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
              />
            </div>
          </div>
          {integrations?.garmin_configured && (
            <button
              type="button"
              onClick={() => void handleClearIntegration('garmin')}
              className="text-xs font-medium text-rose-400 hover:text-rose-300"
            >
              Esborrar credencials Garmin
            </button>
          )}
        </div>

        <button
          type="submit"
          disabled={savingIntegrations}
          className="min-h-[44px] rounded-xl bg-slate-100 px-5 text-sm font-semibold text-slate-950 hover:bg-white disabled:opacity-50"
        >
          {savingIntegrations ? 'Desant...' : 'Desar integracions'}
        </button>

        {/* COROS MCP OAuth */}
        <div className={`space-y-3 rounded-xl border border-slate-800 bg-slate-950/60 p-4 transition ${integrations?.coros_enabled === false ? 'opacity-65' : ''}`}>
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div>
              <div className="flex items-center gap-2.5">
                <span className="text-sm font-medium text-white">COROS (MCP oficial · OAuth 2.0)</span>
                <span className={`shrink-0 text-xs ${integrations?.coros_configured ? 'text-violet-300' : 'text-slate-500'}`}>
                  {integrations?.coros_configured ? 'Connectada' : 'No connectada'}
                </span>
              </div>
              <p className="text-[11px] text-slate-400">
                Sincronitza entrenaments, passos, son i FC en repòs automàticament sense contrasenya emmagatzemada.
              </p>
            </div>
            <label className="inline-flex shrink-0 cursor-pointer items-center gap-1.5 text-xs text-slate-200">
              <input
                type="checkbox"
                checked={integrations?.coros_enabled ?? true}
                disabled={savingIntegrations}
                onChange={(e) => void handleToggleIntegration('coros_enabled', e.target.checked)}
                className="h-4 w-4 accent-emerald-500"
              />
              <span>Sincronitzar</span>
            </label>
          </div>
          {integrations?.coros_last_sync_at && (
            <p className="text-[11px] text-slate-400">
              Última sync: {new Date(integrations.coros_last_sync_at).toLocaleString('ca-ES')}
            </p>
          )}
          {integrations?.coros_last_error && (
            <p className="text-[11px] text-rose-400">Últim error: {integrations.coros_last_error}</p>
          )}
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              disabled={corosBusy}
              onClick={() => void handleConnectCoros()}
              className="inline-flex min-h-[40px] items-center gap-2 rounded-xl bg-violet-500/20 px-4 text-xs font-semibold text-violet-200 hover:bg-violet-500/30 disabled:opacity-50"
            >
              <ExternalLink className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{integrations?.coros_configured ? 'Reautoritzar COROS' : 'Connectar amb COROS'}</span>
            </button>
            {integrations?.coros_configured && (
              <>
                <button
                  type="button"
                  disabled={corosBusy}
                  onClick={() => void handleSyncCorosNow()}
                  className="inline-flex min-h-[40px] items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3.5 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-50"
                >
                  <RefreshCw className={`h-3.5 w-3.5 ${corosBusy ? 'animate-spin' : ''}`} aria-hidden="true" />
                  <span>Sincronitzar ara</span>
                </button>
                <button
                  type="button"
                  disabled={corosBusy}
                  onClick={() => void handleDisconnectCoros()}
                  className="min-h-[40px] px-2 text-xs font-medium text-rose-400 hover:text-rose-300"
                >
                  Desconnectar
                </button>
              </>
            )}
          </div>
        </div>

        {/* Apple Health (iOS) & Google Health Connect (Android) */}
        <div className={`space-y-3 rounded-xl border border-slate-800 bg-slate-950/60 p-4 transition ${integrations?.health_connect_enabled === false ? 'opacity-65' : ''}`}>
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div>
              <div className="flex items-center gap-2.5">
                <span className="text-sm font-medium text-white">Apple Health (iOS) i Health Connect (Android)</span>
                <span className={`shrink-0 text-xs ${integrations?.health_connect_configured ? 'text-teal-300' : 'text-slate-500'}`}>
                  {integrations?.health_connect_configured ? 'Token actiu' : 'No configurat'}
                </span>
              </div>
              <p className="text-[11px] text-slate-400">
                Sincronitza via Dreceres d&apos;iOS, webhook d&apos;Android o importa directament el{' '}
                <code>Health Connect.zip</code> natiu d&apos;Android (.zip / .db / .csv / .json).
              </p>
            </div>
            <label className="inline-flex shrink-0 cursor-pointer items-center gap-1.5 text-xs text-slate-200">
              <input
                type="checkbox"
                checked={integrations?.health_connect_enabled ?? true}
                disabled={savingIntegrations}
                onChange={(e) => void handleToggleIntegration('health_connect_enabled', e.target.checked)}
                className="h-4 w-4 accent-emerald-500"
              />
              <span>Sincronitzar</span>
            </label>
          </div>
          {integrations?.health_connect_last_sync_at && (
            <p className="text-[11px] text-slate-400">
              Última ingesta: {new Date(integrations.health_connect_last_sync_at).toLocaleString('ca-ES')}
            </p>
          )}
          {integrations?.health_connect_last_error && (
            <p className="text-[11px] text-rose-400">Últim error: {integrations.health_connect_last_error}</p>
          )}

          {hcTokenInfo?.configured && (
            <div className="space-y-2 rounded-xl border border-slate-800 bg-slate-900/70 p-3 text-xs">
              <div>
                <p className="mb-1 text-[11px] text-slate-400">URL del Webhook (POST)</p>
                <div className="flex items-center gap-2">
                  <code className="flex-1 truncate rounded-lg bg-slate-950 px-2.5 py-1.5 text-[11px] text-teal-200">
                    {hcTokenInfo.webhook_url}
                  </code>
                  <button
                    type="button"
                    onClick={() => void handleCopyValue('url', hcTokenInfo.webhook_url)}
                    className="inline-flex min-h-[32px] items-center gap-1 rounded-lg border border-slate-700 px-2.5 text-[11px] text-slate-200 hover:bg-slate-800"
                  >
                    {copiedField === 'url' ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
                    <span>{copiedField === 'url' ? 'Copiat' : 'Copiar'}</span>
                  </button>
                </div>
              </div>
              {hcTokenInfo.token && (
                <div>
                  <p className="mb-1 text-[11px] text-slate-400">Token personal (header Bearer o X-Health-Token)</p>
                  <div className="flex items-center gap-2">
                    <code className="flex-1 truncate rounded-lg bg-slate-950 px-2.5 py-1.5 text-[11px] text-slate-200">
                      {hcTokenInfo.token}
                    </code>
                    <button
                      type="button"
                      onClick={() => void handleCopyValue('token', hcTokenInfo.token ?? '')}
                      className="inline-flex min-h-[32px] items-center gap-1 rounded-lg border border-slate-700 px-2.5 text-[11px] text-slate-200 hover:bg-slate-800"
                    >
                      {copiedField === 'token' ? <Check className="h-3 w-3 text-emerald-400" /> : <Copy className="h-3 w-3" />}
                      <span>{copiedField === 'token' ? 'Copiat' : 'Copiar'}</span>
                    </button>
                  </div>
                </div>
              )}
            </div>
          )}

          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              disabled={hcBusy}
              onClick={() => void handleRegenerateHCToken()}
              className="inline-flex min-h-[40px] items-center gap-1.5 rounded-xl bg-teal-500/20 px-4 text-xs font-semibold text-teal-200 hover:bg-teal-500/30 disabled:opacity-50"
            >
              <RefreshCw className={`h-3.5 w-3.5 ${hcBusy ? 'animate-spin' : ''}`} aria-hidden="true" />
              <span>{hcTokenInfo?.configured ? 'Regenerar token' : 'Generar token webhook'}</span>
            </button>

            <input
              ref={hcFileInputRef}
              type="file"
              accept=".json,.csv,.zip,.db,.sqlite"
              className="hidden"
              onChange={(e) => void handleImportHCFile(e)}
            />
            <button
              type="button"
              disabled={hcBusy}
              onClick={() => hcFileInputRef.current?.click()}
              className="inline-flex min-h-[40px] items-center gap-1.5 rounded-xl border border-slate-700 bg-slate-900 px-3.5 text-xs font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-50"
            >
              <Upload className="h-3.5 w-3.5" aria-hidden="true" />
              <span>Importar (Health Connect .zip / .csv / .json)</span>
            </button>

            {hcTokenInfo?.configured && (
              <button
                type="button"
                disabled={hcBusy}
                onClick={() => void handleRevokeHCToken()}
                className="min-h-[40px] px-2 text-xs font-medium text-rose-400 hover:text-rose-300"
              >
                Revocar token
              </button>
            )}
          </div>

          <div>
            <button
              type="button"
              onClick={() => setShowHCGuide((v) => !v)}
              className="inline-flex items-center gap-1 text-xs text-slate-400 hover:text-slate-200"
            >
              {showHCGuide ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
              <span>Guia de connexió automàtica (iPhone Dreceres i Android Health Connect)</span>
            </button>
            {showHCGuide && (
              <div className="mt-2 space-y-3 rounded-xl border border-slate-800 bg-slate-900/60 p-3 text-[11px] text-slate-300">
                <div className="flex gap-1.5">
                  <button
                    type="button"
                    onClick={() => setHcGuideTab('ios')}
                    className={`rounded-lg px-2.5 py-1 text-[11px] font-semibold ${
                      hcGuideTab === 'ios' ? 'bg-teal-500 text-slate-950' : 'bg-slate-950 text-slate-400 hover:text-white'
                    }`}
                  >
                    iPhone (iOS · Dreceres)
                  </button>
                  <button
                    type="button"
                    onClick={() => setHcGuideTab('android')}
                    className={`rounded-lg px-2.5 py-1 text-[11px] font-semibold ${
                      hcGuideTab === 'android' ? 'bg-teal-500 text-slate-950' : 'bg-slate-950 text-slate-400 hover:text-white'
                    }`}
                  >
                    Android (Health Connect)
                  </button>
                </div>

                {hcGuideTab === 'ios' ? (
                  <div className="space-y-2">
                    <p>
                      A l&apos;iPhone no cal cap app externa: crea una automatització diària a l&apos;app{' '}
                      <strong>Dreceres (Shortcuts)</strong> d&apos;Apple (ex. cada nit a les 23:00):
                    </p>
                    <ol className="list-decimal space-y-1 pl-4 text-slate-300">
                      <li>Prem <strong>«Generar token webhook»</strong> aquí dalt i copia la URL i el Token.</li>
                      <li>
                        A <strong>Dreceres → Automatització → Nova</strong>, afegeix <em>«Cercar mostres de Salut»</em> per{' '}
                        <strong>Passos</strong> (avui) i opcionalment <strong>Son</strong> (últimes 24h) / <strong>Energia activa</strong>.
                      </li>
                      <li>
                        Afegeix <em>«Obtenir contingut d&apos;URL»</em> cap a <code>{hcTokenInfo?.webhook_url || 'https://recomp.ericzapater.cat/api/sync/health-ingest'}</code>, mètode <strong>POST</strong>.
                      </li>
                      <li>
                        Capçalera: <code>Authorization</code> = <code>Bearer {hcTokenInfo?.token || 'hc_...'}</code>.
                      </li>
                      <li>
                        Cos JSON (<code>steps</code>, <code>sleep_hours</code> o <code>sleep_minutes</code>, <code>active_kcal</code>, <code>resting_hr</code> — accepta decimals amb coma o punt):
                      </li>
                    </ol>
                    <pre className="overflow-x-auto rounded-lg bg-slate-950 p-2 text-[10px] text-slate-300">
{`{"steps": "[Passos]", "sleep_hours": "[Hores de son]", "active_kcal": "[Energia activa]"}`}
                    </pre>
                  </div>
                ) : (
                  <div className="space-y-2">
                    <p>
                      <strong>Via directa sense apps:</strong> ves a Android{' '}
                      <em>Configuració → Health Connect → Gestiona les dades → Exporta dades</em>, obtindràs un{' '}
                      <code>Health Connect.zip</code> (amb la base SQLite interna) i el pots pujar directament amb el botó{' '}
                      <strong>Importar</strong>.
                    </p>
                    <p>
                      <strong>Via automàtica (webhook):</strong> utilitza <strong>Health Connect Webhook</strong>,{' '}
                      <strong>HC Gateway</strong> o <strong>Tasker</strong> enviant un <code>POST</code> amb{' '}
                      <code>Authorization: Bearer &lt;TOKEN&gt;</code>:
                    </p>
                    <pre className="overflow-x-auto rounded-lg bg-slate-950 p-2 text-[10px] text-slate-300">
{`curl -X POST "${hcTokenInfo?.webhook_url || 'https://recomp.ericzapater.cat/api/sync/health-ingest'}" \\
  -H "Authorization: Bearer ${hcTokenInfo?.token || 'hc_...'}" \\
  -H "Content-Type: application/json" \\
  -d '{"date":"2026-12-17","steps":8900,"active_kcal":380,"sleep_minutes":450,"resting_hr":54}'`}
                    </pre>
                  </div>
                )}
              </div>
            )}
          </div>
        </div>
      </form>

      {/* Canviar contrasenya */}
      <form onSubmit={handlePasswordChange} className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-5">
        <h2 className="text-base font-semibold text-white">Canviar contrasenya</h2>
        <div className="grid gap-3 sm:grid-cols-2">
          <div>
            <label htmlFor="pwd-current" className="mb-1 block text-xs text-slate-400">Contrasenya actual</label>
            <input
              id="pwd-current"
              type="password"
              required
              autoComplete="current-password"
              value={currentPassword}
              onChange={(e) => setCurrentPassword(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
          <div>
            <label htmlFor="pwd-new" className="mb-1 block text-xs text-slate-400">Nova contrasenya (mínim 8)</label>
            <input
              id="pwd-new"
              type="password"
              required
              minLength={8}
              autoComplete="new-password"
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              className="min-h-[42px] w-full rounded-xl border border-slate-700 bg-slate-950 px-3 text-sm text-white"
            />
          </div>
        </div>
        <button
          type="submit"
          disabled={savingPassword}
          className="min-h-[42px] rounded-xl border border-slate-700 bg-slate-800 px-4 text-sm font-medium text-white hover:bg-slate-700 disabled:opacity-50"
        >
          {savingPassword ? 'Actualitzant...' : 'Actualitzar contrasenya'}
        </button>
      </form>
    </div>
  );
}
