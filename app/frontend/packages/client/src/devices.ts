// Paired devices (decisions 0022, 0057).
import type { PairedDevice } from './types.js'

// letInBy is every device this one let in, and those they let in: revoking
// a lost phone can take them with it.
export function letInBy(devices: PairedDevice[], id: string): PairedDevice[] {
  const ids = new Set([id])
  let before = 0
  while (before !== ids.size) {
    before = ids.size
    for (const d of devices) if (d.approvedBy && ids.has(d.approvedBy)) ids.add(d.id)
  }
  return devices.filter(d => d.id !== id && ids.has(d.id))
}
