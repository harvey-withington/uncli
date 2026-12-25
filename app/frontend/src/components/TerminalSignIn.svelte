<script lang="ts">
  import { onMount } from 'svelte'
  import Icon from '@goodegg/uncli-chat/components/Icon.svelte'
  import Modal from '@goodegg/uncli-chat/components/Modal.svelte'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { atServer } from '@goodegg/uncli-chat/lib/remoteonly'
  import { useShell } from '@goodegg/uncli-chat/lib/shell.svelte'
  import { RPCError } from '@goodegg/uncli-client'
  import { useApp } from '../lib/context'
  import { openTerminalScreen, type TerminalScreen } from '../lib/terminalscreen'

  // A CLI that signs in only in a terminal, signed in away from its PC's
  // screen (decision 0056): the CLI runs on the PC, and its terminal is
  // drawn and typed in here. A phone's keyboard has no arrows, Esc or Tab,
  // so they're buttons, and what's typed or pasted can go in a box first. A
  // link the CLI shows gets a button, since it can't be tapped whole.
  interface Props {
    provider: string // its id, or its sign-in for containers' (lib/containers inContainers)
    cli: string // its name
    onclose: () => void
  }
  let { provider, cli, onclose }: Props = $props()
  const app = useApp()
  const shell = useShell()

  let host: HTMLElement | undefined = $state()
  let screen: TerminalScreen | null = null
  let key = ''
  let gone = false
  let status = $state<'starting' | 'open' | 'away' | 'ended'>('starting')
  let error = $state('')
  let links = $state<string[]>([])
  let line = $state('')

  const KEYS = [
    { id: 'up', icon: 'arrow-up', send: '\x1b[A' },
    { id: 'down', icon: 'arrow-down', send: '\x1b[B' },
    { id: 'left', icon: 'arrow-left', send: '\x1b[D' },
    { id: 'right', icon: 'arrow-right', send: '\x1b[C' },
    { id: 'enter', text: 'Enter', send: '\r' },
    { id: 'space', text: 'Space', send: ' ' },
    { id: 'tab', text: 'Tab', send: '\t' },
    { id: 'esc', text: 'Esc', send: '\x1b' },
    { id: 'interrupt', text: 'Ctrl+C', send: '\x03' },
  ] as const
  const RETRY_MS = 2000

  const clean = (e: unknown) => String(e).replace(/^(RPC)?Error:\s*/, '')
  const bytes = (b64: string) => Uint8Array.from(atob(b64), c => c.charCodeAt(0))

  // Keys go one after another, so they arrive as typed.
  let typing = Promise.resolve()
  function type(text: string) {
    if (!key || status === 'ended') return
    typing = typing.then(() => app.backend.writeSignInTerminal(key, text)).catch(e => shell.toast(clean(e), 'error'))
  }

  function sendLine() {
    if (line) type(line)
    line = ''
  }

  // Reads until the CLI ends. A phone that was away reads on from where it
  // was.
  async function follow(s: TerminalScreen) {
    let from = 0
    while (!gone) {
      try {
        const o = await app.backend.readSignInTerminal(key, from)
        if (gone) return
        status = 'open'
        if (o.reset) s.reset()
        if (o.data) s.write(bytes(o.data))
        from = o.next
        if (o.ended) {
          status = 'ended'
          return
        }
      } catch (e) {
        if (gone) return
        // Out of reach for now, unless UNCLI itself said it's over.
        if (atServer(app.backend) || (e instanceof RPCError && e.code < 0)) {
          status = 'ended'
          error = clean(e)
          return
        }
        status = 'away'
        await new Promise(r => setTimeout(r, RETRY_MS))
      }
    }
  }

  async function start() {
    try {
      const s = await openTerminalScreen(host!, {
        label: t('terminal.label', { cli }),
        onkeys: type,
        onsize: (cols, rows) => { if (key) void app.backend.resizeSignInTerminal(key, cols, rows).catch(() => {}) }, // the next resize puts it right
        onchange: () => (links = screen?.links() ?? []),
      })
      if (gone) return s.dispose()
      screen = s
      const { cols, rows } = s.size()
      const k = await app.backend.startSignInTerminal(provider, cols, rows)
      if (gone) return void app.backend.closeSignInTerminal(k).catch(() => {})
      key = k
      await follow(s)
    } catch (e) {
      status = 'ended'
      error = clean(e)
    }
  }

  onMount(() => {
    void start()
    return () => {
      gone = true
      screen?.dispose()
      if (key) void app.backend.closeSignInTerminal(key).catch(() => {}) // the PC ends it by itself in a while
    }
  })
</script>

<Modal title={t('terminal.title', { cli })} width={760} {onclose}>
  <p class="muted">{t('terminal.note', { cli })}</p>
  <div class="screen" bind:this={host}></div>
  {#if status !== 'open' || error}
    <p class="muted" class:err={!!error} role={error ? 'alert' : 'status'}>
      {#if status !== 'ended'}<Icon name="loader" spin size={13} />{/if}
      {error || t(`terminal.${status}`, { cli })}
    </p>
  {/if}
  {#each links.slice(0, 2) as link (link)}
    <div class="row">
      <button class="btn small primary link" onclick={() => app.backend.openURL(link)} title={link}><Icon name="external-link" size={13} /><span>{t('terminal.openLink', { link: link.replace(/^https?:\/\//, '') })}</span></button>
      <button class="btn small ghost icon" onclick={() => app.backend.copyText(link)} aria-label={t('terminal.copyLink')} title={t('terminal.copyLink')}><Icon name="copy" size={13} /></button>
    </div>
  {/each}
  {#if status !== 'ended'}
    <form class="row" onsubmit={e => { e.preventDefault(); sendLine() }}>
      <input class="input" bind:value={line} placeholder={t('terminal.type')} aria-label={t('terminal.type')} autocomplete="off" autocapitalize="off" spellcheck="false" />
      <button class="btn small" type="submit" disabled={!line}>{t('terminal.send')}</button>
    </form>
    <div class="keys" role="group" aria-label={t('terminal.keys')}>
      {#each KEYS as k (k.id)}
        <button class="btn small" onclick={() => type(k.send)} aria-label={t(`terminal.key.${k.id}`)}>{#if 'icon' in k}<Icon name={k.icon} size={14} />{:else}{k.text}{/if}</button>
      {/each}
    </div>
  {/if}
  {#snippet footer()}
    <button class="btn" class:primary={status === 'ended'} onclick={onclose}>{t('common.close')}</button>
  {/snippet}
</Modal>

<style>
  .muted {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    margin: 0 0 var(--space-2);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .err {
    color: var(--danger);
  }
  .screen {
    height: min(360px, 40dvh);
    margin-bottom: var(--space-2);
    padding: var(--space-2);
    overflow: hidden;
    border: 1px solid var(--border);
    border-radius: var(--radius-sm);
    background: var(--surface-2);
  }
  .screen:focus-within {
    border-color: var(--accent);
  }
  .row {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    margin-bottom: var(--space-2);
  }
  .row .input {
    flex: 1;
    min-width: 0;
    min-height: 40px;
    font-size: 16px; /* no zoom on focus */
  }
  .link {
    flex: 0 1 auto;
    min-width: 0;
  }
  .link span {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .keys {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-1);
  }
  .btn {
    min-height: 40px;
  }
  .keys .btn {
    min-width: 40px;
    justify-content: center;
  }
</style>
