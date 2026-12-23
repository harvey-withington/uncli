<script lang="ts">
  import { useChat } from '../lib/chatcontext'
  import { FILES_EVENT } from '../lib/composerevents'
  import { t } from '../lib/i18n.svelte'
  import { atServer } from '../lib/remoteonly'
  import { useShell } from '../lib/shell.svelte'
  import Icon from './Icon.svelte'

  // Files dropped anywhere on a session's pane, on a remote client or in an
  // embedding host's page: they're handed to its message box, which uploads
  // them as its picker does. The window on the server itself takes its
  // drops from the OS, with their paths (the app's lib/drops.ts), so this
  // stays out of its way.
  interface Props {
    pane: HTMLElement | undefined // positioned: the hint covers it
  }

  let { pane }: Props = $props()
  const chat = useChat()
  const shell = useShell()
  let over = $state(false)

  const messageBox = () => pane?.querySelector<HTMLTextAreaElement>('.composer textarea')

  $effect(() => {
    const el = pane
    if (!el || atServer(chat.backend)) return
    const ondragover = (e: DragEvent) => {
      if (!e.dataTransfer?.types.includes('Files')) return
      e.preventDefault()
      // An archived session has no message box, so nothing to drop onto.
      over = !!messageBox()
      e.dataTransfer.dropEffect = over ? 'copy' : 'none'
    }
    const ondragleave = (e: DragEvent) => {
      if (!(e.relatedTarget instanceof Node && el.contains(e.relatedTarget))) over = false
    }
    const ondrop = (e: DragEvent) => {
      over = false
      if (!e.dataTransfer?.types.includes('Files')) return
      e.preventDefault()
      // A folder comes as a file that can't be read; only its entry tells.
      const folders = new Set(Array.from(e.dataTransfer.items ?? []).map(i => i.webkitGetAsEntry?.()).filter(x => x?.isDirectory).map(x => x?.name))
      const files = Array.from(e.dataTransfer.files).filter(f => !folders.has(f.name))
      if (folders.size > 0) shell.toast(t('composer.noFolders'), 'info')
      if (files.length > 0) messageBox()?.dispatchEvent(new CustomEvent(FILES_EVENT, { detail: files }))
    }
    el.addEventListener('dragover', ondragover)
    el.addEventListener('dragleave', ondragleave)
    el.addEventListener('drop', ondrop)
    return () => {
      el.removeEventListener('dragover', ondragover)
      el.removeEventListener('dragleave', ondragleave)
      el.removeEventListener('drop', ondrop)
    }
  })
</script>

{#if over}
  <div class="drop"><span class="label"><Icon name="paperclip" />{t('composer.dropFiles')}</span></div>
{/if}

<style>
  /* Over the whole pane, taking the pointer: a view's or an artifact's
     iframe under it would otherwise swallow the drop. */
  .drop {
    position: absolute;
    inset: 0;
    z-index: 20;
    display: grid;
    place-items: center;
    border: 2px dashed var(--accent);
    border-radius: var(--radius-lg);
    background: color-mix(in srgb, var(--bg) 80%, transparent);
  }
  .label {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    color: var(--text);
  }
</style>
