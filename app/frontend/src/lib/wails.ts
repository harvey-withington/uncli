import { peerBackend, withServer, type Backend, type Bridge, type Handlers, type PeerState } from '@goodegg/uncli-client'

// The Wails runtime injects window.go (bound methods) and window.runtime
// (events, clipboard). We call them directly rather than through generated
// bindings so the TypeScript types stay ours.
type Bound = Record<string, (...args: unknown[]) => Promise<unknown>>

interface WailsWindow {
  go?: { bridge?: { App?: Bound } }
  runtime?: {
    EventsOn(name: string, cb: (data: unknown) => void): () => void
    OnFileDrop?(cb: (x: number, y: number, paths: string[]) => void, useDropTarget: boolean): void
    ClipboardSetText(text: string): Promise<boolean>
  }
}

const w = (): WailsWindow => window as unknown as WailsWindow

export function hasWails(): boolean {
  return !!w().go?.bridge?.App
}

function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const fn = w().go?.bridge?.App?.[method]
  if (!fn) return Promise.reject(new Error(`bridge method ${method} missing`))
  return fn(...args) as Promise<T>
}

// bridge is the bound methods and events, for the paired servers' backends.
const bridge: Bridge = {
  call,
  on: (name, cb) => w().runtime?.EventsOn(name, cb) ?? (() => {}),
}

export function wailsBackend(): Backend {
  // The paired servers' addresses, for their signed links; kept current by
  // peer:status.
  const bases: Record<string, string> = {}
  const known = (l: PeerState[]) => l.forEach(p => { bases[p.key] = p.url })
  bridge.on('peer:status', d => known(d as PeerState[]))
  const peers: Record<string, Backend> = {}
  const self: Backend = {
    kind: 'wails',
    subscribe(h: Handlers) {
      const rt = w().runtime
      if (!rt) return () => {}
      const offs = [
        rt.EventsOn('session:event', d => h.sessionEvent(d as never)),
        rt.EventsOn('session:changed', d => h.sessionChanged(d as never)),
        rt.EventsOn('session:deleted', d => h.sessionDeleted?.(String(d ?? ''))),
        rt.EventsOn('page:changed', d => h.pageChanged(d as never)),
        rt.EventsOn('cli:progress', d => h.cliProgress(d as never)),
        rt.EventsOn('cli:status', d => h.cliStatus(d as never)),
        rt.EventsOn('provider:status', d => h.providerStatus?.(d as never)),
        rt.EventsOn('providers:changed', d => h.providersChanged?.(d as never)),
        rt.EventsOn('preferences:changed', d => h.preferencesChanged?.(d as never)),
        rt.EventsOn('containers:changed', d => h.containersChanged?.(d as never)),
        rt.EventsOn('notify:open', d => h.notifyOpen?.(String(d ?? ''))),
        rt.EventsOn('remote:status', d => h.remoteStatus?.(d as never)),
        rt.EventsOn('remote:pair', d => h.pairRequest?.(d as never)),
        rt.EventsOn('remote:pair-answered', d => h.pairAnswered?.(String(d ?? ''))),
        rt.EventsOn('remote:devices', d => h.devicesChanged?.(d as never)),
        rt.EventsOn('update:status', d => h.updateStatus?.(d as never)),
        rt.EventsOn('peer:status', d => h.peersChanged?.(d as never)),
      ]
      return () => offs.forEach(off => off())
    },
    bootstrap: () => call('Bootstrap'),
    cliStatus: fresh => call('CLIStatus', fresh),
    installCLI: () => call('InstallCLI'),
    signIn: id => call('StartSignIn', id),
    submitLoginCode: (id, code) => call('FinishSignIn', id, code),
    signInProgress: id => call('SignInProgress', id),
    cancelSignIn: id => call('StopSignIn', id),
    setCLIVersion: v => call('SetCLIVersion', v),
    cliChannels: () => call('CLIChannels'),
    providerStatus: (id, fresh) => call('ProviderStatus', id, fresh),
    installProvider: id => call('InstallProvider', id),
    setProviderVersion: (id, v) => call('SetProviderVersion', id, v),
    providerChannels: id => call('ProviderChannels', id),
    enablePlugin: (id, hash) => call('EnablePlugin', id, hash),
    signInTerminal: id => call('SignInTerminal', id),
    startSignInTerminal: (id, cols, rows) => call('StartSignInTerminal', id, cols, rows),
    readSignInTerminal: (key, from) => call('ReadSignInTerminal', key, from),
    writeSignInTerminal: (key, text) => call('WriteSignInTerminal', key, text),
    resizeSignInTerminal: (key, cols, rows) => call('ResizeSignInTerminal', key, cols, rows),
    closeSignInTerminal: (key) => call('CloseSignInTerminal', key),
    revealCLI: id => call('RevealCLI', id),
    disablePlugin: id => call('DisablePlugin', id),
    reloadPlugins: () => call('ReloadPlugins'),
    pluginHub: refresh => call('PluginHub', refresh),
    installHubPlugin: id => call('InstallHubPlugin', id),
    removePlugin: id => call('RemovePlugin', id),
    pluginShareURL: id => call('PluginShareURL', id),
    pluginReportURL: (id, works) => call('PluginReportURL', id, works),
    pickFolder: title => call('PickFolder', title),
    createSession: (p, d, m, c, prov, sh, o) => (o && Object.keys(o).length ? call('CreateSessionWith', p, d, m, c, prov, sh, o) : call('CreateSession', p, d, m, c, prov, sh)),
    setShares: (id, sh) => call('SetShares', id, sh),
    pages: id => call('Pages', id),
    send: (id, text, attachments = [], opts) => (opts?.context ? call('SendWith', id, text, attachments, opts) : call('Send', id, text, attachments)),
    interrupt: id => call('Interrupt', id),
    restart: id => call('Restart', id),
    setModel: (id, m) => call('SetModel', id, m),
    toggleModifier: (id, mod, on) => call('ToggleModifier', id, mod, on),
    rename: (id, t) => call('Rename', id, t),
    setSortOrder: (id, o) => call('SetSortOrder', id, o),
    describePaths: p => call('DescribePaths', p),
    describeAttachments: p => call('DescribeAttachments', p),
    search: q => call('Search', q),
    answerApproval: (s, r, d, scope) => call('AnswerApproval', s, r, d, scope ?? ''),
    answerAsk: (s, r, allow, answers, note) => call('AnswerAsk', s, r, allow, answers, note),
    answerElicitation: (s, r, answer, content) => call('AnswerElicitation', s, r, answer, content),
    readView: (s, server, uri) => call('ReadView', s, server, uri),
    callViewTool: (s, server, tool, args) => call('CallViewTool', s, server, tool, args),
    setViewContext: (s, key, server, text) => call('SetViewContext', s, key, server, text),
    viewFrame: async () => '', // the window has no policy of its own: frames are built in the page
    commands: id => call('Commands', id),
    mcpSignIn: (s, server) => call('MCPSignIn', s, server),
    mcpCallback: (s, server, url) => call('MCPCallback', s, server, url),
    mcpReconnect: (s, server) => call('MCPReconnect', s, server),
    mcpToggle: (s, server, on) => call('MCPToggle', s, server, on),
    queue: (s, text, attachments = [], opts) => call('Queue', s, text, attachments, opts ?? {}),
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
    clipboardFiles: () => call('ClipboardFiles'),
    remove: (id, o) => (o?.removeWorktree ? call('DeleteWith', id, o) : call('Delete', id)),
    setBookmark: (s, p, on) => call('SetBookmark', s, p, on),
    setPinned: (s, p, on) => call('SetPinned', s, p, on),
    pinned: () => call('Pinned'),
    archive: (s, on) => call('Archive', s, on),
    focus: id => call('Focus', id),
    setPreferences: p => call('SetPreferences', p),
    setSmartBookmark: s => call('SetSmartBookmark', s),
    setDecisionKey: k => call('SetDecisionKey', k),
    hasDecisionKey: () => call('HasDecisionKey'),
    testDecisionModel: () => call('TestDecisionModel'),
    testNotification: () => call('TestNotification'),
    remoteStatus: () => call('RemoteStatus'),
    updateStatus: () => call('UpdateStatus'),
    checkForUpdates: () => call('CheckForUpdates'),
    installUpdate: () => call('InstallUpdate'),
    setRemoteAccess: (on, port) => call('SetRemoteAccess', on, port),
    startPairing: () => call('StartPairing'),
    cancelPairing: () => call('CancelPairing'),
    answerPairing: (id, allow) => call('AnswerPairing', id, allow),
    pairedDevices: () => call('PairedDevices'),
    revokeDevice: (id, approved) => call('RevokeDevice', id, !!approved),
    remoteServers: async () => {
      const l = await call<PeerState[]>('RemoteServers')
      known(l)
      return l
    },
    addRemoteServer: (link, name) => call('AddRemoteServer', link, name),
    cancelAddRemoteServer: () => call('CancelAddRemoteServer'),
    removeRemoteServer: key => call('RemoveRemoteServer', key),
    thisPCName: () => call('ThisPCName'),
    // Links and the clipboard are this PC's, whichever server a session is on.
    peer: key => (peers[key] ??= withServer({ ...peerBackend(bridge, key, () => bases[key] ?? ''), openURL: self.openURL, copyText: self.copyText }, key)),
    listFolder: p => call('ListFolder', p),
    makeFolder: (parent, name) => call('MakeFolder', parent, name),
    folderTemplate: p => call('FolderTemplate', p),
    applyFolderTemplate: (p, values) => call('ApplyFolderTemplate', p, values),
    gitRepo: f => call('GitRepo', f),
    // Files are this PC's: attached by path, and shown in the window itself.
    upload: () => Promise.reject(new Error('uploads are for remote clients')),
    artifactLink: (s, ref) => call('ArtifactLink', s, ref),
    uploadLink: () => Promise.reject(new Error('links are for remote clients')),
    fileLink: (s, p) => call('FileLink', s, p),
    // The window notifies through the desktop; push is for remote clients.
    pushKey: () => Promise.reject(new Error('push is for remote clients')),
    pushState: async () => ({ subscribed: false, setting: 'off' }),
    pushSubscribe: () => Promise.reject(new Error('push is for remote clients')),
    pushUnsubscribe: async () => {},
    setPushNotifications: () => Promise.reject(new Error('push is for remote clients')),
    testPush: () => Promise.reject(new Error('push is for remote clients')),
    summarisePage: (s, p, b) => call('SummarisePage', s, p, b),
    pageChanges: (s, p) => call('PageChanges', s, p),
    explainPage: (s, p, o) => call('ExplainPage', s, p, o),
    explainSize: (s, p, o) => call('ExplainSize', s, p, o),
    usage: () => call('Usage'),
    usageReport: q => call('UsageReport', q),
    containers: () => call('Containers'),
    installWSL: () => call('InstallWSL'),
    stopContainers: () => call('StopContainers'),
    buildContainer: id => call('BuildContainer', id),
    removeContainer: id => call('RemoveContainer', id),
    saveContainer: p => call('SaveContainer', p),
    suggestedContainers: folder => call('SuggestedContainers', folder),
    importContainer: (p, repo, suggestion) => call('ImportContainer', p, repo, suggestion),
    removeContainerConfig: id => call('RemoveContainerConfig', id),
    startContainerSignIn: () => call('StartContainerSignIn'),
    finishContainerSignIn: code => call('FinishContainerSignIn', code),
    cancelContainerSignIn: () => call('CancelContainerSignIn'),
    signOutContainers: () => call('SignOutContainers'),
    signOutGuests: id => call('SignOutGuests', id),
    startContainerAccountSignIn: () => call('StartContainerAccountSignIn'),
    finishContainerAccountSignIn: code => call('FinishContainerAccountSignIn', code),
    cancelContainerAccountSignIn: () => call('CancelContainerAccountSignIn'),
    signOutContainerAccount: () => call('SignOutContainerAccount'),
    theme: () => call('Theme'),
    openFolder: p => call('OpenFolder', p),
    openFile: (s, p, l) => call('OpenFile', s, p, l),
    openPath: (s, p, l) => call('OpenPath', s, p, l),
    revealFile: p => call('RevealFile', p),
    watchFiles: (s, q) => call('WatchFiles', s, q),
    watchRead: (s, p, since) => call('WatchRead', s, p, since),
    editors: () => call('Editors'),
    transcripts: () => call('Transcripts'),
    importTranscript: (id, p) => call('ImportTranscript', id, p),
    artifactFiles: s => call('ArtifactFiles', s),
    readArtifact: (s, r) => call('ReadArtifact', s, r),
    artifactPath: (s, p) => call('ArtifactPath', s, p),
    openURL: u => call('OpenURL', u),
    // The WebView's own clipboard first; the native one if that's refused.
    async copyText(text) {
      try {
        await navigator.clipboard.writeText(text)
        return
      } catch (first) {
        const rt = w().runtime
        if (!rt) throw first
        await rt.ClipboardSetText(text)
      }
    },
  }
  return self
}
