# @goodegg/uncli-client

The client underneath [UNCLI](https://github.com/harvey-withington/uncli)'s
chat, with no UI and no framework. It has the API's types, the `Backend`
interface, the HTTP backend that talks to a UNCLI core, and a mock backend
with canned sessions for trying things out and for tests. **Alpha.**

```
npm install @goodegg/uncli-client
```

```ts
import { mountedBackend, chatClient } from '@goodegg/uncli-client'
import { mockBackend } from '@goodegg/uncli-client/mock'

const backend = mountedBackend('/uncli') // your server's path to its UNCLI core
const client = chatClient(backend)
```

Most hosts don't need this package directly:
[`@goodegg/uncli-chat`](https://www.npmjs.com/package/@goodegg/uncli-chat)'s
elements bring their own copy, and a page using them imports `chatClient`
and `mountedBackend` from `@goodegg/uncli-chat/element` instead, so it
shares the elements' connection. You need this package for the mock, or to
drive UNCLI from code with no elements.

The package is ES modules with TypeScript types, for bundlers (Vite,
webpack, esbuild).
[Embedding UNCLI](https://github.com/harvey-withington/uncli/blob/main/docs/EMBEDDING.md)
covers the rest.

MIT licensed.
