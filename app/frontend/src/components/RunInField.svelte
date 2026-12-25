<script lang="ts">
  import type { ContainersInfo, Provider } from '@goodegg/uncli-chat/lib/api'
  import { t } from '@goodegg/uncli-chat/lib/i18n.svelte'
  import { onlyAtServer } from '@goodegg/uncli-chat/lib/remoteonly'
  import { canRunIn, listText, signedInForContainers, systemsText } from '../lib/containers'

  // New session's Run in: this computer or a built container. One the
  // provider's CLI has no build for is listed, disabled, and the line under
  // it says why and which Linux it does run on (decision 0052); a sign-in
  // containers still need is said too, with a way to it.
  interface Props {
    provider: Provider | undefined
    info: ContainersInfo | null
    value: string // bindable: the container's id, '' for this computer
    onsetup?: (section: string) => void // opens Settings at a section; none for a paired server's containers
  }
  let { provider, info, value = $bindable(), onsetup }: Props = $props()
  const built = $derived((info?.containers ?? []).filter(c => c.built))
  const cant = $derived(built.filter(c => !canRunIn(provider, c, info)))
  const cli = $derived(provider?.name ?? '')
  // What a line under it says, and the Settings section that sorts it out.
  const note = $derived.by((): { text: string; section?: string } | null => {
    if (info?.signIns && !provider?.containers) return { text: t('newSession.noneFit', { cli }) }
    if (!built.length) return { text: t('newSession.noneBuilt'), section: 'containers' }
    if (value && !signedInForContainers(provider, info)) return { text: t('newSession.containerSignIn', { cli }), section: `provider-containers-${provider?.id ?? ''}` }
    if (cant.length) {
      const linux = [...new Set(cant.map(c => c.system))]
      return { text: t('newSession.needsSystem', { cli, linux: systemsText(linux), list: listText(cant.map(c => c.label)), system: systemsText(provider?.containers?.systems ?? []) }), section: cant.length === built.length ? 'containers' : undefined }
    }
    return null
  })
</script>

<label class="field">
  <span class="flabel">{t('newSession.runIn')}</span>
  <select class="select" bind:value disabled={cant.length === built.length}>
    <option value="">{t('newSession.thisComputer')}</option>
    {#each built as c (c.id)}
      {@const ok = !cant.includes(c)}
      <option value={c.id} disabled={!ok}>{ok ? c.label : t('newSession.cantRunIn', { label: c.label, cli })}</option>
    {/each}
  </select>
</label>
{#if note}
  {@const section = note.section}
  <p class="hint">
    {note.text}
    {#if section}<button class="btn small" onclick={() => onsetup?.(section)} disabled={!onsetup} title={onsetup ? undefined : onlyAtServer()}>{t(section === 'containers' ? 'newSession.setUpContainers' : 'containers.signIn')}</button>{/if}
  </p>
{/if}

<style>
  .field {
    display: flex;
    flex-direction: column;
    gap: 6px;
    margin-bottom: var(--space-4);
  }
  .flabel {
    font-size: var(--text-sm);
    font-weight: 500;
  }
  .hint {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-2);
    margin: calc(-1 * var(--space-2)) 0 var(--space-4);
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .hint .btn {
    flex: none;
  }
</style>
