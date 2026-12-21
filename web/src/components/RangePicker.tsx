import { useEffect } from 'react';
import { useSearchParams } from 'react-router-dom';
import { RANGES, RANGE_LABELS, useApp } from '@/context/AppContext';
import { Segmented } from '@/components/ui/page';

/** The dates of the page. They are part of its address, so a copied link shows
 *  what its sender saw. */
export function RangePicker() {
  const { range, setRange } = useApp();
  const [params] = useSearchParams();
  const inUrl = params.has('range');
  useEffect(() => {
    if (!inUrl) setRange(range);
  }, [inUrl, range, setRange]);
  return (
    <Segmented
      label="Date range"
      value={range}
      onChange={setRange}
      options={RANGES.map((r) => ({ value: r, label: r, title: RANGE_LABELS[r] }))}
    />
  );
}
