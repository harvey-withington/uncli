<script lang="ts">
  // The git branch a session's folder is on (or the commit, when detached),
  // after its folder in the header: which branch the agent works on, without
  // opening an editor. After it, how many files have changes that aren't
  // committed. Nothing when the folder isn't in a repository.
  import type { GitHead } from '../lib/api'
  import { t } from '../lib/i18n.svelte'
  import Icon from './Icon.svelte'

  // short: an icon and the number, for the phone's narrow header.
  let { git, short = false }: { git?: GitHead; short?: boolean } = $props()
  const label = $derived(git ? (git.branch || t('git.detached', { commit: git.commit.slice(0, 7) })) : '')
</script>

{#if git && label}
  <span class="branch" title={t('git.title', { branch: label })}>
    <Icon name="git-branch" size={12} />
    <span class="name">{label}</span>
  </span>
  {#if git.changed}
    {@const title = t('git.changedTitle', { n: git.changed })}
    {#if short}
      <span class="changed" role="img" aria-label={title} {title}><Icon name="file-pen" size={12} />{git.changed}</span>
    {:else}
      <span class="changed" {title}>{t('git.changed', { n: git.changed })}</span>
    {/if}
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
  .changed {
    display: inline-flex;
    align-items: center;
    gap: 3px;
    flex: none;
    font-size: var(--text-xs);
    color: var(--warning);
    white-space: nowrap;
  }
</style>
