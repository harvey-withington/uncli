<script lang="ts">
  import { untrack } from 'svelte'
  import MobileSession from '@goodegg/uncli-chat/mobile/MobileSession.svelte'
  import { provideApp } from '../lib/context'
  import ConnectionBanner from '../mobile/ConnectionBanner.svelte'
  import { mismatched } from '../mobile/version'
  import type { PcLink } from './pclink.svelte'

  // The open session, in its PC's store, under that PC's connection banner.

  interface Props {
    link: PcLink
    onback: () => void
  }

  let { link, onback }: Props = $props()
  const app = untrack(() => link.app)
  provideApp(app)
</script>

<ConnectionBanner server={link.name} mismatch={mismatched(link.version)} />
{#if app.current}<MobileSession session={app.current} {onback} />{/if}
