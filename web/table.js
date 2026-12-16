// Hand cards can be chosen together. A second click on the stock or a
// discard takes that draw. Dragging a hand card reorders it, then posts that order.
(function () {
  var RANKS = ["A", "2", "3", "4", "5", "6", "7", "8", "9", "10", "J", "Q", "K"];

  if (typeof document === "undefined") {
    globalThis.obligationCanBeLaid = obligationCanBeLaid;
    return;
  }

  var drag = null;
  var suppressClick = false;

  function paint(button, on) {
    button.classList.toggle("selected", on);
    button.setAttribute("aria-pressed", on ? "true" : "false");
  }

  document.addEventListener("click", function (event) {
    if (suppressClick) {
      suppressClick = false;
      event.preventDefault();
      event.stopPropagation();
      return;
    }
    var target = event.target;
    if (!target || typeof target.closest !== "function") {
      return;
    }
    var stock = target.closest("button.stock-back");
    if (stock) {
      if (!canDraw()) {
        return;
      }
      if (stock.classList.contains("armed")) {
        postDraw({ from: "stock" });
        return;
      }
      arm(stock);
      return;
    }
    var button = target.closest("button.card");
    if (!button) {
      return;
    }
    if (button.classList.contains("meld-card") || button.classList.contains("laid-single")) {
      selectPlayOff(button);
      return;
    }
    if (button.classList.contains("pile")) {
      if (!canDraw()) {
        return;
      }
      var deeper = !button.classList.contains("top");
      if (deeper && !button.classList.contains("playable")) {
        return;
      }
      if (button.classList.contains("armed")) {
        if (deeper) {
          postDraw({ from: "deep", index: button.getAttribute("data-index") });
        } else {
          postDraw({ from: "top" });
        }
        return;
      }
      arm(button);
      return;
    }
    if (button.classList.contains("yours")) {
      paint(button, !button.classList.contains("selected"));
    }
  });

  document.addEventListener("pointerdown", function (event) {
    if (event.button !== 0) {
      return;
    }
    var target = event.target;
    if (!target || typeof target.closest !== "function") {
      return;
    }
    var button = target.closest("button.card.yours");
    if (!button) {
      return;
    }
    var row = button.closest(".hand-row");
    if (!row) {
      return;
    }
    drag = {
      button: button,
      row: row,
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      active: false,
      startOrder: ""
    };
  });

  document.addEventListener("pointermove", function (event) {
    if (!drag || event.pointerId !== drag.pointerId) {
      return;
    }
    var dx = event.clientX - drag.startX;
    var dy = event.clientY - drag.startY;
    if (!drag.active) {
      if (dx * dx + dy * dy < 64) {
        return;
      }
      drag.active = true;
      drag.startOrder = orderOf(drag.row);
      drag.button.classList.add("dragging");
      drag.row.classList.add("sorting");
      if (drag.button.setPointerCapture) {
        try {
          drag.button.setPointerCapture(event.pointerId);
        } catch (err) {
          // Reordering still follows the document pointer listener.
        }
      }
    }
    event.preventDefault();
    var before = cardBefore(drag.row, drag.button, event.clientX, event.clientY);
    if (before !== drag.button) {
      keepPlace(function () {
        drag.row.insertBefore(drag.button, before);
      });
    }
  }, { passive: false });

  document.addEventListener("pointerup", endDrag);
  document.addEventListener("pointercancel", endDrag);

  document.addEventListener("keydown", function (event) {
    if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") {
      return;
    }
    var target = event.target;
    if (target && target.closest && target.closest("input, textarea, select")) {
      return;
    }
    var row = document.querySelector(".hand-row");
    if (!row) {
      return;
    }
    var items = [].slice.call(row.querySelectorAll("button.card.yours"));
    var selected = [];
    var i;
    for (i = 0; i < items.length; i++) {
      selected.push(items[i].classList.contains("selected"));
    }
    if (selected.indexOf(true) < 0) {
      return;
    }
    event.preventDefault();
    var beforeOrder = orderOf(row);
    if (event.key === "ArrowRight") {
      for (i = items.length - 2; i >= 0; i--) {
        if (selected[i] && !selected[i + 1]) {
          keepPlace(function () {
            row.insertBefore(items[i + 1], items[i]);
          });
          var right = items[i];
          items[i] = items[i + 1];
          items[i + 1] = right;
          selected[i] = false;
          selected[i + 1] = true;
        }
      }
    } else {
      for (i = 1; i < items.length; i++) {
        if (selected[i] && !selected[i - 1]) {
          keepPlace(function () {
            row.insertBefore(items[i], items[i - 1]);
          });
          var left = items[i];
          items[i] = items[i - 1];
          items[i - 1] = left;
          selected[i] = false;
          selected[i - 1] = true;
        }
      }
    }
    if (orderOf(row) !== beforeOrder) {
      submitOrder(row);
    }
  });

  function endDrag(event) {
    if (!drag || event.pointerId !== drag.pointerId) {
      return;
    }
    var state = drag;
    drag = null;
    state.button.classList.remove("dragging");
    state.row.classList.remove("sorting");
    if (!state.active) {
      return;
    }
    suppressClick = true;
    if (orderOf(state.row) === state.startOrder) {
      return;
    }
    submitOrder(state.row);
  }

  function cardBefore(row, button, x, y) {
    var cards = row.querySelectorAll("button.card.yours");
    for (var i = 0; i < cards.length; i++) {
      var card = cards[i];
      if (card === button) {
        continue;
      }
      var rect = card.getBoundingClientRect();
      if (y < rect.top || (y <= rect.bottom && x < rect.left + rect.width / 2)) {
        return card;
      }
    }
    return null;
  }

  function orderOf(row) {
    var cards = row.querySelectorAll("button.card.yours");
    var keys = [];
    for (var i = 0; i < cards.length; i++) {
      keys.push(cards[i].getAttribute("data-suit") + ":" + cards[i].getAttribute("data-rank"));
    }
    return keys.join(",");
  }

  function keepPlace(move) {
    var x = window.scrollX;
    var y = window.scrollY;
    move();
    window.scrollTo(x, y);
  }

  function refreshBreaks(row) {
    var cards = row.querySelectorAll("button.card.yours");
    var blocks = 1;
    var i;
    for (i = 1; i < cards.length; i++) {
      if (cards[i].getAttribute("data-suit") !== cards[i - 1].getAttribute("data-suit")) {
        blocks++;
      }
    }
    for (i = 0; i < cards.length; i++) {
      var gap = i > 0 && blocks <= 4 && cards[i].getAttribute("data-suit") !== cards[i - 1].getAttribute("data-suit");
      cards[i].classList.toggle("suit-break", gap);
    }
  }

  function submitOrder(row) {
    refreshBreaks(row);
    var form = document.createElement("form");
    form.method = "POST";
    form.action = "/arrange";
    form.target = "arrange-frame";
    var cards = row.querySelectorAll("button.card.yours");
    for (var c = 0; c < cards.length; c++) {
      var input = document.createElement("input");
      input.type = "hidden";
      input.name = "card";
      input.value = cards[c].getAttribute("data-suit") + ":" + cards[c].getAttribute("data-rank");
      form.appendChild(input);
    }
    document.body.appendChild(form);
    form.submit();
  }

  document.addEventListener("submit", function (event) {
    var form = event.target;
    if (form && form.getAttribute("action") === "/arrange") {
      try {
        sessionStorage.setItem("table-scroll", String(window.scrollY));
      } catch (err) {}
      if (form.querySelector('input[name="mode"]') && !form.querySelector('input[name="aces"]')) {
        var aces = document.createElement("input");
        aces.type = "hidden";
        aces.name = "aces";
        aces.value = acesHigh() ? "high" : "low";
        form.appendChild(aces);
      }
    }
    if (form && form.getAttribute("action") === "/undo" && form.getAttribute("data-sounded") !== "yes") {
      event.preventDefault();
      form.setAttribute("data-sounded", "yes");
      window.setTimeout(function () {
        form.submit();
      }, playChime());
      return;
    }
    if (!form || !form.classList || !form.classList.contains("needs-cards")) {
      return;
    }
    var stale = form.querySelectorAll("input.picked");
    for (var i = 0; i < stale.length; i++) {
      stale[i].remove();
    }
    var cards = document.querySelectorAll("button.card.yours.selected");
    if (form.classList.contains("needs-one") && cards.length !== 1) {
      event.preventDefault();
      return;
    }
    if (cards.length === 0) {
      event.preventDefault();
      return;
    }
    if (form.getAttribute("action") === "/lay") {
      setLayTarget(form);
    }
    for (var c = 0; c < cards.length; c++) {
      addField(form, "card", cards[c].getAttribute("data-suit") + ":" + cards[c].getAttribute("data-rank"));
    }
    if (form.getAttribute("action") === "/discard" && form.getAttribute("data-sounded") !== "yes") {
      event.preventDefault();
      form.setAttribute("data-sounded", "yes");
      var wait = playSnap();
      window.setTimeout(function () {
        form.submit();
      }, wait);
    }
  });

  function selectPlayOff(button) {
    var already = button.classList.contains("selected");
    var chosen = document.querySelectorAll("button.card.meld-card.selected, button.card.laid-single.selected");
    var i;
    for (i = 0; i < chosen.length; i++) {
      paint(chosen[i], false);
    }
    if (!already) {
      paint(button, true);
    }
  }

  // One lay button. A selected table card means play onto that meld.
  // With no table card selected, the same button starts a new meld.
  function setLayTarget(form) {
    var mode = form.querySelector('input[name="mode"]');
    var meld = form.querySelector('input[name="meld"]');
    var playOff = document.querySelector("button.card.meld-card.selected, button.card.laid-single.selected");
    if (playOff) {
      if (mode) {
        mode.value = "on";
      }
      if (!meld) {
        meld = document.createElement("input");
        meld.type = "hidden";
        meld.name = "meld";
        form.appendChild(meld);
      }
      meld.value = playOff.getAttribute("data-meld");
      return;
    }
    if (mode) {
      mode.value = "new";
    }
    if (meld) {
      meld.remove();
    }
  }

  function addField(form, name, value) {
    var input = document.createElement("input");
    input.type = "hidden";
    input.name = name;
    input.value = value;
    input.className = "picked";
    form.appendChild(input);
  }

  function canDraw() {
    return document.body.getAttribute("data-can-draw") === "yes";
  }

  function acesHigh() {
    return document.body.getAttribute("data-ace") === "high";
  }

  function arm(button) {
    var armed = document.querySelectorAll(".armed");
    for (var i = 0; i < armed.length; i++) {
      armed[i].classList.remove("armed");
      if (armed[i].classList.contains("pile")) {
        paint(armed[i], false);
      }
      if (armed[i].classList.contains("stock-back")) {
        armed[i].setAttribute("aria-pressed", "false");
      }
    }
    button.classList.add("armed");
    if (button.classList.contains("pile")) {
      paint(button, true);
    }
    if (button.classList.contains("stock-back")) {
      button.setAttribute("aria-pressed", "true");
    }
  }

  function postDraw(fields) {
    var form = document.createElement("form");
    form.method = "POST";
    form.action = "/draw";
    var names = Object.keys(fields);
    for (var i = 0; i < names.length; i++) {
      var input = document.createElement("input");
      input.type = "hidden";
      input.name = names[i];
      input.value = fields[names[i]];
      form.appendChild(input);
    }
    document.body.appendChild(form);
    var wait = 0;
    if (fields.from === "stock") {
      wait = playStock();
    } else if (fields.from === "top") {
      wait = playRake(1);
    } else {
      var piles = document.querySelectorAll("button.card.pile");
      var index = parseInt(fields.index, 10);
      var count = piles.length - (isNaN(index) ? 0 : index);
      wait = playRake(count > 0 ? count : 1);
    }
    window.setTimeout(function () {
      form.submit();
    }, wait);
  }

  // The yellow outline is decided here from the cards already on the page.
  // The server still rejects a deeper draw that cannot lay the obligation.
  function rankIndex(rank) {
    for (var i = 0; i < RANKS.length; i++) {
      if (RANKS[i] === rank) {
        return i;
      }
    }
    return -1;
  }

  function sameCard(a, b) {
    return a.suit === b.suit && a.rank === b.rank;
  }

  function containsCard(hand, card) {
    for (var i = 0; i < hand.length; i++) {
      if (sameCard(hand[i], card)) {
        return true;
      }
    }
    return false;
  }

  function countRank(hand, rank) {
    var n = 0;
    for (var i = 0; i < hand.length; i++) {
      if (hand[i].rank === rank) {
        n++;
      }
    }
    return n;
  }

  function runPos(rank, aceHigh) {
    if (rank === "A") {
      return aceHigh ? 13 : 0;
    }
    return rankIndex(rank);
  }

  function orderRunAce(cards, aceHigh) {
    var seen = {};
    var items = [];
    for (var i = 0; i < cards.length; i++) {
      var pos = runPos(cards[i].rank, aceHigh);
      if (pos < 0 || seen[pos]) {
        return null;
      }
      seen[pos] = true;
      items.push({ card: cards[i], pos: pos });
    }
    items.sort(function (a, b) {
      return a.pos - b.pos;
    });
    for (var j = 1; j < items.length; j++) {
      if (items[j].pos !== items[j - 1].pos + 1) {
        return null;
      }
    }
    var out = [];
    for (var k = 0; k < items.length; k++) {
      out.push(items[k].card);
    }
    return out;
  }

  function orderRun(cards) {
    if (cards.length < 3) {
      return null;
    }
    var suit = cards[0].suit;
    for (var i = 1; i < cards.length; i++) {
      if (cards[i].suit !== suit) {
        return null;
      }
    }
    return orderRunAce(cards, false) || orderRunAce(cards, true);
  }

  function orderSet(cards) {
    if (cards.length !== 3 && cards.length !== 4) {
      return null;
    }
    var rank = cards[0].rank;
    if (rankIndex(rank) < 0) {
      return null;
    }
    var seen = {};
    for (var i = 0; i < cards.length; i++) {
      if (cards[i].rank !== rank || seen[cards[i].suit]) {
        return null;
      }
      seen[cards[i].suit] = true;
    }
    return cards.slice();
  }

  function runBounds(meld) {
    if (meld.kind !== "run" || meld.cards.length < 3) {
      return null;
    }
    var first = meld.cards[0];
    var last = meld.cards[meld.cards.length - 1];
    if (first.suit !== last.suit) {
      return null;
    }
    if (first.rank === "A") {
      var hi = rankIndex(last.rank);
      if (hi <= 0) {
        return null;
      }
      return { low: 0, high: hi };
    }
    if (last.rank === "A") {
      var lo = rankIndex(first.rank);
      if (lo < 0) {
        return null;
      }
      return { low: lo, high: 13 };
    }
    var low = rankIndex(first.rank);
    var high = rankIndex(last.rank);
    if (low < 0 || high < low) {
      return null;
    }
    return { low: low, high: high };
  }

  function cardForPos(suit, pos) {
    if (pos === 0 || pos === 13) {
      return { suit: suit, rank: "A" };
    }
    if (pos >= 1 && pos <= 12) {
      return { suit: suit, rank: RANKS[pos] };
    }
    return null;
  }

  function segmentLen(hand, suit, target, aceAt) {
    var pos = {};
    for (var i = 0; i < hand.length; i++) {
      var card = hand[i];
      if (card.suit !== suit) {
        continue;
      }
      if (card.rank === "A") {
        if (aceAt === 0 || aceAt === 13) {
          pos[aceAt] = true;
        }
        continue;
      }
      var idx = rankIndex(card.rank);
      if (idx >= 0) {
        pos[idx] = true;
      }
    }
    if (!pos[target]) {
      return 0;
    }
    var left = target;
    var right = target;
    while (left > 0 && pos[left - 1]) {
      left--;
    }
    while (right < 13 && pos[right + 1]) {
      right++;
    }
    return right - left + 1;
  }

  function runSegment(hand, obligation) {
    var suit = obligation.suit;
    var hasAce = false;
    for (var i = 0; i < hand.length; i++) {
      if (hand[i].suit === suit && hand[i].rank === "A") {
        hasAce = true;
      }
    }
    if (obligation.rank === "A") {
      if (!hasAce) {
        return 0;
      }
      var low = segmentLen(hand, suit, 0, 0);
      var high = segmentLen(hand, suit, 13, 13);
      return low > high ? low : high;
    }
    var idx = rankIndex(obligation.rank);
    if (idx < 0) {
      return 0;
    }
    var best = segmentLen(hand, suit, idx, -1);
    if (hasAce) {
      var lowAce = segmentLen(hand, suit, idx, 0);
      var highAce = segmentLen(hand, suit, idx, 13);
      if (lowAce > best) {
        best = lowAce;
      }
      if (highAce > best) {
        best = highAce;
      }
    }
    return best;
  }

  function hasNewMeldIncluding(hand, obligation) {
    if (hand.length <= 3 || !containsCard(hand, obligation)) {
      return false;
    }
    if (countRank(hand, obligation.rank) >= 3) {
      return true;
    }
    return runSegment(hand, obligation) >= 3;
  }

  function aceTargets(obligation, low, high) {
    if (obligation.rank !== "A") {
      var idx = rankIndex(obligation.rank);
      return idx < 0 ? [] : [idx];
    }
    if (low === 0 || high === 13) {
      return [];
    }
    return [0, 13];
  }

  function fillGap(suit, low, high, target, hand) {
    if (target >= low && target <= high) {
      return null;
    }
    if ((target === 13 && low === 0) || (target === 0 && high === 13)) {
      return null;
    }
    var positions = [];
    var p;
    if (target < low) {
      for (p = target + 1; p < low; p++) {
        positions.push(p);
      }
    } else {
      for (p = high + 1; p < target; p++) {
        positions.push(p);
      }
    }
    var cards = [];
    for (var i = 0; i < positions.length; i++) {
      var card = cardForPos(suit, positions[i]);
      if (!card || !containsCard(hand, card)) {
        return null;
      }
      cards.push(card);
    }
    return cards;
  }

  function attachmentConnectors(meld, obligation, hand) {
    if (meld.kind === "set") {
      if (meld.cards.length === 0 || meld.cards.length >= 4) {
        return null;
      }
      if (meld.cards[0].rank !== obligation.rank) {
        return null;
      }
      return [];
    }
    if (meld.kind !== "run" || meld.cards.length === 0 || obligation.suit !== meld.cards[0].suit) {
      return null;
    }
    var bounds = runBounds(meld);
    if (!bounds) {
      return null;
    }
    var targets = aceTargets(obligation, bounds.low, bounds.high);
    for (var i = 0; i < targets.length; i++) {
      var cards = fillGap(obligation.suit, bounds.low, bounds.high, targets[i], hand);
      if (cards) {
        return cards;
      }
    }
    return null;
  }

  function canAttach(melds, hand, obligation) {
    if (!containsCard(hand, obligation)) {
      return false;
    }
    for (var i = 0; i < melds.length; i++) {
      var connectors = attachmentConnectors(melds[i], obligation, hand);
      if (!connectors) {
        continue;
      }
      if (hand.length > connectors.length + 1) {
        return true;
      }
    }
    return false;
  }

  function subtract(hand, remove) {
    var drop = {};
    for (var i = 0; i < remove.length; i++) {
      var key = remove[i].suit + ":" + remove[i].rank;
      drop[key] = (drop[key] || 0) + 1;
    }
    var out = [];
    for (var j = 0; j < hand.length; j++) {
      var have = hand[j].suit + ":" + hand[j].rank;
      if (drop[have]) {
        drop[have]--;
        continue;
      }
      out.push(hand[j]);
    }
    return out;
  }

  function combinations(cards, k) {
    var out = [];
    var cur = new Array(k);
    function rec(start, n) {
      if (n === k) {
        out.push(cur.slice());
        return;
      }
      for (var i = start; i <= cards.length - (k - n); i++) {
        cur[n] = cards[i];
        rec(i + 1, n + 1);
      }
    }
    if (k > 0 && k <= cards.length) {
      rec(0, 0);
    }
    return out;
  }

  function enumerateOpenings(cards) {
    var byRank = {};
    var bySuit = {};
    var i;
    for (i = 0; i < cards.length; i++) {
      var card = cards[i];
      if (!byRank[card.rank]) {
        byRank[card.rank] = [];
      }
      byRank[card.rank].push(card);
      if (!bySuit[card.suit]) {
        bySuit[card.suit] = [];
      }
      bySuit[card.suit].push(card);
    }
    var out = [];
    var rankNames = Object.keys(byRank);
    for (i = 0; i < rankNames.length; i++) {
      var group = byRank[rankNames[i]];
      if (group.length >= 3) {
        var combos = combinations(group, 3);
        for (var j = 0; j < combos.length; j++) {
          out.push(combos[j]);
        }
      }
      if (group.length >= 4) {
        out.push(group.slice());
      }
    }
    var suitNames = Object.keys(bySuit);
    for (i = 0; i < suitNames.length; i++) {
      var suited = bySuit[suitNames[i]];
      var n = suited.length;
      if (n < 3) {
        continue;
      }
      for (var mask = 1; mask < (1 << n); mask++) {
        var sub = [];
        for (var b = 0; b < n; b++) {
          if (mask & (1 << b)) {
            sub.push(suited[b]);
          }
        }
        if (sub.length >= 3 && orderRun(sub)) {
          out.push(sub);
        }
      }
    }
    return out;
  }

  function shapeOf(cards) {
    var set = orderSet(cards);
    if (set) {
      return { kind: "set", cards: set };
    }
    var run = orderRun(cards);
    if (run) {
      return { kind: "run", cards: run };
    }
    return null;
  }

  function hasOpeningThenAdd(melds, preDraw, post, obligation) {
    var openings = enumerateOpenings(preDraw);
    for (var i = 0; i < openings.length; i++) {
      var opening = openings[i];
      if (containsCard(opening, obligation)) {
        continue;
      }
      var formed = shapeOf(opening);
      if (!formed) {
        continue;
      }
      var remaining = subtract(post, opening);
      if (!containsCard(remaining, obligation)) {
        continue;
      }
      var trial = melds.slice();
      trial.push({ kind: formed.kind, cards: formed.cards });
      if (canAttach(trial, remaining, obligation)) {
        return true;
      }
    }
    return false;
  }

  function obligationCanBeLaid(melds, opened, preDraw, post, obligation) {
    if (!containsCard(post, obligation)) {
      return false;
    }
    if (hasNewMeldIncluding(post, obligation)) {
      return true;
    }
    if (opened) {
      return canAttach(melds, post, obligation);
    }
    return hasOpeningThenAdd(melds, preDraw, post, obligation);
  }

  function readCard(el) {
    return { suit: el.getAttribute("data-suit"), rank: el.getAttribute("data-rank") };
  }

  function markPlayable() {
    if (!canDraw()) {
      return;
    }
    var hand = [];
    var yours = document.querySelectorAll("button.card.yours");
    var i;
    for (i = 0; i < yours.length; i++) {
      hand.push(readCard(yours[i]));
    }
    var piles = document.querySelectorAll("button.card.pile");
    var discard = [];
    for (i = 0; i < piles.length; i++) {
      discard.push(readCard(piles[i]));
    }
    var meldEls = document.querySelectorAll("article.meld");
    var melds = [];
    for (i = 0; i < meldEls.length; i++) {
      var title = meldEls[i].querySelector("h3");
      var kindAttr = meldEls[i].getAttribute("data-kind");
      var kind = kindAttr === "set" || kindAttr === "run" ? kindAttr : "run";
      if (kindAttr !== "set" && kindAttr !== "run" && title && title.textContent.indexOf("Set") !== -1) {
        kind = "set";
      }
      var cards = [];
      var raw = meldEls[i].getAttribute("data-cards") || "";
      var tokens = raw.split(" ");
      var c;
      for (c = 0; c < tokens.length; c++) {
        if (!tokens[c]) {
          continue;
        }
        var parts = tokens[c].split(":");
        cards.push({ suit: parts[0], rank: parts[1] });
      }
      if (!cards.length) {
        var faces = meldEls[i].querySelectorAll(".meld-card");
        for (c = 0; c < faces.length; c++) {
          cards.push(readCard(faces[c]));
        }
      }
      melds.push({ kind: kind, cards: cards });
    }
    var opened = document.body.getAttribute("data-opened") === "yes";
    for (i = 0; i < piles.length; i++) {
      if (piles[i].classList.contains("top")) {
        continue;
      }
      var index = parseInt(piles[i].getAttribute("data-index"), 10);
      var slice = discard.slice(index);
      var post = hand.concat(slice);
      if (obligationCanBeLaid(melds, opened, hand, post, discard[index])) {
        piles[i].classList.add("playable");
      }
    }
  }

  var audioCtx = null;
  var MARKS = { hearts: "♥", diamonds: "♦", clubs: "♣", spades: "♠" };

  function soundsOn() {
    return document.body.getAttribute("data-sounds") === "yes";
  }

  function unlockAudio() {
    var AC = window.AudioContext || window.webkitAudioContext;
    if (!AC) {
      return null;
    }
    if (!audioCtx) {
      audioCtx = new AC();
    }
    if (audioCtx.state === "suspended") {
      audioCtx.resume();
    }
    return audioCtx;
  }

  document.addEventListener("pointerdown", function () { unlockAudio(); }, true);
  document.addEventListener("keydown", function () { unlockAudio(); }, true);

  function recentlySounded() {
    try {
      return Date.now() - Number(sessionStorage.getItem("sound-at") || 0) < 700;
    } catch (err) {
      return false;
    }
  }

  function markSounded() {
    try {
      sessionStorage.setItem("sound-at", String(Date.now()));
    } catch (err) {}
  }

  function canHear() {
    if (!soundsOn()) {
      return false;
    }
    var ctx = unlockAudio();
    return !!(ctx && ctx.state === "running" && !recentlySounded());
  }

  function tone(freq, at, dur, type, gain) {
    var ctx = audioCtx;
    if (!ctx) {
      return;
    }
    var osc = ctx.createOscillator();
    var amp = ctx.createGain();
    osc.type = type || "sine";
    osc.frequency.value = freq;
    var start = ctx.currentTime + at;
    amp.gain.setValueAtTime(0.0001, start);
    amp.gain.exponentialRampToValueAtTime(gain, start + 0.02);
    amp.gain.exponentialRampToValueAtTime(0.0001, start + dur);
    osc.connect(amp);
    amp.connect(ctx.destination);
    osc.start(start);
    osc.stop(start + dur + 0.02);
  }

  function noise(at, dur, gain) {
    var ctx = audioCtx;
    if (!ctx) {
      return;
    }
    var length = Math.max(1, Math.floor(ctx.sampleRate * dur));
    var buffer = ctx.createBuffer(1, length, ctx.sampleRate);
    var data = buffer.getChannelData(0);
    var i;
    for (i = 0; i < length; i++) {
      data[i] = Math.random() * 2 - 1;
    }
    var src = ctx.createBufferSource();
    src.buffer = buffer;
    var filter = ctx.createBiquadFilter();
    filter.type = "highpass";
    filter.frequency.value = 900;
    var amp = ctx.createGain();
    var start = ctx.currentTime + at;
    amp.gain.setValueAtTime(gain, start);
    amp.gain.exponentialRampToValueAtTime(0.0001, start + dur);
    src.connect(filter);
    filter.connect(amp);
    amp.connect(ctx.destination);
    src.start(start);
    src.stop(start + dur);
  }

  function playChime() {
    if (!canHear()) {
      return 0;
    }
    markSounded();
    tone(523, 0, 0.16, "sine", 0.07);
    tone(784, 0.1, 0.28, "sine", 0.06);
    return 280;
  }

  function playStock() {
    if (!canHear()) {
      return 0;
    }
    markSounded();
    noise(0, 0.09, 0.05);
    tone(196, 0.02, 0.12, "triangle", 0.04);
    return 280;
  }

  function playSnap() {
    if (!canHear()) {
      return 0;
    }
    markSounded();
    noise(0, 0.06, 0.08);
    tone(140, 0, 0.08, "square", 0.03);
    return 220;
  }

  function playRake(count) {
    if (!canHear()) {
      return 0;
    }
    markSounded();
    var n = count < 1 ? 1 : count;
    var notes = n > 6 ? 6 : n;
    var i;
    for (i = 0; i < notes; i++) {
      tone(240 + i * 55, i * (n >= 5 ? 0.045 : 0.07), 0.16, n >= 5 ? "sawtooth" : "triangle", n >= 5 ? 0.035 : 0.045);
    }
    if (n >= 5) {
      tone(880, notes * 0.045, 0.32, "sine", 0.07);
    }
    noise(0, 0.05 + Math.min(n, 8) * 0.01, 0.04);
    return 280;
  }

  function cardKey(el) {
    return el.getAttribute("data-suit") + ":" + el.getAttribute("data-rank");
  }

  function keysFrom(selector) {
    var nodes = document.querySelectorAll(selector);
    var out = [];
    var i;
    for (i = 0; i < nodes.length; i++) {
      out.push(cardKey(nodes[i]));
    }
    return out;
  }

  function loadView() {
    try {
      var raw = sessionStorage.getItem("table-view");
      return raw ? JSON.parse(raw) : null;
    } catch (err) {
      return null;
    }
  }

  function saveView(view) {
    try {
      sessionStorage.setItem("table-view", JSON.stringify(view));
    } catch (err) {}
  }

  function keptCount(prev, now) {
    var have = {};
    var i;
    for (i = 0; i < now.length; i++) {
      have[now[i]] = true;
    }
    var n = 0;
    for (i = 0; i < prev.length; i++) {
      if (have[prev[i]]) {
        n++;
      }
    }
    return n;
  }

  function addedKeys(prev, now) {
    var have = {};
    var extra = [];
    var i;
    for (i = 0; i < prev.length; i++) {
      have[prev[i]] = (have[prev[i]] || 0) + 1;
    }
    for (i = 0; i < now.length; i++) {
      if (have[now[i]]) {
        have[now[i]]--;
      } else {
        extra.push(now[i]);
      }
    }
    return extra;
  }

  function removedSuffix(prev, now) {
    if (!prev || now.length > prev.length) {
      return [];
    }
    var i;
    for (i = 0; i < now.length; i++) {
      if (now[i] !== prev[i]) {
        return [];
      }
    }
    return prev.slice(now.length);
  }

  function describeMove(prev, now) {
    if (!prev) {
      return null;
    }
    var hand = now.hand || [];
    var discard = now.discard || [];
    if ((now.stock || 0) >= 30 && discard.length <= 1 && hand.length >= 10 && (prev.stock || 0) < 30) {
      return {
        gained: [], lost: [], taken: [], dropped: [],
        stockDown: false, yourTurn: !!now.yourTurn, wasTurn: !!prev.yourTurn
      };
    }
    var kept = keptCount(prev.hand || [], hand);
    return {
      gained: kept > 0 ? addedKeys(prev.hand || [], hand) : [],
      lost: kept > 0 ? addedKeys(hand, prev.hand || []) : [],
      taken: removedSuffix(prev.discard || [], discard),
      dropped: removedSuffix(discard, prev.discard || []),
      stockDown: (prev.stock || 0) > (now.stock || 0),
      yourTurn: !!now.yourTurn,
      wasTurn: !!prev.yourTurn
    };
  }

  function playDescribed(move) {
    if (!move) {
      return false;
    }
    if (!move.wasTurn && move.yourTurn) {
      return playChime() > 0;
    }
    if (move.taken.length) {
      return playRake(move.taken.length) > 0;
    }
    if (move.stockDown && !move.dropped.length) {
      return playStock() > 0;
    }
    if (move.dropped.length) {
      return playSnap() > 0;
    }
    return false;
  }

  function reduceMotion() {
    return window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  }

  function cardMeasure() {
    var sample = document.querySelector("button.card.yours, button.card.pile");
    if (!sample) {
      return { w: 65, h: 84 };
    }
    var rect = sample.getBoundingClientRect();
    if (rect.width < 24 || rect.width > 110 || rect.height < 24 || rect.height > 150) {
      return { w: 65, h: 84 };
    }
    return { w: rect.width, h: rect.height };
  }

  // A spot is always one card. A wide area, such as the hand or the pile
  // row, only supplies a place to start. It does not set the ghost's size.
  function cardSpot(el) {
    var size = cardMeasure();
    if (!el) {
      return { x: 0, y: 0, w: size.w, h: size.h };
    }
    var rect = el.getBoundingClientRect();
    var wide = rect.width > size.w * 1.8 || rect.height > size.h * 1.8;
    return {
      x: wide ? rect.left + (rect.width - size.w) / 2 : rect.left,
      y: wide ? rect.top + (rect.height - size.h) / 2 : rect.top,
      w: size.w,
      h: size.h
    };
  }

  function edgeSpot(el) {
    var size = cardMeasure();
    var rect = el.getBoundingClientRect();
    return {
      x: Math.max(rect.left, rect.right - size.w),
      y: rect.top + Math.max(0, (rect.height - size.h) / 2),
      w: size.w,
      h: size.h
    };
  }

  function pileSpot(pile, index, count) {
    var size = cardMeasure();
    var rect = pile.getBoundingClientRect();
    var x = rect.right - size.w - (count - 1 - index) * 12;
    if (x < rect.left) {
      x = rect.left;
    }
    return { x: x, y: rect.top, w: size.w, h: size.h };
  }

  function handCard(key) {
    var cards = document.querySelectorAll("button.card.yours");
    var i;
    for (i = 0; i < cards.length; i++) {
      if (cardKey(cards[i]) === key) {
        return cards[i];
      }
    }
    return null;
  }

  function glide(el, from, to, opts) {
    var dx = to.x - from.x;
    var dy = to.y - from.y;
    var arc = opts.arc || -16;
    var rot = opts.rot || 0;
    var dur = opts.dur || 420;
    var delay = opts.delay || 0;
    if (el.animate) {
      el.animate([
        { transform: "translate(0px, 0px) rotate(0deg)" },
        { transform: "translate(" + (dx * 0.55) + "px, " + (dy * 0.4 + arc) + "px) rotate(" + rot + "deg)", offset: 0.45 },
        { transform: "translate(" + dx + "px, " + dy + "px) rotate(0deg)" }
      ], { duration: dur, delay: delay, easing: "cubic-bezier(0.2, 0.7, 0.2, 1)", fill: "forwards" });
    }
    window.setTimeout(function () {
      if (el.parentNode) {
        el.parentNode.removeChild(el);
      }
    }, dur + delay + 40);
  }

  function flyFace(key, from, to, opts) {
    var parts = key.split(":");
    var suit = parts[0];
    var el = document.createElement("div");
    el.className = "card fly-card" + (suit === "hearts" || suit === "diamonds" ? " red" : "") + (opts.cls ? " " + opts.cls : "");
    el.style.left = from.x + "px";
    el.style.top = from.y + "px";
    el.innerHTML = '<span class="rank">' + parts[1] + '</span><span class="mark">' + (MARKS[suit] || "") + '</span>';
    document.body.appendChild(el);
    glide(el, from, to, opts);
  }

  function flyBack(fromEl, toEl) {
    var from = cardSpot(fromEl);
    var to = cardSpot(toEl);
    var el = document.createElement("div");
    el.className = "stock-back fly-card";
    el.style.left = from.x + "px";
    el.style.top = from.y + "px";
    document.body.appendChild(el);
    glide(el, from, to, { arc: -20, rot: -6, dur: 420, delay: 0 });
  }

  function launchFaces(keys, anchor, toHand) {
    var n = keys.length;
    var dur = n >= 5 ? 720 : n >= 3 ? 560 : 380;
    var stagger = n >= 5 ? 50 : n >= 3 ? 70 : 40;
    var arc = n >= 5 ? -36 : n >= 3 ? -24 : -14;
    var cls = n >= 5 ? "rake" : n >= 3 ? "fan" : "";
    var opp = document.querySelector(".back-stack") || document.querySelector(".opponent");
    var wide = anchor.getBoundingClientRect().width > cardMeasure().w * 1.8;
    var i;
    for (i = 0; i < n; i++) {
      var target = toHand ? handCard(keys[i]) : opp;
      if (target && toHand) {
        target.classList.add("arriving");
      }
      var from = wide ? pileSpot(anchor, i, n) : cardSpot(anchor);
      var to = target ? cardSpot(target) : from;
      flyFace(keys[i], from, to, {
        cls: i === n - 1 && n >= 5 ? "finale" : cls,
        arc: arc - i * 3,
        rot: (i % 2 === 0 ? -1 : 1) * (n >= 3 ? 6 : 2),
        dur: dur,
        delay: i * stagger
      });
    }
    if (toHand) {
      window.setTimeout(function () {
        var j;
        for (j = 0; j < n; j++) {
          var card = handCard(keys[j]);
          if (card) {
            card.classList.remove("arriving");
          }
        }
      }, dur + stagger * n + 50);
    }
  }

  function showMotion(move) {
    if (!move || reduceMotion()) {
      return;
    }
    var pile = document.querySelector(".pile-row") || document.querySelector(".discard");
    var stockEl = document.querySelector(".stock-back") || document.querySelector(".stock");
    var opp = document.querySelector(".back-stack") || document.querySelector(".opponent");
    var top = document.querySelector("button.card.pile.top");
    var handRow = document.querySelector(".hand-row") || document.querySelector(".your-side");
    if (move.gained.length && move.taken.length && pile) {
      launchFaces(move.taken.slice().reverse(), pile, true);
      return;
    }
    if (move.gained.length && move.stockDown && stockEl) {
      launchFaces(move.gained, stockEl, true);
      return;
    }
    if (move.lost.length && move.dropped.length && top && handRow) {
      top.classList.add("arriving");
      flyFace(move.dropped[move.dropped.length - 1], edgeSpot(handRow), cardSpot(top), { dur: 340, arc: -16, rot: 4 });
      window.setTimeout(function () { top.classList.remove("arriving"); }, 400);
      return;
    }
    if (!move.gained.length && move.taken.length && pile && opp) {
      launchFaces(move.taken.slice().reverse(), pile, false);
      return;
    }
    if (!move.gained.length && move.stockDown && stockEl && opp) {
      flyBack(stockEl, opp);
      return;
    }
    if (!move.lost.length && move.dropped.length && top && opp) {
      top.classList.add("arriving");
      flyFace(move.dropped[move.dropped.length - 1], cardSpot(opp), cardSpot(top), { dur: 340, arc: -16, rot: -4 });
      window.setTimeout(function () { top.classList.remove("arriving"); }, 400);
    }
  }

  function applyFresh(prev, gained) {
    var fresh = {};
    var nowMs = Date.now();
    var prevFresh = (prev && prev.fresh) || {};
    var want = {};
    var i;
    for (i = 0; i < gained.length; i++) {
      want[gained[i]] = true;
    }
    var hand = document.querySelectorAll("button.card.yours");
    for (i = 0; i < hand.length; i++) {
      var key = cardKey(hand[i]);
      var started = want[key] ? nowMs : prevFresh[key];
      if (!started || nowMs - started >= 5000) {
        continue;
      }
      fresh[key] = started;
      hand[i].classList.add("fresh");
      hand[i].style.animationDelay = (-(nowMs - started) / 1000) + "s";
    }
    return fresh;
  }

  function currentView() {
    var stock = document.querySelector(".stock-count");
    return {
      hand: keysFrom("button.card.yours"),
      discard: keysFrom("button.card.pile"),
      stock: stock ? parseInt(stock.textContent, 10) || 0 : 0,
      yourTurn: document.body.getAttribute("data-your-turn") === "yes",
      phase: document.body.getAttribute("data-phase") || "",
      fresh: {}
    };
  }

  function bootMotion() {
    var prev = loadView();
    var now = currentView();
    var move = describeMove(prev, now);
    now.fresh = applyFresh(prev, move ? move.gained : []);
    if (move) {
      showMotion(move);
      playDescribed(move);
    }
    saveView(now);
  }

  window.tableBeforeRefresh = function (msg) {
    if (!msg || !msg.yourHand) {
      return false;
    }
    var now = {
      hand: (msg.yourHand || []).map(function (card) { return card.suit + ":" + card.rank; }),
      discard: (msg.discard || []).map(function (card) { return card.suit + ":" + card.rank; }),
      stock: msg.stockCount || 0,
      yourTurn: msg.turn === msg.you
    };
    return playDescribed(describeMove(loadView(), now));
  };

  function fitFelt() {
    if (!document.body || !document.body.classList.contains("at-table")) {
      return;
    }
    var felt = document.querySelector(".felt");
    if (!felt) {
      return;
    }
    var floor = 0.66;
    function fits(scale) {
      felt.style.setProperty("--card-scale", String(scale));
      return felt.scrollHeight <= felt.clientHeight + 1;
    }
    if (fits(1)) {
      return;
    }
    var low = floor;
    var high = 1;
    var best = floor;
    var step;
    for (step = 0; step < 8; step++) {
      var mid = (low + high) / 2;
      if (fits(mid)) {
        best = mid;
        low = mid;
      } else {
        high = mid;
      }
    }
    felt.style.setProperty("--card-scale", String(Math.max(best, floor)));
  }

  var fitTimer;
  window.addEventListener("resize", function () {
    window.clearTimeout(fitTimer);
    fitTimer = window.setTimeout(fitFelt, 60);
  });

  markPlayable();
  bootMotion();
  fitFelt();
})();
