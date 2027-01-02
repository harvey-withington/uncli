<script lang="ts">
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import PeerDot from '../components/PeerDot.svelte'
  import type { PcLink } from './pclink.svelte'

  // The paired PCs, each with Unpair, whether or not it can be reached.

  interface Props {
    links: PcLink[]
    onunpair: (link: PcLink) => void
  }

  let { links, onunpair }: Props = $props()
  const status = (l: PcLink) => (l.state === 'unpaired' ? t('peers.unpairedShort') : t(`peers.${l.state}`))
</script>

<ul aria-label={t('pcs.yours')}>
  {#each links as link (link)}
    <li>
      <PeerDot state={link.state} />
      <span class="name">{link.name}</span>
      <span class="status">{status(link)}</span>
      <button class="btn small" onclick={() => onunpair(link)} aria-label={t('pcs.unpair', { name: link.name })}>{t('mobile.forget')}</button>
    </li>
  {/each}
</ul>

<style>
  ul {
    margin: 0;
    padding: 0;
    list-style: none;
  }
  li {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    min-height: 48px;
  }
  .name {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .status {
    color: var(--text-muted);
    font-size: var(--text-sm);
  }
  .btn {
    min-height: 40px;
  }
</style>
