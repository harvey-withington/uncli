// The folders the new session dialog offers above Choose: the ones used
// most recently by sessions on the place it starts on, newest first, one
// each. Sessions in a fresh folder of their own (Chat's scratch) aren't
// projects, so they're left out. Each shows by its name; two with the same
// name show their parent folder too. The full path is the tooltip.
import type { SessionView } from '@goodegg/uncli-chat/lib/api'

export interface RecentFolder {
  path: string
  name: string // what the button shows
}

export const RECENT_FOLDERS = 5

// sep is a path's separator: Windows' or Linux's.
const sep = (path: string) => (path.includes('\\') ? '\\' : '/')

function parts(path: string): string[] {
  return path.split(/[\\/]+/).filter(Boolean)
}

// key compares Windows paths without case or a trailing separator, and
// Linux paths as they are.
function key(path: string): string {
  const p = path.replace(/[\\/]+$/, '')
  return p.includes('\\') || /^[a-z]:/i.test(p) ? p.toLowerCase().replaceAll('/', '\\') : p
}

export function recentFolders(sessions: readonly SessionView[], scratchProfiles: ReadonlySet<string>, limit = RECENT_FOLDERS): RecentFolder[] {
  const seen = new Set<string>()
  const out: { path: string; name: string; parent: string }[] = []
  for (const s of [...sessions].sort((a, b) => b.updatedAt - a.updatedAt)) {
    // A session in a worktree UNCLI made counts for its repository.
    const dir = s.worktree?.repo || s.workdir
    if (!dir || scratchProfiles.has(s.profileId)) continue
    const [name, parent = ''] = parts(dir).reverse()
    const k = key(dir)
    if (!name || seen.has(k)) continue
    seen.add(k)
    out.push({ path: dir.replace(/[\\/]+$/, ''), name, parent })
    if (out.length === limit) break
  }
  const count = new Map<string, number>()
  for (const f of out) count.set(f.name.toLowerCase(), (count.get(f.name.toLowerCase()) ?? 0) + 1)
  return out.map(f => {
    const twin = (count.get(f.name.toLowerCase()) ?? 0) > 1 && f.parent !== ''
    return { path: f.path, name: twin ? f.parent + sep(f.path) + f.name : f.name }
  })
}

// sameFolder tells whether two paths are the same folder (for the one chosen).
export function sameFolder(a: string, b: string): boolean {
  return !!a && !!b && key(a) === key(b)
}
