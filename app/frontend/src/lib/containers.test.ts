import { describe, expect, it } from 'vitest'
import { addPackages, blank, cleanLocal, copyOf, folderNameFor, folderProblem, idFor, localProblem, localProblems, packagesOn, problems, same, splitPackages, tidy } from './containers'

describe('container editor rules', () => {
  it('makes an id from the name, unlike the others', () => {
    expect(idFor('Web dev (Node 22)', [])).toBe('web-dev-node-22')
    expect(idFor('Sandbox', ['sandbox', 'sandbox-2'])).toBe('sandbox-3')
    expect(idFor('…', [])).toBe('container')
  })

  it('reads package names typed with spaces or commas, once each', () => {
    expect(splitPackages(' git, Go  make ')).toEqual(['git', 'go', 'make'])
    expect(addPackages(['git'], 'git go')).toEqual(['git', 'go'])
  })

  it('says what stops a save', () => {
    const p = { ...blank('web', 'alpine-3.24'), label: 'Web' }
    expect(problems(p)).toEqual([])
    expect(problems({ ...p, label: ' ' })).toEqual(['containerEdit.problem.name'])
    expect(problems({ ...p, packages: ['go;rm'] })).toEqual(['containerEdit.problem.package'])
    expect(problems({ ...p, id: 'Web' })).toEqual(['containerEdit.problem.id'])
    expect(problems({ ...p, setup: ['x'.repeat(4001)] })).toEqual(['containerEdit.problem.step'])
  })

  it('leaves out empty steps, and counts that as no change', () => {
    const p = { ...blank('web', 'alpine-3.24'), label: 'Web', setup: ['npm i -g pnpm'] }
    expect(tidy({ ...p, label: ' Web ', setup: ['npm i -g pnpm', '  '] })).toEqual(p)
    expect(same(p, { ...p, setup: [...p.setup, ''] })).toBe(true)
    expect(same(p, { ...p, packages: ['go'] })).toBe(false)
  })

  it('copies a container whole, under its own name and id', () => {
    const from = { ...blank('web', 'alpine-3.24'), label: 'Web', packages: ['go'], setup: ['x'], network: 'internet' as const, local: ['node_modules'] }
    const c = { ...from, system: 'alpine' as const, baseLabel: 'Alpine', builtin: true, edited: false, built: true, from: { repo: 'r', id: 'web', imported: '', sum: '' } }
    expect(copyOf(c, 'Copy of Web', ['web', 'copy-of-web'])).toEqual({ ...from, id: 'copy-of-web-2', label: 'Copy of Web' })
    expect(copyOf(c, 'x'.repeat(80), []).label).toHaveLength(60)
  })

  it('renames the packages it knows for another kind of Linux, and back', () => {
    const to = packagesOn(['py3-pip', 'jq', 'go', 'golang-go'], 'ubuntu')
    expect(to).toEqual({ packages: ['python3-pip', 'jq', 'golang-go'], renamed: [['py3-pip', 'python3-pip'], ['go', 'golang-go']] })
    expect(packagesOn(['python3-pip', 'jq'], 'alpine').packages).toEqual(['py3-pip', 'jq'])
  })
})

describe('a container’s folders', () => {
  const f = (source: string, name: string, access: 'ro' | 'rw' = 'ro') => ({ source, name, access })

  it('takes full paths and the three variables, and refuses what is too wide', () => {
    expect(folderProblem(f('%USERPROFILE%\\notes', 'notes'))).toBe('')
    expect(folderProblem(f('S:\\Source\\arc', 'arc', 'rw'))).toBe('')
    expect(folderProblem(f('%TEMP%\\x', 'x'))).toBe('containerEdit.folderBadVar')
    expect(folderProblem(f('notes', 'notes'))).toBe('containerEdit.folderNotFull')
    expect(folderProblem(f('C:\\', 'c'))).toBe('containerEdit.folderTooWide')
    expect(folderProblem(f('%USERPROFILE%\\', 'me'))).toBe('containerEdit.folderTooWide')
    expect(folderProblem(f('C:\\Program Files (x86)', 'pf'))).toBe('containerEdit.folderTooWide')
    expect(folderProblem(f('S:\\Source', '.ssh'))).toBe('containerEdit.folderBadName')
  })

  it('names a folder from its last part', () => {
    expect(folderNameFor('%USERPROFILE%\\My Notes\\')).toBe('my-notes')
    expect(folderNameFor('%APPDATA%')).toBe('appdata')
  })

  it('stops a save on a bad or repeated folder, and leaves out empty rows', () => {
    const p = { ...blank('dev', 'alpine-3.24'), label: 'Dev' }
    expect(problems({ ...p, folders: [f('S:\\A', 'a'), f('S:\\B', 'a')] })).toContain('containerEdit.problem.folderTwice')
    expect(problems({ ...p, folders: [f('C:\\', 'c')] })).toContain('containerEdit.problem.folder')
    expect(problems({ ...p, folders: [f('', '')] })).toEqual([])
    expect(tidy({ ...p, folders: [f(' S:\\A ', ' a '), f('', '')] }).folders).toEqual([f('S:\\A', 'a')])
  })
})

describe('a container’s own copies (local paths)', () => {
  it('takes paths in the project, cleaned, and refuses the rest', () => {
    expect(localProblem('node_modules')).toBe('')
    expect(localProblem('apps\\web\\node_modules\\')).toBe('')
    expect(cleanLocal(' ./apps\\web//node_modules/ ')).toBe('apps/web/node_modules')
    expect(localProblem('/node_modules')).toBe('containerEdit.localFull')
    expect(localProblem('C:\\work\\node_modules')).toBe('containerEdit.localFull')
    expect(localProblem('./')).toBe('containerEdit.localFull')
    expect(localProblem('../node_modules')).toBe('containerEdit.localUp')
    expect(localProblem('.git')).toBe('containerEdit.localGit')
    expect(localProblem('sub/.GIT/hooks')).toBe('containerEdit.localGit')
    expect(localProblem('a|b')).toBe('containerEdit.localChars')
    expect(localProblem('cache.')).toBe('containerEdit.localChars')
  })

  it('marks a path listed twice or inside another, and stops the save', () => {
    expect(localProblems(['node_modules', './Node_Modules', 'node_modules/.cache', '', 'apps/web/node_modules']))
      .toEqual(['', 'containerEdit.localTwice', 'containerEdit.localNested', '', ''])
    const p = { ...blank('dev', 'alpine-3.24'), label: 'Dev' }
    expect(problems({ ...p, local: ['node_modules', '../x'] })).toEqual(['containerEdit.problem.local'])
    expect(problems({ ...p, local: ['node_modules', ' '] })).toEqual([])
    expect(tidy({ ...p, local: [' apps\\web\\node_modules ', '', '../x '] }).local).toEqual(['apps/web/node_modules', '../x'])
  })
})
