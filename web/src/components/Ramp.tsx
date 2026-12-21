import { useId } from 'react';
import { cn } from '@/lib/utils';

const GAP = 22;
const STRIPES = [34, 42, 50, 58, 66, 76, 86, 98, 112, 126];

/** The logo's ramp, large: stripes that thicken as they come down, with a
 *  quarter circle cut out of the corner where the text goes. */
export function Ramp({ className, white, still }: { className?: string; white?: boolean; still?: boolean }) {
  const id = useId();
  let y = 0;
  return (
    <svg viewBox="0 0 1440 946" preserveAspectRatio="none" className={className} aria-hidden="true">
      <defs>
        <linearGradient id={`${id}-ink`} gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="0" y2="946">
          <stop offset="0" stopColor="#4a7bff" />
          <stop offset="1" stopColor="#2443c4" />
        </linearGradient>
        <clipPath id={`${id}-cut`}>
          <path d="M0 790A1120 790 0 0 0 1120 0H1440V946H0Z" />
        </clipPath>
      </defs>
      <g clipPath={`url(#${id}-cut)`} fill={white ? '#fff' : `url(#${id}-ink)`}>
        {STRIPES.map((h, i) => {
          const at = y;
          y += h + GAP;
          return <rect key={h} y={at} width="1440" height={h} className={cn(!still && 'ramp-stripe')} style={{ animationDelay: `${i * 45}ms` }} />;
        })}
      </g>
    </svg>
  );
}
