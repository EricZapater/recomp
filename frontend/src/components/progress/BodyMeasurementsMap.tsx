import { useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import {
  CheckCircle2,
  ChevronLeft,
  ChevronRight,
  CloudDownload,
  CloudUpload,
  Ruler,
  Save,
} from 'lucide-react';
import type { BodyMetric, BodyTapeMeasurements } from '../../types/api';

export type TapeFieldKey =
  | 'neck_cm'
  | 'shoulder_cm'
  | 'chest_cm'
  | 'right_bicep_cm'
  | 'left_bicep_cm'
  | 'right_forearm_cm'
  | 'left_forearm_cm'
  | 'waist_cm'
  | 'abdomen_cm'
  | 'hips_cm'
  | 'right_thigh_cm'
  | 'left_thigh_cm'
  | 'right_calf_cm'
  | 'left_calf_cm';

interface ZoneMeta {
  key: TapeFieldKey;
  label: string;
  shortLabel: string;
  group: 'tronc' | 'bracos' | 'cames';
  tip: string;
  placeholder: string;
  // SVG coordinates inside viewBox="0 0 340 580"
  bandPath: string;
  pinX: number;
  pinY: number;
  anchorX: number;
  anchorY: number;
}

const VIEW_W = 340;
const VIEW_H = 580;

const ZONES: ZoneMeta[] = [
  {
    key: 'neck_cm',
    label: 'Coll',
    shortLabel: 'Coll',
    group: 'tronc',
    tip: 'Just sota la nou d’Adam, amb la cinta horitzontal i sense estrènyer.',
    placeholder: '39.0',
    bandPath: 'M156 91 Q170 96 184 91',
    pinX: 258,
    pinY: 70,
    anchorX: 184,
    anchorY: 91,
  },
  {
    key: 'shoulder_cm',
    label: 'Espatlles',
    shortLabel: 'Espatlles',
    group: 'tronc',
    tip: 'Voltant la part més ampla dels deltoides, amb els braços relaxats als costats.',
    placeholder: '121.0',
    bandPath: 'M105 123 Q170 131 235 123',
    pinX: 78,
    pinY: 90,
    anchorX: 120,
    anchorY: 120,
  },
  {
    key: 'chest_cm',
    label: 'Pit',
    shortLabel: 'Pit',
    group: 'tronc',
    tip: 'A l’alçada dels mugrons, després d’una expiració normal i sense inflar el pit.',
    placeholder: '104.0',
    bandPath: 'M126 164 Q170 173 214 164',
    pinX: 170,
    pinY: 164,
    anchorX: 170,
    anchorY: 164,
  },
  {
    key: 'right_bicep_cm',
    label: 'Bíceps dret',
    shortLabel: 'Bíceps D',
    group: 'bracos',
    tip: 'Part més gruixuda del braç dret. Fes sempre la mateixa postura (relaxat o en flexió).',
    placeholder: '37.0',
    bandPath: 'M89 182 Q103 188 117 183',
    pinX: 52,
    pinY: 182,
    anchorX: 90,
    anchorY: 183,
  },
  {
    key: 'left_bicep_cm',
    label: 'Bíceps esquerre',
    shortLabel: 'Bíceps E',
    group: 'bracos',
    tip: 'Part més gruixuda del braç esquerre, mantenint el mateix criteri que el dret.',
    placeholder: '37.0',
    bandPath: 'M223 183 Q237 188 251 182',
    pinX: 288,
    pinY: 182,
    anchorX: 250,
    anchorY: 183,
  },
  {
    key: 'waist_cm',
    label: 'Cintura',
    shortLabel: 'Cintura',
    group: 'tronc',
    tip: 'La part més estreta del tors (sobre el melic), en dejú i relaxat.',
    placeholder: '86.0',
    bandPath: 'M135 224 Q170 232 205 224',
    pinX: 170,
    pinY: 224,
    anchorX: 170,
    anchorY: 224,
  },
  {
    key: 'right_forearm_cm',
    label: 'Avantbraç dret',
    shortLabel: 'Avant. D',
    group: 'bracos',
    tip: 'Part més ampla de l’avantbraç dret, uns 3-4 cm per sota del colze.',
    placeholder: '29.0',
    bandPath: 'M68 254 Q82 260 95 253',
    pinX: 50,
    pinY: 266,
    anchorX: 70,
    anchorY: 255,
  },
  {
    key: 'left_forearm_cm',
    label: 'Avantbraç esquerre',
    shortLabel: 'Avant. E',
    group: 'bracos',
    tip: 'Part més ampla de l’avantbraç esquerre, uns 3-4 cm per sota del colze.',
    placeholder: '29.0',
    bandPath: 'M245 253 Q258 260 272 254',
    pinX: 290,
    pinY: 266,
    anchorX: 270,
    anchorY: 255,
  },
  {
    key: 'abdomen_cm',
    label: 'Abdomen',
    shortLabel: 'Abdomen',
    group: 'tronc',
    tip: 'Exactament sobre el melic, horitzontal, sense ficar panxa.',
    placeholder: '89.0',
    bandPath: 'M132 268 Q170 276 208 268',
    pinX: 170,
    pinY: 268,
    anchorX: 170,
    anchorY: 268,
  },
  {
    key: 'hips_cm',
    label: 'Malucs',
    shortLabel: 'Malucs',
    group: 'tronc',
    tip: 'La part més ampla dels glutis i malucs, amb els peus junts.',
    placeholder: '98.0',
    bandPath: 'M126 314 Q170 323 214 314',
    pinX: 170,
    pinY: 314,
    anchorX: 170,
    anchorY: 314,
  },
  {
    key: 'right_thigh_cm',
    label: 'Cuixa dreta',
    shortLabel: 'Cuixa D',
    group: 'cames',
    tip: 'Part més gruixuda de la cuixa dreta (uns 10-15 cm sobre el genoll o sota el plec gluti).',
    placeholder: '58.0',
    bandPath: 'M129 382 Q148 390 167 382',
    pinX: 68,
    pinY: 382,
    anchorX: 129,
    anchorY: 382,
  },
  {
    key: 'left_thigh_cm',
    label: 'Cuixa esquerra',
    shortLabel: 'Cuixa E',
    group: 'cames',
    tip: 'Part més gruixuda de la cuixa esquerra, a la mateixa distància que la dreta.',
    placeholder: '58.0',
    bandPath: 'M173 382 Q192 390 211 382',
    pinX: 272,
    pinY: 382,
    anchorX: 211,
    anchorY: 382,
  },
  {
    key: 'right_calf_cm',
    label: 'Bessó dret',
    shortLabel: 'Bessó D',
    group: 'cames',
    tip: 'Part més ampla del bessó dret, dempeus amb el pes repartit entre els dos peus.',
    placeholder: '38.0',
    bandPath: 'M126 476 Q142 483 158 476',
    pinX: 68,
    pinY: 476,
    anchorX: 126,
    anchorY: 476,
  },
  {
    key: 'left_calf_cm',
    label: 'Bessó esquerre',
    shortLabel: 'Bessó E',
    group: 'cames',
    tip: 'Part més ampla del bessó esquerre, dempeus amb els dos peus plans a terra.',
    placeholder: '38.0',
    bandPath: 'M182 476 Q198 483 214 476',
    pinX: 272,
    pinY: 476,
    anchorX: 214,
    anchorY: 476,
  },
];

const GROUP_LABELS: Record<ZoneMeta['group'], string> = {
  tronc: 'Tronc',
  bracos: 'Braços',
  cames: 'Cames',
};

interface Props {
  date: string;
  onDateChange: (d: string) => void;
  metrics: BodyMetric[];
  hevyConfigured: boolean;
  onSave: (payload: {
    date: string;
    weight_kg: number | null;
    body_fat_est_pct: number | null;
    waist_cm: number | null;
    measurements: BodyTapeMeasurements;
    sync_to_hevy: boolean;
  }) => Promise<void>;
  onImportHevy: () => Promise<void>;
}

function toStr(v: number | null | undefined): string {
  return v != null ? String(v) : '';
}

function parseNum(s: string): number | null {
  const t = s.trim().replace(',', '.');
  if (!t) return null;
  const n = Number(t);
  return Number.isFinite(n) ? n : null;
}

function findPrevValue(
  metrics: BodyMetric[],
  currentDate: string,
  getter: (m: BodyMetric) => number | null | undefined,
): { date: string; value: number } | null {
  // metrics is sorted DESC by recorded_at
  for (const m of metrics) {
    if (m.recorded_at >= currentDate) continue;
    const v = getter(m);
    if (v != null) return { date: m.recorded_at, value: v };
  }
  return null;
}

function getTapeFromMetric(m: BodyMetric, key: TapeFieldKey): number | null | undefined {
  if (key === 'waist_cm') {
    return m.measurements?.waist_cm ?? m.waist_cm;
  }
  return m.measurements?.[key];
}

export function BodyMeasurementsMap({
  date,
  onDateChange,
  metrics,
  hevyConfigured,
  onSave,
  onImportHevy,
}: Props) {
  const [activeKey, setActiveKey] = useState<TapeFieldKey>('waist_cm');
  const [weightStr, setWeightStr] = useState('');
  const [fatStr, setFatStr] = useState('');
  const [leanMassStr, setLeanMassStr] = useState('');
  const [values, setValues] = useState<Record<TapeFieldKey, string>>(() =>
    Object.fromEntries(ZONES.map((z) => [z.key, ''])) as Record<TapeFieldKey, string>,
  );
  const [syncToHevy, setSyncToHevy] = useState(true);
  const [saving, setSaving] = useState(false);
  const [importing, setImporting] = useState(false);
  const activeInputRef = useRef<HTMLInputElement | null>(null);

  const currentMetric = useMemo(
    () => metrics.find((m) => m.recorded_at === date) ?? null,
    [metrics, date],
  );

  // Sync form inputs when selected date or server data changes
  useEffect(() => {
    setWeightStr(toStr(currentMetric?.weight_kg));
    setFatStr(toStr(currentMetric?.body_fat_est_pct));
    setLeanMassStr(toStr(currentMetric?.measurements?.lean_mass_kg));
    const next = {} as Record<TapeFieldKey, string>;
    for (const z of ZONES) {
      next[z.key] = toStr(currentMetric ? getTapeFromMetric(currentMetric, z.key) : null);
    }
    setValues(next);
  }, [currentMetric, date]);

  const activeZoneIndex = ZONES.findIndex((z) => z.key === activeKey);
  const activeZone = ZONES[activeZoneIndex] ?? ZONES[0];

  const handleSelectZone = (key: TapeFieldKey, focusInput = true) => {
    setActiveKey(key);
    if (focusInput) {
      requestAnimationFrame(() => activeInputRef.current?.focus());
    }
  };

  const handleStepZone = (dir: -1 | 1) => {
    const nextIdx = (activeZoneIndex + dir + ZONES.length) % ZONES.length;
    handleSelectZone(ZONES[nextIdx].key, true);
  };

  const filledCount = useMemo(() => {
    let n = 0;
    for (const z of ZONES) {
      if (parseNum(values[z.key]) != null) n++;
    }
    return n;
  }, [values]);

  const recentDates = useMemo(() => {
    return metrics
      .filter(
        (m) =>
          m.measurements &&
          Object.values(m.measurements).some((v) => v != null),
      )
      .slice(0, 4)
      .map((m) => m.recorded_at);
  }, [metrics]);

  const activePrev = useMemo(
    () => findPrevValue(metrics, date, (m) => getTapeFromMetric(m, activeZone.key)),
    [metrics, date, activeZone.key],
  );
  const activeNum = parseNum(values[activeZone.key]);
  const activeDelta =
    activeNum != null && activePrev != null ? Number((activeNum - activePrev.value).toFixed(1)) : null;

  const hasAnyValue =
    parseNum(weightStr) != null ||
    parseNum(fatStr) != null ||
    parseNum(leanMassStr) != null ||
    filledCount > 0;

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault();
    if (!hasAnyValue) return;
    setSaving(true);
    try {
      const meas: BodyTapeMeasurements = {
        lean_mass_kg: parseNum(leanMassStr),
      };
      for (const z of ZONES) {
        const parsed = parseNum(values[z.key]);
        if (parsed != null) {
          meas[z.key] = parsed;
        }
      }
      await onSave({
        date,
        weight_kg: parseNum(weightStr),
        body_fat_est_pct: parseNum(fatStr),
        waist_cm: parseNum(values.waist_cm),
        measurements: meas,
        sync_to_hevy: hevyConfigured && syncToHevy,
      });
    } finally {
      setSaving(false);
    }
  };

  const handleImport = async () => {
    setImporting(true);
    try {
      await onImportHevy();
    } finally {
      setImporting(false);
    }
  };

  return (
    <form onSubmit={handleSubmit} className="space-y-4">
      {/* Top bar: date + Hevy status */}
      <div className="flex flex-wrap items-center justify-between gap-2.5 rounded-2xl border border-slate-800 bg-slate-900/60 p-3.5">
        <div className="flex flex-wrap items-center gap-2">
          <div className="flex items-center gap-1.5 text-sm font-semibold text-white">
            <Ruler className="h-4 w-4 text-emerald-400" aria-hidden="true" />
            <label htmlFor="body-map-date">Data</label>
          </div>
          <input
            id="body-map-date"
            type="date"
            required
            value={date}
            onChange={(e) => onDateChange(e.target.value)}
            className="min-h-[36px] rounded-xl border border-slate-700 bg-slate-950 px-2.5 text-xs text-white"
          />
          {currentMetric?.hevy_synced_at && (
            <span className="inline-flex items-center gap-1 rounded-full bg-emerald-500/15 px-2.5 py-0.5 text-[11px] font-medium text-emerald-300 ring-1 ring-emerald-500/30">
              <CheckCircle2 className="h-3 w-3" aria-hidden="true" />
              Sincronitzat amb Hevy
            </span>
          )}
          <span className="rounded-full bg-slate-800 px-2.5 py-0.5 text-[11px] font-medium text-slate-300">
            {filledCount}/{ZONES.length} zones
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {recentDates.length > 0 && (
            <div className="flex items-center gap-1">
              <span className="text-[11px] text-slate-500">Recents:</span>
              {recentDates.map((d) => (
                <button
                  key={d}
                  type="button"
                  onClick={() => onDateChange(d)}
                  className={`rounded-lg px-2 py-1 text-[10px] font-medium transition ${
                    d === date
                      ? 'bg-emerald-500/20 text-emerald-300 ring-1 ring-emerald-500/40'
                      : 'bg-slate-800/80 text-slate-400 hover:text-slate-200'
                  }`}
                >
                  {d.slice(5)}
                </button>
              ))}
            </div>
          )}
          {hevyConfigured && (
            <button
              type="button"
              onClick={() => void handleImport()}
              disabled={importing}
              className="inline-flex min-h-[34px] items-center gap-1.5 rounded-xl border border-sky-500/30 bg-sky-500/10 px-3 text-[11px] font-semibold text-sky-300 hover:bg-sky-500/20 disabled:opacity-50"
            >
              <CloudDownload className="h-3.5 w-3.5" aria-hidden="true" />
              <span>{importing ? 'Important...' : "Importar d'Hevy"}</span>
            </button>
          )}
        </div>
      </div>

      {/* Main split: interactive anatomical SVG + side inputs */}
      <div className="grid gap-4 lg:grid-cols-[minmax(0,360px)_1fr]">
        {/* Interactive Body Diagram */}
        <section
          aria-label="Diagrama corporal interactiu de mesures"
          className="rounded-2xl border border-slate-800 bg-slate-900/60 p-3.5"
        >
          <div className="mb-1 flex items-center justify-between px-1 text-[10px] font-semibold uppercase tracking-wider text-slate-500">
            <span>Dreta (D)</span>
            <span>Vista frontal</span>
            <span>Esquerra (E)</span>
          </div>

          <div className="relative mx-auto w-full max-w-[340px] select-none" style={{ aspectRatio: `${VIEW_W} / ${VIEW_H}` }}>
            <svg
              viewBox={`0 0 ${VIEW_W} ${VIEW_H}`}
              className="h-full w-full"
              aria-hidden="true"
            >
              <defs>
                <linearGradient id="bodySilhouetteGrad" x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="#1e293b" />
                  <stop offset="100%" stopColor="#0f172a" />
                </linearGradient>
                <filter id="tapeGlow" x="-30%" y="-30%" width="160%" height="160%">
                  <feGaussianBlur stdDeviation="2.5" result="blur" />
                  <feMerge>
                    <feMergeNode in="blur" />
                    <feMergeNode in="SourceGraphic" />
                  </feMerge>
                </filter>
              </defs>

              {/* Head */}
              <ellipse
                cx="170"
                cy="51"
                rx="22"
                ry="27"
                fill="url(#bodySilhouetteGrad)"
                stroke="#334155"
                strokeWidth="2"
              />

              {/* Athletic human body silhouette (neck, shoulders, arms, torso, hips, legs, feet) */}
              <path
                d="
                  M 157 76
                  L 157 98
                  C 145 104 123 107 109 116
                  C 97 124 92 146 89 178
                  C 85 206 75 232 69 258
                  C 65 276 62 292 59 306
                  C 56 318 66 322 72 312
                  C 78 302 83 288 89 272
                  C 97 248 106 226 113 200
                  C 117 186 120 172 124 156
                  C 125 182 128 205 134 226
                  C 138 242 135 256 131 274
                  C 126 296 123 314 125 338
                  C 128 368 131 398 134 426
                  C 131 446 125 466 127 492
                  C 129 514 132 532 131 548
                  L 119 558
                  C 116 562 122 567 135 566
                  L 148 564
                  C 152 558 151 548 150 538
                  C 150 518 156 496 158 474
                  C 160 452 158 438 159 422
                  C 163 398 166 368 170 342
                  C 174 368 177 398 181 422
                  C 182 438 180 452 182 474
                  C 184 496 190 518 190 538
                  C 189 548 188 558 192 564
                  L 205 566
                  C 218 567 224 562 221 558
                  L 209 548
                  C 208 532 211 514 213 492
                  C 215 466 209 446 206 426
                  C 209 398 212 368 215 338
                  C 217 314 214 296 209 274
                  C 205 256 202 242 206 226
                  C 212 205 215 182 216 156
                  C 220 172 223 186 227 200
                  C 234 226 243 248 251 272
                  C 257 288 262 302 268 312
                  C 274 322 284 318 281 306
                  C 278 292 275 276 271 258
                  C 265 232 255 206 251 178
                  C 248 146 243 124 231 116
                  C 217 107 195 104 183 98
                  L 183 76 Z
                "
                fill="url(#bodySilhouetteGrad)"
                stroke="#334155"
                strokeWidth="2"
                strokeLinejoin="round"
              />

              {/* Subtle anatomical lines for visual depth */}
              <g stroke="#334155" strokeWidth="1" fill="none" opacity="0.55">
                <path d="M138 118 Q154 125 168 122" />
                <path d="M202 118 Q186 125 172 122" />
                <line x1="170" y1="126" x2="170" y2="292" strokeDasharray="3 4" />
                <path d="M136 168 Q152 177 167 171" />
                <path d="M204 168 Q188 177 173 171" />
                <circle cx="170" cy="268" r="1.8" fill="#475569" stroke="none" />
              </g>

              {/* Measurement connector lines & tape bands */}
              {ZONES.map((z) => {
                const isActive = z.key === activeKey;
                const isFilled = parseNum(values[z.key]) != null;
                const isCentered = z.pinX === 170;
                const strokeColor = isActive
                  ? '#34d399'
                  : isFilled
                    ? '#10b981'
                    : '#475569';

                return (
                  <g key={z.key}>
                    {!isCentered && (
                      <line
                        x1={z.anchorX}
                        y1={z.anchorY}
                        x2={z.pinX}
                        y2={z.pinY}
                        stroke={strokeColor}
                        strokeWidth={isActive ? 1.8 : 1}
                        strokeDasharray={isActive ? 'none' : '2 2'}
                        opacity={isActive ? 1 : isFilled ? 0.75 : 0.45}
                      />
                    )}
                    <path
                      d={z.bandPath}
                      fill="none"
                      stroke={strokeColor}
                      strokeWidth={isActive ? 4 : isFilled ? 2.8 : 1.8}
                      strokeLinecap="round"
                      strokeDasharray={isActive ? '6 3' : isFilled ? 'none' : '3 3'}
                      filter={isActive ? 'url(#tapeGlow)' : undefined}
                      opacity={isActive ? 1 : isFilled ? 0.85 : 0.45}
                    />
                    {!isCentered && (
                      <circle
                        cx={z.anchorX}
                        cy={z.anchorY}
                        r={isActive ? 3.5 : 2.2}
                        fill={strokeColor}
                      />
                    )}
                  </g>
                );
              })}
            </svg>

            {/* Accessible interactive HTML hotspot buttons aligned with SVG */}
            {ZONES.map((z) => {
              const isActive = z.key === activeKey;
              const num = parseNum(values[z.key]);
              const isFilled = num != null;
              return (
                <button
                  key={z.key}
                  type="button"
                  onClick={() => handleSelectZone(z.key, true)}
                  aria-label={`${z.label}${isFilled ? `: ${num} cm` : ' (sense dada)'}`}
                  aria-pressed={isActive}
                  style={{
                    left: `${(z.pinX / VIEW_W) * 100}%`,
                    top: `${(z.pinY / VIEW_H) * 100}%`,
                  }}
                  className={`absolute -translate-x-1/2 -translate-y-1/2 whitespace-nowrap rounded-full px-2 py-0.5 text-[10px] font-semibold leading-tight shadow-md transition focus:outline-none focus:ring-2 focus:ring-emerald-400 focus:ring-offset-1 focus:ring-offset-slate-950 ${
                    isActive
                      ? 'z-20 scale-105 bg-emerald-400 text-slate-950 ring-2 ring-emerald-200/80'
                      : isFilled
                        ? 'z-10 bg-slate-950/95 text-emerald-300 ring-1 ring-emerald-500/60 hover:bg-emerald-500/20'
                        : 'z-10 bg-slate-950/85 text-slate-400 ring-1 ring-slate-700 hover:text-white hover:ring-slate-500'
                  }`}
                >
                  {isFilled ? `${num} cm` : z.shortLabel}
                </button>
              );
            })}
          </div>
          <p className="mt-2 text-center text-[11px] text-slate-400">
            Toca qualsevol zona del cos per editar-la i veure com prendre la mesura.
          </p>
        </section>

        {/* Right panel: active zone editor + composition + grouped inputs */}
        <div className="space-y-4">
          {/* Active Zone Guide & Focused Input */}
          <section className="space-y-3 rounded-2xl border border-emerald-500/40 bg-emerald-500/5 p-4">
            <div className="flex items-start justify-between gap-2">
              <div>
                <p className="text-[11px] font-semibold uppercase tracking-wide text-emerald-400">
                  Zona seleccionada · {GROUP_LABELS[activeZone.group]}
                </p>
                <h3 className="text-base font-bold text-white">{activeZone.label}</h3>
              </div>
              <div className="flex items-center gap-1">
                <button
                  type="button"
                  onClick={() => handleStepZone(-1)}
                  aria-label="Zona anterior"
                  className="flex h-8 w-8 items-center justify-center rounded-lg border border-slate-700 bg-slate-900 text-slate-300 hover:text-white"
                >
                  <ChevronLeft className="h-4 w-4" aria-hidden="true" />
                </button>
                <button
                  type="button"
                  onClick={() => handleStepZone(1)}
                  aria-label="Zona següent"
                  className="flex h-8 w-8 items-center justify-center rounded-lg border border-slate-700 bg-slate-900 text-slate-300 hover:text-white"
                >
                  <ChevronRight className="h-4 w-4" aria-hidden="true" />
                </button>
              </div>
            </div>

            <p className="text-xs leading-relaxed text-slate-300">{activeZone.tip}</p>

            <div className="flex flex-wrap items-center gap-3">
              <div className="flex flex-1 items-center gap-2">
                <input
                  ref={activeInputRef}
                  type="number"
                  inputMode="decimal"
                  step="0.1"
                  aria-label={`${activeZone.label} en centímetres`}
                  value={values[activeZone.key]}
                  onChange={(e) =>
                    setValues((prev) => ({ ...prev, [activeZone.key]: e.target.value }))
                  }
                  placeholder={activeZone.placeholder}
                  className="min-h-[44px] w-full max-w-[140px] rounded-xl border border-emerald-500/50 bg-slate-950 px-3 text-base font-semibold tabular-nums text-white placeholder:text-slate-600 focus:border-emerald-400 focus:outline-none"
                />
                <span className="text-sm font-medium text-slate-400">cm</span>
              </div>

              {activePrev && (
                <div className="rounded-xl border border-slate-800 bg-slate-950/70 px-3 py-1.5 text-right">
                  <p className="text-[10px] text-slate-400">Anterior ({activePrev.date})</p>
                  <p className="text-xs font-semibold tabular-nums text-slate-200">
                    {activePrev.value} cm
                    {activeDelta != null && (
                      <span
                        className={`ml-1.5 rounded px-1 py-0.5 text-[10px] ${
                          activeDelta === 0
                            ? 'bg-slate-800 text-slate-400'
                            : activeZone.key === 'waist_cm' || activeZone.key === 'abdomen_cm'
                              ? activeDelta < 0
                                ? 'bg-emerald-500/15 text-emerald-300'
                                : 'bg-amber-500/15 text-amber-300'
                              : activeDelta > 0
                                ? 'bg-emerald-500/15 text-emerald-300'
                                : 'bg-sky-500/15 text-sky-300'
                        }`}
                      >
                        {activeDelta > 0 ? `+${activeDelta}` : activeDelta}
                      </span>
                    )}
                  </p>
                </div>
              )}
            </div>
          </section>

          {/* Composition: weight, fat %, lean mass */}
          <section className="space-y-2.5 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
            <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-400">
              Composició corporal
            </h3>
            <div className="grid grid-cols-3 gap-2.5">
              <div>
                <label htmlFor="bm-map-weight" className="mb-1 block text-[11px] text-slate-400">
                  Pes (kg)
                </label>
                <input
                  id="bm-map-weight"
                  type="number"
                  inputMode="decimal"
                  step="0.1"
                  value={weightStr}
                  onChange={(e) => setWeightStr(e.target.value)}
                  placeholder="82.4"
                  className="min-h-[38px] w-full rounded-xl border border-slate-700 bg-slate-950 px-2.5 text-sm tabular-nums text-white"
                />
              </div>
              <div>
                <label htmlFor="bm-map-fat" className="mb-1 block text-[11px] text-slate-400">
                  % Greix
                </label>
                <input
                  id="bm-map-fat"
                  type="number"
                  inputMode="decimal"
                  step="0.1"
                  value={fatStr}
                  onChange={(e) => setFatStr(e.target.value)}
                  placeholder="18.5"
                  className="min-h-[38px] w-full rounded-xl border border-slate-700 bg-slate-950 px-2.5 text-sm tabular-nums text-white"
                />
              </div>
              <div>
                <label htmlFor="bm-map-lean" className="mb-1 block text-[11px] text-slate-400">
                  Massa magra (kg)
                </label>
                <input
                  id="bm-map-lean"
                  type="number"
                  inputMode="decimal"
                  step="0.1"
                  value={leanMassStr}
                  onChange={(e) => setLeanMassStr(e.target.value)}
                  placeholder="67.2"
                  className="min-h-[38px] w-full rounded-xl border border-slate-700 bg-slate-950 px-2.5 text-sm tabular-nums text-white"
                />
              </div>
            </div>
          </section>

          {/* Grouped grid of all 14 tape measurements */}
          <section className="space-y-3 rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
            <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-400">
              Totes les mesures (cm)
            </h3>
            {(['tronc', 'bracos', 'cames'] as const).map((group) => (
              <div key={group} className="space-y-1.5">
                <p className="text-[11px] font-medium text-slate-500">{GROUP_LABELS[group]}</p>
                <div className="grid grid-cols-2 gap-2 sm:grid-cols-3">
                  {ZONES.filter((z) => z.group === group).map((z) => {
                    const isActive = z.key === activeKey;
                    return (
                      <label
                        key={z.key}
                        className={`flex items-center justify-between gap-2 rounded-xl border px-2.5 py-1.5 transition ${
                          isActive
                            ? 'border-emerald-500/60 bg-emerald-500/10'
                            : 'border-slate-800 bg-slate-950/70 hover:border-slate-700'
                        }`}
                      >
                        <span className="truncate text-[11px] font-medium text-slate-300">
                          {z.shortLabel}
                        </span>
                        <input
                          type="number"
                          inputMode="decimal"
                          step="0.1"
                          value={values[z.key]}
                          placeholder="—"
                          onFocus={() => setActiveKey(z.key)}
                          onChange={(e) =>
                            setValues((prev) => ({ ...prev, [z.key]: e.target.value }))
                          }
                          className="w-14 bg-transparent text-right text-xs font-semibold tabular-nums text-white placeholder:text-slate-600 focus:outline-none"
                        />
                      </label>
                    );
                  })}
                </div>
              </div>
            ))}
          </section>

          {/* Save & Hevy sync footer */}
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-800 bg-slate-900/80 p-3.5">
            {hevyConfigured ? (
              <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-200">
                <input
                  type="checkbox"
                  checked={syncToHevy}
                  onChange={(e) => setSyncToHevy(e.target.checked)}
                  className="h-4 w-4 rounded border-slate-600 bg-slate-950 text-emerald-500 focus:ring-emerald-400"
                />
                <CloudUpload className="h-3.5 w-3.5 text-emerald-400" aria-hidden="true" />
                <span>Pujar també a Hevy en desar</span>
              </label>
            ) : (
              <p className="text-[11px] text-slate-500">
                Configura la clau d&apos;Hevy a Ajustos per sincronitzar les mesures.
              </p>
            )}

            <button
              type="submit"
              disabled={saving || !hasAnyValue}
              className="inline-flex min-h-[42px] items-center gap-2 rounded-xl bg-emerald-500 px-5 text-xs font-semibold text-slate-950 transition hover:bg-emerald-400 disabled:opacity-50"
            >
              <Save className="h-4 w-4" aria-hidden="true" />
              <span>{saving ? 'Desant...' : `Desar mesures (${date})`}</span>
            </button>
          </div>
        </div>
      </div>
    </form>
  );
}
