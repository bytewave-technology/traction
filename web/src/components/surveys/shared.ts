import type { Survey } from '@/lib/api';

export type Question = Survey['questions'][number];
export type QuestionType = 'nps' | 'rating' | 'yes_no' | 'single_choice' | 'multi_choice' | 'open_text';

export const TYPES: Record<QuestionType, { label: string; example: string }> = {
  nps: { label: 'Would they recommend it (0 to 10)', example: 'How likely are you to recommend us to a friend?' },
  rating: { label: 'Rating (1 to 5)', example: 'How easy was this to use?' },
  yes_no: { label: 'Yes or no', example: 'Did you find what you were looking for?' },
  single_choice: { label: 'Pick one', example: 'How did you hear about us?' },
  multi_choice: { label: 'Pick several', example: 'Which features do you use?' },
  open_text: { label: 'Written answer', example: 'What could we do better?' },
};

export const hasChoices = (type: string) => type === 'single_choice' || type === 'multi_choice';

/** Who sees a survey, in a sentence. */
export function describeAudience(t: Survey['targeting'] = {}): string {
  const parts = [
    t.url_contains && `on pages with “${t.url_contains}” in the address`,
    t.event_name && `after “${t.event_name}”`,
    t.flag_key && `to people with the flag “${t.flag_key}”${t.flag_variant ? ` set to ${t.flag_variant}` : ' on'}`,
  ].filter(Boolean);
  return parts.length ? `Shown ${parts.join(', ')}` : 'Shown to everyone, on every page';
}
