// A table message means the server has a new public view. Reload it.
(function () {
  if (!window.WebSocket) {
    return;
  }
  var delay = 1000;
  var stopped = false;
  var retry;

  function connect() {
    if (stopped) {
      return;
    }
    var proto = location.protocol === "https:" ? "wss://" : "ws://";
    var socket = new WebSocket(proto + location.host + "/events");
    socket.addEventListener("open", function () {
      delay = 1000;
    });
    socket.addEventListener("message", function (ev) {
      var msg;
      try {
        msg = JSON.parse(ev.data);
      } catch (err) {
        return;
      }
      if (msg && msg.ready === true) {
        return;
      }
      if (window.tableLeaving) {
        return;
      }
      window.tableLeaving = true;
      stopped = true;
      var wait = 0;
      if (typeof window.tableBeforeRefresh === "function") {
        try {
          if (window.tableBeforeRefresh(msg)) {
            wait = 320;
          }
        } catch (err) {}
      }
      if (document.body && document.body.classList.contains("at-table")) {
        try {
          sessionStorage.setItem("table-scroll", String(window.scrollY));
        } catch (err) {}
      }
      window.setTimeout(function () {
        window.location.reload();
      }, wait);
    });
    socket.addEventListener("close", function () {
      if (stopped) {
        return;
      }
      window.clearTimeout(retry);
      retry = window.setTimeout(connect, delay);
      if (delay < 8000) {
        delay *= 2;
      }
    });
  }

  connect();
})();
