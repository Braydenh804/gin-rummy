# Phase 10

This is the rules authority for Phase 10 in this app. It is the two-player 108-card game with ten phases. It is not the Masters edition, and it is not House Rummy. Do not apply [rules.md](rules.md) to this game.

The mechanics follow the current published Phase 10 sheet. This file is the wording the engine implements. If a rule here changes, edit this file first and then change the code to match.

## Deck and players

- Two players.
- 108 cards: two of each number 1 through 12 in red, yellow, green, and blue (96 cards), 8 wilds, and 4 skips.
- Shuffle once per round with Fisher-Yates and `crypto/rand`. Deal from that single order.
- Deal 10 cards to each player, one at a time, starting with the player who is not the dealer. The rest is the draw pile. Turn one card up to start the discard pile.
- The players choose the first dealer before the first round. Later rounds pass the deal to the other player. The player who does not deal leads, unless the upcard is a skip. Do not choose that first dealer at random.

## Phases

Each player has one phase for the round. A player who lays it advances to the next phase next round, even if they do not go out. A player who does not lay it repeats it. Players may be on different phases in the same round.

The phases, in order:

1. Two sets of 3.
2. One set of 3 and one run of 4.
3. One set of 4 and one run of 4.
4. One run of 7.
5. One run of 8.
6. One run of 9.
7. Two sets of 4.
8. Seven cards of one color.
9. One set of 5 and one set of 2.
10. One set of 5 and one set of 3.

A set is two or more cards of the same number, any colors. The two sets in one phase may be the same number.

A run is four or more cards in consecutive number order, any colors. The order is 1 through 12. A run does not wrap.

A color group is cards of one color. The numbers do not have to match or be in order.

The whole phase is laid at once, as the groups the phase asks for. Each group must be at least the size the phase names. The phase must include at least one numbered card. A skip cannot be part of a phase.

## Wilds and skips

A wild stands for one number, or for one color in a color group. Once it is laid, it stays in that group.

A skip cannot be picked up from the discard pile and cannot be laid in a phase. Discarding a skip skips the other player, so the same player takes another turn. The same player cannot be skipped twice in a row. They must have a normal turn before they can be skipped again.

If the upcard is a skip, the leader's first turn is skipped and that skip counts toward the limit. The dealer leads.

## A turn

1. Draw one card, the top of the draw pile or the top discard. A skip on top of the discard cannot be drawn.
2. The player may lay their phase if it is still in hand and the groups are legal.
3. After that phase is on the table, the player may hit: add fitting cards to any laid group, theirs or the other player's. A set takes the same number. A run grows by one at either end. A color group takes the same color. A hit that would leave nothing to discard is rejected.
4. Discard one card.

Hitting before the player's own phase is down is rejected. Laying or hitting does not skip the discard.

If the player must draw and the draw pile is empty, shuffle the discard pile except its top card into a new draw pile. The current published sheet does not spell this case. This is the convention for it.

## Going out

Going out is discarding the last card after the player's phase is down. The round ends at once. Discarding the last card before the phase is down is rejected.

## Scoring

When the round ends, each player scores the cards still in hand. Laid cards score nothing. The player who went out has no cards left and scores 0.

- 1 through 9: 5
- 10 through 12: 10
- Skip: 15
- Wild: 25

Add the points to that player's total for the game. Lower is better.

The first player who has completed phase 10 when a round ends wins, even if the other total is lower. If both complete phase 10 in that round, the lower total wins. If those totals are also equal, they replay phase 10, and the first to go out on that replay wins.
