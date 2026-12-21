import { useEffect, useRef, useState } from 'react';
import rrwebPlayer from 'rrweb-player';
import 'rrweb-player/dist/style.css';
import { FastForward, Pause, Play, SkipForward } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { Switch } from '@/components/ui/switch';

interface ReplayPlayerProps {
  events: unknown[];
  jumpTo?: { offsetMs: number; seq: number } | null;
}

export function ReplayPlayer({ events, jumpTo }: ReplayPlayerProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const playerRef = useRef<InstanceType<typeof rrwebPlayer> | null>(null);
  const [speed, setSpeed] = useState<number>(1);
  const [skipInactive, setSkipInactive] = useState<boolean>(true);
  const [playing, setPlaying] = useState<boolean>(true);

  useEffect(() => {
    const el = containerRef.current;
    if (!el || !events || events.length < 2) return;

    el.innerHTML = '';
    try {
      const width = Math.max(480, Math.min(el.clientWidth || 760, 960));
      const height = Math.round(width * 0.56);
      const instance = new rrwebPlayer({
        target: el,
        props: {
          events: events as never[],
          width,
          height,
          autoPlay: true,
          showController: true,
          skipInactive,
          speed,
          speedOption: [1, 2, 4],
        },
      });
      playerRef.current = instance;
      setPlaying(true);
    } catch (err) {
      console.error('rrweb-player init failed', err);
    }

    return () => {
      try {
        playerRef.current?.pause();
        playerRef.current?.getReplayer?.()?.destroy?.();
      } catch {
        // ignore cleanup error
      }
      playerRef.current = null;
      if (el) el.innerHTML = '';
    };
  }, [events]);

  useEffect(() => {
    if (!jumpTo || !playerRef.current) return;
    try {
      playerRef.current.goto(Math.max(0, Math.round(jumpTo.offsetMs)), true);
      setPlaying(true);
    } catch {
      // ignore invalid offset
    }
  }, [jumpTo]);

  const handleSpeedChange = (nextSpeed: number) => {
    setSpeed(nextSpeed);
    try {
      playerRef.current?.setSpeed(nextSpeed);
    } catch {
      // ignore
    }
  };

  const handleSkipToggle = (checked: boolean) => {
    if (checked !== skipInactive) {
      setSkipInactive(checked);
      try {
        playerRef.current?.toggleSkipInactive();
      } catch {
        // ignore
      }
    }
  };

  const handleTogglePlay = () => {
    try {
      playerRef.current?.toggle();
      setPlaying((p) => !p);
    } catch {
      // ignore
    }
  };

  if (!events || events.length < 2) {
    return (
      <div className="flex h-72 items-center justify-center rounded-lg border border-border bg-background text-xs text-muted">
        Not enough rrweb snapshots to reconstruct this session yet (need at least 2 events).
      </div>
    );
  }

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-border bg-surface-elevated px-3 py-2">
        <div className="flex items-center gap-2">
          <Button variant="secondary" size="sm" onClick={handleTogglePlay}>
            {playing ? <Pause className="h-3.5 w-3.5" /> : <Play className="h-3.5 w-3.5" />}
            {playing ? 'Pause' : 'Play'}
          </Button>
          <div className="flex items-center gap-1 rounded-md border border-border bg-surface p-0.5">
            <FastForward className="ml-1.5 mr-0.5 h-3 w-3 text-muted" />
            {[1, 2, 4].map((s) => (
              <button
                key={s}
                type="button"
                onClick={() => handleSpeedChange(s)}
                className={`rounded px-2 py-0.5 font-mono text-[11px] transition-colors ${
                  speed === s
                    ? 'bg-primary text-white'
                    : 'text-muted hover:text-foreground hover:bg-surface-elevated'
                }`}
              >
                {s}x
              </button>
            ))}
          </div>
        </div>

        <label className="flex items-center gap-2 text-xs text-muted cursor-pointer">
          <SkipForward className="h-3.5 w-3.5" />
          <span>Skip inactivity</span>
          <Switch checked={skipInactive} onCheckedChange={handleSkipToggle} />
        </label>
      </div>

      <div
        ref={containerRef}
        className="w-full overflow-hidden rounded-lg border border-border bg-[#08090A] flex justify-center [&_.rr-player]:!bg-transparent [&_.rr-player]:!shadow-none"
      />
    </div>
  );
}
