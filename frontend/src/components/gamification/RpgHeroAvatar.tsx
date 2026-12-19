import { useId } from 'react';
import {
  computeAvatarLoadout,
  resolveHairColor,
  resolveSkinTone,
  type AvatarAppearance,
  type AvatarLoadout,
  type AvatarStatsInput,
  type HairStyle,
  type WeaponKind,
} from './avatarEvolution';

interface RpgHeroAvatarProps {
  stats: AvatarStatsInput;
  appearance: AvatarAppearance;
  compact?: boolean;
  className?: string;
}

function ArmorColors(tier: AvatarLoadout['armorTier']) {
  switch (tier) {
    case 5:
      return {
        primary: '#1e293b',
        plate: '#0f172a',
        highlight: '#334155',
        trim: '#fbbf24',
        glow: '#34d399',
        cape: '#065f46',
        capeTrim: '#fbbf24',
        pedestalTop: '#334155',
        pedestalSide: '#0f172a',
        pedestalEdge: '#fbbf24',
      };
    case 4:
      return {
        primary: '#0f172a',
        plate: '#1e293b',
        highlight: '#334155',
        trim: '#34d399',
        glow: '#fbbf24',
        cape: '#064e3b',
        capeTrim: '#34d399',
        pedestalTop: '#1e293b',
        pedestalSide: '#0f172a',
        pedestalEdge: '#34d399',
      };
    case 3:
      return {
        primary: '#334155',
        plate: '#475569',
        highlight: '#64748b',
        trim: '#38bdf8',
        glow: '#34d399',
        cape: '#0c4a6e',
        capeTrim: '#38bdf8',
        pedestalTop: '#334155',
        pedestalSide: '#0f172a',
        pedestalEdge: '#38bdf8',
      };
    case 2:
      return {
        primary: '#1e293b',
        plate: '#334155',
        highlight: '#475569',
        trim: '#34d399',
        glow: '#38bdf8',
        cape: '#1e293b',
        capeTrim: '#34d399',
        pedestalTop: '#1e293b',
        pedestalSide: '#0f172a',
        pedestalEdge: '#10b981',
      };
    case 1:
      return {
        primary: '#1e293b',
        plate: '#0f172a',
        highlight: '#334155',
        trim: '#10b981',
        glow: '#34d399',
        cape: '#1e293b',
        capeTrim: '#10b981',
        pedestalTop: '#1e293b',
        pedestalSide: '#0f172a',
        pedestalEdge: '#475569',
      };
    default:
      return {
        primary: '#334155',
        plate: '#1e293b',
        highlight: '#475569',
        trim: '#64748b',
        glow: '#34d399',
        cape: '#1e293b',
        capeTrim: '#64748b',
        pedestalTop: '#1e293b',
        pedestalSide: '#0f172a',
        pedestalEdge: '#334155',
      };
  }
}

function renderHair(style: HairStyle, fill: string, shadow: string) {
  switch (style) {
    case 'spiky':
      return (
        <g>
          <path
            d="M107 62 Q108 42 117 44 L120 34 L127 42 L134 32 L139 42 L147 36 L146 47 Q154 48 153 62 L149 58 Q140 50 130 51 Q120 50 111 58 Z"
            fill={fill}
            stroke={shadow}
            strokeWidth={1.2}
            strokeLinejoin="round"
          />
        </g>
      );
    case 'long':
      return (
        <g>
          <path
            d="M106 60 Q105 92 110 100 L118 96 Q114 78 114 66 Z M154 60 Q155 92 150 100 L142 96 Q146 78 146 66 Z"
            fill={shadow}
          />
          <path
            d="M105 64 Q105 39 130 39 Q155 39 155 64 L149 58 Q140 49 130 50 Q120 49 111 58 Z"
            fill={fill}
            stroke={shadow}
            strokeWidth={1.2}
          />
        </g>
      );
    case 'buzz':
      return (
        <path
          d="M109 61 Q109 42 130 42 Q151 42 151 61 Q145 50 130 50 Q115 50 109 61 Z"
          fill={fill}
          opacity={0.78}
        />
      );
    default: // short
      return (
        <path
          d="M106 62 Q106 40 130 39 Q154 40 154 62 Q149 54 140 51 Q132 54 123 50 Q114 51 106 62 Z"
          fill={fill}
          stroke={shadow}
          strokeWidth={1.2}
          strokeLinejoin="round"
        />
      );
  }
}

function renderWeapon(kind: WeaponKind, handX: number, handY: number) {
  switch (kind) {
    case 'hybrid_sword':
      return (
        <g transform={`translate(${handX}, ${handY}) rotate(-26)`}>
          {/* Radiant aura blade */}
          <path d="M-4 -10 L0 -84 L4 -10 Z" fill="#34d399" opacity={0.35} />
          <path d="M-5 -8 L0 -78 L5 -8 Z" fill="#e2e8f0" stroke="#10b981" strokeWidth={1.4} />
          <line x1="0" y1="-12" x2="0" y2="-70" stroke="#fbbf24" strokeWidth={1.4} />
          {/* Crossguard */}
          <path d="M-15 -8 L15 -8 L11 -1 L-11 -1 Z" fill="#fbbf24" stroke="#92400e" strokeWidth={1} />
          <circle cx="0" cy="-5" r="3" fill="#34d399" />
          {/* Hilt & pommel */}
          <rect x="-2.8" y="-1" width="5.6" height="19" rx="2" fill="#0f172a" stroke="#fbbf24" strokeWidth={0.9} />
          <circle cx="0" cy="20" r="4.2" fill="#fbbf24" stroke="#92400e" strokeWidth={1} />
        </g>
      );
    case 'titan_axe':
      return (
        <g transform={`translate(${handX}, ${handY}) rotate(-22)`}>
          {/* Shaft */}
          <rect x="-3" y="-62" width="6" height="84" rx="2" fill="#475569" stroke="#0f172a" strokeWidth={1.2} />
          {/* Double axe blades */}
          <path
            d="M-3 -56 Q-24 -64 -26 -42 Q-24 -22 -3 -32 Z"
            fill="#94a3b8"
            stroke="#fb7185"
            strokeWidth={1.6}
          />
          <path
            d="M3 -56 Q24 -64 26 -42 Q24 -22 3 -32 Z"
            fill="#94a3b8"
            stroke="#fb7185"
            strokeWidth={1.6}
          />
          <circle cx="0" cy="-44" r="5" fill="#fb7185" stroke="#0f172a" strokeWidth={1} />
          <circle cx="0" cy="23" r="4" fill="#334155" stroke="#0f172a" strokeWidth={1} />
        </g>
      );
    case 'wind_spear':
      return (
        <g transform={`translate(${handX}, ${handY}) rotate(-20)`}>
          <rect x="-2.4" y="-68" width="4.8" height="96" rx="2" fill="#334155" stroke="#0f172a" strokeWidth={1} />
          <path d="M-9 -64 L0 -90 L9 -64 L0 -56 Z" fill="#38bdf8" stroke="#e0f2fe" strokeWidth={1.2} />
          <path d="M-12 -52 L-3 -60 M12 -52 L3 -60" stroke="#7dd3fc" strokeWidth={2} strokeLinecap="round" />
        </g>
      );
    case 'alchemy_blade':
      return (
        <g transform={`translate(${handX}, ${handY}) rotate(-24)`}>
          <path d="M-4 -8 L0 -70 L4 -8 Z" fill="#6ee7b7" stroke="#059669" strokeWidth={1.3} />
          <path d="M-12 -8 L12 -8 L9 -2 L-9 -2 Z" fill="#34d399" stroke="#065f46" strokeWidth={1} />
          <rect x="-2.5" y="-2" width="5" height="17" rx="2" fill="#0f172a" />
          <circle cx="0" cy="17" r="3.6" fill="#34d399" />
        </g>
      );
    case 'lunar_staff':
      return (
        <g transform={`translate(${handX}, ${handY}) rotate(-18)`}>
          <rect x="-2.6" y="-58" width="5.2" height="84" rx="2.2" fill="#475569" stroke="#0f172a" strokeWidth={1} />
          <path
            d="M-13 -64 A14 14 0 1 0 13 -64 A10 10 0 1 1 -13 -64 Z"
            fill="#c4b5fd"
            stroke="#7c3aed"
            strokeWidth={1.2}
          />
          <circle cx="0" cy="-64" r="5" fill="#e9d5ff" />
        </g>
      );
    case 'tactical_holo':
      return (
        <g transform={`translate(${handX}, ${handY}) rotate(-20)`}>
          <rect x="-2.5" y="-48" width="5" height="72" rx="2" fill="#334155" stroke="#0f172a" strokeWidth={1} />
          <polygon points="0,-78 13,-58 0,-38 -13,-58" fill="#fbbf24" opacity={0.85} stroke="#fef3c7" strokeWidth={1.2} />
          <polygon points="0,-68 6,-58 0,-48 -6,-58" fill="#fef3c7" />
        </g>
      );
    case 'barbell_hammer':
      return (
        <g transform={`translate(${handX}, ${handY}) rotate(-22)`}>
          <rect x="-2.6" y="-50" width="5.2" height="70" rx="2" fill="#64748b" stroke="#0f172a" strokeWidth={1.2} />
          {/* Loaded plate head */}
          <rect x="-15" y="-62" width="30" height="16" rx="3" fill="#334155" stroke="#94a3b8" strokeWidth={1.4} />
          <rect x="-19" y="-65" width="6" height="22" rx="2" fill="#1e293b" stroke="#34d399" strokeWidth={1.2} />
          <rect x="13" y="-65" width="6" height="22" rx="2" fill="#1e293b" stroke="#34d399" strokeWidth={1.2} />
        </g>
      );
    default: // dumbbell
      return (
        <g transform={`translate(${handX}, ${handY}) rotate(-18)`}>
          <rect x="-15" y="-3" width="30" height="6" rx="2" fill="#94a3b8" stroke="#0f172a" strokeWidth={1} />
          <rect x="-21" y="-12" width="8" height="24" rx="2.5" fill="#1e293b" stroke="#64748b" strokeWidth={1.4} />
          <rect x="13" y="-12" width="8" height="24" rx="2.5" fill="#1e293b" stroke="#64748b" strokeWidth={1.4} />
        </g>
      );
  }
}

function renderShield(tier: 0 | 1 | 2, handX: number, handY: number) {
  if (tier === 0) return null;
  if (tier === 2) {
    return (
      <g transform={`translate(${handX}, ${handY})`}>
        <path
          d="M-21 -26 L21 -26 L25 4 Q20 26 0 36 Q-20 26 -25 4 Z"
          fill="#0f172a"
          stroke="#fbbf24"
          strokeWidth={2.8}
          strokeLinejoin="round"
        />
        <path
          d="M-15 -19 L15 -19 L18 3 Q14 19 0 27 Q-14 19 -18 3 Z"
          fill="#0284c7"
          opacity={0.85}
          stroke="#34d399"
          strokeWidth={1.5}
        />
        <path d="M0 -13 L6 2 L0 17 L-6 2 Z" fill="#fef08a" stroke="#0f172a" strokeWidth={0.8} />
      </g>
    );
  }
  return (
    <g transform={`translate(${handX}, ${handY})`}>
      <path
        d="M-17 -21 L17 -21 L20 4 Q16 20 0 28 Q-16 20 -20 4 Z"
        fill="#1e293b"
        stroke="#38bdf8"
        strokeWidth={2.4}
        strokeLinejoin="round"
      />
      <path d="M0 -11 L7 1 L0 14 L-7 1 Z" fill="#34d399" />
    </g>
  );
}

export function RpgHeroAvatar({ stats, appearance, compact = false, className = '' }: RpgHeroAvatarProps) {
  const rawId = useId();
  const uid = rawId.replace(/[^a-zA-Z0-9_-]/g, '');

  const loadout = computeAvatarLoadout(stats);
  const skin = resolveSkinTone(appearance.skinId);
  const hair = resolveHairColor(appearance.hairColorId);
  const c = ArmorColors(loadout.armorTier);

  // Derived torso & arm geometry from muscle/waist scaling
  const shHalf = Math.round(28 * loadout.shoulderScale); // ~25..35
  const waistHalf = Math.round(21 * loadout.waistScale); // ~18..22
  const armThick = Math.round(13 * loadout.armScale); // ~11..17
  const leftShoulderX = 130 - shHalf;
  const rightShoulderX = 130 + shHalf;
  const legSpread = loadout.muscleTier >= 3 ? 13 : 11;
  const thighW = 14 + Math.min(4, loadout.muscleTier);

  const ariaLabel = `Avatar RPG nivell ${stats.level} (${stats.rank}), físic ${loadout.physiqueName}, armadura ${loadout.armorName}, arma ${loadout.weaponName}`;

  return (
    <svg
      viewBox="0 0 260 300"
      role="img"
      aria-label={ariaLabel}
      className={className || (compact ? 'h-24 w-20 shrink-0' : 'mx-auto w-full max-w-[230px]')}
    >
      <defs>
        <radialGradient id={`bg-glow-${uid}`} cx="50%" cy="46%" r="48%">
          <stop offset="0%" stopColor={loadout.accentColor} stopOpacity={loadout.hasHybridAura ? 0.34 : 0.2} />
          <stop offset="55%" stopColor={loadout.secondaryColor} stopOpacity={0.08} />
          <stop offset="100%" stopColor="#020617" stopOpacity={0} />
        </radialGradient>
        <linearGradient id={`cape-grad-${uid}`} x1="0%" y1="0%" x2="0%" y2="100%">
          <stop offset="0%" stopColor={c.cape} />
          <stop offset="100%" stopColor="#020617" />
        </linearGradient>
        <linearGradient id={`plate-grad-${uid}`} x1="0%" y1="0%" x2="100%" y2="100%">
          <stop offset="0%" stopColor={c.highlight} />
          <stop offset="55%" stopColor={c.primary} />
          <stop offset="100%" stopColor={c.plate} />
        </linearGradient>
      </defs>

      {/* 1. Background Aura & Energy Halo */}
      <circle cx="130" cy="142" r="108" fill={`url(#bg-glow-${uid})`} className="rpg-avatar-aura" />

      {loadout.hasRecAura && (
        <circle
          cx="130"
          cy="142"
          r="88"
          fill="none"
          stroke="#a78bfa"
          strokeWidth={2}
          strokeDasharray="6 6"
          opacity={0.55}
          className="rpg-avatar-aura"
        />
      )}

      {loadout.hasHybridAura && (
        <g className="rpg-avatar-aura">
          <circle cx="130" cy="140" r="98" fill="none" stroke="#fbbf24" strokeWidth={1.6} opacity={0.45} />
          <polygon
            points="130,36 226,140 130,244 34,140"
            fill="none"
            stroke="#34d399"
            strokeWidth={1.2}
            opacity={0.4}
          />
          <circle cx="52" cy="86" r="2.6" fill="#fbbf24" />
          <circle cx="208" cy="92" r="2.4" fill="#34d399" />
          <circle cx="48" cy="198" r="2.2" fill="#34d399" />
          <circle cx="212" cy="190" r="2.6" fill="#fbbf24" />
        </g>
      )}

      {/* 2. Pedestal & Streak Flames */}
      <g>
        <ellipse cx="130" cy="268" rx="70" ry="15" fill={c.pedestalSide} stroke={c.pedestalEdge} strokeWidth={2} />
        <ellipse cx="130" cy="262" rx="64" ry="12" fill={c.pedestalTop} stroke={c.pedestalEdge} strokeWidth={1.2} />
        <rect x="96" y="264" width="68" height="16" rx="8" fill="#0f172a" stroke={c.pedestalEdge} strokeWidth={1.2} />
        <text
          x="130"
          y="275.5"
          textAnchor="middle"
          fill={c.pedestalEdge}
          fontSize="9.5"
          fontWeight="800"
          letterSpacing="0.8"
        >
          NV {stats.level}
        </text>
      </g>

      {loadout.streakFlameTier > 0 && (
        <g className="rpg-avatar-flame">
          <path
            d="M72 262 Q64 242 75 232 Q76 244 82 238 Q80 250 86 260 Z"
            fill={loadout.streakFlameTier >= 3 ? '#fbbf24' : '#f97316'}
            opacity={0.85}
          />
          <path
            d="M188 262 Q196 242 185 232 Q184 244 178 238 Q180 250 174 260 Z"
            fill={loadout.streakFlameTier >= 3 ? '#fbbf24' : '#f97316'}
            opacity={0.85}
          />
          {loadout.streakFlameTier >= 2 && (
            <>
              <path d="M90 264 Q86 248 94 241 Q95 250 100 262 Z" fill="#fb923c" opacity={0.9} />
              <path d="M170 264 Q174 248 166 241 Q165 250 160 262 Z" fill="#fb923c" opacity={0.9} />
            </>
          )}
          {loadout.streakFlameTier >= 3 && (
            <>
              <path d="M60 266 Q50 232 68 214 Q67 232 76 226 Q72 246 78 264 Z" fill="#f97316" opacity={0.65} />
              <path d="M200 266 Q210 232 192 214 Q193 232 184 226 Q188 246 182 264 Z" fill="#f97316" opacity={0.65} />
            </>
          )}
        </g>
      )}

      {/* Ground shadow */}
      <ellipse cx="130" cy="259" rx="34" ry="6" fill="#020617" opacity={0.55} />

      {/* 3. Animated Hero Group */}
      <g className="rpg-avatar-float">
        {/* Mythic Energy Wings (Tier 5) */}
        {loadout.armorTier === 5 && (
          <g opacity={0.8}>
            <path
              d="M106 122 L38 78 L58 118 L44 128 L76 142 L56 154 L104 156 Z"
              fill="#34d399"
              opacity={0.32}
              stroke="#fbbf24"
              strokeWidth={1.6}
              strokeLinejoin="round"
            />
            <path
              d="M154 122 L222 78 L202 118 L216 128 L184 142 L204 154 L156 156 Z"
              fill="#34d399"
              opacity={0.32}
              stroke="#fbbf24"
              strokeWidth={1.6}
              strokeLinejoin="round"
            />
          </g>
        )}

        {/* Cape behind body */}
        {loadout.capeTier >= 1 && (
          <path
            d={
              loadout.capeTier === 2
                ? 'M102 108 Q80 180 72 246 Q130 258 188 246 Q180 180 158 108 Z'
                : 'M106 112 Q92 162 88 214 Q130 226 172 214 Q168 162 154 112 Z'
            }
            fill={`url(#cape-grad-${uid})`}
            stroke={c.capeTrim}
            strokeWidth={1.8}
            strokeLinejoin="round"
          />
        )}

        {/* Legs & Shorts / Greaves */}
        <g>
          {/* Left leg (viewer's left) */}
          <rect
            x={130 - legSpread - thighW / 2}
            y={184}
            width={thighW}
            height={52}
            rx={6}
            fill={loadout.armorTier >= 2 ? c.plate : '#1e293b'}
            stroke={loadout.armorTier >= 2 ? c.trim : '#475569'}
            strokeWidth={1.4}
          />
          {/* Right leg (viewer's right) */}
          <rect
            x={130 + legSpread - thighW / 2}
            y={184}
            width={thighW}
            height={52}
            rx={6}
            fill={loadout.armorTier >= 2 ? c.plate : '#1e293b'}
            stroke={loadout.armorTier >= 2 ? c.trim : '#475569'}
            strokeWidth={1.4}
          />

          {/* Knee pads for tactical/armored tiers */}
          {loadout.armorTier >= 2 && (
            <>
              <rect
                x={130 - legSpread - thighW / 2 + 1}
                y={206}
                width={thighW - 2}
                height={10}
                rx={3}
                fill={c.highlight}
                stroke={c.trim}
                strokeWidth={1.1}
              />
              <rect
                x={130 + legSpread - thighW / 2 + 1}
                y={206}
                width={thighW - 2}
                height={10}
                rx={3}
                fill={c.highlight}
                stroke={c.trim}
                strokeWidth={1.1}
              />
            </>
          )}

          {/* Boots */}
          <path
            d={`M${130 - legSpread - thighW / 2 - 4} 252 Q${130 - legSpread - thighW / 2 - 2} 234 ${130 - legSpread + thighW / 2 + 1} 234 L${130 - legSpread + thighW / 2 + 2} 254 Z`}
            fill={loadout.bootsTier >= 1 ? '#0f172a' : '#334155'}
            stroke={loadout.bootsTier === 2 ? '#38bdf8' : loadout.bootsTier === 1 ? '#2dd4bf' : '#64748b'}
            strokeWidth={1.8}
            strokeLinejoin="round"
          />
          <path
            d={`M${130 + legSpread - thighW / 2 - 1} 234 Q${130 + legSpread + thighW / 2 + 2} 234 ${130 + legSpread + thighW / 2 + 4} 252 L${130 + legSpread - thighW / 2 - 2} 254 Z`}
            fill={loadout.bootsTier >= 1 ? '#0f172a' : '#334155'}
            stroke={loadout.bootsTier === 2 ? '#38bdf8' : loadout.bootsTier === 1 ? '#2dd4bf' : '#64748b'}
            strokeWidth={1.8}
            strokeLinejoin="round"
          />

          {/* Wind boot ankle wings (END >= 75) */}
          {loadout.bootsTier === 2 && (
            <g fill="#7dd3fc" stroke="#e0f2fe" strokeWidth={0.9}>
              <path d={`M${130 - legSpread - thighW / 2 - 2} 239 L${130 - legSpread - thighW / 2 - 16} 230 L${130 - legSpread - thighW / 2 - 10} 242 Z`} />
              <path d={`M${130 + legSpread + thighW / 2 + 2} 239 L${130 + legSpread + thighW / 2 + 16} 230 L${130 + legSpread + thighW / 2 + 10} 242 Z`} />
            </g>
          )}
        </g>

        {/* Torso & Armor */}
        <g>
          {/* Neck */}
          <rect x="122" y="90" width="16" height="20" rx="5" fill={skin.shadow} />
          {/* Main torso trapezoid */}
          <path
            d={`M${leftShoulderX} 112 Q130 100 ${rightShoulderX} 112 L${130 + waistHalf} 188 L${130 - waistHalf} 188 Z`}
            fill={`url(#plate-grad-${uid})`}
            stroke={c.trim}
            strokeWidth={loadout.armorTier >= 2 ? 2.2 : 1.5}
            strokeLinejoin="round"
          />

          {/* Tier 0–1 athletic details & muscle lines */}
          {loadout.armorTier <= 1 && (
            <g>
              {loadout.armorTier === 1 && (
                <>
                  <path d={`M${leftShoulderX + 6} 118 L124 184`} stroke="#10b981" strokeWidth={2.5} opacity={0.75} />
                  <path d={`M${rightShoulderX - 6} 118 L136 184`} stroke="#10b981" strokeWidth={2.5} opacity={0.75} />
                </>
              )}
              {loadout.muscleTier >= 1 && (
                <path
                  d="M112 132 Q121 139 130 133 Q139 139 148 132"
                  fill="none"
                  stroke="#94a3b8"
                  strokeWidth={1.3}
                  opacity={0.5}
                />
              )}
              {loadout.muscleTier >= 2 && (
                <path
                  d="M122 146 H138 M123 158 H137 M130 135 V170"
                  fill="none"
                  stroke="#94a3b8"
                  strokeWidth={1.1}
                  opacity={0.45}
                />
              )}
            </g>
          )}

          {/* Tier 2+ armored chest plate & glowing core */}
          {loadout.armorTier >= 2 && (
            <g>
              <path
                d={`M${leftShoulderX + 6} 118 L130 154 L${rightShoulderX - 6} 118`}
                fill="none"
                stroke={c.trim}
                strokeWidth={2}
              />
              {/* Power core emblem */}
              <polygon
                points="130,126 140,136 130,148 120,136"
                fill={c.glow}
                stroke="#020617"
                strokeWidth={1.2}
              />
              <polygon points="130,131 135,136 130,142 125,136" fill="#ecfdf5" opacity={0.85} />
            </g>
          )}

          {/* Waist belt */}
          <rect
            x={130 - waistHalf - 1}
            y={174}
            width={waistHalf * 2 + 2}
            height={11}
            rx={3}
            fill="#0f172a"
            stroke={loadout.armorTier >= 1 ? c.trim : '#475569'}
            strokeWidth={1.6}
          />
          <rect x="124" y="175" width="12" height="9" rx={2} fill={c.trim} />
        </g>

        {/* Arms & Biceps */}
        <g>
          {/* Left arm (viewer's left, holds weapon) */}
          <path
            d={`M${leftShoulderX + 2} 116 Q${leftShoulderX - armThick - 4} 138 ${leftShoulderX - 18} 162`}
            fill="none"
            stroke={skin.fill}
            strokeWidth={armThick}
            strokeLinecap="round"
          />
          {/* Right arm (viewer's right, holds shield) */}
          <path
            d={`M${rightShoulderX - 2} 116 Q${rightShoulderX + armThick + 4} 138 ${rightShoulderX + 18} 162`}
            fill="none"
            stroke={skin.fill}
            strokeWidth={armThick}
            strokeLinecap="round"
          />

          {/* Bicep/shoulder sleeve or armored pauldrons */}
          {loadout.armorTier >= 3 ? (
            <>
              <path
                d={`M${leftShoulderX - 14} 122 Q${leftShoulderX - 6} 98 ${leftShoulderX + 12} 108 L${leftShoulderX + 8} 128 Z`}
                fill={`url(#plate-grad-${uid})`}
                stroke={c.trim}
                strokeWidth={2}
                strokeLinejoin="round"
              />
              <path
                d={`M${rightShoulderX + 14} 122 Q${rightShoulderX + 6} 98 ${rightShoulderX - 12} 108 L${rightShoulderX - 8} 128 Z`}
                fill={`url(#plate-grad-${uid})`}
                stroke={c.trim}
                strokeWidth={2}
                strokeLinejoin="round"
              />
            </>
          ) : (
            <>
              <circle
                cx={leftShoulderX - 2}
                cy={117}
                r={armThick * 0.62}
                fill={loadout.armorTier >= 1 ? c.plate : skin.fill}
                stroke={loadout.armorTier >= 1 ? c.trim : skin.shadow}
                strokeWidth={1.5}
              />
              <circle
                cx={rightShoulderX + 2}
                cy={117}
                r={armThick * 0.62}
                fill={loadout.armorTier >= 1 ? c.plate : skin.fill}
                stroke={loadout.armorTier >= 1 ? c.trim : skin.shadow}
                strokeWidth={1.5}
              />
            </>
          )}

          {/* Wristbands / Gauntlets */}
          {loadout.armorTier >= 1 && (
            <>
              <circle
                cx={leftShoulderX - 16}
                cy={158}
                r={armThick * 0.48}
                fill={c.plate}
                stroke={c.trim}
                strokeWidth={1.6}
              />
              <circle
                cx={rightShoulderX + 16}
                cy={158}
                r={armThick * 0.48}
                fill={c.plate}
                stroke={c.trim}
                strokeWidth={1.6}
              />
            </>
          )}

          {/* Hands */}
          <circle cx={leftShoulderX - 18} cy={163} r={7} fill={skin.fill} stroke={skin.shadow} strokeWidth={1.2} />
          <circle cx={rightShoulderX + 18} cy={163} r={7} fill={skin.fill} stroke={skin.shadow} strokeWidth={1.2} />
        </g>

        {/* Weapon (right hand / viewer's left) */}
        {renderWeapon(loadout.weaponKind, leftShoulderX - 20, 163)}

        {/* Shield (left hand / viewer's right) */}
        {renderShield(loadout.shieldTier, rightShoulderX + 20, 165)}

        {/* Head, Face, Hair & Headgear */}
        <g>
          {/* Ears */}
          <circle cx="107" cy="70" r="5" fill={skin.shadow} />
          <circle cx="153" cy="70" r="5" fill={skin.shadow} />
          {/* Head shape */}
          <ellipse cx="130" cy="68" rx="23" ry="26" fill={skin.fill} stroke={skin.shadow} strokeWidth={1.5} />

          {/* Eyes */}
          <circle cx="121" cy="68" r="2.6" fill="#0f172a" />
          <circle cx="139" cy="68" r="2.6" fill="#0f172a" />
          <circle cx="122" cy="67" r="0.9" fill="#ffffff" />
          <circle cx="140" cy="67" r="0.9" fill="#ffffff" />

          {/* Eyebrows */}
          <path d="M115 61 L126 62.5 M134 62.5 L145 61" stroke={hair.shadow} strokeWidth={2.2} strokeLinecap="round" />

          {/* Confident smile */}
          <path d="M123 79 Q130 84 137 79" fill="none" stroke={skin.shadow} strokeWidth={2} strokeLinecap="round" />

          {/* Hair */}
          {renderHair(appearance.hairStyle, hair.fill, hair.shadow)}

          {/* Tactical Visor (INT >= 65) */}
          {loadout.hasVisor && (
            <g>
              <rect
                x="110"
                y="62"
                width="40"
                height="11"
                rx="4"
                fill="#0ea5e9"
                opacity={0.42}
                stroke="#38bdf8"
                strokeWidth={1.5}
              />
              <line x1="115" y1="65" x2="128" y2="65" stroke="#e0f2fe" strokeWidth={1.3} opacity={0.85} />
            </g>
          )}

          {/* Athletic Headband (Tier 1) */}
          {loadout.headgearTier === 1 && (
            <rect
              x="107"
              y="50"
              width="46"
              height="6.5"
              rx="3"
              fill="#10b981"
              stroke="#065f46"
              strokeWidth={1}
            />
          )}

          {/* Champion Crest / Diadem (Tier 2) */}
          {loadout.headgearTier === 2 && (
            <g>
              <path
                d="M107 54 L118 46 L130 50 L142 46 L153 54 L149 58 L130 54 L111 58 Z"
                fill="#0f172a"
                stroke="#34d399"
                strokeWidth={1.8}
                strokeLinejoin="round"
              />
              <polygon points="130,40 134,48 130,54 126,48" fill="#fbbf24" />
            </g>
          )}

          {/* Floating Mythic Crown (Tier 3 / Level 25+) */}
          {loadout.headgearTier === 3 && (
            <g>
              <path
                d="M111 35 L116 19 L124 28 L130 14 L136 28 L144 19 L149 35 Z"
                fill="#fbbf24"
                stroke="#92400e"
                strokeWidth={1.4}
                strokeLinejoin="round"
              />
              <circle cx="130" cy="27" r="2.6" fill="#34d399" />
            </g>
          )}
        </g>
      </g>

      {/* 4. Flex Day Protective Dome */}
      {loadout.hasFlexDome && (
        <ellipse
          cx="130"
          cy="154"
          rx="96"
          ry="122"
          fill="#10b981"
          fillOpacity={0.05}
          stroke="#34d399"
          strokeWidth={1.8}
          strokeDasharray="8 5"
          opacity={0.75}
        />
      )}
    </svg>
  );
}
