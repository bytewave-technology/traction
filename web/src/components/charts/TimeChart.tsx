import { useEffect, useId, useRef, useState } from 'react';
import { cn } from '@/lib/utils';
import { compact, labelIndexes, niceTicks } from './scale';

export interface ChartSeries {
  key: string;
  name: string;
  values: number[];
  /** A CSS colour. By default the series' place in the palette. */
  color?: string;
  /** The same thing in an earlier period: thinner, dashed and grey. */
  previous?: boolean;
}

export const seriesColor = (i: number) => (i < 8 ? `var(--series-${i + 1})` : 'var(--fg-subtle)');

export function useWidth<T extends HTMLElement>() {
  const ref = useRef<T>(null);
  const [width, setWidth] = useState(0);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    setWidth(el.clientWidth);
    const ro = new ResizeObserver(() => setWidth(el.clientWidth));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return [ref, width] as const;
}

const PAD = { top: 10, right: 6, bottom: 24 };

/**
 * Values over time, as lines or bars. Hover, touch or the arrow keys read any
 * point. The last bucket is still being counted, so its line is dashed.
 */
export function TimeChart({
  labels,
  tooltipLabels = labels,
  series,
  kind = 'line',
  height = 240,
  format = compact,
  integers = true,
  partialLast = false,
  onSelect,
  label,
  className,
}: {
  labels: string[];
  tooltipLabels?: string[];
  series: ChartSeries[];
  kind?: 'line' | 'bar';
  height?: number;
  format?: (n: number) => string;
  integers?: boolean;
  partialLast?: boolean;
  onSelect?: (index: number) => void;
  /** What the chart shows, for people who cannot see it. */
  label: string;
  className?: string;
}) {
  const [ref, width] = useWidth<HTMLDivElement>();
  const [at, setAt] = useState<number | null>(null);
  const gradient = useId();
  const n = labels.length;

  const all = series.flatMap((s) => s.values).filter(Number.isFinite);
  const ticks = niceTicks(Math.min(0, ...all), Math.max(0, ...all), height < 180 ? 3 : 4, integers);
  const lo = ticks[0];
  const hi = ticks[ticks.length - 1];
  const plot = height - PAD.top - PAD.bottom;
  const y = (v: number) => PAD.top + plot - ((v - lo) / (hi - lo)) * plot;

  // Room at the left for the widest number of the scale.
  const left = 12 + Math.max(...ticks.map((t) => format(t).length)) * 7.2;
  const inner = Math.max(1, width - left - PAD.right);
  const band = n > 0 ? inner / n : inner;
  const x = (i: number) => left + (kind === 'bar' ? band * (i + 0.5) : n < 2 ? inner / 2 : (i * inner) / (n - 1));

  const current = series.filter((s) => !s.previous);
  const colorOf = (s: ChartSeries) => (s.previous ? 'var(--fg-subtle)' : (s.color ?? seriesColor(current.indexOf(s))));

  const pick = (clientX: number, rect: DOMRect) => {
    const px = clientX - rect.left - left;
    const i = kind === 'bar' ? Math.floor(px / band) : Math.round((px / inner) * (n - 1));
    setAt(Math.max(0, Math.min(n - 1, i)));
  };

  const shown = at !== null && at < n ? at : null;

  return (
    <div
      ref={ref}
      className={cn('relative touch-pan-y select-none rounded-md', className)}
      style={{ height }}
      role="application"
      aria-roledescription="chart"
      aria-label={`${label}. Use the arrow keys to read each point.`}
      tabIndex={0}
      onPointerMove={(e) => n > 0 && pick(e.clientX, e.currentTarget.getBoundingClientRect())}
      onPointerDown={(e) => n > 0 && pick(e.clientX, e.currentTarget.getBoundingClientRect())}
      onPointerLeave={() => setAt(null)}
      onBlur={() => setAt(null)}
      onClick={() => shown !== null && onSelect?.(shown)}
      onKeyDown={(e) => {
        const step = e.key === 'ArrowRight' ? 1 : e.key === 'ArrowLeft' ? -1 : 0;
        if (step) {
          e.preventDefault();
          setAt((i) => Math.max(0, Math.min(n - 1, i === null ? n - 1 : i + step)));
        } else if (e.key === 'Enter' && shown !== null) onSelect?.(shown);
        else if (e.key === 'Escape') setAt(null);
      }}
    >
      {width > 0 && n > 0 && (
        <svg width={width} height={height} aria-hidden="true" className={cn('block overflow-visible', onSelect && 'cursor-pointer')}>
          {ticks.map((t, i) => (
            <g key={t}>
              <line x1={left} x2={width} y1={y(t)} y2={y(t)} stroke={i === 0 ? 'var(--border-strong)' : 'var(--border)'} />
              <text x={left - 10} y={y(t) + 4} fontSize={12} textAnchor="end" fill="var(--fg-subtle)" className="tabular-nums">
                {format(t)}
              </text>
            </g>
          ))}
          {labelIndexes(n, inner, kind === 'bar' && n < 8 ? 64 : 72).map((i) => (
            <text
              key={i}
              x={Math.min(width, x(i))}
              y={height - 6}
              fontSize={12}
              fill="var(--fg-subtle)"
              textAnchor={x(i) > width - 28 ? 'end' : 'middle'}
            >
              {labels[i]}
            </text>
          ))}

          {kind === 'bar'
            ? series.map((s, si) => {
                const gap = Math.min(8, band * 0.2);
                const w = Math.min(44, Math.max(1, (band - gap) / series.length - (series.length > 1 ? 2 : 0)));
                const start = left + band / 2 - ((w + 2) * series.length - 2) / 2;
                return s.values.map((v, i) => (
                  <path
                    key={`${s.key}${i}`}
                    d={barPath(band * i + start + si * (w + 2), y(Math.max(v, 0)), w, Math.abs(y(v) - y(0)))}
                    fill={colorOf(s)}
                    opacity={shown === null || shown === i ? (s.previous ? 0.5 : 1) : 0.45}
                  />
                ));
              })
            : [...series].reverse().map((s) => {
                const pts = s.values.map((v, i) => [x(i), y(Number.isFinite(v) ? v : 0)] as const);
                const dashTail = partialLast && !s.previous && pts.length > 1;
                const solid = dashTail ? pts.slice(0, -1) : pts;
                return (
                  <g key={s.key}>
                    {current.length === 1 && !s.previous && pts.length > 1 && (
                      <>
                        <defs>
                          <linearGradient id={gradient} x1="0" y1="0" x2="0" y2="1">
                            <stop offset="0" stopColor={colorOf(s)} stopOpacity={0.18} />
                            <stop offset="1" stopColor={colorOf(s)} stopOpacity={0.02} />
                          </linearGradient>
                        </defs>
                        <path d={`${line(pts)}L${pts[pts.length - 1][0]} ${y(0)}L${pts[0][0]} ${y(0)}Z`} fill={`url(#${gradient})`} />
                      </>
                    )}
                    <path
                      d={line(solid)}
                      fill="none"
                      stroke={colorOf(s)}
                      strokeWidth={s.previous ? 1.5 : 2}
                      strokeDasharray={s.previous ? '3 4' : undefined}
                      strokeLinejoin="round"
                      strokeLinecap="round"
                    />
                    {dashTail && (
                      <path d={line(pts.slice(-2))} fill="none" stroke={colorOf(s)} strokeWidth={2} strokeDasharray="2 5" strokeLinecap="round" />
                    )}
                    {pts.length === 1 && <circle cx={pts[0][0]} cy={pts[0][1]} r={4} fill={colorOf(s)} />}
                  </g>
                );
              })}

          {shown !== null && kind === 'line' && (
            <g>
              <line x1={x(shown)} x2={x(shown)} y1={PAD.top} y2={height - PAD.bottom} stroke="var(--fg-subtle)" />
              {series.map((s) => (
                <circle key={s.key} cx={x(shown)} cy={y(s.values[shown] ?? 0)} r={4.5} fill={colorOf(s)} stroke="var(--surface)" strokeWidth={2} />
              ))}
            </g>
          )}
        </svg>
      )}
      {shown !== null && (
        <ChartTooltip x={x(shown)} width={width} title={tooltipLabels[shown]} note={partialLast && shown === n - 1 ? 'So far' : undefined}>
          {[...series]
            .sort((a, b) => Number(Boolean(a.previous)) - Number(Boolean(b.previous)) || (b.values[shown] ?? 0) - (a.values[shown] ?? 0))
            .slice(0, 10)
            .map((s) => (
              <TooltipRow key={s.key} color={colorOf(s)} dashed={s.previous} name={s.name} value={format(s.values[shown] ?? 0)} />
            ))}
        </ChartTooltip>
      )}
    </div>
  );
}

function line(pts: readonly (readonly [number, number])[]): string {
  return pts.map(([px, py], i) => `${i ? 'L' : 'M'}${px.toFixed(1)} ${py.toFixed(1)}`).join('');
}

function barPath(px: number, py: number, w: number, h: number): string {
  if (h <= 0) return '';
  const r = Math.min(4, w / 2, h);
  return `M${px} ${py + h}V${py + r}Q${px} ${py} ${px + r} ${py}H${px + w - r}Q${px + w} ${py} ${px + w} ${py + r}V${py + h}Z`;
}

export function ChartTooltip({
  x,
  width,
  title,
  note,
  children,
}: {
  x: number;
  width: number;
  title: React.ReactNode;
  note?: string;
  children: React.ReactNode;
}) {
  const right = x > width / 2;
  return (
    <div
      role="status"
      className="pointer-events-none absolute top-2 z-20 min-w-36 max-w-72 rounded-lg border border-border-strong bg-surface px-3 py-2 text-xs shadow-card-lg"
      style={right ? { right: width - x + 12 } : { left: x + 12 }}
    >
      <div className="mb-1 flex justify-between gap-4 text-muted">
        <span>{title}</span>
        {note && <span>{note}</span>}
      </div>
      {children}
    </div>
  );
}

export function TooltipRow({ color, name, value, dashed }: { color: string; name: string; value: string; dashed?: boolean }) {
  return (
    <div className="flex items-center gap-2 py-0.5">
      <span
        className="h-0 w-3 shrink-0 border-t-2"
        style={{ borderColor: color, borderStyle: dashed ? 'dashed' : 'solid' }}
        aria-hidden="true"
      />
      <span className="min-w-0 flex-1 truncate">{name}</span>
      <span className="pl-3 font-semibold tabular-nums">{value}</span>
    </div>
  );
}

/** Names the lines of a chart. A name that is a button turns its line on and off. */
export function Legend({
  items,
  onToggle,
}: {
  items: { key: string; name: string; color: string; value?: string; dashed?: boolean; off?: boolean }[];
  onToggle?: (key: string) => void;
}) {
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1.5 text-xs">
      {items.map((it) => {
        const body = (
          <>
            <span
              className="h-0 w-3.5 shrink-0 border-t-2"
              style={{ borderColor: it.color, borderStyle: it.dashed ? 'dashed' : 'solid' }}
              aria-hidden="true"
            />
            <span className={cn('truncate', it.off && 'line-through')}>{it.name}</span>
            {it.value !== undefined && <span className="tabular-nums text-muted">{it.value}</span>}
          </>
        );
        return (
          <li key={it.key} className={cn('min-w-0 max-w-full', it.off && 'opacity-50')}>
            {onToggle ? (
              <button type="button" aria-pressed={!it.off} onClick={() => onToggle(it.key)} className="flex max-w-full items-center gap-1.5 rounded hover:text-accent">
                {body}
              </button>
            ) : (
              <span className="flex items-center gap-1.5">{body}</span>
            )}
          </li>
        );
      })}
    </ul>
  );
}
