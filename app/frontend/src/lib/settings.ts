import { tick } from 'svelte'
import type { SettingsFold } from './settingsfold.svelte'

// Settings is split into tabs. Each section has an id (#settings-<id>) that
// palette commands and buttons elsewhere open Settings at; the section
// decides the tab. The last tab is remembered per viewer.

export type SettingsTab = 'general' | 'application' | 'approvals' | 'providers' | 'plugins' | 'remote' | 'containers'

export const SETTINGS_TABS: SettingsTab[] = ['general', 'application', 'approvals', 'providers', 'plugins', 'remote', 'containers']

// Which tab each section is on.
const SECTION_TAB: Record<string, SettingsTab> = {
  appearance: 'general',
  notify: 'application',
  startup: 'application',
  updates: 'application',
  editor: 'general',
  quick: 'general',
  smartbookmark: 'general',
  safe: 'approvals',
  decider: 'approvals',
  provider: 'providers',
  cli: 'providers',
  account: 'providers',
  cache: 'providers',
  views: 'providers',
  'plugin-hub': 'plugins',
  remote: 'remote',
  peers: 'remote',
  containers: 'containers',
}

// A provider's own section (provider-<id>), and its sign-in for
// containers (provider-containers-<id>), are on AI Providers too.
export function tabOf(section: string): SettingsTab | null {
  if (section.startsWith('provider-')) return 'providers'
  return SECTION_TAB[section] ?? null
}

// tabsFor is the tabs shown, on the desktop and the phone alike: Containers
// only where they run (Windows).
export function tabsFor(platform: string | undefined): SettingsTab[] {
  return SETTINGS_TABS.filter(t => t !== 'containers' || platform === 'windows')
}

// showSection opens Settings at a section (settingsAt, from a button
// elsewhere), or at a part of one: its tab, if it's among those shown, the
// section unfolded, scrolled to it.
export function showSection(section: string, shown: SettingsTab[], choose: (tab: SettingsTab) => void, fold: SettingsFold) {
  const to = tabOf(section)
  if (to && shown.includes(to)) choose(to)
  void tick().then(async () => {
    const at = document.getElementById(`settings-${section}`)
    const holder = at?.closest<HTMLElement>('[data-section]')?.dataset.section
    if (holder) fold.open(holder)
    await tick()
    at?.scrollIntoView?.({ block: 'start' })
  })
}

const KEY = 'uncli-settings-tab'

export function loadSettingsTab(shown: SettingsTab[]): SettingsTab {
  try {
    const v = localStorage.getItem(KEY) as SettingsTab | null
    if (v && shown.includes(v)) return v
  } catch {
    // storage unavailable: start at the first tab
  }
  return shown[0] ?? 'general'
}

export function saveSettingsTab(tab: SettingsTab) {
  try {
    localStorage.setItem(KEY, tab)
  } catch {
    // not remembered; fine
  }
}

// nextTab is where an arrow key, Home or End moves in a tab list: ↑ / ↓
// down the desktop's, ← / → along the phone's.
export function nextTab(tabs: SettingsTab[], current: SettingsTab, key: string, across = false): SettingsTab | null {
  const i = tabs.indexOf(current)
  if (i < 0 || tabs.length === 0) return null
  switch (key) {
    case across ? 'ArrowRight' : 'ArrowDown': return tabs[(i + 1) % tabs.length] ?? null
    case across ? 'ArrowLeft' : 'ArrowUp': return tabs[(i - 1 + tabs.length) % tabs.length] ?? null
    case 'Home': return tabs[0] ?? null
    case 'End': return tabs[tabs.length - 1] ?? null
  }
  return null
}
