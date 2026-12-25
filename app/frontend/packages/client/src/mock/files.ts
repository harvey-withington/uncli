// The server's folders, uploads and push, for the browser mock: a small
// folder tree under C:\Users\you, uploads that remember only their name,
// and a push subscription that's only remembered.
import type { AttachmentKind, FolderListing, FolderTemplate, GitRepo, NotifySetting, PushState, PushSubscriptionInfo, Upload } from '../types.js'
import { mockMediaLink } from './media.js'

const tree = (): Record<string, string[]> => ({
  '': ['C:\\Users\\you', 'C:\\', 'D:\\'],
  'C:\\Users\\you': ['code', 'Documents', 'Downloads', 'projects'],
  'C:\\Users\\you\\code': ['_template_{projectName}', 'uncli', 'website', 'notes'],
  'C:\\Users\\you\\projects': ['demo'], // its .uncli suggests containers (mock/containers.ts)
  'C:\\': ['Users', 'Projects'],
  'D:\\': ['Backups'],
})

// The one folder template: a project, made beside it as <name>\<name>-<version>.
const TEMPLATE = 'C:\\Users\\you\\code\\_template_{projectName}'
const PROJECT: FolderTemplate = {
  name: 'Project', description: 'A new project with its README, licence and website.', target: 'C:\\Users\\you\\code',
  params: [
    { name: 'projectName', prompt: 'Project name', placeholder: 'my-app', default: '' },
    { name: 'projectVersion', prompt: 'Version', placeholder: '', default: '1.0' },
  ],
}

const parentOf = (p: string) => {
  if (p === '' || /^[A-Z]:\\$/.test(p)) return ''
  const up = p.slice(0, p.lastIndexOf('\\'))
  return /^[A-Z]:$/.test(up) ? up + '\\' : up
}

const join = (dir: string, name: string) => (dir.endsWith('\\') ? dir + name : `${dir}\\${name}`)

function kindOf(type: string, name: string): AttachmentKind {
  if (type.startsWith('image/')) return 'image'
  if (type === 'application/pdf' || name.endsWith('.pdf')) return 'pdf'
  if (/\.(mp3|wav|m4a|ogg|opus|flac)$/i.test(name)) return 'audio'
  if (/\.(mp4|mov|webm)$/i.test(name)) return 'video'
  if (type.startsWith('text/') || /\.(txt|md|json|ts|go|py)$/.test(name)) return 'text'
  return 'unsupported'
}

export function mockFiles() {
  let n = 0
  const push: PushState = { subscribed: false, setting: 'all' }
  const folders = tree()
  const add = (parent: string, name: string) => {
    const there = (folders[parent] ??= [])
    if (there.some(f => f.toLowerCase() === name.toLowerCase())) throw new Error(`${name} is already there`)
    there.push(name)
    there.sort((a, b) => a.toLowerCase().localeCompare(b.toLowerCase()))
    return join(parent, name)
  }
  return {
    // Every folder is a repository on main but those under Documents.
    async gitRepo(folder: string): Promise<GitRepo> {
      return folder && !/documents/i.test(folder) ? { git: true, repo: true, root: folder, branch: 'main' } : { git: true, repo: false }
    },
    async listFolder(path: string): Promise<FolderListing> {
      const names = folders[path] ?? []
      return {
        path, parent: parentOf(path),
        folders: names.map(name => {
          const p = path === '' ? name : join(path, name)
          return p === TEMPLATE ? { name, path: p, template: true } : { name, path: p }
        }),
      }
    },
    async makeFolder(parent: string, name: string): Promise<string> {
      if (!name.trim()) throw new Error('give the folder a name')
      return add(parent, name.trim())
    },
    async folderTemplate(path: string): Promise<FolderTemplate> {
      if (path !== TEMPLATE) throw new Error('folder contains no .ft/template.json')
      return structuredClone(PROJECT)
    },
    async applyFolderTemplate(path: string, values: Record<string, string>): Promise<string> {
      if (path !== TEMPLATE) throw new Error('folder contains no .ft/template.json')
      const name = values.projectName?.trim() || '{projectName}'
      const made = add(PROJECT.target, name)
      add(made, `${name}-${values.projectVersion || '1.0'}`)
      return made
    },
    async upload(file: Blob, name: string): Promise<Upload> {
      const kind = kindOf(file.type, name)
      return {
        id: `up${++n}`, path: `uploads\\up${n}\\${name}`, name, size: file.size, kind, mediaType: file.type || undefined,
        reason: kind === 'unsupported' ? 'only images, PDFs, text, audio and video files can be attached' : undefined,
      }
    },
    // Push: subscribing works, and is remembered for the session.
    async pushKey(): Promise<string> { return 'BMockVapidPublicKeyForTheBrowserMockOnly' },
    async pushState(): Promise<PushState> { return { ...push } },
    async pushSubscribe(sub: PushSubscriptionInfo) { push.subscribed = !!sub.endpoint },
    async pushUnsubscribe() { push.subscribed = false },
    async setPushNotifications(setting: NotifySetting) { push.setting = setting },
    async testPush() {},
    async artifactLink(): Promise<string> { return 'about:blank' },
    async fileLink(_id: string, path: string): Promise<string> { return mockMediaLink(path) },
    async uploadLink(): Promise<string> { return 'about:blank' },
  }
}
