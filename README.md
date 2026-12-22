<div align="center">

# 🤖 Telegram Content Store & Deep-Link Bot

**A fast, production-ready Telegram File & Content Store Bot written in Go with SQLite (WAL), dynamic admins, private Request-to-Join force-sub, and persistent auto-delete.**

[![Go Version](https://img.shields.io/badge/Go-1.22+-00ADD8?style=for-the-badge&logo=go&logoColor=white)](https://go.dev/)
[![gotgbot v2](https://img.shields.io/badge/gotgbot-v2-26A5E4?style=for-the-badge&logo=telegram&logoColor=white)](https://github.com/PaulSonOfLars/gotgbot)
[![SQLite WAL](https://img.shields.io/badge/SQLite-WAL%20Mode-003B57?style=for-the-badge&logo=sqlite&logoColor=white)](https://pkg.go.dev/modernc.org/sqlite)
[![CGO Free](https://img.shields.io/badge/CGO-Free-success?style=for-the-badge)](#)

</div>

---

## ✨ Key Features

- **Zero Local Media Storage (`file_id` Engine):** Photos, videos, documents/ZIPs, audio, voice notes, stickers, GIFs, and video notes are never downloaded to disk. Only Telegram `file_id` references and captions/text are stored in SQLite.
- **Unified Start Page:**
  - **Normal Users** see `📢 Our Channels` and `❓ Help / How to Use`.
  - **Admins** see the same normal user interface **plus** an extra `Admin Page` button.
- **Unlimited Dynamic Admins:**
  - `SUPER_ADMIN_IDS` from `.env` are seeded on startup and protected from removal.
  - Add or remove admins anytime inside the bot (`👥 Manage Admins`).
- **Step-by-Step `🔗 Create Link` Wizard:**
  - Collect unlimited media/text items in exact order (`✅ Done` / `❌ Cancel` at every step).
  - **Album Grouping (`sendMediaGroup`):** Automatically groups album photos/videos/documents/audio into clean Telegram albums (2–10 items) on delivery while preserving order for single items & text.
  - Optional **Link Title** and **Custom Short Code** (`?start=your_code`) or auto-generated short code.
  - Toggle `protect_content` (`Yes` / `No`) to block forwarding, copying, and saving.
  - Custom auto-delete timer in minutes (`Yes` / `No` + positive integer).
  - Optional **Max Unlocks Limit** and **Expiry Duration (hours)**.
  - Flexible Force-Join setup (`📢 Use Saved Channels`, `➕ Add New Channel`, or `⏭️ Skip (No Force-Join)`).
  - Generates a short deep-link: `https://t.me/<bot_username>?start=<code>`.
- **Force-Join (Direct Join + Private Request-to-Join):**
  - Add channels via forwarded message, `@username`, `https://t.me/username`, or `-100... <invite_link>`.
  - **`🚪 Direct Join`:** Verifies membership via `getChatMember`.
  - **`📩 Request to Join`:** Tracks `chat_join_request` updates in SQLite so users only send a join request and tap **`✅ Verify / Joined`** to unlock.
- **Full Link Management (`📂 Manage Links`):** Paginated list with title/opens/items/timer/restrict stats, URL copy, item preview, **`➕ Add More Items`**, toggle restrict, edit auto-delete timer, edit max opens, edit expiry, edit force-join channels, enable/disable, and delete.
- **Persistent Auto-Delete Scheduler:** Background 10-second ticker deletes expired messages from `scheduled_deletions` across restarts and handles `429 Retry-After`.
- **Rate-Limited Broadcast (`📣 Broadcast`):** ~25 msg/sec worker pool with `429 Retry-After` backoff, automatic inactive/blocked user cleanup, and final delivery report.

---

## 🎛️ Bot Navigation & Buttons

### Home Page
| Role | Reply Keyboard Buttons |
| :--- | :--- |
| **Normal User** | `📢 Our Channels` \| `❓ Help / How to Use` |
| **Admin** | `📢 Our Channels` \| `❓ Help / How to Use` <br> `Admin Page` |

### Admin Panel (`Admin Page`)
```text
┌─────────────────────┬─────────────────────┐
│   🔗 Create Link    │   📂 Manage Links   │
├─────────────────────┼─────────────────────┤
│   ➕ Add Channel    │  🗑️ Remove Channel  │
├─────────────────────┼─────────────────────┤
│   👥 Manage Admins  │      📊 Stats       │
├─────────────────────┼─────────────────────┤
│    📣 Broadcast     │     ⚙️ Settings     │
├─────────────────────┴─────────────────────┤
│             🔙 Back to Home             │
└───────────────────────────────────────────┘
```

---

## 🚀 Quick Start (Clone & Run)

### 1. Clone the Repository
```bash
git clone https://github.com/rythnx/Bot.git
cd Bot
```

### 2. Configure Environment
```bash
cp .env.example .env
```
Edit `.env` with your credentials:
```env
BOT_TOKEN=123456789:ABCdefGHIjklMNOpqrsTUVwxyz
SUPER_ADMIN_IDS=123456789,987654321
DB_PATH=bot.db
```
- `BOT_TOKEN`: Get it from [@BotFather](https://t.me/BotFather).
- `SUPER_ADMIN_IDS`: Comma-separated Telegram numeric user IDs (get yours from [@userinfobot](https://t.me/userinfobot)).
- `DB_PATH`: SQLite database file path (default `bot.db`).

### 3. Install Dependencies & Run
```bash
go mod tidy
go build -o bot ./cmd/bot
./bot
```

Or run directly without building a binary:
```bash
go run ./cmd/bot
```

### 4. Run Tests
```bash
go test ./...
```

---

## 📢 Channel-Admin Permissions (Force-Join)

For Force-Join verification (**Direct Join** and **Request-to-Join**) to work:
1. Add your bot as an **Administrator** in every target channel or group.
2. Enable **Invite Users via Link** permission for the bot.
3. When adding a channel in the bot (`➕ Add Channel` or inside `🔗 Create Link`):
   - **Public channel:** Send `@username`, `https://t.me/username`, or forward any message from it.
   - **Private channel:** Forward any message from the channel, or send `-100<channel_id> https://t.me/+<invite_hash>`.
   - Choose **`🚪 Direct Join`** or **`📩 Request to Join`**.

---

## 🖥️ VPS Deployment (`systemd`)

1. Build and place files in `/opt/tgbot`:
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

3. Enable, start, and view logs:
```bash
sudo systemctl daemon-reload
sudo systemctl enable --now tgbot
sudo journalctl -u tgbot -f
```

---

## 📁 Project Structure

```text
Bot/
├── cmd/bot/main.go               # Entrypoint, polling, scheduler, graceful shutdown
├── internal/
│   ├── config/config.go          # .env & environment loader
│   ├── db/                       # SQLite (WAL), schema, migrations, queries & tests
│   ├── handlers/                 # Command, message, callback, wizard & join-request handlers
│   ├── keyboards/                # Reply & inline keyboards
│   ├── scheduler/                # Persistent 10s background message deleter
│   └── state/                    # Mutex-protected wizard state & user cooldowns
├── .env.example
├── .gitignore
├── go.mod
└── README.md
```
