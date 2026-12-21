import type { KnownPerson } from '@/lib/activity';

/** A person by name, or an anonymous visitor by the start of their id. */
export function Who({ person, distinctId }: { person?: KnownPerson; distinctId: string }) {
  if (person) return <span title={person.email || distinctId}>{person.name}</span>;
  if (!distinctId) return <span className="text-subtle">Anonymous</span>;
  return (
    <span className="text-muted" title={distinctId}>
      Anonymous <span className="text-xs text-subtle">{distinctId.replace(/^anon_/, '').slice(0, 8)}</span>
    </span>
  );
}
