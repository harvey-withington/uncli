// The phone's Back (its button, its gesture and the app's own), through the
// page's history: an open session has an entry of its own, #s=<session>, so
// Back leaves it for the list, and a link with that fragment (a
// notification's) opens it. The phone app and the Android app share it.
//
// While something holds Back (an open edit, Settings; lib/backguard.ts),
// Back cancels that and the page stays: a history entry of its own gives
// the back gesture something to undo, and goes when the edit ends some
// other way. history.back() lands later: an edit starting before it has
// must wait for it (wantEntry), or the late pop would take the new edit's
// entry.
import { take, watch } from '@goodegg/uncli-chat/lib/backguard'
import { sessionFromHash } from './pairing'

export interface PhoneNav {
  opened(id: string): void // a session opened over the list
  switched(id: string): void // another shows in its place (a tablet's list)
  closed(): void // the list shows again, the fragment goes
  back(): void // the app's own Back
  linked(): string // the session the page's link asks for, taken once
  destroy(): void
}

export function phoneNav(on: { show: (id: string) => void; close: () => void }): PhoneNav {
  const hash = (id: string) => `#s=${encodeURIComponent(id)}`
  let editEntry = false
  let wantEntry = false
  let skipPops = 0

  function pushEditEntry() {
    history.pushState({ ...history.state, edit: true }, '', location.href)
    editEntry = true
  }

  const stopWatching = watch(held => {
    if (held) {
      if (skipPops > 0) wantEntry = true
      else if (!editEntry) pushEditEntry()
      return
    }
    wantEntry = false
    if (editEntry) {
      editEntry = false
      skipPops++
      history.back()
    }
  })

  const onpop = () => {
    if (skipPops > 0) {
      skipPops--
      if (skipPops === 0 && wantEntry) {
        wantEntry = false
        pushEditEntry()
      }
      return
    }
    if (editEntry) {
      // The back gesture took the edit's entry: cancel the edit, stay here.
      editEntry = false
      take()
      return
    }
    const id = sessionFromHash(location.hash)
    if (id) on.show(id)
    else on.close()
  }
  addEventListener('popstate', onpop)

  // Read as the page opens: by the time the list is in, the fragment may be
  // one a tap set.
  let asked = sessionFromHash(location.hash)

  return {
    opened: id => history.pushState({ session: id }, '', hash(id)),
    switched: id => history.replaceState({ session: id }, '', hash(id)),
    closed() {
      if (location.hash) history.replaceState(null, '', location.pathname)
    },
    back() {
      if (take()) return
      if (history.state?.session) history.back()
      else on.close()
    },
    linked() {
      const id = asked
      asked = ''
      if (id) history.replaceState(null, '', location.pathname)
      return id
    },
    destroy() {
      removeEventListener('popstate', onpop)
      stopWatching()
    },
  }
}
