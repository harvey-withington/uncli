# 0046. Every CLI takes attachments

Status: accepted (extends 0013, 0014)
Date: 2026-12-18

## Context

Images, PDFs and text files attached to a turn reached only Claude Code,
whose stream input takes content blocks. The Antigravity CLI refused them
("this CLI can't take … as an attachment"), as did every plugin provider,
though they all read files. The Antigravity CLI's stream input takes text
blocks only (`content block type "image" is not supported (only "text")`,
1.5.23). ACP's prompts take image and embedded-resource blocks when the
agent's `initialize` says so (`promptCapabilities`), and resource links
always.

## Decision

- **A CLI whose input is text gets its files as paths to read.** Text
  files go in the message, as before. Any other file is saved in the
  session's state folder, named by its content and its own name, and
  listed after the question with a line asking the model to read each
  before it answers (`attach.Message`). The model reads them with its own
  file tool; a read is safe to UNCLI's approvals, so this asks the user
  nothing. Recorded with the Antigravity CLI 1.5.23: an image, a PDF and
  a path with spaces were all read and described.
- **An ACP agent gets ACP's own blocks** where it takes them: an image
  block for an image, an embedded resource for any other file. Otherwise
  the file is saved as above and sent as a `resource_link`.
- Line-protocol plugins take files the same way as the Antigravity CLI
  when their manifest says `images` or `documents`.

## Alternatives

- The CLI's own `@path` mentions: the Antigravity CLI doesn't take a path
  with spaces in one.
- Files inlined as base64 in the message: large, and no model reads them
  well.
