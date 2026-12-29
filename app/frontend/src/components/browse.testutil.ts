// Picking folders in tests: New session browses for them (FolderBrowser).
import { fireEvent, screen, waitFor } from '@testing-library/svelte'
import { expect, vi } from 'vitest'
import type { Backend } from '@goodegg/uncli-chat/lib/api'

// openAt has the folder browser open at each path in turn, whatever it
// asks for, so useFolder then picks it.
export function openAt(backend: Backend, ...paths: string[]) {
  const list = vi.spyOn(backend, 'listFolder')
  for (const path of paths) list.mockResolvedValueOnce({ path, parent: '', folders: [] })
  return list
}

// useFolder picks the folder the browser shows, once it shows one, and
// waits for the browser to go (opened again while it fades out, the same
// one would come back).
export async function useFolder() {
  const use = await waitFor(() => {
    const b = screen.getByRole('button', { name: 'Use this folder' })
    expect(b).toBeEnabled()
    return b
  })
  await fireEvent.click(use)
  await waitFor(() => expect(screen.queryByRole('button', { name: 'Use this folder' })).not.toBeInTheDocument(), { timeout: 10_000 })
}
