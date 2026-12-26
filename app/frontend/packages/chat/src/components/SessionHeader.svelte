<script lang="ts">
  import type { SessionView } from '../lib/api'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import { attentionCount } from '../lib/attention'
  import { modeOf } from '../lib/approvals'
  import { signInFailed } from '../lib/signin'
  import { useShell } from '../lib/shell.svelte'
  import { confirmDelete } from '../lib/deletesession'
  import { tintStyle } from '../lib/tint'
  import ActivityBadge from './ActivityBadge.svelte'
  import BackgroundBadge from './BackgroundBadge.svelte'
  import GitBranch from './GitBranch.svelte'
  import Icon from './Icon.svelte'
  import McpServers from './McpServers.svelte'
  import MessageStamp from './MessageStamp.svelte'
  import ModeSwitch from './ModeSwitch.svelte'
  import RemoteButton from './RemoteButton.svelte'
  import SessionStatus from './SessionStatus.svelte'
  import SessionTitle from './SessionTitle.svelte'
  import SharesNote from './SharesNote.svelte'
  import Toolbar from './Toolbar.svelte'

  // A session's header, in the desktop's layout or the compact one (the
  // phone's, and an embedded chat's when narrow). Both have the type's
  // icon, the title and what it's doing, the toolbar with the prompt level
  // and Unattended, the session's status and error under it, and the
  // host's header-extra slot when embedded.
  // - The desktop: the session's actions on the title's line, the folder
  //   under it, and the toolbar always shown; it collapses to two lines.
  // - Compact: Back (where there's somewhere to go back to), and the toolbar
  //   and Restart folded away under Options.

  interface Props {
    session: SessionView
    compact?: boolean
    onback?: () => void
  }

  let { session, compact = false, onback }: Props = $props()
  const chat = useChat()
  const shell = useShell()
  const names = $derived(chat.namesFor(session.adapter))
  const profile = $derived(chat.boot?.profiles.find(p => p.id === session.profileId))
  // A session in a container says which (decision 0011).
  const place = $derived(session.runtimeRef ? ` · ${t(session.ownCopy ? 'session.inOwnCopy' : 'session.inContainer', { label: chat.containers?.containers.find(c => c.id === session.runtimeRef)?.label ?? session.runtimeRef })}` : '')
  // The folders it was given beside its own: how many, and
  // which on hover.
  const folders = $derived(session.folders ?? [])
  // A session in a git worktree UNCLI made says which repository it's of.
  const tree = $derived(session.worktree ? ` · ${t('session.worktreeOf', { repo: session.worktree.repo })}` : '')
  const more = $derived(folders.length ? ` · ${t(folders.length === 1 ? 'session.moreFolder' : 'session.moreFolders', { n: folders.length })}` : '')
  const paths = $derived([session.workdir, ...folders.map(f => `${f.path} (${t(f.access === 'rw' ? 'folders.readWrite' : 'folders.readOnly')})`)].join('\n'))
  // The session's error, unless its last page says it already: a failed
  // sign-in shows there with Sign in again, so it isn't said twice.
  const last = $derived(chat.pages[session.id]?.at(-1))
  const failed = $derived(!!session.error && session.state === 'error' && !(last && signInFailed(last)))
  // The status line goes when the header (desktop) or the question
  // (compact) is collapsed; an error still shows.
  // What runs in the background then shows beside the activity badge.
  const quiet = $derived(compact ? chat.questionCompact : chat.headerCompact)
  // The compact header's Options, kept by the chat so a remount (the
  // layout switching with the width, a host mounting the chat again)
  // leaves them as they were.
  const options = $derived(chat.optionsOpen)
  // The side panel's button, when the session has any tabs (an embedding
  // host may list none): named for its tabs in the app, plainly when embedded.
  const panelTabs = $derived(chat.tabsFor(session.id).length > 0)
  const panelLabel = $derived(t(chat.embedded ? 'panel.toggle' : chat.hasArtifacts(session.id) ? 'panel.toggleBoth' : 'outline.toggle'))
  // A dot on what opens a folded header when something in it wants the
  // user (lib/attention.ts).
  const attention = $derived(attentionCount(session) + chat.reviewsOf(session.id).length)
  const attentionLabel = (what: string) => (attention === 0 ? what : attention === 1 ? t('header.attentionOne', { what }) : t('header.attentionMany', { what, n: attention }))
  // The prompt level and Unattended live in the toolbar, whose buttons say
  // what each does (their tooltips). On the phone the toolbar is in Options,
  // folded away, so the risky ones still show, as marks on the Options
  // button: Never (zap), Unattended (coffee); open, Options says what the
  // level does in words. (The desktop's collapsed header keeps the toolbar.)
  const mode = $derived(modeOf(session))
  const marks = $derived(
    [mode === 'never' && { icon: 'zap', text: t('mode.never.on', names) }, session.unattended && { icon: 'coffee', text: t('unattended.on', names) }].filter(m => !!m),
  )
  const withMarks = (what: string) => [what, ...marks.map(m => m.text)].join(' ')

  // In a host's page, with no session list to delete it from: Delete chat
  // here, confirmed, and the host told (it may keep its own record).
  async function removeChat() {
    const opts = await confirmDelete(shell, session)
    if (!opts) return
    // Taken now: once it's deleted, this header (and its session) goes.
    const id = session.id
    const told = chat.deleted
    try {
      await chat.remove(id, opts)
      told?.(id)
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }

  // Unattended: rules still apply, but anything that would wait for the
  // user is declined, and the agent is told the user is away.
  async function toggleUnattended() {
    try {
      chat.upsertSession(await chat.backend.setUnattended(session.id, !session.unattended))
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
</script>

{#snippet markIcons()}
  {#if marks.length}
    <span class="marks" aria-hidden="true">{#each marks as m (m.icon)}<Icon name={m.icon} size={10} />{/each}</span>
  {/if}
{/snippet}

{#snippet toolbar()}
  <Toolbar {session}>
    {#snippet end()}
      <ModeSwitch {session} />
      <button class="btn ghost small away" class:on={session.unattended} onclick={toggleUnattended} aria-pressed={!!session.unattended} title={t('unattended.hint', names)}>
        <Icon name="coffee" size={15} />{t('unattended.label')}
      </button>
    {/snippet}
  </Toolbar>
{/snippet}

{#snippet notes()}
  {#if !quiet || failed}
    <div class="notes" class:desk={!compact}>
      {#if !quiet}<SessionStatus {session} />{/if}
      {#if failed}<p class="err" role="alert"><Icon name="triangle-alert" size={14} />{session.error}</p>
        {#if session.signInFailed && chat.openSettings}
          {@const open = chat.openSettings}
          <button class="btn small signin" onclick={() => open(`provider-${session.adapter}`)}><Icon name="log-in" size={13} />{t('signinFailed.openSettings')}</button>
        {/if}
      {/if}
    </div>
  {/if}
{/snippet}

{#snippet extra()}
  <!-- An embedding host's own controls (decision 0026). -->
  {#if chat.embedded}<svelte:element this={'slot'} name="header-extra" />{/if}
{/snippet}

{#snippet hostStart()}
  <!-- An embedding host's own controls at the start and end of the
       header's top line (its close button, say), so its header and UNCLI's
       can be one. -->
  {#if chat.embedded}<svelte:element this={'slot'} name="header-start" />{/if}
{/snippet}

{#snippet hostEnd()}
  {#if chat.embedded}<svelte:element this={'slot'} name="header-end" />{/if}
{/snippet}

{#snippet chatActions(labelled: boolean)}
  <!-- In a host's page, where there may be no session list: words in the
       compact Options, where there's room; icons on the desktop's title line. -->
  {#if chat.newChat}
    {@const start = chat.newChat}
    <button class="btn ghost small" class:icon={!labelled} onclick={() => start()} aria-label={t('chat.new')} title={t('chat.new')}><Icon name="plus" size={labelled ? 15 : 16} />{#if labelled}{t('chat.new')}{/if}</button>
  {/if}
  {#if chat.deleted}
    <button class="btn ghost small" class:icon={!labelled} onclick={removeChat} aria-label={t('chat.delete')} title={t('chat.delete')}><Icon name="trash" size={labelled ? 15 : 16} />{#if labelled}{t('chat.delete')}{/if}</button>
  {/if}
{/snippet}

{#if compact}
  <!-- One panel down to the page's question bar, which sits flush under it. -->
  <div class="head" part="header">
    <header class="bar">
      {@render hostStart()}
      <!-- Pressing Back leaves the focus where it is: a rename box losing it
           would save, where Back cancels (lib/backguard.ts). -->
      {#if onback}<button class="btn ghost icon touch" onmousedown={e => e.preventDefault()} onclick={onback} aria-label={t('mobile.back')} title={t('mobile.back')}><Icon name="arrow-left" /></button>{/if}
      <span class="mode" style={tintStyle(profile?.hue)}><Icon name={profile?.icon ?? 'message-circle'} size={15} /></span>
      <div class="title">
        <h1><SessionTitle {session} /></h1>
        <ActivityBadge state={session.state} />
        {#if quiet}<BackgroundBadge {session} />{/if}
        <div class="under"><MessageStamp at={session.lastMessageAt} /><GitBranch git={session.git} short /></div>
      </div>
      {#if options}
        <!-- Open, Options shows every icon the desktop's title line has, each
             with its own warning: the MCP servers (whose dot the Options
             button carried while closed); the safe list is in the options. -->
        <McpServers {session} />
      {/if}
      <button class="btn ghost icon touch tight dotted" onclick={() => chat.setOptionsOpen(!options)} aria-expanded={options} aria-label={options ? t('mobile.options') : withMarks(attentionLabel(t('mobile.options')))} title={options ? t('mobile.options') : withMarks(attentionLabel(t('mobile.options')))}><Icon name="sliders-horizontal" />{#if !options && attention}<span class="dot" aria-hidden="true"></span>{/if}{#if !options}{@render markIcons()}{/if}</button>
      {#if chat.openSettings}
        {@const open = chat.openSettings}
        <button class="btn ghost icon touch tight" onclick={() => open()} aria-label={t('mobile.settings')} title={t('mobile.settings')}><Icon name="settings" /></button>
      {/if}
      {#if panelTabs}<button class="btn ghost icon touch tight" onclick={() => chat.togglePanel()} aria-pressed={chat.panelShown} aria-label={panelLabel} title={panelLabel}><Icon name={chat.panelShown ? 'panel-right-close' : 'panel-right-open'} /></button>{/if}
      {@render hostEnd()}
    </header>
    {@render extra()}
    {#if options}
      <div class="options">
        {@render toolbar()}
        <p class="mode-hint"><Icon name={mode === 'never' ? 'zap' : mode === 'always' ? 'hand' : 'shield'} size={13} />{t(`mode.${mode}.hint`, names)}</p>
        {#if session.unattended}<p class="mode-hint warn"><Icon name="coffee" size={13} />{t('unattended.on', names)}</p>{/if}
        {#if chat.openSettings}
          {@const open = chat.openSettings}
          <p class="chat-actions"><button class="btn ghost small away" onclick={() => open('safe')}><Icon name="shield" size={15} />{t('safe.open')}</button></p>
        {/if}
        {#if chat.newChat || chat.deleted}
          <p class="chat-actions">{@render chatActions(true)}</p>
        {/if}
        {#if !session.archived}
          <p class="restart">
            <button class="btn ghost small away" onclick={() => chat.restart(session.id)}><Icon name="rotate-ccw" size={15} />{t('restart.label')}</button>
            <span>{t('restart.hintShort', names)}</span>
          </p>
        {/if}
      </div>
    {/if}
    {@render notes()}
  </div>
{:else}
  <header class="top" class:collapsed={chat.headerCompact} part="header">
    <div class="title-row">
      {@render hostStart()}
      <span class="mode" style={tintStyle(profile?.hue)}><Icon name={profile?.icon ?? 'message-circle'} size={15} /></span>
      <h1><SessionTitle {session} /></h1>
      <ActivityBadge state={session.state} />
      {#if quiet}<BackgroundBadge {session} />{/if}
      <MessageStamp at={session.lastMessageAt} />
      {#if chat.headerCompact}
        <!-- Collapsed: the folder follows the title on its line. -->
        <span class="path" title={paths}>{profile?.label} · {session.workdir}{tree}{place}{more}</span>
        <GitBranch git={session.git} />
        <SharesNote {session} compact />
      {/if}
      <span class="gap"></span>
      <RemoteButton />
      <McpServers {session} />
      {#if !session.archived}
        <button class="btn ghost small icon" onclick={() => chat.restart(session.id)} aria-label={t('restart.label')} title={t('restart.hint', names)}>
          <Icon name="rotate-ccw" />
        </button>
      {/if}
      {#if chat.openSettings}
        {@const open = chat.openSettings}
        <button class="btn ghost small icon" onclick={() => open('safe')} aria-label={t('safe.open')} title={t('safe.open')}>
          <Icon name="shield" />
        </button>
      {/if}
      {@render chatActions(false)}
      {#if panelTabs}
        <button class="btn ghost small icon" onclick={() => chat.togglePanel()} aria-pressed={chat.panelShown} aria-label={panelLabel} title={panelLabel}>
          <Icon name={chat.panelShown ? 'panel-right-close' : 'panel-right-open'} />
        </button>
      {/if}
      <!-- Always last on the line, expanded or collapsed. -->
      <button
        class="btn ghost small icon h-toggle dotted"
        onclick={() => chat.toggleHeaderCompact()}
        aria-expanded={!chat.headerCompact}
        aria-label={chat.headerCompact ? attentionLabel(t('header.expand')) : t('header.collapse')}
        title={chat.headerCompact ? attentionLabel(t('header.expand')) : t('header.collapse')}
      >
        <Icon name={chat.headerCompact ? 'chevron-down' : 'chevron-up'} size={14} />
        {#if chat.headerCompact && attention}<span class="dot" aria-hidden="true"></span>{/if}
      </button>
      {@render hostEnd()}
    </div>
    {#if !chat.headerCompact}
      <div class="where">
        <span class="workdir" title={paths}>{profile?.label} · {session.workdir}{tree}{place}{more}</span>
        <GitBranch git={session.git} />
        <SharesNote {session} />
      </div>
    {/if}
    <!-- The toolbar, with the prompt level and Unattended at the right end
         of its last line (a line of their own, still at the right, when
         there's no room). -->
    {@render toolbar()}
    {@render extra()}
  </header>
  <!-- Status and warnings, in a strip of their own under the header, all
       aligned on the left. Collapsed shows only an error there. MCP servers
       that need the user are left to the plug button's dot. -->
  {@render notes()}
{/if}

<style>
  .mode {
    display: grid;
    place-items: center;
    flex: none;
    width: 26px;
    height: 26px;
    border-radius: 8px;
    background: var(--tint-soft, var(--accent-soft));
    color: var(--tint, var(--accent));
  }
  h1 {
    margin: 0;
    font-weight: 620;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .away {
    gap: 6px;
    color: var(--text-muted);
  }
  .away.on {
    background: var(--warning-soft);
    color: var(--warning);
  }
  .err {
    display: flex;
    gap: var(--space-2);
    font-size: var(--text-sm);
    color: var(--danger);
  }

  /* The desktop. */
  .top {
    display: flex;
    flex-direction: column;
    gap: var(--space-2);
    padding: var(--space-4) var(--space-6) var(--space-3);
    border-bottom: 1px solid var(--border);
    background: var(--surface);
  }
  .title-row {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    min-width: 0;
  }
  .top h1 {
    font-size: var(--text-lg);
    letter-spacing: -0.01em;
  }
  /* Collapsed: the folder takes the room between the title and the
     controls, cut short (from the end) before anything else gives way. */
  .path {
    flex: 0 1 auto;
    min-width: 0;
    font-size: var(--text-xs);
    color: var(--text-faint);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .collapsed {
    padding-top: var(--space-3);
  }
  .collapsed h1 {
    flex: 0 1 auto;
    max-width: 45%;
  }
  .gap {
    flex: 1;
  }
  .h-toggle {
    flex: none;
    margin-left: calc(-1 * var(--space-2));
    color: var(--text-faint);
  }
  .where {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-width: 0;
    margin: -4px 0 2px 38px;
    font-size: var(--text-xs);
  }
  .workdir {
    display: block;
    min-width: 0;
    font-size: var(--text-xs);
    color: var(--text-faint);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .notes {
    display: flex;
    flex-direction: column;
    gap: 4px;
    padding: 0 var(--space-3) var(--space-2);
  }
  .notes .signin {
    align-self: flex-start;
  }
  .notes:not(.desk):empty {
    display: none;
  }
  .notes .err {
    margin: var(--space-1) 0;
  }
  .notes.desk {
    padding: var(--space-2) var(--space-6);
    border-bottom: 1px solid var(--border);
    background: var(--surface-2);
  }
  .notes.desk .err {
    align-items: center;
    margin: 0;
  }

  /* Compact. */
  .head {
    background: var(--surface);
  }
  .bar {
    display: flex;
    align-items: center;
    gap: var(--space-1);
    padding: var(--space-1) var(--space-1);
  }
  .touch {
    width: 44px;
    height: 44px;
    flex: none;
  }
  /* The buttons at the right end: side by side, 16 px between their icons,
     which leaves the title the room. As tall to tap as the others. */
  .tight {
    width: 32px;
  }
  .tight + .tight {
    margin-left: calc(-1 * var(--space-1));
  }
  .title {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    gap: 2px;
    padding-left: var(--space-2);
  }
  /* When it was last messaged and the branch it's on, the branch cut short
     where they don't both fit. */
  .under {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-width: 0;
  }
  .under:empty {
    display: none;
  }
  .under :global(.branch) {
    flex: 0 1 auto;
    min-width: 0;
    max-width: none;
  }
  .bar h1 {
    font-size: var(--text-md);
  }
  /* At most a third of the screen, scrolling past that, so the answer
     keeps most of a phone even with Options open. */
  .options {
    max-height: 33vh;
    overflow-y: auto;
    overscroll-behavior: contain;
    padding: var(--space-2) var(--space-3);
    border-top: 1px solid var(--border);
  }
  /* Folded away, the prompt level and Unattended start their line, like
     everything else in Options, rather than sitting at the right end of it. */
  .options :global(.end) {
    margin-left: 0;
    padding-left: 0;
  }
  /* The toolbar wraps here, so a divider between groups would end a line. */
  .options :global(.sep) {
    display: none;
  }
  /* The attention dot: small, top right of the button, in the warning tone. */
  .dotted {
    position: relative;
  }
  .dot {
    position: absolute;
    top: 4px;
    right: 4px;
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--warning);
    box-shadow: 0 0 0 2px var(--surface);
  }
  /* On the compact bar's taller button, at its icon's corner. */
  .tight .dot {
    top: 10px;
  }
  /* Never and Unattended, on a button whose toolbar is folded: small,
     over its icon's bottom right corner, in the warning tone. */
  .marks {
    position: absolute;
    right: 1px;
    bottom: 8px;
    display: inline-flex;
    gap: 1px;
    padding: 1px;
    border-radius: var(--radius-sm);
    background: var(--surface);
    color: var(--warning);
    line-height: 0;
  }
  .mode-hint {
    display: flex;
    align-items: flex-start;
    gap: var(--space-2);
    margin: var(--space-2) 0 0;
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .mode-hint :global(svg) {
    flex: none;
    margin-top: 1px;
  }
  .mode-hint.warn {
    color: var(--warning);
  }
  .chat-actions {
    display: flex;
    gap: var(--space-1);
    margin: var(--space-2) 0 0;
  }
  .restart {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin: var(--space-2) 0 0;
    font-size: var(--text-xs);
    color: var(--text-faint);
  }
  .restart .btn {
    flex: none;
  }
</style>
