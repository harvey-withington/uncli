# @goodegg/uncli-chat

UNCLI's chat as standard custom elements, `<uncli-chat>` and
`<uncli-session-list>`, so any web app can show an AI coding CLI's
conversation: sessions, pages, approvals and artifacts. It's the same chat
[UNCLI](https://github.com/harvey-withington/uncli) shows in its own app.
It works in any stack.

The elements talk to a UNCLI core that your server runs privately, either
in your Go program or as the `uncli-core` program (from UNCLI's releases)
beside any other server. **Alpha**, and Windows only, like UNCLI.

```
npm install @goodegg/uncli-chat
```

```ts
import '@goodegg/uncli-chat/element' // registers the elements
```

```html
<uncli-chat src="/uncli"></uncli-chat>
```

`src` is the path your server forwards to its UNCLI core. To try the
element without one, give it the mock backend from
[`@goodegg/uncli-client`](https://www.npmjs.com/package/@goodegg/uncli-client):

```ts
import { mockBackend } from '@goodegg/uncli-client/mock'
document.querySelector('uncli-chat')!.backend = mockBackend()
```

What's in the package:

- **`@goodegg/uncli-chat/element`**: the elements, built into one ES module with their
  TypeScript types. This is the part for most hosts.
- **The Svelte components as source** (`@goodegg/uncli-chat/components/…`), for
  Svelte 5 apps built with Vite.

Running the core, the elements' attributes, events, slots, theming and
host hooks are in
[Embedding UNCLI](https://github.com/harvey-withington/uncli/blob/main/docs/EMBEDDING.md).

MIT licensed.
