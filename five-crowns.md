# Five Crowns

This is the rules authority for Five Crowns in this app. It is the two-player game: two decks, eleven rounds, books and runs, lowest score wins. It is not House Rummy. Do not apply [rules.md](rules.md) to this game.

The mechanics follow the current published Five Crowns sheet. This file is the wording the engine implements. If a rule here changes, edit this file first and then change the code to match.

## Deck and players

- Two players.
- Two decks shuffled together, 116 cards. Each deck has five suits (stars, hearts, clubs, spades, diamonds) and ranks 3, 4, 5, 6, 7, 8, 9, 10, jack, queen, and king, plus three jokers. There are two cards of each suit and rank, and six jokers. No aces and no twos.
- Shuffle both decks together once per round with Fisher-Yates and `crypto/rand`. Deal from that single order.

## Rounds

There are eleven rounds.

- Round 1 deals 3 cards to each player. Each later round deals one more card. Round 11 deals 13.
- Deal one card at a time, starting with the player who is not the dealer, then the dealer, and so on.
- The remaining cards are the draw pile. Turn one card up to start the discard pile.
- Jokers are always wild. The rank that matches the number of cards dealt is also wild: 3s in round 1, 4s in round 2, and so on, through kings in round 11. A wild rank scores 20 points if it is still in a hand. It does not score its face value.
- The players choose the first dealer before round 1. Later rounds pass the deal to the other player. The player who does not deal leads. Do not choose that first dealer at random.

## Books and runs

A book is three or more cards of the same rank. A run is three or more consecutive cards of the same suit. The order of ranks is 3, 4, 5, 6, 7, 8, 9, 10, jack, queen, king. A run does not wrap.

A wild card, joker or the current wild rank, may stand in for any card in a book or a run. A wild stands for one named rank. In a run it also stands for one named suit. Wilds may sit next to each other. Any number of wilds may be in one book or run.

A wild rank is never a natural card of that rank. In the round of 7s, a 7 cannot be the natural 7 in a book or a run. It has to be named as some card.

Books and runs stay in the hand until the player lays them while going out, or on the one last turn after the other player has gone out. A player cannot add cards to the other player's books or runs.

## A turn

A turn is two steps:

1. Draw one card, either the top of the draw pile or the top card of the discard pile. Only the top discard may be taken.
2. Discard one card.

If the draw pile is empty and the player draws from it, shuffle the discard pile into a new draw pile, then draw. If both piles are empty, the draw is rejected.

## Going out

After the draw, a player may go out by laying the whole hand except one card in legal books and runs, then discarding that last card. The discard may be a card that could have been laid. The lay has to use exactly the number of cards that were dealt. A partial lay does not go out. Leaving no card to discard is rejected.

The player chooses the books and runs. The server checks them. It does not arrange the hand.

When a player goes out, the other player gets one turn. On that turn they draw, may lay any of their own legal books and runs, and discard one card. Cards they do not lay, and do not discard, score. The round ends after that discard. There is no further turn.

## Scoring

Only cards still in a hand score. Laid cards score nothing. A discard scores nothing.

- 3 through 10: face value
- Jack: 11
- Queen: 12
- King: 13
- Current wild rank: 20
- Joker: 50

The player who went out scores 0 for the round. Add each round to that player's total for the game. After round 11, the lower total wins. If the totals are equal, the game is a shared win.
