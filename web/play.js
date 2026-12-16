(function () {
  document.addEventListener("click", function (event) {
    var card = event.target.closest("button.card.yours");
    if (!card) {
      return;
    }
    var on = !card.classList.contains("selected");
    card.classList.toggle("selected", on);
    card.setAttribute("aria-pressed", on ? "true" : "false");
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
      var id = cards[c].getAttribute("data-id");
      add(form, "card", id);
      var rank = document.querySelector('select.as-rank[data-for="' + id + '"]');
      var suit = document.querySelector('select.as-suit[data-for="' + id + '"]');
      var color = document.querySelector('select.as-color[data-for="' + id + '"]');
      if (rank || suit || color) {
        add(form, "as", id + "=" + (rank ? rank.value : "") + ":" + (suit ? suit.value : "") + ":" + (color ? color.value : ""));
      }
    }
  });

  function add(form, name, value) {
    var input = document.createElement("input");
    input.type = "hidden";
    input.className = "picked";
    input.name = name;
    input.value = value;
    form.appendChild(input);
  }
})();
