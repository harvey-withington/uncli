// A newer version of the Android app: UNCLI's releases on GitHub carry it
// as uncli-android-<version>.apk, signed with the same key, so it installs
// over this one and the PCs stay paired.

export interface AppRelease {
  tag: string
  files: { name: string; url: string }[]
}

export interface AppUpdate {
  version: string
  url: string // the APK's
}

const DOWNLOADS = 'https://github.com/harvey-withington/uncli/releases/download/'

// compareVersions orders versions as the desktop does (update.Compare):
// by number, and a pre-release before its release.
export function compareVersions(a: string, b: string): number {
  const split = (v: string) => {
    const [core = '', ...pre] = v.replace(/^v/, '').split('-')
    return { nums: core.split('.').map(n => parseInt(n, 10) || 0), pre: pre.join('-') }
  }
  const x = split(a)
  const y = split(b)
  for (let i = 0; i < 3; i++) {
    const d = (x.nums[i] ?? 0) - (y.nums[i] ?? 0)
    if (d) return Math.sign(d)
  }
  if (x.pre === y.pre) return 0
  if (!x.pre) return 1
  if (!y.pre) return -1
  return Math.sign(x.pre.localeCompare(y.pre, 'en', { numeric: true }))
}

// newerApp is the newest release after current that has the app in it.
export function newerApp(current: string, releases: AppRelease[]): AppUpdate | null {
  let best: AppUpdate | null = null
  for (const r of releases) {
    const version = r.tag.replace(/^v/, '')
    const url = r.files.find(f => f.name === `uncli-android-${version}.apk`)?.url
    if (url?.startsWith(DOWNLOADS) && compareVersions(version, best?.version ?? current) > 0) best = { version, url }
  }
  return best
}

// "Later" is remembered for that version only.
const LATER = 'uncli-app-update-later'
export const putOff = (version: string) => localStorage.setItem(LATER, version)
export const isPutOff = (version: string) => localStorage.getItem(LATER) === version
