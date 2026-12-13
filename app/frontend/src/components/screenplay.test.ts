import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { describe, expect, it } from 'vitest'
import { mockBackend } from '@goodegg/uncli-client/mock'
import { APP_CONTEXT } from '../lib/context'
import { AppStore } from '../stores/app.svelte'
import SessionPane from '@goodegg/uncli-chat/components/SessionPane.svelte'

type Writer = { writeWatched(sid: string, path: string, text: string | null): void }

const SCENE = `Title: Pilot
Author: Sam

INT. DINER - NIGHT

Rain on the glass.

MARGE
(to herself)
Coffee's *cold* again.
`

async function watching(path: string, text: string) {
  localStorage.clear()
  const backend = mockBackend()
  const s = new AppStore(backend)
  await s.init()
  await s.select('s-code')
  ;(backend as unknown as Writer).writeWatched('s-code', path, text)
  s.watchFile('s-code', path)
  render(SessionPane, { props: { session: s.current! }, context: new Map([[APP_CONTEXT, s]]) })
  return within(screen.getByRole('complementary'))
}

describe('Screenplays', () => {
  it('lays out a Fountain file in the File tab as a screenplay, and shows its source on request', async () => {
    const side = await watching('scripts/pilot.fountain', SCENE)
    const play = await side.findByRole('article', { name: 'Screenplay' })
    expect(within(play).getByRole('heading', { name: 'INT. DINER - NIGHT' })).toBeInTheDocument()
    expect(within(play).getByText('Pilot')).toBeInTheDocument()
    expect(play.querySelector('.character')).toHaveTextContent('MARGE')
    expect(play.querySelector('.paren')).toHaveTextContent('(to herself)')
    expect(play.querySelector('.dialogue')).toHaveTextContent("Coffee's cold again.")
    expect(within(play).getByText('cold')).toHaveClass('i')

    await fireEvent.click(side.getByRole('button', { name: 'Show the source' }))
    await waitFor(() => expect(side.queryByRole('article')).not.toBeInTheDocument())
    expect(screen.getByRole('complementary').querySelector('.code')).toHaveTextContent('INT. DINER - NIGHT')
    await fireEvent.click(side.getByRole('button', { name: 'Show the screenplay' }))
    expect(await side.findByRole('article', { name: 'Screenplay' })).toBeInTheDocument()
  }, 15000)

  it('lays out a fountain block in Markdown, with its Fountain source a click away', async () => {
    const side = await watching('notes.md', '# Draft\n\n```fountain\n' + SCENE.split('\n').slice(3).join('\n') + '```\n')
    const play = await side.findByRole('article', { name: 'Screenplay' })
    expect(within(play).getByRole('heading', { name: 'INT. DINER - NIGHT' })).toBeInTheDocument()
    await fireEvent.click(side.getByRole('button', { name: 'Fountain' }))
    await waitFor(() => expect(side.queryByRole('article')).not.toBeInTheDocument())
    expect(screen.getByRole('complementary').querySelector('.code')).toHaveTextContent('MARGE')
  }, 15000)
})
