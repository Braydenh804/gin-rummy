// Hand cards can be chosen together. A discard pick keeps a single pile card.
(function () {
  function paint(button, on) {
    button.classList.toggle("selected", on);
    button.setAttribute("aria-pressed", on ? "true" : "false");
  }

  document.addEventListener("click", function (event) {
    var target = event.target;
    if (!target || typeof target.closest !== "function") {
      return;
    }
    var button = target.closest("button.card");
    if (!button) {
      return;
    }
    if (button.classList.contains("pile")) {
      var piles = document.querySelectorAll("button.card.pile");
      for (var i = 0; i < piles.length; i++) {
        if (piles[i] !== button) {
          paint(piles[i], false);
        }
      }
      paint(button, true);
      return;
    }
    if (button.classList.contains("yours")) {
      paint(button, !button.classList.contains("selected"));
    }
  });

  document.addEventListener("submit", function (event) {
    var form = event.target;
    if (!form || !form.classList || !form.classList.contains("needs-cards")) {
      return;
    }
    var stale = form.querySelectorAll("input.picked");
    for (var i = 0; i < stale.length; i++) {
      stale[i].remove();
    }
    if (form.classList.contains("needs-pile")) {
      var pile = document.querySelector("button.card.pile.selected");
      if (!pile) {
        event.preventDefault();
        return;
      }
      addField(form, "index", pile.getAttribute("data-index"));
      return;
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
    for (var c = 0; c < cards.length; c++) {
      addField(form, "card", cards[c].getAttribute("data-suit") + ":" + cards[c].getAttribute("data-rank"));
    }
  });

  function addField(form, name, value) {
    var input = document.createElement("input");
    input.type = "hidden";
    input.name = name;
    input.value = value;
    input.className = "picked";
    form.appendChild(input);
  }
})();
