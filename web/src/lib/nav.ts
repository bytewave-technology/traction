import {
  Bug, ChartLine, CirclePlay, Flag, FlaskConical, Gauge, LayoutDashboard, List, MessageSquareText, Settings, Users,
  type LucideIcon,
} from 'lucide-react';

export interface NavItem {
  /** Path under /app/<project>/; empty is the overview. */
  page: string;
  label: string;
  icon: LucideIcon;
  /** Pressed after G. */
  key: string;
}

export const NAV: { label: string; items: NavItem[] }[] = [
  {
    label: 'Understand',
    items: [
      { page: '', label: 'Overview', icon: Gauge, key: 'O' },
      { page: 'dashboards', label: 'Dashboards', icon: LayoutDashboard, key: 'D' },
      { page: 'insights', label: 'Insights', icon: ChartLine, key: 'I' },
      { page: 'events', label: 'Events', icon: List, key: 'E' },
      { page: 'persons', label: 'People', icon: Users, key: 'P' },
    ],
  },
  {
    label: 'Ship',
    items: [
      { page: 'flags', label: 'Feature flags', icon: Flag, key: 'F' },
      { page: 'experiments', label: 'Experiments', icon: FlaskConical, key: 'X' },
      { page: 'surveys', label: 'Surveys', icon: MessageSquareText, key: 'V' },
    ],
  },
  {
    label: 'Fix',
    items: [
      { page: 'replays', label: 'Session replays', icon: CirclePlay, key: 'R' },
      { page: 'errors', label: 'Errors', icon: Bug, key: 'B' },
    ],
  },
];

export const SETTINGS: NavItem = { page: 'settings', label: 'Settings', icon: Settings, key: 'S' };
