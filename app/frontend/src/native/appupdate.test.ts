import { describe, expect, it } from 'vitest'
import { compareVersions, newerApp, type AppRelease } from './appupdate'

const release = (version: string, apk = true): AppRelease => ({
  tag: `v${version}`,
  files: [
    { name: `uncli-${version}-windows-x64-setup.exe`, url: 'https://github.com/harvey-withington/uncli/releases/download/x.exe' },
    ...(apk ? [{ name: `uncli-android-${version}.apk`, url: `https://github.com/harvey-withington/uncli/releases/download/v${version}/uncli-android-${version}.apk` }] : []),
  ],
})

describe('a newer Android app', () => {
  it('orders versions, a pre-release before its release', () => {
    expect(compareVersions('0.34.0-alpha', '0.3.1')).toBe(1)
    expect(compareVersions('0.34.0-alpha', '0.34.0')).toBe(-1)
    expect(compareVersions('1.0.0-beta', '1.0.0-alpha')).toBe(1)
    expect(compareVersions('v0.34.0-alpha', '0.34.0-alpha')).toBe(0)
    expect(compareVersions('0.9.0', '0.10.0')).toBe(-1)
  })

  it('is the newest release with the app in it', () => {
    expect(newerApp('0.34.0-alpha', [release('0.36.0-alpha', false), release('0.35.0-alpha'), release('0.34.1-alpha')])?.version).toBe('0.35.0-alpha')
    expect(newerApp('0.35.0-alpha', [release('0.35.0-alpha'), release('0.34.0-alpha')])).toBeNull()
  })

  it('takes a download from UNCLI’s own releases only', () => {
    const r = release('0.35.0-alpha')
    r.files[1]!.url = 'https://elsewhere.example/uncli-android-0.35.0-alpha.apk'
    expect(newerApp('0.34.0-alpha', [r])).toBeNull()
  })
})
