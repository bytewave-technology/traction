import type { Experiment, ExperimentResultsResponse, Metric, VariantComparison } from '@/lib/api';
import { formatNumber, plural } from '@/lib/utils';

export type MetricResult = ExperimentResultsResponse['metrics'][number];
export type Tone = 'default' | 'positive' | 'negative' | 'warning';

export const METRIC_TYPES: Record<Metric['type'], { label: string; hint: string }> = {
  binomial: { label: 'Did it happen', hint: 'The share of people who did the event at least once.' },
  count: { label: 'How many times', hint: 'How often each person did the event, on average.' },
  revenue: { label: 'Total of a property', hint: 'Adds up a number on the event for each person, such as an amount paid.' },
  continuous: { label: 'Value of a property', hint: 'Adds up a number on the event for each person, such as time spent.' },
  retention: { label: 'Did they come back', hint: 'The share of people who did the event a day or more after they first saw the change.' },
  ratio: { label: 'One event per another', hint: 'How many of the first event for each of the second.' },
  funnel: { label: 'Finished the steps', hint: 'The share of people who got through all the steps.' },
};

export const STATUS: Record<Experiment['status'], { label: string; tone: Tone }> = {
  draft: { label: 'Not started', tone: 'default' },
  running: { label: 'Running', tone: 'positive' },
  paused: { label: 'Paused', tone: 'warning' },
  concluded: { label: 'Ended', tone: 'default' },
};

/** Whether results are a share of people, and not an amount for each. */
export const isShare = (type: Metric['type']) => type === 'binomial' || type === 'funnel' || type === 'retention';

export const formatResult = (m: Metric, v: number) => (isShare(m.type) ? `${(v * 100).toFixed(1)}%` : formatNumber(Number(v.toFixed(2))));

export const formatChange = (pct: number) => `${pct > 0 ? '+' : pct < 0 ? '−' : ''}${Math.abs(pct) >= 100 ? Math.round(Math.abs(pct)) : Math.abs(pct).toFixed(1)}%`;

export function formatChance(p: number): string {
  if (p > 0.999) return 'over 99.9%';
  if (p < 0.001) return 'under 0.1%';
  return `${(p * 100).toFixed(p > 0.99 || p < 0.01 ? 1 : 0)}%`;
}

export const variantName = (exp: Experiment, key: string) => exp.variants.find((v) => v.key === key)?.name || key;

/** The range the change is likely in, in percent of the control's result. */
export function changeRange(v: VariantComparison): [number, number] | null {
  if (!v.control_rate_or_mean || !v.users) return null;
  const base = Math.abs(v.control_rate_or_mean);
  return [(v.ci_low / base) * 100, (v.ci_high / base) * 100];
}

export const variantTone = (v: VariantComparison): Tone => (!changeRange(v) ? 'default' : v.is_winner ? 'positive' : v.is_harmful ? 'negative' : 'default');

export const mainMetric = (r: ExperimentResultsResponse) => r.metrics.find((m) => m.role === 'primary') ?? r.metrics[0];

/** Whether it ran for as long, and for as many people, as was planned. */
export function hasEnough(r: ExperimentResultsResponse): boolean {
  return r.elapsed_days >= r.experiment.min_days && r.health.total_users >= r.experiment.min_sample_size;
}

/** Is it winning? The answer in a sentence, and why in another. */
export function verdict(r: ExperimentResultsResponse): { tone: Tone; title: string; detail: string; best?: string } {
  const { experiment: exp } = r;
  const name = (k: string) => variantName(exp, k);
  if (exp.winner_variant) {
    return { tone: 'positive', title: `${name(exp.winner_variant)} was shipped to everyone`, detail: 'The experiment is over, and the numbers below are its final ones.' };
  }
  if (exp.status === 'draft') return { tone: 'default', title: 'Not started yet', detail: 'Nobody is split between the versions until you start it.' };
  const main = mainMetric(r);
  if (!main) return { tone: 'default', title: 'No metric to judge it by', detail: 'It was created without one, or the metric was deleted. Create a new experiment with a metric to compare the versions.' };
  if (r.health.total_users === 0) {
    return { tone: 'default', title: 'Nobody has seen it yet', detail: `People are counted the first time your app asks for the flag “${exp.flag_key ?? exp.flag_id}”.` };
  }
  if (r.srm.mismatch) {
    return { tone: 'warning', title: 'Don’t trust these numbers yet', detail: 'People are not split between the versions as planned, so the comparison may be wrong. See why below.' };
  }
  const best = [...main.variants].filter((v) => v.users > 0).sort((a, b) => b.chance_to_beat_control - a.chance_to_beat_control)[0];
  if (!best || !main.control.users) {
    return { tone: 'default', title: 'Too early to tell', detail: 'Not every version has been seen yet.' };
  }
  const who = name(best.variant_key);
  const control = name(main.control.variant_key);
  const numbers = `${main.metric.name} is ${formatResult(main.metric, best.rate_or_mean)} with ${who} and ${formatResult(main.metric, best.control_rate_or_mean)} with ${control}.`;
  const chance = `The chance that ${who} really is better is ${formatChance(best.chance_to_beat_control)}.`;

  if (exp.status !== 'concluded' && !hasEnough(r)) {
    const days = exp.min_days - r.elapsed_days;
    const people = exp.min_sample_size - r.health.total_users;
    const wait = [days > 0 && plural(days, 'more day'), people > 0 && plural(people, 'more person', 'more people')].filter(Boolean).join(' and ');
    return {
      tone: best.is_harmful ? 'warning' : 'default',
      title: best.is_winner ? `${who} is ahead, but it’s too early to call` : best.is_harmful ? `${who} is behind, but it’s too early to call` : 'Too early to tell',
      detail: `${numbers} Wait for ${wait}: early numbers often change.`,
    };
  }
  if (best.is_winner) return { tone: 'positive', title: `Yes, ${who} is winning`, detail: `${numbers} ${chance}`, best: best.variant_key };
  if (best.is_harmful) return { tone: 'negative', title: `No, ${control} is better`, detail: `${numbers} ${chance}`, best: main.control.variant_key };
  return { tone: 'default', title: exp.status === 'running' ? 'No clear winner yet' : 'No clear winner', detail: `${numbers} ${chance} That is not enough to be sure either way.` };
}
