<script lang="ts">
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { httpBackend, serverKey, withServer, type Backend } from '@goodegg/uncli-chat/lib/api'
  import MobileShell from './MobileShell.svelte'
  import PairScreen from './PairScreen.svelte'
  import UnlockDialog from './UnlockDialog.svelte'
  import type { Unlocking } from '@goodegg/uncli-chat/lib/api'
  import { loadDeviceName, loadToken, pairCodeFromHash, saveNickname, saveToken, type Paired } from './pairing'

  // The phone app UNCLI serves at /m/ (decision 0021). Not paired (or
  // revoked), it pairs: with the code from the server's QR code, or with
  // how to get one. Paired, it's the session list and sessions of this
  // server, through the HTTP backend, keyed as this server's.

  interface Props {
    // A backend to use instead of the server (tests and the mock preview).
    backend?: Backend
  }

  let { backend: given }: Props = $props()
  const server = serverKey(location.origin)
  let token = $state(loadToken())
  let code = $state(pairCodeFromHash(location.hash))
  // A pairing link opened in a tab already showing the app changes only
  // the fragment: take its code too.
  $effect(() => {
    const onhash = () => {
      const c = pairCodeFromHash(location.hash)
      if (c) code = c
    }
    addEventListener('hashchange', onhash)
    return () => removeEventListener('hashchange', onhash)
  })
  let revoked = $state(false)

  function paired(p: Paired) {
    saveToken(p.token)
    history.replaceState(null, '', location.pathname)
    code = ''
    revoked = false
    token = p.token
  }

  function forget(wasRevoked: boolean) {
    saveToken(null)
    saveNickname('')
    revoked = wasRevoked
    token = null
  }

  // unpair takes this phone off the PC's list, where that can be reached
  // now, and forgets the pairing here either way.
  const UNPAIR_MS = 3_000
  async function unpair() {
    try {
      await Promise.race([backend?.unpair?.(), new Promise(done => setTimeout(done, UNPAIR_MS))])
    } catch {
      // Off, or an older UNCLI: it lists this phone until it's revoked there.
    }
    forget(false)
  }

  // A change that needs this phone unlocked (decision 0057): the dialog
  // asks, and the call waiting for it goes on, or fails if it's put away.
  let unlocking = $state.raw<{ u: Unlocking; settle: (e?: Error) => void } | null>(null)
  function unlock(u: Unlocking): Promise<void> {
    return new Promise((resolve, reject) => {
      unlocking = { u, settle: e => { unlocking = null; if (e) reject(e); else resolve() } }
    })
  }

  const backend = $derived.by(() => {
    if (given) return given
    if (!token) return null
    return withServer(httpBackend({ base: '', token: () => token, unauthorized: () => forget(true), setup: true, unlock }), server)
  })
</script>

{#if backend && !code}
  {#key backend}
    <MobileShell {backend} {server} deviceName={loadDeviceName()} onforget={unpair} />
  {/key}
{:else}
  <PairScreen {code} {server} {revoked} onpaired={paired} oncode={c => (code = c)} />
{/if}
{#if unlocking}
  <UnlockDialog unlocking={unlocking.u} onunlocked={() => unlocking?.settle()} oncancel={() => unlocking?.settle(new Error(t('remote.notUnlocked')))} />
{/if}
