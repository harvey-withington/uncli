<script lang="ts">
  import { canFullscreen, toggleFullscreen } from '../lib/fullscreen'
  import { t } from '../lib/i18n.svelte'
  import { closer, FITTED, keepIn, maxScale, zoomTo, type ZoomSize, type ZoomView } from '../lib/zoom'
  import Icon from './Icon.svelte'

  // A picture to look at closely: fitted to its panel, then as photo
  // viewers do. Touch: pinch, double-tap, drag. Mouse: the wheel (or a
  // trackpad's pinch), double-click, drag. Keys, with the picture focused:
  // + and -, 0 to fit, arrows to move. Buttons do the same, and full screen
  // gives it the whole screen. The gestures are the picture's: the page
  // itself doesn't zoom or scroll.

  interface Props {
    src: string
    name: string
    onerror: (e: Event) => void
  }

  let { src, name, onerror }: Props = $props()

  const TAP_MS = 300 // between the two taps of a double tap
  const TAP_PX = 30 // and how far apart
  const STEP = 1.5 // a button's or key's zoom
  const MOVE = 60 // an arrow key's move

  let view = $state<ZoomView>(FITTED)
  let easing = $state(false) // a step or a double tap glides; a gesture follows the hand
  let moving = $state(false)
  let full = $state(false)
  let box = $state<HTMLElement>()
  let stage = $state<HTMLElement>()
  let img = $state<HTMLImageElement>()
  let shown = $state<ZoomSize>({ boxW: 0, boxH: 0, w: 0, h: 0, natural: 0 })
  const zoomed = $derived(view.scale > 1.01)
  // How big its own pixels are drawn.
  const percent = $derived(shown.natural ? Math.round((view.scale * shown.w * 100) / shown.natural) : 100)

  function measure() {
    if (!stage || !img) return
    shown = { boxW: stage.clientWidth, boxH: stage.clientHeight, w: img.offsetWidth, h: img.offsetHeight, natural: img.naturalWidth }
    view = keepIn(view, shown)
  }
  // The panel resized, the phone turned, full screen: fitted afresh.
  $effect(() => {
    if (!stage || typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(stage)
    return () => ro.disconnect()
  })

  // at is a point of the screen, from the stage's middle.
  function at(e: { clientX: number; clientY: number }) {
    const r = stage!.getBoundingClientRect()
    return { x: e.clientX - r.left - r.width / 2, y: e.clientY - r.top - r.height / 2 }
  }

  function zoom(scale: number, x = 0, y = 0, ease = true) {
    measure()
    easing = ease
    view = zoomTo(view, scale, x, y, shown)
  }
  function pan(dx: number, dy: number, ease = false) {
    easing = ease
    view = keepIn({ ...view, x: view.x + dx, y: view.y + dy }, shown)
  }

  // Fingers (or the mouse) down on the picture, by pointer id.
  const down = new Map<number, { x: number; y: number }>()
  let first: { x: number; y: number } | null = null // where a tap started; null once it's a drag or a pinch
  let tapped: { x: number; y: number; t: number } | null = null

  function onpointerdown(e: PointerEvent) {
    if (e.button !== 0) return
    stage?.setPointerCapture?.(e.pointerId)
    const p = at(e)
    down.set(e.pointerId, p)
    first = down.size === 1 ? p : null
    if (down.size > 1) tapped = null
    moving = true
  }

  function onpointermove(e: PointerEvent) {
    const was = down.get(e.pointerId)
    if (!was) return
    const p = at(e)
    const other = [...down].find(([id]) => id !== e.pointerId)?.[1]
    if (other) {
      // Two fingers: closer by how far apart they go, moved by their middle.
      const gap = (q: typeof p) => Math.hypot(q.x - other.x, q.y - other.y) || 1
      const mid = (q: typeof p) => ({ x: (q.x + other.x) / 2, y: (q.y + other.y) / 2 })
      const from = mid(was)
      const to = mid(p)
      zoom((view.scale * gap(p)) / gap(was), from.x, from.y, false)
      pan(to.x - from.x, to.y - from.y)
    } else {
      if (first && Math.hypot(p.x - first.x, p.y - first.y) > 8) first = null
      if (!first) pan(p.x - was.x, p.y - was.y)
    }
    if (!first || other) down.set(e.pointerId, p)
  }

  function onpointerup(e: PointerEvent) {
    if (!down.delete(e.pointerId)) return
    moving = down.size > 0
    if (moving) return
    const p = first
    first = null
    if (!p || e.type === 'pointercancel') {
      tapped = null
      return
    }
    // The browser's own dblclick isn't used: some send it for touch too, and
    // some don't.
    if (tapped && e.timeStamp - tapped.t < TAP_MS && Math.hypot(p.x - tapped.x, p.y - tapped.y) < TAP_PX) {
      tapped = null
      measure()
      zoom(zoomed ? 1 : closer(shown), p.x, p.y)
    } else tapped = { ...p, t: e.timeStamp }
  }

  // Not passive, so the page (and, with Ctrl or a trackpad's pinch, the
  // whole window) doesn't scroll or zoom under the picture; nor in Safari,
  // which has gestures of its own.
  $effect(() => {
    const el = stage
    if (!el) return
    const wheel = (e: WheelEvent) => {
      e.preventDefault()
      const p = at(e)
      const lines = e.deltaMode === 1 ? 16 : 1
      zoom(view.scale * Math.exp(-e.deltaY * lines * (e.ctrlKey ? 0.01 : 0.002)), p.x, p.y, false)
    }
    const gesture = (e: Event) => e.preventDefault()
    el.addEventListener('wheel', wheel, { passive: false })
    el.addEventListener('gesturestart', gesture)
    return () => {
      el.removeEventListener('wheel', wheel)
      el.removeEventListener('gesturestart', gesture)
    }
  })

  function onkeydown(e: KeyboardEvent) {
    if (e.ctrlKey || e.metaKey || e.altKey) return
    const moves: Record<string, [number, number]> = { ArrowLeft: [MOVE, 0], ArrowRight: [-MOVE, 0], ArrowUp: [0, MOVE], ArrowDown: [0, -MOVE] }
    const m = moves[e.key]
    if (m && zoomed) pan(m[0], m[1], true)
    else if (e.key === '+' || e.key === '=') zoom(view.scale * STEP)
    else if (e.key === '-') zoom(view.scale / STEP)
    else if (e.key === '0') zoom(1)
    else return
    e.preventDefault()
    e.stopPropagation() // not the app's own keys (paging)
  }
</script>

<svelte:document onfullscreenchange={() => (full = !!document.fullscreenElement)} />

<div class="view" bind:this={box}>
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_no_noninteractive_tabindex (the buttons do all of it) -->
  <div class="stage" class:zoomed class:moving role="group" aria-label={t('image.view', { name })} tabindex="0" bind:this={stage}
    {onpointerdown} {onpointermove} {onpointerup} onpointercancel={onpointerup} {onkeydown}>
    <img bind:this={img} {src} alt={name} draggable="false" class:easing onload={measure} {onerror}
      style:transform="translate({view.x}px, {view.y}px) scale({view.scale})" />
  </div>
  <div class="tools" role="toolbar" aria-label={t('image.tools')}>
    <button class="btn ghost small icon" onclick={() => zoom(view.scale / STEP)} disabled={!zoomed} aria-label={t('image.out')} title={t('image.out')}><Icon name="zoom-out" size={15} /></button>
    <button class="btn ghost small percent" onclick={() => (zoomed ? zoom(1) : zoom(shown.natural / (shown.w || 1)))}
      aria-label={`${percent}%: ${t(zoomed ? 'image.fit' : 'image.actual')}`} title={t(zoomed ? 'image.fit' : 'image.actual')}>{percent}%</button>
    <button class="btn ghost small icon" onclick={() => zoom(view.scale * STEP)} disabled={view.scale >= maxScale(shown)} aria-label={t('image.in')} title={t('image.in')}><Icon name="zoom-in" size={15} /></button>
    {#if canFullscreen()}
      <button class="btn ghost small icon" onclick={() => toggleFullscreen(box)} aria-label={t(full ? 'walk.leaveFullscreen' : 'walk.fullscreen')} title={t(full ? 'walk.leaveFullscreen' : 'walk.fullscreen')}><Icon name={full ? 'minimize' : 'maximize'} size={15} /></button>
    {/if}
  </div>
</div>

<style>
  .view {
    position: relative;
    flex: 1;
    align-self: stretch;
    min-width: 0;
    min-height: 0;
    background: var(--surface-2);
  }
  .stage {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    overflow: hidden;
    touch-action: none; /* pinches and drags are the picture's, not the page's */
    user-select: none;
    -webkit-user-select: none;
    cursor: zoom-in;
  }
  .stage:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
  .stage.zoomed {
    cursor: grab;
  }
  .stage.zoomed.moving {
    cursor: grabbing;
  }
  /* The whole picture, never larger than it is until it's zoomed. */
  img {
    display: block;
    max-width: 100%;
    max-height: 100%;
    min-width: 0;
    min-height: 0;
    object-fit: contain;
    -webkit-touch-callout: none;
  }
  img.easing {
    transition: transform 0.18s ease-out;
  }
  @media (prefers-reduced-motion: reduce) {
    img.easing {
      transition: none;
    }
  }
  .tools {
    position: absolute;
    right: var(--space-2);
    bottom: calc(var(--space-2) + env(safe-area-inset-bottom));
    display: flex;
    align-items: center;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
    box-shadow: var(--shadow-lg);
  }
  .percent {
    min-width: 52px;
    justify-content: center;
    font-variant-numeric: tabular-nums;
  }
  @media (pointer: coarse) {
    .tools .btn {
      min-width: 44px;
      height: 44px;
    }
  }
</style>
