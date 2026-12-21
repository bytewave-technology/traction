import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Replayer } from 'rrweb';
import 'rrweb/dist/style.css';
import { Maximize2, Minimize2, Pause, Play, RotateCcw, RotateCw } from 'lucide-react';
import { useWidth } from '@/components/charts/TimeChart';
import { Button } from '@/components/ui/button';
import { Segmented } from '@/components/ui/page';
import { Switch } from '@/components/ui/switch';
import { clock } from '@/lib/activity';
import { cn } from '@/lib/utils';

/** A moment worth finding on the bar. */
export interface ReplayMark {
  /** Milliseconds from the start. */
  at: number;
  label: string;
  kind: 'page' | 'event' | 'error';
}

interface RecordedEvent {
  type?: number;
  timestamp?: number;
  data?: { href?: string; width?: number; height?: number };
}

const META = 4;
const FULL_SNAPSHOT = 2;

const SPEEDS = ['1', '2', '4', '8'] as const;
type Speed = (typeof SPEEDS)[number];

/** Plays a recording. rrweb draws the page; the one bar of controls is ours.
 *  Loaded only when a recording is open: rrweb is larger than the rest. */
export function ReplayPlayer({
  events,
  marks = [],
  startAt = 0,
  seek,
  onTime,
}: {
  events: unknown[];
  marks?: ReplayMark[];
  startAt?: number;
  /** Goes to `at` whenever this object changes. */
  seek?: { at: number } | null;
  onTime?: (ms: number) => void;
}) {
  const recorded = events as RecordedEvent[];
  const playable = events.length >= 2 && recorded.some((e) => e.type === FULL_SNAPSHOT);
  const pages = useMemo(() => recorded.filter((e) => e.type === META), [recorded]);
  const first = pages[0]?.data;

  const frame = useRef<HTMLDivElement>(null);
  const host = useRef<HTMLDivElement>(null);
  const player = useRef<Replayer | null>(null);
  const [stage, stageWidth] = useWidth<HTMLDivElement>();
  const [size, setSize] = useState({ width: first?.width || 1280, height: first?.height || 720 });
  const [playing, setPlaying] = useState(false);
  const [time, setTime] = useState(0);
  const [total, setTotal] = useState(0);
  const [speed, setSpeed] = useState<Speed>('1');
  const [skip, setSkip] = useState(true);
  const [skipping, setSkipping] = useState(false);
  const [full, setFull] = useState(false);
  const [screenHeight, setScreenHeight] = useState(window.innerHeight);
  const settings = useRef({ speed: 1, skip: true });

  useEffect(() => {
    if (!host.current || !playable) return;
    const root = host.current;
    const r = new Replayer(events as ConstructorParameters<typeof Replayer>[0], {
      root,
      speed: settings.current.speed,
      skipInactive: settings.current.skip,
      showWarning: false,
      mouseTail: { strokeStyle: '#4a7bff' },
    });
    player.current = r;
    // The page of the recording must not take the keyboard.
    r.iframe.tabIndex = -1;
    r.iframe.title = 'Recorded page';
    const length = r.getMetaData().totalTime;
    setTotal(length);
    r.on('resize', (d) => setSize(d as { width: number; height: number }));
    r.on('skip-start', () => setSkipping(true));
    r.on('skip-end', () => setSkipping(false));
    r.on('finish', () => {
      setPlaying(false);
      setSkipping(false);
      setTime(length);
    });
    r.play(Math.min(Math.max(0, startAt), Math.max(0, length - 500)));
    setPlaying(true);
    return () => {
      player.current = null;
      r.destroy();
      root.replaceChildren();
    };
    // startAt only says where to begin.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [events, playable]);

  useEffect(() => {
    if (!playing) return;
    const t = setInterval(() => player.current && setTime(Math.min(total, player.current.getCurrentTime())), 100);
    return () => clearInterval(t);
  }, [playing, total]);

  useEffect(() => onTime?.(time), [time, onTime]);

  const go = useCallback(
    (ms: number, play?: boolean) => {
      const r = player.current;
      if (!r) return;
      const to = Math.max(0, Math.min(total, ms));
      setTime(to);
      setSkipping(false);
      const run = play ?? playing;
      if (run && to < total) {
        r.play(to);
        setPlaying(true);
      } else {
        r.pause(to);
        setPlaying(false);
      }
    },
    [playing, total]
  );
  const toggle = () => (playing ? go(time, false) : go(time >= total - 50 ? 0 : time, true));

  const lastSeek = useRef(seek);
  useEffect(() => {
    if (!seek || seek === lastSeek.current) return;
    lastSeek.current = seek;
    go(seek.at, true);
  }, [seek, go]);

  useEffect(() => {
    const onFull = () => setFull(document.fullscreenElement === frame.current);
    const onResize = () => setScreenHeight(window.innerHeight);
    document.addEventListener('fullscreenchange', onFull);
    window.addEventListener('resize', onResize);
    return () => {
      document.removeEventListener('fullscreenchange', onFull);
      window.removeEventListener('resize', onResize);
    };
  }, []);

  if (!playable) {
    return (
      <div className="flex h-72 items-center justify-center rounded-xl border border-border bg-surface-elevated px-6 text-center text-sm text-muted">
        This recording stopped before the page was captured, so there is nothing to play. The activity is still listed.
      </div>
    );
  }

  const room = full ? screenHeight - 150 : Math.min(620, Math.max(220, screenHeight * 0.62));
  const scale = stageWidth ? Math.min(stageWidth / size.width, room / size.height) : 0;
  const start = recorded[0]?.timestamp ?? 0;
  const page = [...pages].reverse().find((p) => (p.timestamp ?? 0) - start <= time + 1)?.data?.href ?? first?.href ?? '';
  const part = total ? (time / total) * 100 : 0;

  return (
    <div
      ref={frame}
      className={cn('flex flex-col overflow-hidden border-border bg-surface', full ? 'h-full justify-between' : 'rounded-xl border')}
      onKeyDown={(e) => {
        const el = e.target as HTMLElement;
        if (el.closest('[role=radiogroup], [role=switch]')) return;
        if (e.key === ' ' && el.tagName !== 'BUTTON') toggle();
        else if (e.key === 'ArrowLeft') go(time - 5000);
        else if (e.key === 'ArrowRight') go(time + 5000);
        else return;
        e.preventDefault();
      }}
    >
      <div className="truncate border-b border-border px-4 py-2 text-xs text-muted" title={page}>{page || 'Recorded page'}</div>
      <div ref={stage} className="relative flex justify-center overflow-hidden bg-[#1a1d27]" style={{ height: size.height * scale || room }}>
        <div className="relative shrink-0 overflow-hidden bg-white" style={{ width: size.width * scale, height: size.height * scale }}>
          <div ref={host} className="absolute left-0 top-0 origin-top-left [&_iframe]:border-0" style={{ width: size.width, height: size.height, transform: `scale(${scale})` }} />
        </div>
        <button type="button" tabIndex={-1} aria-hidden="true" onClick={toggle} className="absolute inset-0 cursor-pointer" />
        {!playing && (
          <span aria-hidden="true" className="pointer-events-none absolute inset-0 flex items-center justify-center">
            <span className="flex h-14 w-14 items-center justify-center rounded-full bg-primary text-white shadow-card-lg"><Play className="h-6 w-6 translate-x-0.5" /></span>
          </span>
        )}
        {skipping && playing && (
          <span className="pointer-events-none absolute bottom-3 left-1/2 -translate-x-1/2 rounded-md bg-[#0b0d13]/80 px-2.5 py-1 text-xs text-white">Skipping a quiet part</span>
        )}
      </div>

      <div className="border-t border-border px-3 pb-2.5 pt-2 sm:px-4">
        <div className="relative h-6">
          <div className="absolute inset-x-0 top-1/2 h-1.5 -translate-y-1/2 overflow-hidden rounded-full bg-secondary">
            <div className="h-full bg-primary" style={{ width: `${part}%` }} />
          </div>
          {total > 0 &&
            marks.map((m, i) => (
              <span
                key={i}
                aria-hidden="true"
                className={cn('absolute top-1/2 -translate-x-1/2 -translate-y-1/2 rounded-full', m.kind === 'error' ? 'z-[1] h-3.5 w-1 bg-negative' : m.kind === 'page' ? 'h-3 w-0.5 bg-foreground/60' : 'h-1.5 w-0.5 bg-foreground/35')}
                style={{ left: `${Math.min(100, Math.max(0, (m.at / total) * 100))}%` }}
              />
            ))}
          <span aria-hidden="true" className="absolute top-1/2 z-[2] h-3.5 w-3.5 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-surface bg-primary shadow-pill" style={{ left: `${part}%` }} />
          <input
            type="range"
            aria-label="Position in the recording"
            aria-valuetext={`${clock(time)} of ${clock(total)}`}
            min={0}
            max={total}
            step={100}
            value={time}
            onChange={(e) => go(Number(e.target.value))}
            className="peer absolute inset-0 z-[3] h-full w-full cursor-pointer opacity-0"
          />
          <span className="pointer-events-none absolute -inset-x-1 inset-y-0 rounded peer-focus-visible:outline peer-focus-visible:outline-2 peer-focus-visible:outline-accent" />
        </div>
        <div className="mt-1 flex flex-wrap items-center gap-x-1 gap-y-2">
          <Button size="icon" className="h-9 w-9" title={playing ? 'Pause' : 'Play'} onClick={toggle}>
            {playing ? <Pause className="h-4 w-4" /> : <Play className="h-4 w-4" />}
          </Button>
          <Button variant="ghost" size="icon" title="Back 10 seconds" onClick={() => go(time - 10_000)}><RotateCcw className="h-4 w-4" /></Button>
          <Button variant="ghost" size="icon" title="Forward 10 seconds" onClick={() => go(time + 10_000)}><RotateCw className="h-4 w-4" /></Button>
          <span className="ml-1.5 whitespace-nowrap text-sm tabular-nums">
            {clock(time)} <span className="text-muted">/ {clock(total)}</span>
          </span>
          <div className="ml-auto flex items-center gap-3">
            <label className="flex cursor-pointer items-center gap-2 text-xs text-muted">
              <Switch
                checked={skip}
                onCheckedChange={(on) => {
                  setSkip(on);
                  settings.current.skip = on;
                  player.current?.setConfig({ skipInactive: on });
                  if (!on) setSkipping(false);
                }}
              />
              Skip quiet parts
            </label>
            <Segmented
              label="Speed"
              value={speed}
              onChange={(v) => {
                setSpeed(v);
                settings.current.speed = Number(v);
                player.current?.setConfig({ speed: Number(v) });
              }}
              options={SPEEDS.map((s) => ({ value: s, label: `${s}×` }))}
            />
            {document.fullscreenEnabled && (
              <Button variant="ghost" size="icon" title={full ? 'Leave full screen' : 'Full screen'} className="hidden sm:inline-flex" onClick={() => (full ? document.exitFullscreen() : frame.current?.requestFullscreen())}>
                {full ? <Minimize2 className="h-4 w-4" /> : <Maximize2 className="h-4 w-4" />}
              </Button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
