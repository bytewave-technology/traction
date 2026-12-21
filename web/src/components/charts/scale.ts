/** Round axis values from 0 (or a negative minimum) to at least max. */
export function niceTicks(min: number, max: number, count = 4, integers = false): number[] {
  if (!(max > min)) max = min + (integers ? count : 1);
  const raw = (max - min) / count;
  const mag = 10 ** Math.floor(Math.log10(raw));
  let step = ([1, 2, 2.5, 5, 10].find((m) => m * mag >= raw * 0.999) ?? 10) * mag;
  if (integers) step = Math.max(1, Math.ceil(step));
  const ticks: number[] = [];
  for (let v = Math.floor(min / step) * step; ; v += step) {
    ticks.push(Number(v.toPrecision(12)));
    if (v >= max - step * 1e-9) return ticks;
  }
}

/** Which of n labels to show so that they do not touch. */
export function labelIndexes(n: number, width: number, labelWidth: number): number[] {
  if (n === 0) return [];
  const every = Math.max(1, Math.ceil((n * labelWidth) / Math.max(width, 1)));
  const out: number[] = [];
  // Counted back from the last one: "today" is always labelled.
  for (let i = n - 1; i >= 0; i -= every) out.unshift(i);
  return out;
}

export function compact(n: number): string {
  const abs = Math.abs(n);
  if (abs >= 1_000_000) return `${trim(n / 1_000_000)}M`;
  if (abs >= 10_000) return `${trim(n / 1000)}k`;
  if (Number.isInteger(n)) return n.toLocaleString('en-US');
  return n.toLocaleString('en-US', { maximumFractionDigits: 2 });
}

const trim = (n: number) => n.toFixed(1).replace(/\.0$/, '');
