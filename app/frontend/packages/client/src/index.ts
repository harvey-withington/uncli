// @goodegg/uncli-client: UNCLI's client without a UI (decision 0026). The types of
// the API, the Backend interface, the HTTP backend that reaches a UNCLI
// over its remote access server, server-qualified session ids, and the
// ChatClient and SessionStore that hold a server's state for a UI. The
// mock backend is @goodegg/uncli-client/mock.
export type * from './types.js'
export { absolute, httpBackend, mountedBackend, parseSSE, setHostHeaders, RemoteOnlyError, RPCError, type HttpOptions, type SSEFrame } from './http.js'
export { combinedBackend } from './combined.js'
export { peerBackend, type Bridge } from './peer.js'
export { parsePairLink } from './pairlink.js'
export { dispatchEvent, remoteBackend, type Transport } from './remote.js'
export { LOCAL, parseRef, qualify, serverKey, SESSION_FIRST, withServer, type SessionRef } from './identity.js'
export { letInBy } from './devices.js'
export { dayKey, startOfDay } from './days.js'
export { SECTION_KINDS, type SectionKind } from './sections.js'
export { CLIENT_TEXT, setClientText, type ClientTextKey, type Translate } from './text.js'
export { namesOf, providerOf, type ProviderNames } from './providers.js'
export { orderAt, type Ordered } from './reorder.js'
export { ChatClient, chatClient } from './chat/client.js'
export { SessionStore, type SessionSnapshot } from './chat/session.js'
export {
  EMPTY_SESSION, INITIAL_STATE, connectedNow, displayAnswer, sortSessions,
  type ClientState, type Live, type Notice, type SessionData,
} from './chat/state.js'
