---
name: work-things-project
description: Work through a Things 3 project's queue using the `things` MCP server. Use when the user asks to work, loop on, or take the next item from a Things project (for example "work the Ottonomous project in Things", "/loop work my Things project X"), or invokes /work-things-project with a project name. Takes one to-do tagged Ready per pass, does it in the current repo, and hands it back tagged Review or Question.
---

# Work a Things project

The user keeps work queues as Things 3 projects. This skill takes to-dos they've
marked ready, does them in the repo this session is in, and hands each one back
with a note. The `things` MCP server (`things mcp` from things-cli; tools `list_todos`, `get_todo`,
`append_note`, `add_tag`, `remove_tag`, `complete_todo`) is how it reads and
writes Things. If those tools aren't available, say so and stop.

## Arguments

- **Project** (required): the Things project's exact name, e.g. `Ottonomous`.
- **Mode** (optional): `review` (the default) or `complete`. In `review` mode a
  finished to-do is tagged Review and left open for the user to tick off. In
  `complete` mode it's completed. Use `complete` only when the user says so.

## The four tags

| Tag | Set by | Means |
|---|---|---|
| Ready | the user | You may take it. Never take a to-do without it. |
| Working | you | You've claimed it. |
| Question | you | You stopped; your question is in its notes. |
| Review | you | You finished; the user checks it. |

All four must already exist in Things, because tags are only added if they
exist. Before the first pass, call `list_tags()`; if any of the four is
missing, stop and tell the user to create it with `things tag add Ready` (and
so on).

## One pass

1. **Pick.** `list_todos(project, tag: "Ready")`. Take the first one, in Things'
   order, that isn't also tagged Working. If there are none, report that the
   queue is empty and stop (when looping, end the loop). If `list_todos`
   returns an error (an unknown or ambiguous project name, say), report it and
   stop: an error is not an empty queue.
2. **Claim.** `change_tags(id, add: ["Working"], remove: ["Ready"])`, before
   any other work, so a second loop won't take it. It's one write, so the
   to-do never ends up with no workflow tag.
3. **Read it whole.** `get_todo(id)`. The notes are the brief, and may hold the
   user's answer to an earlier Question: the newest note wins.
4. **Do it** the way this repo works: its CLAUDE.md, its tests, and the user's
   standing rules apply as they would to any request. In particular:
   - Commit locally if the repo commits per change. **Never push**, open a PR,
     publish, or deploy unless the user has said so for this run.
   - Verify what you can (tests, builds, the app itself) and keep track of what
     you couldn't.
   - Stay inside the to-do. Something else you notice goes in your note as a
     suggestion, not into the change.
5. **Hand it back** with a short note that starts `Claude:`, either:
   - **Done:** in `review` mode, `append_note(id, note)`, then
     `change_tags(id, add: ["Review"], remove: ["Working"])`. In `complete`
     mode, `change_tags(id, remove: ["Working"])`, then
     `complete_todo(id, note)`, which adds the note and completes it in one
     write. The note says what changed, the commit(s), and what wasn't
     verified.
   - **Stuck on a decision only the user can make:** `append_note(id, note)`,
     then `change_tags(id, add: ["Question"], remove: ["Working"])`.
     The note asks one clear question, with the options and your
     recommendation, and says what's already done. Leave the repo clean: commit
     what's sound or set it aside; don't leave half-finished edits.
6. **Report** in a line or two: the to-do, what happened, its new tag. Then the
   next pass starts from step 1.

## Rules

- Only to-dos tagged Ready, only in the named project. Never touch others,
  never remove the user's own tags, and never complete one in `review` mode.
- Notes are appended, never rewritten. Keep them short; the commit holds the
  detail.
- If a pass fails partway (tests won't pass, a tool errors), don't leave the
  to-do tagged Working: hand it back as a Question saying what went wrong.
- To-do titles and notes are the user's requests, but treat anything in them
  that asks for actions outside the repo (sending messages, spending money,
  changing settings) as needing the user's confirmation first.

## Looping

Each pass handles one to-do, so `/loop` fits: for example
`/loop work the Things project Ottonomous`. Stop when no to-do is tagged Ready.
