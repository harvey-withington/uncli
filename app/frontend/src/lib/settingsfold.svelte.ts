import { getContext, setContext } from 'svelte'

// Which of a Settings tab's sections are open. They start folded to a
// one-line summary, and what's opened stays open while Settings is. How many
// may be open at once is remembered for this viewer: one (to start with), or
// any number. A tab with one section doesn't fold it.

export type FoldMode = 'single' | 'multi'

const KEY = 'uncli-settings-fold'

function storedMode(): FoldMode {
  try {
    return localStorage.getItem(KEY) === 'multi' ? 'multi' : 'single'
  } catch {
    return 'single' // storage unavailable
  }
}

export class SettingsFold {
  mode = $state<FoldMode>(storedMode())
  // The shown tab's sections, top to bottom.
  private shown = $state.raw<readonly string[]>([])
  private opened = $state.raw<ReadonlySet<string>>(new Set())

  // Whether there's more than one, so folding them is worth it.
  readonly folds = $derived(this.shown.length > 1)

  isOpen(id: string): boolean {
    return !this.folds || this.opened.has(id)
  }

  // add is a section coming into view; call what it returns as it goes.
  add(id: string): () => void {
    this.shown = [...this.shown, id]
    return () => { this.shown = this.shown.filter(x => x !== id) }
  }

  toggle(id: string) {
    if (this.opened.has(id)) this.opened = new Set([...this.opened].filter(x => x !== id))
    else this.open(id)
  }

  // open opens a section; one at a time, that folds the tab's others.
  open(id: string) {
    const keep = this.mode === 'single' ? [...this.opened].filter(x => !this.shown.includes(x)) : this.opened
    this.opened = new Set([...keep, id])
  }

  // expandAll opens the tab's sections, whatever the mode.
  expandAll() {
    this.opened = new Set([...this.opened, ...this.shown])
  }

  collapseAll() {
    this.opened = new Set([...this.opened].filter(x => !this.shown.includes(x)))
  }

  // toggleMode switches between one and many; going to one keeps the
  // topmost open section of the tab.
  toggleMode() {
    this.mode = this.mode === 'single' ? 'multi' : 'single'
    try {
      localStorage.setItem(KEY, this.mode)
    } catch {
      // not remembered; fine for this run
    }
    const top = this.shown.find(id => this.opened.has(id))
    if (this.mode === 'single' && top) this.open(top)
  }
}

const CONTEXT = Symbol('settings-fold')

export const setSettingsFold = (fold: SettingsFold) => setContext(CONTEXT, fold)

// useSettingsFold is undefined for a section shown outside Settings, which
// is then simply open.
export const useSettingsFold = () => getContext<SettingsFold | undefined>(CONTEXT)
