<script lang="ts">
  import type { MediaKind } from '../lib/files'
  import { t } from '../lib/i18n.svelte'
  import Icon from './Icon.svelte'
  import ImageView from './ImageView.svelte'

  // A picture, sound or video of a session's, streamed from the disk it's on
  // through a link (this PC's own window, a paired device and a paired
  // server's session alike). A link lasts some minutes: when one ends while
  // something plays, a new one carries on from the same place. A file that
  // changes is loaded again. A picture can be zoomed (ImageView).

  interface Props {
    kind: MediaKind
    name: string
    version: string | number // changes when the file does
    link: () => Promise<string>
  }

  let { kind, name, version, link }: Props = $props()

  const FRESH_MS = 60_000 // a link this new that fails isn't one that ran out

  let src = $state('')
  let failed = $state(false)
  let made = 0
  let seq = 0
  let resume: { at: number; playing: boolean } | null = null

  async function load(v: string | number) {
    const mine = ++seq
    failed = false
    try {
      const url = await link()
      if (mine !== seq) return
      made = Date.now()
      // Told apart by version, so a changed file isn't the one already shown.
      src = /^(https?:|\/)/.test(url) ? `${url}${url.includes('?') ? '&' : '?'}v=${encodeURIComponent(v)}` : url
    } catch {
      if (mine === seq) failed = true
    }
  }

  $effect(() => {
    resume = null
    void load(version)
    return () => void seq++
  })

  function onerror(e: Event) {
    const el = e.currentTarget
    if (Date.now() - made < FRESH_MS) {
      failed = true
      return
    }
    if (el instanceof HTMLMediaElement) resume = { at: el.currentTime, playing: !el.paused }
    void load(version)
  }

  function onloadedmetadata(e: Event) {
    const el = e.currentTarget
    if (!resume || !(el instanceof HTMLMediaElement)) return
    el.currentTime = resume.at
    // Refused where playing needs a tap: it stays paused, at its place.
    if (resume.playing) el.play().catch(() => {})
    resume = null
  }
</script>

<div class="media {kind}">
  {#if failed}
    <p class="note" role="alert">
      <Icon name="triangle-alert" size={14} /><span>{t('media.failed', { name })}</span>
      <button class="btn ghost small" onclick={() => load(version)}>{t('media.retry')}</button>
    </p>
  {:else if !src}
    <p class="note" role="status"><Icon name="loader" spin size={14} />{t('artifacts.loading')}</p>
  {:else if kind === 'image'}
    {#key name}<ImageView {src} {name} {onerror} />{/key}
  {:else if kind === 'audio'}
    <audio {src} controls preload="metadata" aria-label={name} {onerror} {onloadedmetadata}></audio>
  {:else}
    <!-- svelte-ignore a11y_media_has_caption (the user's own file: there are none to give) -->
    <video {src} controls playsinline preload="metadata" aria-label={name} {onerror} {onloadedmetadata}></video>
  {/if}
</div>

<style>
  .media {
    flex: 1;
    box-sizing: border-box;
    display: flex;
    align-items: center;
    justify-content: center;
    width: 100%;
    height: 100%;
    min-height: 0;
    padding: var(--space-3);
    background: var(--surface-2);
    touch-action: pan-x pan-y; /* a pinch here doesn't zoom the page */
  }
  /* A picture has the whole panel to be moved about in. */
  .media.image {
    padding: 0;
  }
  .media.image .note {
    margin: var(--space-3);
  }
  video {
    display: block;
    min-width: 0;
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
  }
  audio {
    width: 100%;
    max-width: 480px;
  }
  .note {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-2);
    margin: 0;
    font-size: var(--text-sm);
    color: var(--text-muted);
  }
  .note span {
    flex: 1;
    min-width: 0;
    overflow-wrap: anywhere;
  }
</style>
