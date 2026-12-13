import { resolve } from 'node:path'
import type { Alias } from 'vite'

// UNCLI's own packages, from their source (decision 0026): the app, the
// phone app, the element build, the sample and the tests all read them as
// written, while a host gets what the packages publish (the client built
// into its dist, the element built into the chat's).
export const packageAliases: Alias[] = [
  { find: /^@goodegg\/uncli-client$/, replacement: resolve(__dirname, 'packages/client/src/index.ts') },
  { find: /^@goodegg\/uncli-client\/mock$/, replacement: resolve(__dirname, 'packages/client/src/mock/index.ts') },
  { find: '@goodegg/uncli-chat', replacement: resolve(__dirname, 'packages/chat/src') },
]
