interface RadarAxis {
  key: string;
  label: string;
  value: number;
}

interface StatsRadarChartProps {
  str: number;
  end: number;
  vit: number;
  rec: number;
  intScore: number;
}

const CX = 150;
const CY = 140;
const RADIUS = 92;
const RINGS = [25, 50, 75, 100];

function polarPoint(index: number, total: number, radius: number): [number, number] {
  const angle = -Math.PI / 2 + (index * 2 * Math.PI) / total;
  return [CX + radius * Math.cos(angle), CY + radius * Math.sin(angle)];
}

function polygonPoints(values: number[]): string {
  return values
    .map((val, idx) => {
      const r = (Math.max(0, Math.min(100, val)) / 100) * RADIUS;
      const [x, y] = polarPoint(idx, values.length, r);
      return `${x.toFixed(1)},${y.toFixed(1)}`;
    })
    .join(' ');
}

export function StatsRadarChart({ str, end, vit, rec, intScore }: StatsRadarChartProps) {
  const axes: RadarAxis[] = [
    { key: 'STR', label: 'Força', value: str },
    { key: 'END', label: 'Resist.', value: end },
    { key: 'VIT', label: 'Forma', value: vit },
    { key: 'REC', label: 'Recup.', value: rec },
    { key: 'INT', label: 'Intel.', value: intScore },
  ];

  const dataPolygon = polygonPoints(axes.map((a) => a.value));
  const summaryLabel = axes.map((a) => `${a.label} ${a.value}/100`).join(', ');

  return (
    <svg
      viewBox="0 0 300 278"
      className="mx-auto w-full max-w-[290px]"
      role="img"
      aria-label={`Radar d'atributs RPG: ${summaryLabel}`}
    >
      {/* Concentric guide pentagons */}
      {RINGS.map((ring) => (
        <polygon
          key={ring}
          points={polygonPoints(axes.map(() => ring))}
          fill="none"
          stroke="rgb(51 65 85 / 0.7)"
          strokeWidth={ring === 100 ? 1.2 : 0.8}
          strokeDasharray={ring === 50 ? '3 3' : undefined}
        />
      ))}

      {/* Axis spokes */}
      {axes.map((ax, idx) => {
        const [x, y] = polarPoint(idx, axes.length, RADIUS);
        return (
          <line
            key={ax.key}
            x1={CX}
            y1={CY}
            x2={x.toFixed(1)}
            y2={y.toFixed(1)}
            stroke="rgb(51 65 85 / 0.7)"
            strokeWidth={0.9}
          />
        );
      })}

      {/* Data polygon */}
      <polygon
        points={dataPolygon}
        fill="rgb(16 185 129 / 0.28)"
        stroke="rgb(52 211 153)"
        strokeWidth={2.2}
        strokeLinejoin="round"
      />

      {/* Vertex dots */}
      {axes.map((ax, idx) => {
        const r = (Math.max(0, Math.min(100, ax.value)) / 100) * RADIUS;
        const [x, y] = polarPoint(idx, axes.length, r);
        return (
          <circle
            key={`dot-${ax.key}`}
            cx={x.toFixed(1)}
            cy={y.toFixed(1)}
            r={3.5}
            fill="rgb(16 185 129)"
            stroke="rgb(2 6 23)"
            strokeWidth={1.5}
          />
        );
      })}

      {/* Axis labels + numeric score */}
      {axes.map((ax, idx) => {
        const [lx, ly] = polarPoint(idx, axes.length, RADIUS + 24);
        const anchor =
          Math.abs(lx - CX) < 8 ? 'middle' : lx > CX ? 'start' : 'end';
        return (
          <g key={`lbl-${ax.key}`} textAnchor={anchor}>
            <text
              x={lx.toFixed(1)}
              y={(ly - 3).toFixed(1)}
              fill="rgb(203 213 225)"
              fontSize="10.5"
              fontWeight="600"
            >
              {ax.key} · {ax.label}
            </text>
            <text
              x={lx.toFixed(1)}
              y={(ly + 11).toFixed(1)}
              fill="rgb(52 211 153)"
              fontSize="11"
              fontWeight="700"
            >
              {ax.value}
            </text>
          </g>
        );
      })}
    </svg>
  );
}
