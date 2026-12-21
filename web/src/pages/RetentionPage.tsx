import { useCallback, useEffect, useState } from 'react';
import { RefreshCw } from 'lucide-react';
import { api, type RetentionReport } from '@/lib/api';
import { useApp } from '@/context/AppContext';
import { Button } from '@/components/ui/button';
import { Card } from '@/components/ui/badge';

export function RetentionPage() {
  const { currentProject } = useApp();
  const [report, setReport] = useState<RetentionReport | null>(null);
  const [weeks, setWeeks] = useState(8);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    if (!currentProject) return;
    setLoading(true);
    try {
      const data = await api.queryRetention(currentProject.id, '90d', weeks);
      setReport(data);
    } finally {
      setLoading(false);
    }
  }, [currentProject, weeks]);

  useEffect(() => {
    load();
  }, [load]);

  if (!currentProject) return null;

  const cols = Array.from({ length: weeks + 1 }, (_, i) => i);

  const cellBg = (pct: number) => {
    if (pct <= 0) return 'rgba(148, 163, 184, 0.04)';
    const alpha = Math.min(0.85, Math.max(0.12, (pct / 100) * 0.78));
    return `rgba(74, 123, 255, ${alpha.toFixed(2)})`;
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-base font-semibold tracking-tight text-foreground">
            Weekly Retention Cohorts
          </h1>
          <p className="text-xs text-muted">
            Percentage of users returning in subsequent weeks after their first seen event (Week 0).
          </p>
        </div>
        <div className="flex items-center gap-2">
          <div className="flex items-center rounded-md border border-border bg-surface p-0.5">
            {[4, 6, 8].map((w) => (
              <button
                key={w}
                type="button"
                onClick={() => setWeeks(w)}
                className={`rounded px-2.5 py-1 font-mono text-[11px] transition-colors ${
                  weeks === w
                    ? 'bg-surface-elevated text-foreground border border-border'
                    : 'text-muted hover:text-foreground border border-transparent'
                }`}
              >
                {w}w
              </button>
            ))}
          </div>
          <Button variant="secondary" size="sm" onClick={load} disabled={loading}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            Refresh
          </Button>
        </div>
      </div>

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-left text-xs">
            <thead className="border-b border-border bg-surface-elevated font-mono text-[11px] text-muted">
              <tr>
                <th className="px-3.5 py-2.5 font-medium">Cohort Week</th>
                <th className="px-3.5 py-2.5 font-medium text-right">Users</th>
                {cols.map((w) => (
                  <th key={w} className="px-2.5 py-2.5 font-medium text-center">
                    {w === 0 ? 'Week 0' : `W+${w}`}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-border font-mono text-[11px]">
              {!report || report.cohorts.length === 0 ? (
                <tr>
                  <td colSpan={cols.length + 2} className="px-4 py-12 text-center font-sans text-xs text-subtle">
                    {loading
                      ? 'Calculating retention cohorts...'
                      : 'No cohort data available yet. Ingest events across days/weeks to populate the matrix.'}
                  </td>
                </tr>
              ) : (
                report.cohorts.map((c) => (
                  <tr key={c.cohort_week}>
                    <td className="px-3.5 py-2.5 text-foreground whitespace-nowrap">
                      {c.cohort_week}
                    </td>
                    <td className="px-3.5 py-2.5 text-right text-muted tabular-nums">
                      {c.cohort_size.toLocaleString()}
                    </td>
                    {cols.map((w) => {
                      const pct = c.retention[w];
                      const count = c.counts[w];
                      if (pct === undefined) {
                        return (
                          <td key={w} className="px-1.5 py-1.5 text-center text-subtle">
                            —
                          </td>
                        );
                      }
                      return (
                        <td key={w} className="p-1">
                          <div
                            title={`${count} / ${c.cohort_size} users (${pct.toFixed(1)}%)`}
                            className="flex h-8 items-center justify-center rounded text-[11px] font-medium tabular-nums"
                            style={{
                              backgroundColor: cellBg(pct),
                              color: pct > 45 ? '#FFFFFF' : 'var(--fg)',
                            }}
                          >
                            {pct.toFixed(0)}%
                          </div>
                        </td>
                      );
                    })}
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}
