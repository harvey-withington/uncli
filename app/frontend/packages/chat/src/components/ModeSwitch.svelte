<script lang="ts">
  import type { SessionMode, SessionView } from '../lib/api'
  import { MODES, modeOf } from '../lib/approvals'
  import { useChat } from '../lib/chatcontext'
  import { t } from '../lib/i18n.svelte'
  import ChoiceMenu from './ChoiceMenu.svelte'
  import CycleButton from './CycleButton.svelte'
  import { useShell } from '../lib/shell.svelte'

  const shell = useShell()

  // When the CLI stops to prompt the user (Always / When unsafe / Never),
  // applied by the backend to the next tool use and to any already waiting
  // (which Never leaves waiting, unless the user's settings say otherwise).
  // One button that cycles through them, coloured by risk: Always (the
  // safest) green, Never a warning; and an arrow beside it that lists them,
  // to go straight to one.
  interface Props {
    session: SessionView
  }

  let { session }: Props = $props()
  const chat = useChat()
  const names = $derived(chat.namesFor(session.adapter))
  const mode = $derived(modeOf(session))
  const TONE = { always: 'success', unsafe: undefined, never: 'warning' } as const
  const choices = $derived(MODES.map(m => ({ id: m.id, label: t(`mode.${m.id}`), icon: m.icon, tone: TONE[m.id], hint: t(`mode.${m.id}.hint`, names) })))

  async function choose(m: string) {
    try {
      chat.upsertSession(await chat.backend.setMode(session.id, m as SessionMode))
    } catch (e) {
      shell.toast(String(e), 'error')
    }
  }
</script>

<span class="split">
  <CycleButton {choices} value={mode} label={t('mode.short')} onchoose={choose} />
  <ChoiceMenu items={choices} value={mode} label={t('mode.short')} arrow={t('mode.choose')} side="down" onchoose={choose} />
</span>

<style>
  /* One control in two parts: what they share is one line. */
  .split {
    display: inline-flex;
  }
  .split :global(.cycle) {
    border-top-right-radius: 0;
    border-bottom-right-radius: 0;
  }
  .split :global(.ctl) {
    margin-left: -1px;
    padding: 0 7px;
    border-top-left-radius: 0;
    border-bottom-left-radius: 0;
  }
  .split :global(.cycle:hover),
  .split :global(.cycle:focus-visible) {
    z-index: 1;
    position: relative;
  }
</style>
