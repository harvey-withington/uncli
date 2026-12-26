import { fireEvent, screen } from '@testing-library/svelte'

// openTab chooses a Settings tab and opens its sections, most of which start folded.
export async function openTab(tab: HTMLElement) {
  await fireEvent.click(tab)
  const expand = screen.queryByRole('button', { name: 'Expand all' })
  if (expand) await fireEvent.click(expand)
}
