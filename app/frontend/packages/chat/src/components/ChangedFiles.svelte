<script lang="ts">
  import { clickOutside, keepInside } from '../lib/actions'
  import type { GitHead, SessionView } from '../lib/api'
  import { useChat } from '../lib/chatcontext'
  import { absPath } from '../lib/files'
  import { t } from '../lib/i18n.svelte'
  import FileRow from './FileRow.svelte'
  import Icon from './Icon.svelte'

  // How many of the repository's files have changes that aren't committed,
  // as a button that drops down the first of them, each with what can be
  // done with it. The list stays, whatever is done from it, until a click
  // elsewhere, the button again or Escape; or, on the phone, until the side
  // panel opens over the page to show a file.
  interface Props {
    session: SessionView
    git: GitHead
    short?: boolean // an icon and the number, for the phone's header
  }

  let { session, git, short = false }: Props = $props()
  const chat = useChat()
  const id = $props.id()
  let open = $state(false)
  let button = $state<HTMLButtonElement>()
  const count = $derived(git.changed ?? 0)
  const files = $derived(git.files ?? [])
  const root = $derived(git.root ?? session.workdir)
  const title = $derived(t('git.changedTitle', { n: count }))

  $effect(() => {
    if (chat.panelCovers) open = false
  })

  function onkeydown(e: KeyboardEvent) {
    if (e.key !== 'Escape' || !open) return
    e.stopPropagation()
    open = false
    button?.focus()
  }
</script>

<!-- svelte-ignore a11y_no_static_element_interactions -->
<span class="wrap" {onkeydown} use:clickOutside={() => (open = false)}>
  <button bind:this={button} class="changed" {title} aria-label={title} aria-expanded={open} aria-controls={open ? id : undefined} onclick={() => (open = !open)}>
    {#if short}<Icon name="file-pen" size={12} />{count}{:else}{t('git.changed', { n: count })}{/if}<span class="chev" class:open><Icon name="chevron-down" size={12} /></span>
  </button>
  {#if open}
    <div class="pop" {id} role="group" aria-label={title} use:keepInside>
      <p>{title}</p>
      {#if files.length}
        <ul>
          {#each files as f (f.path)}
            <FileRow file={{ path: absPath(root, f.path), how: f.how }} sessionId={session.id} base={root} said={t(`git.how.${f.how}`)} shown />
          {/each}
        </ul>
      {/if}
      {#if files.length && count > files.length}<p>{t('git.changedMore', { n: count - files.length })}</p>{/if}
    </div>
  {/if}
</span>

<style>
  .wrap {
    position: relative;
    display: inline-flex;
    flex: none;
  }
  .changed {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    padding: 0;
    border: 0;
    background: none;
    font: inherit;
    font-size: var(--text-xs);
    color: var(--warning);
    white-space: nowrap;
    cursor: pointer;
  }
  .changed:hover {
    text-decoration: underline;
  }
  .chev {
    display: inline-flex;
    transition: transform var(--fast) var(--ease);
  }
  .chev.open {
    transform: rotate(180deg);
  }
  .pop {
    position: absolute;
    top: 100%;
    left: 0;
    z-index: 25; /* above the phone's side panel */
    width: max-content;
    max-width: 560px;
    margin-top: 6px;
    padding: var(--space-2);
    overflow-y: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    box-shadow: var(--shadow-md);
  }
  p {
    margin: 0;
    padding: var(--space-1);
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
</style>
