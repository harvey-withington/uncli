import { getContext, setContext } from 'svelte'

// Which of a Settings tab's sections are open. The others are folded to
// a one-line summary, and what's opened stays open while Settings is. How
// many may be open at once is remembered for this viewer: one (to start
// with), and a tab then starts on its first, or any number, starting folded. A tab with one section doesn't fold it.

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
  // Sections of the tabs the user has opened or folded something on: those
  // tabs no longer show the section they start on.
  private touched = $state.raw<ReadonlySet<string>>(new Set())
  private readonly first = $derived(
    this.mode === 'single' && !this.shown.some(id => this.touched.has(id)) ? this.shown[0] : undefined,
  )

  // Whether there's more than one, so folding them is worth it.
  readonly folds = $derived(this.shown.length > 1)

  isOpen(id: string): boolean {
    return !this.folds || this.opened.has(id) || this.first === id
  }

  // add is a section coming into view; call what it returns as it goes.
  add(id: string): () => void {
    this.shown = [...this.shown, id]
    return () => { this.shown = this.shown.filter(x => x !== id) }
  }

  // set makes these the tab's open sections, leaving other tabs' alone.
  private set(ids: readonly string[]) {
    const others = [...this.opened].filter(x => !this.shown.includes(x))
    this.touched = new Set([...this.touched, ...this.shown, ...ids])
    this.opened = new Set([...others, ...ids])
  }

  private get openHere(): string[] {
    return this.shown.filter(id => this.isOpen(id))
  }

  toggle(id: string) {
    if (this.isOpen(id)) this.set(this.openHere.filter(x => x !== id))
    else this.open(id)
  }

  // open opens a section; one at a time, that folds the tab's others.
  open(id: string) {
    this.set(this.mode === 'single' ? [id] : [...this.openHere, id])
  }

  // expandAll opens the tab's sections, so from then on any number may be.
  expandAll() {
    this.setMode('multi')
    this.set(this.shown)
  }

  collapseAll() {
    this.set([])
  }

  // toggleMode switches between one and many; going to one keeps the
  // topmost open section of the tab.
  toggleMode() {
    const open = this.openHere
    this.setMode(this.mode === 'single' ? 'multi' : 'single')
    if (open.length) this.set(this.mode === 'single' ? open.slice(0, 1) : open)
  }

  private setMode(mode: FoldMode) {
    this.mode = mode
    try {
      localStorage.setItem(KEY, this.mode)
    } catch {
      // not remembered; fine for this run
    }
  }
}

const CONTEXT = Symbol('settings-fold')

export const setSettingsFold = (fold: SettingsFold) => setContext(CONTEXT, fold)

// useSettingsFold is undefined for a section shown outside Settings, which
// is then simply open.
export const useSettingsFold = () => getContext<SettingsFold | undefined>(CONTEXT)
