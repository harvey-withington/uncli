import { createSubscriber } from 'svelte/reactivity'

// One clock for every time shown relative to now ("14:32" today, "Tue"
// this week): it ticks each minute while anything reads it, so a list of
// stamps shares one timer rather than one each.
const subscribe = createSubscriber(update => {
  const id = setInterval(update, 60_000)
  return () => clearInterval(id)
})

export function minuteNow(): number {
  subscribe()
  return Date.now()
}
