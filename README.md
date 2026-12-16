# gin-rummy

House rummy for two browsers.

## Run locally

From this folder in PowerShell:

```powershell
$env:SESSION_SECRET = "local-dev-secret"
go run ./cmd/server
```

Open http://127.0.0.1:8080. The first visit creates the two accounts. Later accounts are created on the Admin page. Use a second browser, or a private window, for the other player.

Use the same `SESSION_SECRET` on later starts or both players log in again. The database file is `ginrummy.db` in this folder.

See [hosting.md](hosting.md) for a saved secret and how to give the other player a link.
