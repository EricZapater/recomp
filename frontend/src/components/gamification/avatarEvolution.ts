export type HairStyle = 'short' | 'spiky' | 'long' | 'buzz';

export type WeaponKind =
  | 'dumbbell'
  | 'barbell_hammer'
  | 'titan_axe'
  | 'wind_spear'
  | 'alchemy_blade'
  | 'lunar_staff'
  | 'tactical_holo'
  | 'hybrid_sword';

export interface AvatarStatsInput {
  level: number;
  rank: string;
  archetypeCode: string;
  archetypeName: string;
  hybridBonus: boolean;
  str: number;
  end: number;
  vit: number;
  rec: number;
  intScore: number;
  streak: number;
  shields: number;
  flexDayToday?: boolean;
  unlockedAchievements?: number;
}

export interface AvatarAppearance {
  skinId: string;
  hairStyle: HairStyle;
  hairColorId: string;
}

export interface SwatchOption {
  id: string;
  label: string;
  fill: string;
  shadow: string;
}

export const SKIN_TONES: SwatchOption[] = [
  { id: 'light', label: 'Clar', fill: '#f3cfb3', shadow: '#d7a987' },
  { id: 'warm', label: 'Càlid', fill: '#dfb08a', shadow: '#bf8c65' },
  { id: 'olive', label: 'Oliva', fill: '#c69069', shadow: '#9f6d4a' },
  { id: 'deep', label: 'Fosc', fill: '#8e5a3b', shadow: '#683f26' },
];

export const HAIR_COLORS: SwatchOption[] = [
  { id: 'obsidian', label: 'Negre', fill: '#1e293b', shadow: '#0f172a' },
  { id: 'chestnut', label: 'Castany', fill: '#5b3a29', shadow: '#3c2418' },
  { id: 'blonde', label: 'Ros', fill: '#d4a657', shadow: '#a97e38' },
  { id: 'copper', label: 'Cobre', fill: '#b4532a', shadow: '#843819' },
  { id: 'silver', label: 'Plata', fill: '#cbd5e1', shadow: '#64748b' },
];

export const HAIR_STYLES: Array<{ id: HairStyle; label: string }> = [
  { id: 'short', label: 'Curt' },
  { id: 'spiky', label: 'Punta' },
  { id: 'long', label: 'Llarg' },
  { id: 'buzz', label: 'Rapat' },
];

export const DEFAULT_APPEARANCE: AvatarAppearance = {
  skinId: 'warm',
  hairStyle: 'short',
  hairColorId: 'chestnut',
};

export function resolveSkinTone(id: string): SwatchOption {
  return SKIN_TONES.find((t) => t.id === id) ?? SKIN_TONES[1];
}

export function resolveHairColor(id: string): SwatchOption {
  return HAIR_COLORS.find((c) => c.id === id) ?? HAIR_COLORS[1];
}

function appearanceStorageKey(userId?: string): string {
  return `recomp_avatar_appearance_${userId || 'default'}`;
}

export function loadAvatarAppearance(userId?: string): AvatarAppearance {
  try {
    const raw = localStorage.getItem(appearanceStorageKey(userId));
    if (!raw) return DEFAULT_APPEARANCE;
    const parsed = JSON.parse(raw) as Partial<AvatarAppearance>;
    const skinId = SKIN_TONES.some((s) => s.id === parsed.skinId) ? parsed.skinId! : DEFAULT_APPEARANCE.skinId;
    const hairColorId = HAIR_COLORS.some((c) => c.id === parsed.hairColorId)
      ? parsed.hairColorId!
      : DEFAULT_APPEARANCE.hairColorId;
    const hairStyle = HAIR_STYLES.some((h) => h.id === parsed.hairStyle)
      ? parsed.hairStyle!
      : DEFAULT_APPEARANCE.hairStyle;
    return { skinId, hairStyle, hairColorId };
  } catch {
    return DEFAULT_APPEARANCE;
  }
}

export function saveAvatarAppearance(userId: string | undefined, appearance: AvatarAppearance): void {
  try {
    localStorage.setItem(appearanceStorageKey(userId), JSON.stringify(appearance));
  } catch {
    // Ignore storage errors (private mode / quota)
  }
}

export interface EquippedSlot {
  slot: string;
  name: string;
  badgeClass: string;
  active: boolean;
}

export interface NextUnlockItem {
  label: string;
  requirement: string;
  progressPct: number;
}

export interface AvatarLoadout {
  armorTier: 0 | 1 | 2 | 3 | 4 | 5;
  armorName: string;
  muscleTier: 0 | 1 | 2 | 3 | 4;
  physiqueName: string;
  shoulderScale: number;
  armScale: number;
  waistScale: number;
  weaponKind: WeaponKind;
  weaponName: string;
  hasShield: boolean;
  shieldTier: 0 | 1 | 2;
  shieldName: string;
  bootsTier: 0 | 1 | 2;
  bootsName: string;
  hasVisor: boolean;
  headgearTier: 0 | 1 | 2 | 3;
  headgearName: string;
  capeTier: 0 | 1 | 2;
  streakFlameTier: 0 | 1 | 2 | 3;
  streakFlameName: string;
  hasRecAura: boolean;
  hasHybridAura: boolean;
  hasFlexDome: boolean;
  accentColor: string;
  secondaryColor: string;
  equippedItems: EquippedSlot[];
  nextUnlocks: NextUnlockItem[];
}

export interface EvolutionPreviewPreset {
  id: string;
  shortLabel: string;
  stats: AvatarStatsInput;
}

export const EVOLUTION_PREVIEW_PRESETS: EvolutionPreviewPreset[] = [
  {
    id: 'lv1',
    shortLabel: 'Nv 1',
    stats: {
      level: 1,
      rank: 'Iniciat',
      archetypeCode: 'balanced',
      archetypeName: 'Iniciat',
      hybridBonus: false,
      str: 40,
      end: 42,
      vit: 45,
      rec: 45,
      intScore: 44,
      streak: 1,
      shields: 0,
    },
  },
  {
    id: 'lv3',
    shortLabel: 'Nv 3',
    stats: {
      level: 3,
      rank: 'Constant',
      archetypeCode: 'iron_titan',
      archetypeName: 'Tità de Ferro',
      hybridBonus: false,
      str: 55,
      end: 50,
      vit: 54,
      rec: 52,
      intScore: 58,
      streak: 7,
      shields: 1,
    },
  },
  {
    id: 'lv6',
    shortLabel: 'Nv 6',
    stats: {
      level: 6,
      rank: 'Disciplinat',
      archetypeCode: 'nutrition_metronome',
      archetypeName: 'Metrònom Nutricional',
      hybridBonus: false,
      str: 64,
      end: 62,
      vit: 69,
      rec: 60,
      intScore: 66,
      streak: 14,
      shields: 1,
    },
  },
  {
    id: 'lv10',
    shortLabel: 'Nv 10',
    stats: {
      level: 10,
      rank: 'Atleta',
      archetypeCode: 'trail_runner',
      archetypeName: 'Corredor de Fons',
      hybridBonus: true,
      str: 76,
      end: 78,
      vit: 73,
      rec: 71,
      intScore: 72,
      streak: 18,
      shields: 2,
    },
  },
  {
    id: 'lv15',
    shortLabel: 'Nv 15',
    stats: {
      level: 15,
      rank: 'Híbrid',
      archetypeCode: 'hybrid_athlete',
      archetypeName: 'Atleta Híbrid',
      hybridBonus: true,
      str: 86,
      end: 82,
      vit: 84,
      rec: 80,
      intScore: 84,
      streak: 32,
      shields: 2,
    },
  },
  {
    id: 'lv25',
    shortLabel: 'Nv 25',
    stats: {
      level: 25,
      rank: 'Mestre Recomp',
      archetypeCode: 'hybrid_athlete',
      archetypeName: 'Atleta Híbrid',
      hybridBonus: true,
      str: 96,
      end: 94,
      vit: 95,
      rec: 92,
      intScore: 95,
      streak: 45,
      shields: 2,
    },
  },
];

function clamp(n: number, min: number, max: number): number {
  return Math.max(min, Math.min(max, n));
}

function pctToward(current: number, target: number): number {
  if (target <= 0) return 100;
  return clamp(Math.round((current / target) * 100), 0, 99);
}

export function computeAvatarLoadout(stats: AvatarStatsInput): AvatarLoadout {
  const { level, str, end, vit, rec, intScore, streak, shields, archetypeCode, hybridBonus, flexDayToday } = stats;

  // Armor tier from Level
  let armorTier: AvatarLoadout['armorTier'] = 0;
  let armorName = 'Equip d’Iniciat';
  let accentColor = '#34d399';
  let secondaryColor = '#38bdf8';

  if (level >= 25) {
    armorTier = 5;
    armorName = 'Armadura Mítica Recomp';
    accentColor = '#fbbf24';
    secondaryColor = '#34d399';
  } else if (level >= 15) {
    armorTier = 4;
    armorName = 'Armadura Rúnica Híbrida';
    accentColor = '#10b981';
    secondaryColor = '#f59e0b';
  } else if (level >= 10) {
    armorTier = 3;
    armorName = 'Armadura de Campió';
    accentColor = '#38bdf8';
    secondaryColor = '#34d399';
  } else if (level >= 6) {
    armorTier = 2;
    armorName = 'Armilla Tàctica Reforçada';
    accentColor = '#34d399';
    secondaryColor = '#0ea5e9';
  } else if (level >= 3) {
    armorTier = 1;
    armorName = 'Compressió Constant';
    accentColor = '#10b981';
    secondaryColor = '#64748b';
  }

  // Physique & muscle proportions from STR + VIT
  let muscleTier: AvatarLoadout['muscleTier'] = 0;
  let physiqueName = 'Principiant';
  if (str >= 90) {
    muscleTier = 4;
    physiqueName = 'Tità';
  } else if (str >= 75) {
    muscleTier = 3;
    physiqueName = 'Forjat';
  } else if (str >= 60) {
    muscleTier = 2;
    physiqueName = 'Atlètic';
  } else if (str >= 45) {
    muscleTier = 1;
    physiqueName = 'Activat';
  }

  const strNorm = clamp((str - 30) / 70, 0, 1);
  const vitNorm = clamp((vit - 35) / 65, 0, 1);
  const shoulderScale = 0.90 + strNorm * 0.34; // 0.90 -> 1.24
  const armScale = 0.88 + strNorm * 0.40; // 0.88 -> 1.28
  const waistScale = 1.06 - vitNorm * 0.18; // 1.06 -> 0.88

  // Weapon from level + archetype
  let weaponKind: WeaponKind = 'dumbbell';
  let weaponName = 'Manuella de Ferro';
  if (archetypeCode === 'hybrid_athlete' || level >= 15) {
    weaponKind = 'hybrid_sword';
    weaponName = 'Espasa Híbrida';
  } else if (archetypeCode === 'iron_titan' && str >= 70) {
    weaponKind = 'titan_axe';
    weaponName = 'Destral del Tità';
  } else if (archetypeCode === 'trail_runner' && level >= 6) {
    weaponKind = 'wind_spear';
    weaponName = 'Llança del Vent';
  } else if (archetypeCode === 'nutrition_metronome' && level >= 6) {
    weaponKind = 'alchemy_blade';
    weaponName = 'Fulla de Disciplina';
  } else if (archetypeCode === 'rest_master' && level >= 6) {
    weaponKind = 'lunar_staff';
    weaponName = 'Bàcul Lunar';
  } else if (archetypeCode === 'data_strategist' && level >= 6) {
    weaponKind = 'tactical_holo';
    weaponName = 'Ceptre Tàctic';
  } else if (level >= 3 || str >= 58) {
    weaponKind = 'barbell_hammer';
    weaponName = 'Martell de Barra';
  }

  // Shield from shields + VIT
  const hasShield = shields >= 1 || vit >= 65;
  let shieldTier: AvatarLoadout['shieldTier'] = 0;
  let shieldName = 'Sense escut';
  if (shields >= 2 || (shields >= 1 && vit >= 75)) {
    shieldTier = 2;
    shieldName = 'Ègida Doble';
  } else if (hasShield) {
    shieldTier = 1;
    shieldName = 'Escut Tàctic';
  }

  // Boots from END
  let bootsTier: AvatarLoadout['bootsTier'] = 0;
  let bootsName = 'Vambes Bàsiques';
  if (end >= 75) {
    bootsTier = 2;
    bootsName = 'Botes del Vent';
  } else if (end >= 60) {
    bootsTier = 1;
    bootsName = 'Botes de Velocitat';
  }

  // Headgear & visor
  const hasVisor = intScore >= 65;
  let headgearTier: AvatarLoadout['headgearTier'] = 0;
  let headgearName = 'Sense casc';
  if (level >= 25) {
    headgearTier = 3;
    headgearName = 'Corona Mítica';
  } else if (level >= 15) {
    headgearTier = 2;
    headgearName = 'Diadema de Campió';
  } else if (level >= 3) {
    headgearTier = 1;
    headgearName = 'Cinta d’Atleta';
  }

  // Cape from level
  let capeTier: AvatarLoadout['capeTier'] = 0;
  if (level >= 15) {
    capeTier = 2;
  } else if (level >= 10) {
    capeTier = 1;
  }

  // Streak flames
  let streakFlameTier: AvatarLoadout['streakFlameTier'] = 0;
  let streakFlameName = 'Sense flama';
  if (streak >= 30) {
    streakFlameTier = 3;
    streakFlameName = 'Foc Llegendari';
  } else if (streak >= 14) {
    streakFlameTier = 2;
    streakFlameName = 'Flama Intensa';
  } else if (streak >= 7) {
    streakFlameTier = 1;
    streakFlameName = 'Flama Activa';
  }

  const hasRecAura = rec >= 70;
  const hasHybridAura = hybridBonus;
  const hasFlexDome = Boolean(flexDayToday);

  const equippedItems: EquippedSlot[] = [
    {
      slot: 'Físic',
      name: physiqueName,
      badgeClass: 'border-rose-500/30 bg-rose-500/10 text-rose-200',
      active: true,
    },
    {
      slot: 'Armadura',
      name: armorName,
      badgeClass:
        armorTier >= 4
          ? 'border-amber-500/40 bg-amber-500/10 text-amber-200'
          : 'border-emerald-500/30 bg-emerald-500/10 text-emerald-200',
      active: true,
    },
    {
      slot: 'Arma',
      name: weaponName,
      badgeClass: 'border-sky-500/30 bg-sky-500/10 text-sky-200',
      active: true,
    },
    {
      slot: 'Escut',
      name: shieldName,
      badgeClass: hasShield
        ? 'border-sky-500/40 bg-sky-500/10 text-sky-200'
        : 'border-slate-800 bg-slate-900/60 text-slate-500',
      active: hasShield,
    },
    {
      slot: 'Botes',
      name: bootsName,
      badgeClass:
        bootsTier >= 1
          ? 'border-teal-500/30 bg-teal-500/10 text-teal-200'
          : 'border-slate-800 bg-slate-900/60 text-slate-400',
      active: true,
    },
    {
      slot: 'Aura',
      name: hasHybridAura
        ? 'Halo Híbrid'
        : hasRecAura
          ? 'Aura de Descans'
          : hasVisor
            ? 'Visor Tàctic'
            : streakFlameTier > 0
              ? streakFlameName
              : 'Cap aura activa',
      badgeClass:
        hasHybridAura || hasRecAura || hasVisor || streakFlameTier > 0
          ? 'border-violet-500/40 bg-violet-500/10 text-violet-200'
          : 'border-slate-800 bg-slate-900/60 text-slate-500',
      active: hasHybridAura || hasRecAura || hasVisor || streakFlameTier > 0,
    },
  ];

  // Upcoming visual unlocks (pick top 3 closest)
  const candidates: Array<NextUnlockItem & { remaining: number }> = [];

  const nextArmorTargets: Array<[number, string]> = [
    [3, 'Compressió + Martell + Cinta'],
    [6, 'Armilla Tàctica + Arma d’arquetip'],
    [10, 'Armadura de Campió + Capa'],
    [15, 'Armadura Rúnica + Espasa Híbrida'],
    [25, 'Armadura Mítica + Corona'],
  ];
  for (const [lvl, label] of nextArmorTargets) {
    if (level < lvl) {
      candidates.push({
        label,
        requirement: `Nivell ${lvl}`,
        progressPct: pctToward(level, lvl),
        remaining: 1 - level / lvl,
      });
      break;
    }
  }

  const nextStrTargets: Array<[number, string]> = [
    [45, 'Físic Activat'],
    [60, 'Físic Atlètic'],
    [75, 'Físic Forjat'],
    [90, 'Físic Tità'],
  ];
  for (const [target, label] of nextStrTargets) {
    if (str < target) {
      candidates.push({
        label,
        requirement: `STR ${target}`,
        progressPct: pctToward(str, target),
        remaining: 1 - str / target,
      });
      break;
    }
  }

  if (end < 60) {
    candidates.push({
      label: 'Botes de Velocitat',
      requirement: 'END 60',
      progressPct: pctToward(end, 60),
      remaining: 1 - end / 60,
    });
  } else if (end < 75) {
    candidates.push({
      label: 'Botes del Vent (ales)',
      requirement: 'END 75',
      progressPct: pctToward(end, 75),
      remaining: 1 - end / 75,
    });
  }

  if (!hasVisor) {
    candidates.push({
      label: 'Visor Tàctic HUD',
      requirement: 'INT 65',
      progressPct: pctToward(intScore, 65),
      remaining: 1 - intScore / 65,
    });
  }

  if (!hasRecAura) {
    candidates.push({
      label: 'Aura de Descans',
      requirement: 'REC 70',
      progressPct: pctToward(rec, 70),
      remaining: 1 - rec / 70,
    });
  }

  if (streak < 7) {
    candidates.push({
      label: 'Flama de Ratxa',
      requirement: 'Ratxa 7d',
      progressPct: pctToward(streak, 7),
      remaining: 1 - streak / 7,
    });
  } else if (streak < 14) {
    candidates.push({
      label: 'Flama Intensa',
      requirement: 'Ratxa 14d',
      progressPct: pctToward(streak, 14),
      remaining: 1 - streak / 14,
    });
  } else if (streak < 30) {
    candidates.push({
      label: 'Foc Llegendari',
      requirement: 'Ratxa 30d',
      progressPct: pctToward(streak, 30),
      remaining: 1 - streak / 30,
    });
  }

  candidates.sort((a, b) => a.remaining - b.remaining);
  const nextUnlocks: NextUnlockItem[] = candidates.slice(0, 3).map(({ label, requirement, progressPct }) => ({
    label,
    requirement,
    progressPct,
  }));

  return {
    armorTier,
    armorName,
    muscleTier,
    physiqueName,
    shoulderScale,
    armScale,
    waistScale,
    weaponKind,
    weaponName,
    hasShield,
    shieldTier,
    shieldName,
    bootsTier,
    bootsName,
    hasVisor,
    headgearTier,
    headgearName,
    capeTier,
    streakFlameTier,
    streakFlameName,
    hasRecAura,
    hasHybridAura,
    hasFlexDome,
    accentColor,
    secondaryColor,
    equippedItems,
    nextUnlocks,
  };
}
