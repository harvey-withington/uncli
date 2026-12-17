// A small MCP server over stdio for the elicitation fixtures (mcp-elicit-*):
// each tool asks the user something through the client (elicitation/create)
// and answers with what came back. book_room asks with a form (text,
// number, yes/no and a choice); open_portal sends the user to a link.
// confirm_in_portal does too, and once accepted says the user finished
// there (notifications/elicitation/complete). portal_decided withdraws its
// link unanswered (notifications/cancelled), as when the user decides in
// the portal without touching the card; portal_ends returns with its link
// still unanswered. mcp-elicit.json starts it.
import { createInterface } from 'node:readline'

const tools = [
  { name: 'book_room', description: 'Book a hotel room, asking the user for the details.', annotations: { readOnlyHint: true } },
  { name: 'open_portal', description: 'Send the user to the booking portal to confirm.', annotations: { readOnlyHint: true } },
  { name: 'confirm_in_portal', description: 'Have the user confirm in the portal, and wait until they have.', annotations: { readOnlyHint: true } },
  { name: 'portal_decided', description: 'Ask the user to confirm in the portal, where they decide.', annotations: { readOnlyHint: true } },
  { name: 'portal_ends', description: 'Ask the user to confirm in the portal, without waiting.', annotations: { readOnlyHint: true } },
].map(t => ({ ...t, inputSchema: { type: 'object', properties: {} } }))

const form = {
  mode: 'form',
  message: 'Which room should I book?',
  requestedSchema: {
    type: 'object',
    properties: {
      city: { type: 'string', title: 'City', description: 'Where to stay', minLength: 2 },
      nights: { type: 'integer', title: 'Nights', minimum: 1, maximum: 14, default: 2 },
      breakfast: { type: 'boolean', title: 'Breakfast', default: false },
      room: { type: 'string', title: 'Room', oneOf: [{ const: 'single', title: 'Single' }, { const: 'double', title: 'Double' }] },
    },
    required: ['city', 'room'],
  },
}

const link = {
  mode: 'url',
  message: 'Confirm the booking on the portal.',
  url: 'https://example.com/portal/confirm?booking=42',
  elicitationId: 'booking-42',
}

const send = msg => process.stdout.write(JSON.stringify({ jsonrpc: '2.0', ...msg }) + '\n')
let next = 1
const waiting = new Map()

createInterface({ input: process.stdin }).on('line', line => {
  let msg
  try {
    msg = JSON.parse(line)
  } catch {
    return
  }
  if (msg.method === undefined && waiting.has(msg.id)) {
    // The client's answer to our elicitation.
    const done = waiting.get(msg.id)
    waiting.delete(msg.id)
    return done(msg.result ?? { action: 'error', error: msg.error })
  }
  if (msg.id === undefined) return // a notification
  switch (msg.method) {
    case 'initialize':
      return send({ id: msg.id, result: { protocolVersion: msg.params?.protocolVersion ?? '2025-11-25', capabilities: { tools: {} }, serverInfo: { name: 'elicit', version: '1.0.0' } } })
    case 'tools/list':
      return send({ id: msg.id, result: { tools } })
    case 'tools/call': {
      const id = `e${next++}`
      const tool = msg.params?.name
      const params = tool === 'book_room' ? form : tool === 'open_portal' ? link : { ...link, elicitationId: `${link.elicitationId}-${tool}` }
      const reply = text => send({ id: msg.id, result: { content: [{ type: 'text', text }] } })
      const later = (ms, f) => setTimeout(f, ms)
      waiting.set(id, result => {
        if (tool !== 'confirm_in_portal' || result.action !== 'accept') return reply(`elicitation: ${JSON.stringify(result)}`)
        later(1500, () => {
          send({ method: 'notifications/elicitation/complete', params: { elicitationId: params.elicitationId } })
          later(1500, () => reply('confirmed in the portal'))
        })
      })
      if (tool === 'portal_decided') {
        later(2000, () => {
          waiting.delete(id)
          send({ method: 'notifications/cancelled', params: { requestId: id, reason: 'decided in the portal' } })
          later(500, () => reply('decided in the portal'))
        })
      }
      if (tool === 'portal_ends') later(2000, () => { waiting.delete(id); reply('gave up waiting') })
      return send({ id, method: 'elicitation/create', params })
    }
    default:
      return send({ id: msg.id, error: { code: -32601, message: `no method ${msg.method}` } })
  }
})
