// A table event means the server has a new public view. Reload it.
(function () {
  if (!window.EventSource) {
    return;
  }
  var stream = new EventSource("events");
  stream.addEventListener("table", function () {
    window.location.reload();
  });
})();
