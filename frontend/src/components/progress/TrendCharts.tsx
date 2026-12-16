import type { BodyTrendPoint, Milestone } from '../../types/api';

interface TrendChartsProps {
  trends: BodyTrendPoint[];
  milestones: Milestone[];
  initialWeightKg: number | null;
}

interface SeriesPoint {
  date: string;
  value: number;
}

function buildPolyline(
  points: SeriesPoint[],
  minVal: number,
  maxVal: number,
  allDates: string[],
  width: number,
  height: number,
  padX: number,
  padY: number,
): string {
  if (points.length === 0) return '';
  const spanX = Math.max(1, allDates.length - 1);
  const spanY = Math.max(0.5, maxVal - minVal);
  const innerW = width - padX * 2;
  const innerH = height - padY * 2;

  return points
    .map((pt) => {
      const idx = allDates.indexOf(pt.date);
      const x = padX + (allDates.length === 1 ? innerW / 2 : (idx / spanX) * innerW);
      const y = padY + innerH - ((pt.value - minVal) / spanY) * innerH;
      return `${x.toFixed(1)},${y.toFixed(1)}`;
    })
    .join(' ');
}

export function TrendCharts({ trends, milestones, initialWeightKg }: TrendChartsProps) {
  const weightRaw: SeriesPoint[] = trends
    .filter((t) => t.weight_kg != null)
    .map((t) => ({ date: t.recorded_at, value: t.weight_kg! }));
  const weightAvg: SeriesPoint[] = trends
    .filter((t) => t.moving_avg_7d != null)
    .map((t) => ({ date: t.recorded_at, value: t.moving_avg_7d! }));

  const waistPts: SeriesPoint[] = trends
    .filter((t) => t.waist_cm != null)
    .map((t) => ({ date: t.recorded_at, value: t.waist_cm! }));
  const fatPts: SeriesPoint[] = trends
    .filter((t) => t.body_fat_est_pct != null)
    .map((t) => ({ date: t.recorded_at, value: t.body_fat_est_pct! }));

  const latestWeight = weightRaw.length > 0 ? weightRaw[weightRaw.length - 1].value : null;
  const latestAvg = weightAvg.length > 0 ? weightAvg[weightAvg.length - 1].value : null;
  const baselineWeight = initialWeightKg ?? (weightRaw.length > 0 ? weightRaw[0].value : null);
  const weightDelta =
    latestWeight != null && baselineWeight != null
      ? Math.round((latestWeight - baselineWeight) * 100) / 100
      : null;

  const latestWaist = waistPts.length > 0 ? waistPts[waistPts.length - 1].value : null;
  const waistDelta =
    waistPts.length >= 2
      ? Math.round((waistPts[waistPts.length - 1].value - waistPts[0].value) * 10) / 10
      : null;

  const latestFat = fatPts.length > 0 ? fatPts[fatPts.length - 1].value : null;

  const weightDates = weightRaw.map((p) => p.date);
  const milestoneWeights = milestones
    .map((m) => m.target_weight_kg)
    .filter((v): v is number => v != null);

  const allWeightVals = [
    ...weightRaw.map((p) => p.value),
    ...weightAvg.map((p) => p.value),
    ...milestoneWeights,
  ];
  const minW = allWeightVals.length > 0 ? Math.min(...allWeightVals) - 1 : 70;
  const maxW = allWeightVals.length > 0 ? Math.max(...allWeightVals) + 1 : 120;

  const W = 360;
  const H = 160;
  const PAD_X = 16;
  const PAD_Y = 16;

  return (
    <div className="space-y-4">
      {/* KPI summary */}
      <div className="grid grid-cols-3 gap-2.5">
        <div className="rounded-2xl border border-slate-800 bg-slate-900/60 p-3.5">
          <p className="text-[11px] text-slate-400">Pes actual / mitj. 7d</p>
          <p className="mt-1 text-base font-bold tabular-nums text-white">
            {latestWeight != null ? `${latestWeight} kg` : '—'}
          </p>
          <p className="text-[11px] tabular-nums text-emerald-400">
            {latestAvg != null ? `Mitj. ${latestAvg} kg` : ''}
            {weightDelta != null ? ` (${weightDelta > 0 ? '+' : ''}${weightDelta} kg)` : ''}
          </p>
        </div>

        <div className="rounded-2xl border border-slate-800 bg-slate-900/60 p-3.5">
          <p className="text-[11px] text-slate-400">Cintura (melic)</p>
          <p className="mt-1 text-base font-bold tabular-nums text-white">
            {latestWaist != null ? `${latestWaist} cm` : '—'}
          </p>
          {waistDelta != null && (
            <p className="text-[11px] tabular-nums text-sky-300">
              {waistDelta > 0 ? '+' : ''}{waistDelta} cm total
            </p>
          )}
        </div>

        <div className="rounded-2xl border border-slate-800 bg-slate-900/60 p-3.5">
          <p className="text-[11px] text-slate-400">% Greix estimat</p>
          <p className="mt-1 text-base font-bold tabular-nums text-white">
            {latestFat != null ? `${latestFat}%` : '—'}
          </p>
          <p className="text-[11px] text-slate-500">Via revisió IA</p>
        </div>
      </div>

      {/* Weight + 7d moving average chart */}
      <section className="rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
        <div className="mb-2 flex items-center justify-between">
          <h3 className="text-sm font-semibold text-white">Evolució del pes i mitjana mòbil 7d</h3>
          <div className="flex items-center gap-3 text-[10px] text-slate-400">
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rounded-full bg-slate-400" /> Pes
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2 w-2 rounded-full bg-emerald-400" /> Mitjana 7d
            </span>
          </div>
        </div>

        {weightRaw.length === 0 ? (
          <p className="py-8 text-center text-xs text-slate-400">Registra almenys un pesatge per veure el gràfic.</p>
        ) : (
          <svg viewBox={`0 0 ${W} ${H}`} className="h-44 w-full overflow-visible" role="img" aria-label="Gràfic de pes corporal">
            {/* Milestone target lines */}
            {milestones.map((ms, idx) => {
              if (ms.target_weight_kg == null) return null;
              const y = PAD_Y + (H - PAD_Y * 2) - ((ms.target_weight_kg - minW) / Math.max(0.5, maxW - minW)) * (H - PAD_Y * 2);
              return (
                <g key={idx}>
                  <line x1={PAD_X} y1={y} x2={W - PAD_X} y2={y} stroke="#38bdf8" strokeDasharray="4 4" strokeOpacity="0.45" />
                  <text x={W - PAD_X} y={y - 4} textAnchor="end" className="fill-sky-300 text-[9px]">
                    {ms.label} ({ms.target_weight_kg}kg)
                  </text>
                </g>
              );
            })}

            {/* Raw weight line */}
            {weightRaw.length > 1 && (
              <polyline
                fill="none"
                stroke="#94a3b8"
                strokeWidth="1.5"
                strokeOpacity="0.55"
                points={buildPolyline(weightRaw, minW, maxW, weightDates, W, H, PAD_X, PAD_Y)}
              />
            )}

            {/* 7-day moving average line */}
            {weightAvg.length > 1 && (
              <polyline
                fill="none"
                stroke="#34d399"
                strokeWidth="2.5"
                strokeLinecap="round"
                strokeLinejoin="round"
                points={buildPolyline(weightAvg, minW, maxW, weightDates, W, H, PAD_X, PAD_Y)}
              />
            )}

            {/* Data dots */}
            {weightRaw.map((pt, i) => {
              const x = PAD_X + (weightDates.length === 1 ? (W - PAD_X * 2) / 2 : (i / Math.max(1, weightDates.length - 1)) * (W - PAD_X * 2));
              const y = PAD_Y + (H - PAD_Y * 2) - ((pt.value - minW) / Math.max(0.5, maxW - minW)) * (H - PAD_Y * 2);
              return <circle key={pt.date} cx={x} cy={y} r="3" className="fill-emerald-400" />;
            })}

            {/* Min / Max labels */}
            <text x={PAD_X} y={11} className="fill-slate-400 text-[9px]">{Math.round(maxW * 10) / 10} kg</text>
            <text x={PAD_X} y={H - 2} className="fill-slate-400 text-[9px]">{Math.round(minW * 10) / 10} kg</text>
            {weightDates.length > 0 && (
              <>
                <text x={PAD_X + 46} y={H - 2} className="fill-slate-500 text-[9px]">{weightDates[0]}</text>
                <text x={W - PAD_X} y={H - 2} textAnchor="end" className="fill-slate-500 text-[9px]">
                  {weightDates[weightDates.length - 1]}
                </text>
              </>
            )}
          </svg>
        )}
      </section>

      {/* Waist & Body fat trend */}
      {(waistPts.length > 0 || fatPts.length > 0) && (
        <section className="rounded-2xl border border-slate-800 bg-slate-900/60 p-4">
          <h3 className="mb-2 text-sm font-semibold text-white">Cintura (cm) i % Greix</h3>
          <div className="grid gap-3 sm:grid-cols-2">
            {waistPts.length > 0 && (
              <div className="rounded-xl bg-slate-950/60 p-3">
                <p className="mb-1 text-xs font-medium text-sky-300">Cintura (cm)</p>
                <svg viewBox="0 0 220 90" className="h-24 w-full">
                  {(() => {
                    const dates = waistPts.map((p) => p.date);
                    const vals = waistPts.map((p) => p.value);
                    const minV = Math.min(...vals) - 1;
                    const maxV = Math.max(...vals) + 1;
                    return (
                      <>
                        {waistPts.length > 1 && (
                          <polyline
                            fill="none"
                            stroke="#38bdf8"
                            strokeWidth="2"
                            points={buildPolyline(waistPts, minV, maxV, dates, 220, 90, 10, 12)}
                          />
                        )}
                        {waistPts.map((pt, i) => {
                          const x = 10 + (dates.length === 1 ? 100 : (i / Math.max(1, dates.length - 1)) * 200);
                          const y = 12 + 66 - ((pt.value - minV) / Math.max(0.5, maxV - minV)) * 66;
                          return <circle key={pt.date} cx={x} cy={y} r="3" className="fill-sky-400" />;
                        })}
                      </>
                    );
                  })()}
                </svg>
              </div>
            )}

            {fatPts.length > 0 && (
              <div className="rounded-xl bg-slate-950/60 p-3">
                <p className="mb-1 text-xs font-medium text-amber-300">% Greix estimat</p>
                <svg viewBox="0 0 220 90" className="h-24 w-full">
                  {(() => {
                    const dates = fatPts.map((p) => p.date);
                    const vals = fatPts.map((p) => p.value);
                    const minV = Math.min(...vals) - 1;
                    const maxV = Math.max(...vals) + 1;
                    return (
                      <>
                        {fatPts.length > 1 && (
                          <polyline
                            fill="none"
                            stroke="#fbbf24"
                            strokeWidth="2"
                            points={buildPolyline(fatPts, minV, maxV, dates, 220, 90, 10, 12)}
                          />
                        )}
                        {fatPts.map((pt, i) => {
                          const x = 10 + (dates.length === 1 ? 100 : (i / Math.max(1, dates.length - 1)) * 200);
                          const y = 12 + 66 - ((pt.value - minV) / Math.max(0.5, maxV - minV)) * 66;
                          return <circle key={pt.date} cx={x} cy={y} r="3" className="fill-amber-400" />;
                        })}
                      </>
                    );
                  })()}
                </svg>
              </div>
            )}
          </div>
        </section>
      )}
    </div>
  );
}
