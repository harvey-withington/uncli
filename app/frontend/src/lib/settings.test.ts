import { afterEach, describe, expect, it } from 'vitest'
import { loadSettingsTab, nextTab, saveSettingsTab, tabOf, tabsFor } from './settings'

describe('settings tabs', () => {
  afterEach(() => localStorage.clear())

  it('opens each section on its tab', () => {
    expect(tabOf('safe')).toBe('approvals')
    expect(tabOf('decider')).toBe('approvals')
    expect(tabOf('notify')).toBe('application')
    expect(tabOf('updates')).toBe('application')
    expect(tabOf('startup')).toBe('application')
    expect(tabOf('quick')).toBe('general')
    expect(tabOf('cli')).toBe('providers')
    expect(tabOf('containers')).toBe('containers')
    expect(tabOf('provider-antigravity')).toBe('providers')
    expect(tabOf('nope')).toBeNull()
  })

  it('shows Containers only on Windows', () => {
    expect(tabsFor('windows')).toEqual(['general', 'application', 'approvals', 'providers', 'plugins', 'remote', 'containers'])
    expect(tabsFor('darwin')).toEqual(['general', 'application', 'approvals', 'providers', 'plugins', 'remote'])
    expect(tabsFor('windows', true)).toEqual(['general', 'application', 'providers', 'plugins', 'remote', 'containers'])
    expect(tabsFor('linux', true)).toEqual(['general', 'application', 'providers', 'plugins', 'remote'])
  })

  it('remembers the last tab, if it is shown', () => {
    expect(loadSettingsTab(tabsFor('windows'))).toBe('general')
    saveSettingsTab('containers')
    expect(loadSettingsTab(tabsFor('windows'))).toBe('containers')
    expect(loadSettingsTab(tabsFor('darwin'))).toBe('general')
  })

  it('moves with the arrow keys, Home and End, wrapping', () => {
    const tabs = tabsFor('windows')
    expect(nextTab(tabs, 'general', 'ArrowDown')).toBe('application')
    expect(nextTab(tabs, 'general', 'ArrowUp')).toBe('containers')
    expect(nextTab(tabs, 'approvals', 'End')).toBe('containers')
    expect(nextTab(tabs, 'containers', 'Home')).toBe('general')
    expect(nextTab(tabs, 'general', 'ArrowLeft')).toBeNull()
  })

  it("moves along the phone's tabs with ← and →", () => {
    const tabs = tabsFor('linux', true)
    expect(nextTab(tabs, 'general', 'ArrowRight', true)).toBe('application')
    expect(nextTab(tabs, 'general', 'ArrowLeft', true)).toBe('remote')
    expect(nextTab(tabs, 'general', 'ArrowDown', true)).toBeNull()
  })
})
