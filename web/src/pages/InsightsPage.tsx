import { useRef } from 'react';
import { Navigate, useLocation, useNavigate, useParams } from 'react-router-dom';
import type { InsightKind } from '@/lib/api';
import { useProjectPath } from '@/lib/url';
import { KIND_NAMES } from '@/components/insights/config';
import { FunnelBuilder } from '@/components/insights/FunnelBuilder';
import { RetentionBuilder } from '@/components/insights/RetentionBuilder';
import { SQLBuilder } from '@/components/insights/SQLBuilder';
import { TrendBuilder } from '@/components/insights/TrendBuilder';
import { PathsBuilder, StickinessBuilder } from '@/components/insights/UsageBuilders';
import { RangePicker } from '@/components/RangePicker';
import { TimeZoneButton } from '@/components/TimeZone';
import { PageHeader, Tabs } from '@/components/ui/page';

const KINDS: Record<InsightKind, { Builder: () => React.ReactNode; ownDates?: boolean }> = {
  trends: { Builder: TrendBuilder },
  funnel: { Builder: FunnelBuilder },
  retention: { Builder: RetentionBuilder, ownDates: true },
  paths: { Builder: PathsBuilder },
  stickiness: { Builder: StickinessBuilder },
  sql: { Builder: SQLBuilder, ownDates: true },
};

export function InsightsPage() {
  const { kind = 'trends' } = useParams();
  const { search } = useLocation();
  const navigate = useNavigate();
  const path = useProjectPath();
  // Each tab keeps its question while the others are looked at.
  const questions = useRef<Partial<Record<InsightKind, string>>>({});

  if (!(kind in KINDS)) return <Navigate to={path('insights')} replace />;
  const current = kind as InsightKind;
  const { Builder, ownDates } = KINDS[current];

  const open = (next: InsightKind) => {
    const params = new URLSearchParams(search);
    params.delete('range');
    questions.current[current] = params.toString();
    const kept = questions.current[next];
    navigate(path(`insights/${next}${kept ? `?${kept}` : ''}`));
  };

  return (
    <>
      <PageHeader title="Insights" actions={<><TimeZoneButton />{!ownDates && <RangePicker />}</>} />
      <Tabs
        label="Kinds of insight"
        className="mb-4"
        value={current}
        onChange={open}
        tabs={(Object.keys(KINDS) as InsightKind[]).map((k) => ({ value: k, label: KIND_NAMES[k] }))}
      />
      <Builder key={current} />
    </>
  );
}
