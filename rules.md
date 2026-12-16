# House Rummy

This is the rules authority for this game. It is two-player house rummy played with one standard deck. It is not classic gin: there is no knock, no gin bonus, no undercut, and no layoff restriction taken from gin.

Implement the stated rules below as written. The Conventions section lists defaults for details the table needs but that were not given as house rules. Keep those defaults until this file changes.

## Stated rules

### Deck and players

- Two players.
- One standard 52-card deck. Four suits (clubs, diamonds, hearts, spades) and thirteen ranks (ace, 2, 3, 4, 5, 6, 7, 8, 9, 10, jack, queen, king). One card of each suit and rank. No jokers.
- Each player is dealt 10 cards at the start of a hand.

### The turn

A turn is three steps, in this order:

1. Draw.
2. Optionally lay cards.
3. Discard exactly one card from your hand. The discard ends the turn.

You may lay more than one meld, and more than one added card, during step 2. You may also lay nothing.

Each lay is either:

- a new set or run of at least 3 cards, or
- one or more cards added to a meld already on the table, when adding is legal.

While the stock still has cards, a lay that would leave you with no cards is illegal. Step 3 still has to happen, so you must hold at least one card when you discard.

When the stock is already empty, you may lay the cards that use up your hand. That lay ends the turn. You do not discard, and you have not gone out. The other player takes the next turn. If the stock and the discard pile are both empty, that turn has no card to draw, so the hand ends at once as a stalemate. Score both players with the normal formula. The player who laid those cards has an empty hand, so nothing is subtracted.

### Going out

You go out only by discarding your last card. After that discard, your hand is empty and the hand ends at once. The other player does not take another turn.

The card you discard to go out scores nothing. It is not a laid card, and it is not still in your hand.

Laying every card and skipping the discard does not make you go out. While the stock still has cards, that lay is illegal. When the stock is empty, that lay is the turn-ending lay described above.

### The discard pile

Every discard stays face up. The pile is a single ordered stack. The top card is the most recently discarded card. Older cards sit further back, and both players can see all of them.

The card discarded at the end of a turn becomes the new top card.

### Drawing

The draw is exactly one of the following.

**Stock.** Take the top card of the stock. That card is unknown to the other player until it is later shown by being laid or discarded. Taking it creates no obligation to lay it.

**Top discard.** Take only the current top card of the discard pile. Taking it creates no obligation to lay it.

**Deeper discard.** Choose a card further back than the top. Take that card and every card above it, down from the top through the chosen card. Those cards leave the pile and enter your hand. The card that was directly under the chosen card becomes the new top. If you took the last card in the pile, the pile is empty until the next discard.

The chosen (deepest, oldest) card in that slice is the **obligation card**. You must lay it during step 2 of this same turn, before the discard. The other cards in the slice have no such duty. They stay in your hand unless you legally lay them too.

Before the pile changes, the draw is legal only if there is a sequence of legal lays that puts the obligation card on the table and still leaves you at least one card to discard. If no such sequence exists, reject the draw and leave the pile as it was.

After a legal deeper draw:

- Reject a lay that makes it impossible to get the obligation card onto the table and still discard.
- Reject the discard until the obligation card is on the table.
- Do not lay the obligation card automatically. The player chooses the lays. The server checks them.

The obligation card cannot be the discard of that turn, because it has to be on the table first.

### Sets, runs, and aces

A set and a run have the shapes in [Shape of melds](#shape-of-melds).

An ace may sit at either end of a run:

- Low, beside a 2: `A-2-3`, and longer runs that start the same way.
- High, beside a king: `Q-K-A`, and longer runs that end the same way.

An ace may be added to a run that currently ends at a 2 or a king when that addition is one of those two shapes.

Wrapping is illegal. These are not runs and are not legal additions: `K-A-2`, `2-A-K`, adding a 2 onto a high ace, adding a king onto a low ace. A run contains at most one ace.

Once a meld is on the table it stays there. Cards are not moved between melds and are not picked back up. Cards may only be added.

### Opening and laying off

You have **opened** for the rest of the hand once you have laid a new set or run of at least 3 of your own. A layoff does not open you. A set of 4, or a run longer than 3, does open you.

Before you have opened, the only legal lay is a new set or run of at least 3 from your hand.

After you have opened, you may also add fitting cards to melds already on the table, yours or the other player's. The player who lays a card is the one who scores it, including a card added to the other player's meld.

A card added to a set must match the rank, and the set must have fewer than 4 cards. A card added to a run must match the suit and extend one end by exactly one rank, using the ace rule above. Each added card has to be legal at the moment it is played. Several cards added to one meld in the same lay are legal when some order makes each of them a legal addition at that moment. The cards do not have to arrive in that order.

### Choosing a set or a run

A card may fit the other player's run and the other player's set at the same time. The player chooses which meld receives that card. The game does not choose.

The choice is a card already on that meld. Playing off a card in the set chooses the set. Playing off a card in the run chooses the run. If the player has not chosen one, the lay is not treated as either of those melds.

Laying the card on the set blocks one later addition to that run for the rest of the hand. The blocked card is the next rank in the same direction, on that run only:

- If the card would have extended the high end, the next higher rank of that suit is blocked. A high ace has no next card. The block does not wrap around to a 2.
- If the card would have extended the low end, the next lower rank of that suit is blocked. A low ace has no previous card. The block does not wrap around to a king.

The other end of that run is not blocked. A different run is not blocked. The blocked card may still be laid in any other legal way, including a new meld, a set, or a different run.

Example. The other player has `5♥ 6♥ 7♥` and a set of eights, `8♣ 8♦ 8♠`. The player holds `8♥`. It can extend that heart run or join the set of eights. If they lay `8♥` on the set, `9♥` cannot be added to that heart run later in the hand. `9♥` can still be used in any other legal way. `4♥` can still be added to the low end of that same run.

Laying the card on the run does not create this block. A card that fits only one meld does not create this block.

Both players are bound by the block. A blocked lay is rejected. The hands, the melds, the discard pile, and the stock stay as they were. The block is stored with the hand on the server. It is not a card in either hand and it is not a stock card.

### Deeper draw when you have not opened

This is the usual way the obligation card is laid: include it in a new set or run of at least 3, using cards in your hand after the slice is added. Laying that meld opens you if you were not open yet. The new meld may use cards you already held and cards that came in with the slice.

If the obligation card does not fit any new meld, it can still be drawn when all of the following are true:

- You have not opened yet.
- You already hold a separate set or run of at least 3, made only from cards that were in your hand before this draw. That meld does not include the obligation card.
- After that meld is laid, the obligation card is a legal addition to a meld then on the table.

The required order in that case is: lay that opening meld first, then lay the obligation card. Laying the obligation card before you have opened is illegal.

If the obligation card fits neither a new meld nor this open-then-add sequence, and you are not already open with a legal place to add it, the deeper draw is illegal.

### Scoring a hand

Point values, both for cards you lay and for cards left in your hand:

- 2 through 9: 5
- 10, jack, queen, and king: 10
- Ace: 15

You score a card when you lay it. Discards score nothing, including ordinary discards and the discard that goes out.

When the hand ends, each player's hand score is:

**points of cards that player laid, minus the point value of cards still in that player's hand.**

The player who goes out has no cards left, so nothing is subtracted. The other player subtracts whatever they still hold. Laid cards stay scored for the person who laid them.

Add each player's hand score to that player's total for the current play session.

Hand scores may be negative. Session totals may be negative. Do not clamp them at zero.

### Empty stock and stalemate

When the stock has no cards left, a stock draw is unavailable. The only draw is from the discard pile, either the top card or a deeper card under the deeper-draw rule.

When the stock is empty, a player may take the top discard and discard that same card again. That turn is a **pass**. A pass puts the pile back as it was and does not change the number of cards in hand. A pass is not going out.

If the two players both pass on consecutive turns, the hand ends immediately as a **stalemate**. Score both players with the normal hand formula. Both subtract the cards still in their hands. There is no winner and no extra bonus.

A turn that is not a pass clears the consecutive-pass count. One pass by itself does not end the hand.

### Undo

You may undo your latest lay while it is still your play step. A lay is a new set or run, or one or more cards added to a meld. One undo reverses one lay. The cards return to your hand. Laid points, whether you have opened, any run block that lay created, and an obligation that lay put on the table all return to what they were before that lay.

You may undo your latest discard until the other player draws. The card returns to your hand and it is your play step again. That includes a pass that did not end the hand. A lay that used the last cards in your hand, because the stock was empty, may also be undone until the other player draws.

You may undo a draw from the discard pile, either the top card or a deeper slice, while that draw is still the latest action of your turn. No lay from the turn is still on the table, and you have not discarded. Undo puts those cards back on the pile, in the order they had, and returns the turn to the draw step. If you undo every lay from the turn, the draw can be undone again. A draw from the stock cannot be undone.

A discard that ended the hand, whether you went out or the second pass made a stalemate, cannot be undone. The other player cannot undo your lay, your discard, or your draw.

## Conventions

These are engine defaults. They are not house rules that were spelled out separately. Change them here if the table should work differently.

### Opening the pile and who leads

After the 10-card deal, turn the next stock card face up. That card starts the discard pile. The rest of the deck is the stock.

The players choose the first dealer before the first hand of a play session. Later hands alternate the dealer. The player who does not deal takes the first turn of the hand.

### Lifetime totals

The lifetime total is that player's opening balance plus the sum of that player's hand nets from every stored hand. The opening balance is the score from play before those hands were stored. It is not a hand, it is not listed in the history, and it is not part of a sitting total. A sitting total is only the sum of hand nets in that sitting.

An imported in-person sitting is stored as hands and listed in history. Each hand has a score for each player and a date for the sitting. Those nets are part of the lifetime total. They do not change the opening balance, and they are not part of the open table sitting.

### The pass

Taking the top discard and discarding that same card is a pass only when the stock is already empty. While the stock still has cards, discarding that same card is an ordinary discard: it ends the turn and clears the consecutive-pass count. It is not a pass. The obligation card from a deeper draw still has to be laid and cannot be that discard. Cards that arrived above an obligation card may still be discarded on that turn if they are still in hand. A card just taken from the stock may be discarded.

### Shape of melds

These are the defaults for the words "set" and "run." They were taken as the ordinary meaning of those words.

A **set** is 3 or 4 cards of the same rank. It cannot grow past 4.

A **run** is 3 or more cards of the same suit in consecutive rank. Rank order is ace, 2, 3, 4, 5, 6, 7, 8, 9, 10, jack, queen, king. The high ace in the stated ace rule is a second legal position for an ace, not a license to wrap. A run does not change suit.

### What each player is allowed to see

Both players may see:

- both hand counts
- the full discard pile, in order
- every meld on the table, and which player laid each card
- whether each player has opened
- the stock's size, not its order
- the session totals

A player may see their own hand. They may not see the other player's hand or any stock card that has not been revealed. The server never sends those cards to the other browser.

### If no card can be drawn

Every completed turn that does not end the hand discards one card, so the next player should always have a draw. If a turn nevertheless starts with an empty stock and an empty discard pile, end the hand as a stalemate and score it with the normal formula.

## Scoring examples

### Going out

Player A lays `7♥ 7♦ 7♣` (15) and later adds `8♥` to a hearts run (5). Laid total: 20. Player A then discards `K♠` as their last card. That king scores nothing, and Player A has no cards left.

Player B has laid `8♣ 9♣ 10♣` (5 + 5 + 10 = 20) and still holds `A♠` and `2♥` (15 + 5 = 20).

- Player A: 20 − 0 = **20**
- Player B: 20 − 20 = **0**

Those nets are added to the session totals.

### Stalemate

The stock is empty. Each player, on consecutive turns, takes the top discard and discards that same card. The hand ends.

Player A has laid `K♥ K♦ K♣` (30) and still holds `A♥` (15).

Player B has laid `8♣ 9♣ 10♣` (20) and still holds `A♦` and `K♠` (15 + 10 = 25).

- Player A: 30 − 15 = **15**
- Player B: 20 − 25 = **−5**

Both nets are added to the session totals. Neither hand is treated as going out.
