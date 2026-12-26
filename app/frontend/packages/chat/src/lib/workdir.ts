// A session's folder, opened: in the file manager at the PC it's on, and
// away from it as its files, on the File tab.
import type { SessionView } from './api'
import type { useChat } from './chatcontext'
import { atServer } from './remoteonly'

type Chat = ReturnType<typeof useChat>

// canOpenWorkdir: there's somewhere to open it (a host may have no File tab).
export function canOpenWorkdir(chat: Chat, session: SessionView): boolean {
  return atServer(chat.backend, session.id) || chat.hasTab(session.id, 'file')
}

export async function openWorkdir(chat: Chat, session: SessionView): Promise<void> {
  if (atServer(chat.backend, session.id)) await chat.backend.openFolder(session.workdir)
  else chat.chooseFile()
}
