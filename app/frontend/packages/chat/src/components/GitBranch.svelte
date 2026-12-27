<script lang="ts">
  // The git branch a session's folder is on (or the commit, when detached),
  // after its folder in the header: which branch the agent works on, without
  // opening an editor. After it, how many files have changes that aren't
  // committed. Nothing when the folder isn't in a repository.
  import type { SessionView } from '../lib/api'
  import { t } from '../lib/i18n.svelte'
  import ChangedFiles from './ChangedFiles.svelte'
  import Icon from './Icon.svelte'

  // short: an icon and the number, for the phone's narrow header.
  let { session, short = false }: { session: SessionView; short?: boolean } = $props()
  const git = $derived(session.git)
  const label = $derived(git ? (git.branch || t('git.detached', { commit: git.commit.slice(0, 7) })) : '')
</script>

{#if git && label}
  <span class="branch" title={t('git.title', { branch: label })}>
    <Icon name="git-branch" size={12} />
    <span class="name">{label}</span>
  </span>
  {#if git.changed}
    <!-- Another session's starts closed. -->
    {#key session.id}<ChangedFiles {session} {git} {short} />{/key}
  {/if}
{/if}

<style>
  .branch {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    flex: none;
    max-width: 40%;
    font-size: var(--text-xs);
    color: var(--text-muted);
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-family: var(--mono);
  }
</style>
