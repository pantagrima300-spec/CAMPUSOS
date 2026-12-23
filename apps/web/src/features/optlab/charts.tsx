import type { OptlabResult } from "@campusos/api-contracts";

/** Fixed, colour-blind-considerate palette; each series is also labelled directly so colour is never the only cue. */
const COLOURS = ["#2563eb", "#d97706", "#059669", "#db2777", "#7c3aed", "#0891b2"];
export const colourFor = (i: number) => COLOURS[i % COLOURS.length] ?? "#2563eb";

const W = 560;
const H = 260;
const PAD = { l: 48, r: 90, t: 14, b: 34 };

function scale(lo: number, hi: number) {
  const span = hi - lo || 1;
  return { lo: lo - span * 0.05, hi: hi + span * 0.05 };
}

/** Mean best-so-far objective against the share of the evaluation budget used. Baselines have no curve. */
export function ConvergenceChart({ results }: { results: OptlabResult[] }) {
  const series = results.filter((r) => r.convergence.length > 0);
  if (series.length === 0) return <p className="text-sm text-muted">No search algorithm was run, so there is no convergence curve.</p>;
  const all = series.flatMap((s) => s.convergence);
  const { lo, hi } = scale(Math.min(...all), Math.max(...all));
  const n = Math.max(...series.map((s) => s.convergence.length));
  const x = (i: number, len: number) => PAD.l + (len <= 1 ? 0 : (i / (len - 1)) * (W - PAD.l - PAD.r));
  const y = (v: number) => PAD.t + (1 - (v - lo) / (hi - lo)) * (H - PAD.t - PAD.b);
  const ticks = [lo, (lo + hi) / 2, hi];
  return (
    <figure>
      <svg viewBox={`0 0 ${W} ${H}`} role="img" aria-label="Convergence: mean best objective against share of evaluation budget used" className="w-full max-w-2xl">
        {ticks.map((t) => (
          <g key={t}>
            <line x1={PAD.l} x2={W - PAD.r} y1={y(t)} y2={y(t)} stroke="currentColor" strokeOpacity={0.12} />
            <text x={PAD.l - 6} y={y(t) + 4} textAnchor="end" fontSize="10" fill="currentColor">{t.toFixed(3)}</text>
          </g>
        ))}
        <text x={PAD.l} y={H - 8} fontSize="10" fill="currentColor">0%</text>
        <text x={W - PAD.r} y={H - 8} fontSize="10" textAnchor="end" fill="currentColor">100% of evaluations</text>
        {series.map((s, k) => {
          const pts = s.convergence.map((v, i) => `${x(i, s.convergence.length).toFixed(1)},${y(v).toFixed(1)}`).join(" ");
          const last = s.convergence[s.convergence.length - 1] ?? 0;
          return (
            <g key={s.algorithm}>
              <polyline points={pts} fill="none" stroke={colourFor(k)} strokeWidth={2} />
              <text x={W - PAD.r + 6} y={y(last) + 4} fontSize="11" fill={colourFor(k)} fontWeight="700">{s.algorithm}</text>
            </g>
          );
        })}
      </svg>
      <figcaption className="text-xs text-muted">Mean over all runs of the best objective found so far, at {n} points of the evaluation budget. Higher is better.</figcaption>
      <details className="mt-2 text-sm">
        <summary className="cursor-pointer font-bold">Convergence data table</summary>
        <table className="mt-2 w-full text-left text-xs">
          <thead>
            <tr>
              <th scope="col" className="pr-3">Budget used</th>
              {series.map((s) => (
                <th key={s.algorithm} scope="col" className="pr-3">{s.algorithm}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {Array.from({ length: n }, (_, i) => (
              <tr key={i}>
                <th scope="row" className="pr-3 font-normal">{Math.round(((i + 1) * 100) / n)}%</th>
                {series.map((s) => (
                  <td key={s.algorithm} className="pr-3">{s.convergence[i]?.toFixed(3) ?? ""}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </details>
    </figure>
  );
}

/** Mean objective per algorithm with its 95% interval (a whisker). The axis does not start at zero, and says so. */
export function ObjectiveBars({ results }: { results: OptlabResult[] }) {
  if (results.length === 0) return null;
  const lows = results.map((r) => r.objective.ci_low);
  const highs = results.map((r) => r.objective.ci_high);
  const { lo, hi } = scale(Math.min(...lows), Math.max(...highs));
  const rowH = 30;
  const h = PAD.t + results.length * rowH + 28;
  const x = (v: number) => 130 + ((v - lo) / (hi - lo)) * (W - 130 - 20);
  return (
    <figure>
      <svg viewBox={`0 0 ${W} ${h}`} role="img" aria-label="Mean objective per algorithm with 95% intervals" className="w-full max-w-2xl">
        {results.map((r, i) => {
          const cy = PAD.t + i * rowH + rowH / 2;
          return (
            <g key={r.algorithm}>
              <text x={124} y={cy + 4} textAnchor="end" fontSize="11" fill="currentColor" fontWeight="700">{r.algorithm}</text>
              <rect x={130} y={cy - 8} width={Math.max(1, x(r.objective.mean) - 130)} height={16} fill={colourFor(i)} fillOpacity={0.85} rx={2} />
              <line x1={x(r.objective.ci_low)} x2={x(r.objective.ci_high)} y1={cy} y2={cy} stroke="currentColor" strokeWidth={2} />
              <line x1={x(r.objective.ci_low)} x2={x(r.objective.ci_low)} y1={cy - 5} y2={cy + 5} stroke="currentColor" strokeWidth={2} />
              <line x1={x(r.objective.ci_high)} x2={x(r.objective.ci_high)} y1={cy - 5} y2={cy + 5} stroke="currentColor" strokeWidth={2} />
            </g>
          );
        })}
        <text x={130} y={h - 8} fontSize="10" fill="currentColor">{lo.toFixed(3)}</text>
        <text x={W - 20} y={h - 8} fontSize="10" textAnchor="end" fill="currentColor">{hi.toFixed(3)}</text>
      </svg>
      <figcaption className="text-xs text-muted">Bars show the mean objective; black whiskers show the 95% interval over runs. The axis does not start at zero, so compare positions, not bar lengths.</figcaption>
    </figure>
  );
}
