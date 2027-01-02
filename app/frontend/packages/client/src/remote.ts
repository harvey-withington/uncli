// A UNCLI on another machine, as a Backend (decision 0021): calls go to its
// remote access server with the same names and arguments the window's
// bridge takes, and events come from its stream. How they get there is the
// transport's: fetch from a phone or a host's page (http.ts), UNCLI's own
// Go side from the desktop (peer.ts, decision 0031). What only works at the
// server's own screen is refused here, and the UI shows it disabled with
// the reason (lib/remoteonly.ts).
import { text } from './text.js'
import type { AttachmentRef, Backend, CLIStatus, Handlers, SignInStart, SignInState, Upload } from './types.js'

// RemoteOnlyError is a call that only the server's own window can make.
export class RemoteOnlyError extends Error {
  constructor(readonly method: string) {
    super(text('remote.onlyAtServer'))
    this.name = 'RemoteOnlyError'
  }
}

// RPCError is a call the server answered with an error; its message is
// the app's, meant for the user.
export class RPCError extends Error {
  constructor(message: string, readonly code: number) {
    super(message)
    this.name = 'RPCError'
  }
}

// How long the state the app opens with may take before the server is
// taken as unreachable.
const OPEN_DEADLINE_MS = 15_000

export interface Transport {
  // base: the server's address, for its signed links ('' for the page's own).
  base: () => string
  call<T>(method: string, ...params: unknown[]): Promise<T>
  // callWithin: a call that, unanswered after deadlineMs, is taken as not
  // reaching the server.
  callWithin<T>(deadlineMs: number, method: string, ...params: unknown[]): Promise<T>
  subscribe(h: Handlers): () => void
  upload(file: Blob, name: string): Promise<Upload>
  // attach turns attachments into what the server takes (files on this PC
  // uploaded first); absent, they go as they are.
  attach?(refs: AttachmentRef[]): Promise<AttachmentRef[]>
  // canSetUp: this client offers to install the CLIs and sign in to them: a
  // paired phone (decision 0054), and a host's own UNCLI's page (0027).
  canSetUp?: boolean
}

// dispatchEvent hands one of the server's events to its handler; hello
// and anything unknown are the transport's to deal with.
export function dispatchEvent(name: string, data: unknown, h: Handlers): void {
  switch (name) {
    case 'session:event': return h.sessionEvent(data as never)
    case 'session:changed': return h.sessionChanged(data as never)
    case 'session:deleted': return h.sessionDeleted?.(String(data ?? ''))
    case 'page:changed': return h.pageChanged(data as never)
    case 'cli:progress': return h.cliProgress(data as never)
    case 'cli:status': return h.cliStatus(data as never)
    case 'provider:status': return h.providerStatus?.(data as never)
    case 'providers:changed': return h.providersChanged?.(data as never)
    case 'containers:changed': return h.containersChanged?.(data as never)
    case 'preferences:changed': return h.preferencesChanged?.(data as never)
    case 'peer:status': return h.peersChanged?.(data as never)
    case 'remote:pair': return h.pairRequest?.(data as never)
    case 'remote:pair-answered': return h.pairAnswered?.(data as never)
    case 'remote:devices': return h.devicesChanged?.(data as never)
    case 'update:status': return h.updateStatus?.(data as never)
  }
}

export function remoteBackend(tr: Transport): Backend {
  const call = <T>(method: string, ...params: unknown[]) => tr.call<T>(method, ...params)
  const attach = async (refs: AttachmentRef[]) => (tr.attach ? tr.attach(refs) : refs)
  const only = (method: string) => () => Promise.reject(new RemoteOnlyError(method))

  return {
    kind: 'http',
    canSetUp: !!tr.canSetUp,
    subscribe: h => tr.subscribe(h),
    bootstrap: () => tr.callWithin(OPEN_DEADLINE_MS, 'Bootstrap'),
    cliStatus: fresh => (fresh ? call('CLIStatus', fresh) : tr.callWithin(OPEN_DEADLINE_MS, 'CLIStatus', fresh)),
    providerStatus: (pid, fresh) => call('ProviderStatus', pid, fresh),
    cliChannels: () => call('CLIChannels'),
    providerChannels: pid => call('ProviderChannels', pid),
    installCLI: () => call('InstallCLI'),
    // Signing a provider's CLI in, on the server (decisions 0034, 0051).
    // Its link isn't opened here: after an await, a browser takes that for
    // a popup, so the sign-in offers it to click.
    signIn: pid => call<SignInStart>('StartSignIn', pid),
    submitLoginCode: (pid, code) => call<CLIStatus>('FinishSignIn', pid, code),
    signInProgress: pid => call<SignInState>('SignInProgress', pid),
    cancelSignIn: pid => call<void>('StopSignIn', pid),
    setCLIVersion: v => call('SetCLIVersion', v),
    installProvider: pid => call('InstallProvider', pid),
    setProviderVersion: (pid, v) => call('SetProviderVersion', pid, v),
    enablePlugin: (pid, hash) => call('EnablePlugin', pid, hash),
    disablePlugin: pid => call('DisablePlugin', pid),
    reloadPlugins: () => call('ReloadPlugins'),
    pluginHub: refresh => call('PluginHub', refresh),
    installHubPlugin: pid => call('InstallHubPlugin', pid),
    removePlugin: pid => call('RemovePlugin', pid),
    pluginShareURL: pid => call('PluginShareURL', pid),
    pluginReportURL: (pid, works) => call('PluginReportURL', pid, works),
    signInTerminal: only('signInTerminal'), // a window on its screen; this is that in the page:
    startSignInTerminal: (pid, cols, rows) => call('StartSignInTerminal', pid, cols, rows),
    readSignInTerminal: (key, from) => call('ReadSignInTerminal', key, from),
    writeSignInTerminal: (key, text) => call('WriteSignInTerminal', key, text),
    resizeSignInTerminal: (key, cols, rows) => call('ResizeSignInTerminal', key, cols, rows),
    closeSignInTerminal: (key) => call('CloseSignInTerminal', key),
    revealCLI: only('revealCLI'),
    pickFolder: only('pickFolder'),
    createSession: (p, d, m, c, prov, sh, o) => (o?.meta || o?.title || o?.folders?.length || o?.worktree || o?.ownCopy ? call('CreateSessionWith', p, d, m, c, prov, sh, o) : call('CreateSession', p, d, m, c, prov, sh)),
    setShares: (s, sh) => call('SetShares', s, sh),
    pages: s => call('Pages', s),
    // Only a turn with options needs SendWith; Send works with any server.
    send: async (s, text, attachments = [], sendOpts) => {
      const files = await attach(attachments)
      return sendOpts?.context ? call('SendWith', s, text, files, sendOpts) : call('Send', s, text, files)
    },
    interrupt: s => call('Interrupt', s),
    restart: s => call('Restart', s),
    setModel: (s, m) => call('SetModel', s, m),
    toggleModifier: (s, mod, on) => call('ToggleModifier', s, mod, on),
    rename: (s, title) => call('Rename', s, title),
    setSortOrder: (s, o) => call('SetSortOrder', s, o),
    describePaths: async () => [],
    describeAttachments: async () => [],
    search: q => call('Search', q),
    answerApproval: (s, r, d, scope) => call('AnswerApproval', s, r, d, scope ?? ''),
    answerAsk: (s, r, allow, answers, note) => call('AnswerAsk', s, r, allow, answers, note),
    answerElicitation: (s, r, answer, content) => call('AnswerElicitation', s, r, answer, content),
    readView: (s, server, uri) => call('ReadView', s, server, uri),
    callViewTool: (s, server, tool, args) => call('CallViewTool', s, server, tool, args),
    setViewContext: (s, key, server, text) => call('SetViewContext', s, key, server, text),
    viewFrame: async (_s, csp) => absolute(tr.base(), `/l/view-frame?csp=${encodeURIComponent(JSON.stringify(csp ?? {}))}`),
    commands: s => call('Commands', s),
    mcpSignIn: (s, server) => call('MCPSignIn', s, server),
    mcpCallback: (s, server, url) => call('MCPCallback', s, server, url),
    mcpReconnect: (s, server) => call('MCPReconnect', s, server),
    mcpToggle: (s, server, on) => call('MCPToggle', s, server, on),
    queue: async (s, text, attachments = [], opts) => call('Queue', s, text, await attach(attachments), opts ?? {}),
    unqueue: s => call('Unqueue', s),
    sendQueued: s => call('SendQueued', s),
    mcpSignOut: (s, server) => call('MCPSignOut', s, server),
    mcpCancel: (s, server) => call('MCPCancel', s, server),
    setUnattended: (s, on) => call('SetUnattended', s, on),
    setMode: (s, m) => call('SetMode', s, m),
    safeList: s => call('SafeList', s),
    setSafeEntry: (s, e, scope) => call('SetSafeEntry', s, e, scope),
    deleteSafeEntry: (s, e) => call('DeleteSafeEntry', s, e),
    moveSafeEntry: (s, e, scope) => call('MoveSafeEntry', s, e, scope),
    setSafeLabel: (s, e, label) => call('SetSafeLabel', s, e, label),
    markSafe: (s, r, on, scope) => call('MarkSafe', s, r, on, scope),
    teach: (s, c, v, scope) => call('Teach', s, c, v, scope),
    previewClasses: (s, c) => call('PreviewClasses', s, c),
    knownTools: s => call('KnownTools', s),
    explainCommand: (s, c) => call('ExplainCommand', s, c),
    sessionAllowlist: s => call('SessionAllowlist', s),
    clipboardFiles: async () => [],
    remove: (s, o) => (o?.removeWorktree ? call('DeleteWith', s, o) : call('Delete', s)),
    setBookmark: (s, p, on) => call('SetBookmark', s, p, on),
    setPinned: (s, p, on) => call('SetPinned', s, p, on),
    pinned: () => call('Pinned'),
    archive: (s, on) => call('Archive', s, on),
    focus: s => call('Focus', s),
    setPreferences: p => call('SetPreferences', p),
    setSmartBookmark: s => call('SetSmartBookmark', s),
    setDecisionKey: k => call('SetDecisionKey', k),
    hasDecisionKey: () => call('HasDecisionKey'),
    testDecisionModel: () => call('TestDecisionModel'),
    testNotification: () => call('TestNotification'), // on the server's screen
    summarisePage: (s, p, b) => call('SummarisePage', s, p, b),
    pageChanges: (s, p) => call('PageChanges', s, p),
    explainPage: (s, p, o) => call('ExplainPage', s, p, o),
    explainSize: (s, p, o) => call('ExplainSize', s, p, o),
    usage: () => call('Usage'),
    updateStatus: () => call('UpdateStatus'),
    checkForUpdates: () => call('CheckForUpdates'),
    installUpdate: () => call('InstallUpdate'),
    usageReport: q => call('UsageReport', q),
    containers: () => call('Containers'),
    installWSL: only('installWSL'), // Windows asks for administrator rights on its own screen
    stopContainers: () => call('StopContainers'),
    buildContainer: id => call('BuildContainer', id),
    removeContainer: id => call('RemoveContainer', id),
    saveContainer: p => call('SaveContainer', p),
    // A project's containers, imported and built on the server (decision 0033).
    suggestedContainers: f => call('SuggestedContainers', f),
    importContainer: (p, repo, s) => call('ImportContainer', p, repo, s),
    removeContainerConfig: id => call('RemoveContainerConfig', id),
    startContainerSignIn: () => call('StartContainerSignIn'),
    finishContainerSignIn: code => call('FinishContainerSignIn', code),
    cancelContainerSignIn: () => call('CancelContainerSignIn'),
    signOutContainers: () => call('SignOutContainers'),
    signOutGuests: pid => call('SignOutGuests', pid),
    startContainerAccountSignIn: () => call('StartContainerAccountSignIn'),
    finishContainerAccountSignIn: code => call('FinishContainerAccountSignIn', code),
    cancelContainerAccountSignIn: () => call('CancelContainerAccountSignIn'),
    signOutContainerAccount: () => call('SignOutContainerAccount'),
    // The theme file is the server's; a remote client keeps its own look.
    theme: async () => ({ path: '', found: false }),
    openFolder: only('openFolder'),
    openFile: only('openFile'),
    openPath: only('openPath'),
    revealFile: only('revealFile'),
    watchFiles: (s, q) => call('WatchFiles', s, q),
    watchRead: (s, p, since) => call('WatchRead', s, p, since),
    editors: () => call('Editors'),
    transcripts: () => call('Transcripts'),
    importTranscript: (tid, p) => call('ImportTranscript', tid, p),
    artifactFiles: s => call('ArtifactFiles', s),
    readArtifact: (s, r) => call('ReadArtifact', s, r),
    artifactPath: only('artifactPath'),
    openURL: async u => {
      if (/^https?:\/\//.test(u)) window.open(u, '_blank', 'noopener,noreferrer')
    },
    copyText: text => navigator.clipboard.writeText(text),
    remoteStatus: () => call('RemoteStatus'),
    // Off cuts this client off too (decision 0057); on, or on another port,
    // is the server's own window's to do.
    setRemoteAccess: async (on, port) => {
      if (on) throw new RemoteOnlyError('setRemoteAccess')
      await call('TurnOffRemoteAccess')
      return { enabled: false, port, state: 'off' }
    },
    startPairing: () => call('StartPairing'),
    cancelPairing: () => call('CancelPairing'),
    answerPairing: (id, allow) => call('AnswerPairing', id, allow),
    pairedDevices: () => call('PairedDevices'),
    revokeDevice: (id, approved) => call('RevokeDevice', id, !!approved),
    unpair: () => call('Unpair'),
    // The servers the PC is paired with, whose sessions are its window's to
    // show (decisions 0031, 0058).
    remoteServers: () => call('RemoteServers'),
    addRemoteServer: (link, name) => call('AddRemoteServer', link, name),
    cancelAddRemoteServer: () => call('CancelAddRemoteServer'),
    removeRemoteServer: key => call('RemoveRemoteServer', key),
    thisPCName: () => call('ThisPCName'),
    peer: key => {
      throw new Error(`no server ${key} here`)
    },
    listFolder: p => call('ListFolder', p),
    makeFolder: (parent, name) => call('MakeFolder', parent, name),
    folderTemplate: p => call('FolderTemplate', p),
    applyFolderTemplate: (p, values) => call('ApplyFolderTemplate', p, values),
    gitRepo: f => call('GitRepo', f),
    upload: (file, name) => tr.upload(file, name),
    pushKey: () => call('PushKey'),
    pushState: () => call('PushState'),
    pushSubscribe: sub => call('PushSubscribe', sub),
    pushUnsubscribe: () => call('PushUnsubscribe'),
    setPushNotifications: setting => call('SetPushNotifications', setting),
    testPush: () => call('TestPush'),
    artifactLink: async (s, r) => absolute(tr.base(), await call<string>('ArtifactLink', s, r)),
    fileLink: async (s, p) => absolute(tr.base(), await call<string>('FileLink', s, p)),
    uploadLink: async up => absolute(tr.base(), await call<string>('UploadLink', up)),
  }
}


// absolute is a server path as a full URL, to open in the browser. The
// server's paths start at its root, which for a host's own UNCLI is the
// path the host mounted it on (/uncli, say), so they go under base.
export function absolute(base: string, path: string): string {
  const under = path.startsWith('/') ? base.replace(/\/+$/, '') + path : path
  return new URL(under, base && !base.startsWith('/') ? base : globalThis.location?.origin).href
}
