# Telegram File/Content Store & Deep-Link Bot (Go)

A high-performance, SQLite-backed Telegram File & Content Store bot built with Go, `gotgbot/v2`, and `modernc.org/sqlite` (CGO-free, WAL mode).

## Features

- **Zero Local Media Storage (`file_id` based):** Photos, videos, documents/ZIPs, audio, voice, stickers, GIFs, and video notes are never downloaded or stored on disk—only Telegram `file_id` references and captions/text are stored in SQLite (`bot.db`).
- **Normal User Start Page + Extra Admin Button:**
  - Every user gets a clean start interface with **`📢 Our Channels`** and **`❓ Help / How to Use`**.
  - Admins get the exact same interface plus an extra **`Admin Page`** button.
- **Unlimited Dynamic Admin System:**
  - Super admins from `SUPER_ADMIN_IDS` are seeded on startup and protected from removal.
  - Admins can add or remove other admins directly from the bot (`👥 Manage Admins`).
- **Reply-Keyboard Admin Panel:**
  - `🔗 Create Link` | `📂 Manage Links`
  - `➕ Add Channel` | `🗑️ Remove Channel`
  - `👥 Manage Admins` | `📊 Stats`
  - `📣 Broadcast` | `⚙️ Settings`
  - `🔙 Back to Home`
- **Step-by-Step `🔗 Create Link` Wizard:**
  - Collect unlimited media/text items in order (`✅ Done` / `❌ Cancel` at every step).
  - Toggle `protect_content` (`Yes` / `No`) to prevent forwarding, copying, or saving.
  - Enable custom auto-delete timer in minutes (`Yes` / `No` + positive integer).
  - Flexible Force-Join setup (`📢 Use Saved Channels`, `➕ Add New Channel`, or `⏭️ Skip (No Force-Join)`).
  - Generates a unique short deep-link (`https://t.me/<bot_username>?start=<code>`).
- **Force-Join Channels (Direct Join & Private Request-to-Join):**
  - Supports adding channels via forwarded message, `@username`, `https://t.me/username`, or `-100... <invite_link>`.
  - Choose between **`🚪 Direct Join`** (checks membership via `getChatMember`) and **`📩 Request to Join`** (tracks `chat_join_request` updates in SQLite so users only need to send a join request and tap **`✅ Verify / Joined`**).
- **Manage Links:** Paginated list with opens/items/timer/restrict stats, URL copy, item preview, toggle restrict, edit auto-delete timer, edit force-join channels, enable/disable, and delete.
- **Persistent Auto-Delete Scheduler:** Background 10-second ticker deletes expired messages from `scheduled_deletions` across restarts and handles `429 Retry-After`.
- **Rate-Limited Broadcast:** Worker pool (~25 msg/sec) with `429 Retry-After` backoff, automatic inactive/blocked user marking, and final delivery report.
- **Graceful Shutdown & Structured Logging:** Handles `SIGINT`/`SIGTERM` cleanly with `log/slog`.

## Project Structure

```text
cmd/bot/main.go               # Entrypoint, polling, scheduler, graceful shutdown
internal/config/config.go     # .env & environment variable loader
internal/db/                  # SQLite connection (WAL), schema, migrations, queries
internal/handlers/            # Command, message, callback, wizard, and join-request handlers
internal/keyboards/           # Reply and inline keyboard builders
internal/scheduler/           # Persistent 10s background message deleter
internal/state/               # Mutex-protected per-admin wizard state & user cooldowns
```

## Quick Setup

1. **Clone & configure environment:**
   ```bash
   cp .env.example .env
   ```
   Edit `.env`:
   - `BOT_TOKEN`: Your bot token from [@BotFather](https://t.me/BotFather)
   - `SUPER_ADMIN_IDS`: Comma-separated Telegram user IDs of super admins
   - `DB_PATH`: SQLite file path (default `bot.db`)

2. **Build & Run:**
   ```bash
   go mod tidy
   go build -o bot ./cmd/bot
   ./bot
   ```

## Channel-Admin Permissions (Force-Join)

For Force-Join verification (both Direct Join and Request-to-Join) to work:
1. Add your bot as an **Administrator** in every target channel/group.
2. Grant the bot **Invite Users via Link** permission (required for `getChatMember`, `exportChatInviteLink`, and `createChatInviteLink` with `creates_join_request`).
3. For private channels, forward any message from the channel or send `-100<channel_id> https://t.me/+<invite_hash>`.

## VPS `systemd` Deployment

1. Build the binary and place it in `/opt/tgbot`:
   ```bash
   sudo mkdir -p /opt/tgbot
   go build -o /opt/tgbot/bot ./cmd/bot
   sudo cp .env /opt/tgbot/.env
   ```

2. Create `/etc/systemd/system/tgbot.service`:
   ```ini
   [Unit]
   Description=Telegram Content Store Bot
   After=network-online.target
   Wants=network-online.target

   [Service]
   Type=simple
   User=www-data
   WorkingDirectory=/opt/tgbot
   ExecStart=/opt/tgbot/bot
   Restart=always
   RestartSec=5
   LimitNOFILE=65536

   [Install]
   WantedBy=multi-user.target
   ```

3. Enable and start:
   ```bash
   sudo systemctl daemon-reload
   sudo systemctl enable --now tgbot
   sudo journalctl -u tgbot -f
   ```
