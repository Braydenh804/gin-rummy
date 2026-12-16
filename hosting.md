# Launch and hosting

The game process listens only on this computer (`127.0.0.1`). Passwords go over HTTPS once someone is joining from another device. Do not port-forward port 8080 to the internet.

The first visit creates the first two accounts, then setup closes. Add later accounts from the Admin page. There is no public registration. A player changes their own password on Settings. Resetting a password on Admin signs that person's other browsers out. Use two different browsers, or one normal window and one private window. One browser profile shares a single login, so both people would be the same player.

A password must be at least 8 characters. Keep `SESSION_SECRET` the same across restarts. If it changes, both of you have to log in again. The accounts stay in the database.

## One-time setup

Install Go, then open a new terminal so `go` is on `PATH`. From the repo:

```powershell
cd C:\H-Development\gin-rummy
go version
```

Create a session secret and keep it somewhere that is not git:

```powershell
$bytes = New-Object byte[] 32
[System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
$secret = [Convert]::ToBase64String($bytes)
[System.Environment]::SetEnvironmentVariable("SESSION_SECRET", $secret, "User")
$env:SESSION_SECRET = $secret
```

Open a new terminal after the `SetEnvironmentVariable` line if you want later windows to see it. For the window you are in, the `$env:SESSION_SECRET` line is enough.

## Play on this computer

In the repo:

```powershell
cd C:\H-Development\gin-rummy
$env:SESSION_SECRET = [System.Environment]::GetEnvironmentVariable("SESSION_SECRET", "User")
$env:GAME_DB = "ginrummy.db"
go run ./cmd/server
```

Leave that window open. The log line says `listening on 127.0.0.1:8080`.

1. Open `http://127.0.0.1:8080` and create the first account.
2. Open a private window, or a second browser, to the same address and create the second account.
3. In one window, choose **Start a table** on House Rummy. In the other, choose **Join**. Pick who deals, then both choose **Ready**. The player who deals does not go first.

`ginrummy.db` in the repo folder is the whole game: accounts, the sitting, and past hands. It is not in git. Copy that file when you want a backup. Stop the server before copying it.

To stop the game, press `Ctrl+C` in the server window.

## Let her join from her own phone or laptop

She cannot open `127.0.0.1` from her device. That address is only this computer. Put Cloudflare Tunnel in front of the game. The tunnel is HTTPS. She uses the `https://` link it prints. Your computer has to stay on, awake, and connected.

Install `cloudflared` if `cloudflared` is not already a command: [https://developers.cloudflare.com/cloudflare-one/connections/connect-apps/downloads/](https://developers.cloudflare.com/cloudflare-one/connections/connect-apps/downloads/).

### A link for tonight

Start the game as in the section above, on port 8080. In a second terminal:

```powershell
cloudflared tunnel --url http://127.0.0.1:8080
```

The command prints a line like `https://something.trycloudflare.com`. Send her that exact link.

1. You open the link and create your account, or log in if it already exists.
2. She opens the same link on her phone and creates hers, or logs in.
3. One of you chooses **Start a table** on House Rummy. The other chooses **Join**. Pick who deals, then both choose **Ready**. The player who deals does not go first.

That hostname changes every time you start `cloudflared`. When you stop the tunnel, her link stops working. `Ctrl+C` stops the tunnel. Stop the game the same way in its own window.

### A link that stays the same

This needs a free Cloudflare account and a domain that uses Cloudflare for DNS.

```powershell
cloudflared tunnel login
cloudflared tunnel create gin-rummy
```

`tunnel create` prints a tunnel id and writes a credentials file under `%USERPROFILE%\.cloudflared\`. Create `%USERPROFILE%\.cloudflared\config.yml`:

```yaml
tunnel: gin-rummy
credentials-file: C:\Users\YOU\.cloudflared\TUNNEL-ID.json

ingress:
  - hostname: rummy.example.com
    service: http://127.0.0.1:8080
  - service: http_status:404
```

Replace `YOU`, `TUNNEL-ID`, and `rummy.example.com` with your Windows user name, the id from `tunnel create`, and the hostname you want. Then:

```powershell
cloudflared tunnel route dns gin-rummy rummy.example.com
```

Start the game on port 8080, then in a second terminal:

```powershell
cloudflared tunnel run gin-rummy
```

She uses `https://rummy.example.com`. That address stays put across restarts, as long as both windows are running.

## HTTPS on this computer only

Caddy serves the table at `https://localhost:8443` for browsers on this machine. It does not let her phone reach the game. The `Caddyfile` in the repo proxies that address to `127.0.0.1:8080`.

Start the game on port 8080, then in a second terminal from the repo:

```powershell
caddy run
```

If `caddy` is not found, open a new terminal after installing it, or run `caddy.exe` from the folder winget used. The first run may ask to install a local certificate. Trust it if you want the browser to open the page without a warning.

## What not to do

- Do not forward port 8080 on the router. The login would travel over plain HTTP.
- Do not put `SESSION_SECRET` or `ginrummy.db` in git.
- Do not run two servers against the same `ginrummy.db`.
