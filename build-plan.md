# Build plan

Hand this file to a new session that is implementing the game. Read [rules.md](rules.md) and [AGENTS.md](AGENTS.md) before writing code. `rules.md` is the only rules source. `AGENTS.md` locks the stack, hosting, accounts, scoring, security, and shuffle. This file only says how to split that work.

The goal is a playable two-browser game, hosted by one of the owner's machines on the public internet over HTTPS. The game process listens on localhost. Caddy or a Cloudflare Tunnel is the public front.

Branch from `cursor/house-rummy-rules`, which already contains the rules and the agent guide. Do not implement the waves on `main`.

## Order

Four waves. Wave 1 is the only work that runs as parallel subagents in separate worktrees. The other waves share types, routes, or the database, so each of those stays on one branch.

```mermaid
flowchart TD
  foundation[Wave0_Foundation]
  engine[Wave1_RulesEngine]
  accounts[Wave1_Accounts]
  shell[Wave1_TableShell]
  wire[Wave2_WireTheTable]
  host[Wave3_HostAndVerify]
  foundation --> engine
  foundation --> accounts
  foundation --> shell
  engine --> wire
  accounts --> wire
  shell --> wire
  wire --> host
```

Start every wave-1 branch from the foundation commit. Merge all three before wave 2. Use one subagent per worktree. These are three different slices, not three attempts at the same slice.

| Wave | Branch | Owns | Done when |
|---|---|---|---|
| 0 | `cursor/game-foundation` | Go module, card and deck types, shuffle, public view, private snapshot, SQLite migrations, `.gitignore` for the database | `go test` shuffles a 52-card deck with no duplicates, and the schema creates |
| 1 | `cursor/rules-engine` | `internal/game` only | Table tests cover melds, aces, deeper draws, the open-then-lay-off case, going out, stalemate, and scoring |
| 1 | `cursor/player-accounts` | `internal/auth` and the setup/login templates | Two accounts can be created once, passwords are argon2id, and a cookie identifies which player is asking |
| 1 | `cursor/table-shell` | Table template, one CSS file, a little plain JS, using fixture data shaped like the public view | A static page shows the public table: counts, discard pile, melds, and both totals |
| 2 | `cursor/playable-table` | HTTP routes, move handlers, server-sent events, scoring queries | Two browsers can play a hand, and each response contains only that player's cards |
| 3 | `cursor/localhost-hosting` | Localhost bind, Caddy or Cloudflare Tunnel, cross-compile | The process is reachable over HTTPS, and a real hand can be finished from two browsers |

## How to run the parallel slice

After the foundation commit:

1. Add three worktrees from that commit, one per wave-1 branch.
2. Give each subagent this file, `rules.md`, `AGENTS.md`, and that branch's allowlist below.
3. Tell the subagent to stop if the frozen structs or `rules.md` need to change. Fix the contract on the foundation branch, then continue. Do not let each branch invent its own version.
4. Merge the three branches in any order. They must not import one another's new files.
5. Start wave 2 on the combined result. Start wave 3 only after a hand can be played locally.

Accounts and the table shell may both add templates when the files are different. Neither writes the router. Wave 2 owns that file, which is what would make the parallel branches collide.

## Wave 0 — foundation

One agent. This commit is the contract. Later branches implement it. They do not redesign it.

Create:

- The Go module, with `CGO_ENABLED=0` and SQLite through `modernc.org/sqlite`.
- A card type for the standard 52-card deck, and one Fisher-Yates shuffle per hand using `crypto/rand`. Deal both 10-card hands and the opening discard from that single order. Do not use `math/rand` for the deck.
- A localhost stub in `cmd/server`. No rules, no login page, and no table yet.
- `.gitignore` entries for the SQLite file and local secrets.

Freeze these two structs:

**Public view.** Safe to send to a browser. Your cards, the other hand's count, the ordered discard pile, melds and who laid each card, stock count, whose turn it is, whether each player has opened, the obligation card when this turn has one, the play-session totals, and the lifetime totals.

**Private snapshot.** Server only. Both hands, stock order, discard pile, melds, dealer, opened flags, laid points, and whether the previous turn was a pass.

Migrations cover:

- players
- login sessions
- play sessions
- completed hands
- one in-progress hand

A completed hand stores how it ended (went out or stalemate), who went out if anyone, and each player's laid points, deadwood, and net. The net may be negative. Lifetime score is the sum of those nets. Do not add a separate lifetime counter.

A login session is the cookie that proves which player a browser is. A play session is one sitting of many hands.

## Wave 1 — rules engine

Worktree branch `cursor/rules-engine`. Allowlist: `internal/game/**` and its tests.

Pure Go. No HTTP and no SQL. Implement draw, lay, and discard from `rules.md`:

- A deeper draw is legal only when the obligation card can be laid and a card still remains to discard. Reject it before the pile changes when that sequence does not exist.
- A lay that would empty the hand is illegal. Going out is discarding the last card. That discard scores nothing.
- A player who has not opened may take a deeper card that only fits on the table when they already hold a separate meld of at least 3. They lay that meld first, then the obligation card.
- Two consecutive passes after the stock is empty end the hand. Both players subtract the cards still in hand.
- `A-2-3` and `Q-K-A` are legal. `K-A-2` and `2-A-K` are not.

Keep melds, the turn, and scoring in this one worktree. They edit the same types. Splitting them across agents creates merge conflicts rather than speed.

The checks at the bottom of `AGENTS.md` are the test list for this branch.

## Wave 1 — accounts

Worktree branch `cursor/player-accounts`. Allowlist: `internal/auth/**`, plus the setup and login templates only.

Library and those two templates. Tests call the auth functions directly. This branch does not edit the router, `internal/game`, or the table template.

- First-run setup creates exactly two players, then closes. No public registration.
- Hash passwords with argon2id.
- Cookies are HttpOnly, Secure, and SameSite.
- The session secret comes from the environment, not from git.
- One player's login cannot be used to read the other player's hand. Wave 2 enforces the hand filter. This branch establishes which player the cookie is.

## Wave 1 — table shell

Worktree branch `cursor/table-shell`. Allowlist: the table template, one CSS file, and a little plain JavaScript.

Server-rendered page over the public view, filled with fixture data. Show hand counts, the discard pile, melds, whose turn it is, and both totals. Card selection can be plain JS. No rules, no database, and no fetch of a real hand. The table can look warm and playful. The theme does not change the rules.

## Wave 2 — wire the table

One agent, after all three wave-1 branches are merged. Branch `cursor/playable-table`.

Connect the engine, the accounts, and the shell:

- Authenticated routes for draw, lay, and discard. The server validates every move against `rules.md`.
- Persist the private snapshot for the in-progress hand.
- On each change, send each browser its own public view over server-sent events.
- Starting a play session deals 10 cards each and turns one stock card face up. The other player takes the first turn. The first dealer of a play session is chosen with `crypto/rand`. The dealer then alternates.
- Ending a hand writes the hand row. The sitting total is the sum of that player's nets in the current play session. The lifetime total is the sum of that player's nets across every play session. Show the sitting total at the table and the lifetime total nearby.

Acceptance is a test, not only a visual check. The HTML and the event stream for one login contain none of the other hand and none of the stock order. Secret cards do not appear in HTML, URLs, local storage, logs, or a debug route.

## Wave 3 — host and verify

One agent, after a hand can be played on localhost. Branch `cursor/localhost-hosting`.

- Bind the game process to localhost only.
- Put Caddy or a Cloudflare Tunnel in front, terminating HTTPS there. Do not port-forward a raw HTTP listener.
- Keep the session secret in the environment and the SQLite file out of git. A copy of that file is the backup.
- Cross-compile with `CGO_ENABLED=0` for Windows and for `linux/arm64`.

Finish by playing one hand from two browsers over HTTPS: deal, draw, lay, discard, go out or stalemate, and confirm both totals moved.

A tunnel config is small. It can be sketched earlier, and it is not worth its own worktree. The bring-up still waits until wave 2 runs.

## After it is hosted

These are not on the path to a playable hosted game:

- Raspberry Pi service setup beyond the `linux/arm64` binary
- A database backup script
- Extra visual polish after the table shell

Further decoration waits until wave 2 has stopped changing the templates.
