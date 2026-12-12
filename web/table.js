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
})();
