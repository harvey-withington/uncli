import type { Elicitation, ElicitValue } from '../types.js'

// MCP servers asking the user for something mid-turn (decision 0043):
// "book a room" gets the form fixture mcp-elicit-form recorded, "confirm on
// the portal" its link (mcp-elicit-url).
export interface MockElicit {
  match: RegExp
  request: Omit<Elicitation, 'requestId' | 'askedAt'>
  answer: (accepted: Record<string, ElicitValue> | null | undefined) => string
}

export const MOCK_ELICITS: MockElicit[] = [
  {
    match: /\bconfirm on the portal\b/i,
    request: { server: 'elicit', message: 'Confirm the booking on the portal.', mode: 'url', fields: [], url: 'https://example.com/portal/confirm?booking=42' },
    answer: a => (a === undefined ? 'The portal confirmation was declined, so the booking is still unconfirmed.' : 'The booking is confirmed on the portal.'),
  },
  {
    match: /\bbook (a|the) room\b/i,
    request: {
      server: 'elicit', message: 'Which room should I book?', mode: 'form',
      fields: [
        { name: 'city', title: 'City', description: 'Where to stay', kind: 'text', required: true, min: 2 },
        { name: 'nights', title: 'Nights', kind: 'integer', required: false, default: 2, min: 1, max: 14 },
        { name: 'breakfast', title: 'Breakfast', kind: 'boolean', required: false, default: false },
        { name: 'room', title: 'Room', kind: 'choice', required: true, options: [{ value: 'single', title: 'Single' }, { value: 'double', title: 'Double' }] },
      ],
    },
    answer: a => (a ? `Booked a ${a.room} room in ${a.city} for ${a.nights ?? 2} nights${a.breakfast ? ', with breakfast' : ''}.` : "You declined the booking form, so I haven't booked anything."),
  },
]
