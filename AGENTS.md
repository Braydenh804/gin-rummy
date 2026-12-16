# Agent guide

This repository is a two-player web app for House Rummy, Five Crowns, and Phase 10. The people who play it host it themselves on the public internet, first on a laptop or desktop, later on a Raspberry Pi. Each person uses their own browser. The table can look warm and playful. The rules stay strict.

The repo name says gin. House Rummy is not gin. Do not add knocking, a gin bonus, undercut, or any other classic-gin rule.

## Rules authority

Each game has its own rules file. Implement that file for that game. If a rule changes, edit the file first and then change the code to match. Do not let the code drift ahead of the file.

- [rules.md](rules.md) is House Rummy. Do not "correct" it toward published rummy or gin. Conventions in that file are engine defaults. Keep them until `rules.md` is edited.
- [five-crowns.md](five-crowns.md) is Five Crowns.
- [phase-10.md](phase-10.md) is Phase 10.

Do not apply one game's melds, draws, or scoring to another game. Five Crowns and Phase 10 totals are their own games. They do not change the House Rummy lifetime total.

## Stack

Use this stack unless the owner explicitly asks for a different one:

- One Go binary. The game process is the authority for the deck, both hands, and every move.
- SQLite through `modernc.org/sqlite`, with `CGO_ENABLED=0`, so the same module cross-compiles for Windows and for a Raspberry Pi.
- Server-rendered HTML, one CSS file, and a little plain JavaScript. No SPA framework and no client-side game store.
- A WebSocket tells each browser when the table changes.

A second process must not own the deck or the legality checks.

## Hosting

The game process listens on localhost only. Put Caddy or a Cloudflare Tunnel in front of it and terminate HTTPS there. Login passwords must not travel over plain HTTP. Do not port-forward a raw HTTP listener to the internet.

Keep the session secret in the environment, not in git. Keep the SQLite file out of git. A copy of that file is the backup.

## Accounts and scores

The first two player accounts are created in a first-run setup. After both exist, that setup is closed. Later accounts are created by the admin. There is no public registration. A player can change their own password. The admin can reset a password, which ends that player's login sessions.

A table is a joinable list of seats for one game. Any of these accounts can join a table. A table still seats the number of players that game needs.

Use two different words for "session":

- A **login session** is the cookie that proves which player a browser is.
- A **play session** is one sitting: many hands, with a running total per player.

Store play sessions and completed hands in SQLite. For each hand, store how it ended (went out or stalemate), who went out if anyone, and each player's laid points, deadwood, and net. The net is the hand score defined in `rules.md` and may be negative.

The play-session total shown at the table is the sum of that player's hand nets in the current play session. The lifetime total shown nearby is that player's opening balance plus the sum of that player's hand nets across every play session. The opening balance is prior in-person play. It is not a hand. Treat the hand rows as the source of truth for stored hands. Do not keep a lifetime counter that can drift away from those rows.

An in-progress hand, including both hands and the stock order, lives on the server.

## Security

The server validates every draw, lay, and discard against the rules file for the game on the table. Hiding a button in the browser is not a legality check.

A response to one player never includes the other player's cards or any unrevealed stock card. Hand count, the full discard pile, table melds, stock size, and the totals are public, as `rules.md` says. Do not put secret cards in HTML, URLs, local storage, logs, or a debug route.

On a deeper discard, decide that the obligation card can be laid legally before changing the pile. If it cannot, reject the draw and leave the pile as it was.

Hash passwords with argon2id. Cookies are HttpOnly, Secure, and SameSite. An unauthenticated request receives no game state. One player's login cannot be used to read the other player's hand.

## Fairness

Shuffle once per hand with Fisher-Yates and `crypto/rand`. Deal both hands and the opening discard from that single order. House Rummy deals two 10-card hands from one 52-card deck. Five Crowns and Phase 10 deal from the decks in their own rules files. Do not use `math/rand` for the deck. Do not shuffle the two hands separately. Do not log the permutation, either hand, or the stock.

The players choose the first dealer of a play session before the first hand. Later hands alternate the dealer. The player who does not deal takes the first turn. Do not choose that first dealer at random.

## When game logic changes

Confirm these still hold:

- A player goes out only by discarding their last card. A lay that empties the hand is rejected while the stock still has cards. When the stock is empty, that lay ends the turn without a discard and is not going out. If nothing remains to draw, the hand ends as a stalemate.
- `A-2-3` and `Q-K-A` are legal. `K-A-2` and `2-A-K` are rejected.
- A deeper draw that cannot lay the obligation card, and still leave a card to discard, is rejected with the pile unchanged.
- A player who has not opened may take a deeper card that only fits on the table when they already hold a separate meld of at least 3, and they must lay that meld before the obligation card.
- Two consecutive passes after the stock is empty end the hand, and both players subtract their remaining cards.
- The payload for one player contains none of the other player's cards and none of the stock order.
