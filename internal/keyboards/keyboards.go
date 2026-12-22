package keyboards

import (
	"fmt"

	"bot/internal/db"
	"github.com/PaulSonOfLars/gotgbot/v2"
)

const (
	BtnUserChannels  = "📢 Our Channels"
	BtnUserHelp      = "❓ Help / How to Use"
	BtnAdminPage     = "Admin Page"
	BtnCreateLink    = "🔗 Create Link"
	BtnManageLinks   = "📂 Manage Links"
	BtnAddChannel    = "➕ Add Channel"
	BtnRemoveChannel = "🗑️ Remove Channel"
	BtnManageAdmins  = "👥 Manage Admins"
	BtnStats         = "📊 Stats"
	BtnBroadcast     = "📣 Broadcast"
	BtnSettings      = "⚙️ Settings"
	BtnBackToHome    = "🔙 Back to Home"
	BtnDone          = "✅ Done"
	BtnCancel        = "❌ Cancel"
	BtnSkip          = "⏭️ Skip"
	BtnYes           = "✅ Yes"
	BtnNo            = "❌ No"
	BtnUseSavedCh    = "📢 Use Saved Channels"
	BtnAddNewCh      = "➕ Add New Channel"
	BtnSkipForceJoin = "⏭️ Skip (No Force-Join)"
	BtnConfirmBcast  = "✅ Send Broadcast"
	BtnDirectJoin    = "🚪 Direct Join"
	BtnRequestJoin   = "📩 Request to Join"
)

func UserHome() gotgbot.ReplyMarkup {
	return &gotgbot.ReplyKeyboardMarkup{
		Keyboard: [][]gotgbot.KeyboardButton{
			{{Text: BtnUserChannels}, {Text: BtnUserHelp}},
		},
		ResizeKeyboard: true,
	}
}

func AdminHome() gotgbot.ReplyMarkup {
	return &gotgbot.ReplyKeyboardMarkup{
		Keyboard: [][]gotgbot.KeyboardButton{
			{{Text: BtnUserChannels}, {Text: BtnUserHelp}},
			{{Text: BtnAdminPage}},
		},
		ResizeKeyboard: true,
	}
}

func ChannelsDirectory(channels []db.Channel) gotgbot.InlineKeyboardMarkup {
	rows := make([][]gotgbot.InlineKeyboardButton, 0, len(channels))
	for _, ch := range channels {
		rows = append(rows, []gotgbot.InlineKeyboardButton{
			{Text: "📢 " + ch.Title, Url: ch.InviteLink},
		})
	}
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func AdminPanel() gotgbot.ReplyMarkup {
	return &gotgbot.ReplyKeyboardMarkup{
		Keyboard: [][]gotgbot.KeyboardButton{
			{{Text: BtnCreateLink}, {Text: BtnManageLinks}},
			{{Text: BtnAddChannel}, {Text: BtnRemoveChannel}},
			{{Text: BtnManageAdmins}, {Text: BtnStats}},
			{{Text: BtnBroadcast}, {Text: BtnSettings}},
			{{Text: BtnBackToHome}},
		},
		ResizeKeyboard: true,
	}
}

func RemoveKeyboard() gotgbot.ReplyMarkup {
	return &gotgbot.ReplyKeyboardRemove{
		RemoveKeyboard: true,
	}
}

func CreateCollect() gotgbot.ReplyMarkup {
	return &gotgbot.ReplyKeyboardMarkup{
		Keyboard: [][]gotgbot.KeyboardButton{
			{{Text: BtnDone}, {Text: BtnCancel}},
		},
		ResizeKeyboard: true,
	}
}

func YesNoCancel() gotgbot.ReplyMarkup {
	return &gotgbot.ReplyKeyboardMarkup{
		Keyboard: [][]gotgbot.KeyboardButton{
			{{Text: BtnYes}, {Text: BtnNo}},
			{{Text: BtnCancel}},
		},
		ResizeKeyboard: true,
	}
}

func CancelOnly() gotgbot.ReplyMarkup {
	return &gotgbot.ReplyKeyboardMarkup{
		Keyboard: [][]gotgbot.KeyboardButton{
			{{Text: BtnCancel}},
		},
		ResizeKeyboard: true,
	}
}

func SkipCancel() gotgbot.ReplyMarkup {
	return &gotgbot.ReplyKeyboardMarkup{
		Keyboard: [][]gotgbot.KeyboardButton{
			{{Text: BtnSkip}, {Text: BtnCancel}},
		},
		ResizeKeyboard: true,
	}
}

func CreateChannelsMenu() gotgbot.ReplyMarkup {
	return &gotgbot.ReplyKeyboardMarkup{
		Keyboard: [][]gotgbot.KeyboardButton{
			{{Text: BtnUseSavedCh}},
			{{Text: BtnAddNewCh}, {Text: BtnSkipForceJoin}},
			{{Text: BtnCancel}},
		},
		ResizeKeyboard: true,
	}
}

func BroadcastConfirm() gotgbot.ReplyMarkup {
	return &gotgbot.ReplyKeyboardMarkup{
		Keyboard: [][]gotgbot.KeyboardButton{
			{{Text: BtnConfirmBcast}, {Text: BtnCancel}},
		},
		ResizeKeyboard: true,
	}
}

func ChannelJoinType() gotgbot.ReplyMarkup {
	return &gotgbot.ReplyKeyboardMarkup{
		Keyboard: [][]gotgbot.KeyboardButton{
			{{Text: BtnDirectJoin}, {Text: BtnRequestJoin}},
			{{Text: BtnCancel}},
		},
		ResizeKeyboard: true,
	}
}

func ForceJoinPrompt(channels []db.Channel, code string) gotgbot.InlineKeyboardMarkup {
	rows := make([][]gotgbot.InlineKeyboardButton, 0, len(channels)+1)
	for _, ch := range channels {
		label := "📢 Join " + ch.Title
		if ch.RequiresRequest {
			label = "📩 Request to Join " + ch.Title
		}
		rows = append(rows, []gotgbot.InlineKeyboardButton{
			{Text: label, Url: ch.InviteLink},
		})
	}
	rows = append(rows, []gotgbot.InlineKeyboardButton{
		{Text: "✅ Verify / Joined", CallbackData: "verify:" + code},
	})
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func WizardChannelSelect(channels []db.Channel, selected map[int64]bool) gotgbot.InlineKeyboardMarkup {
	rows := make([][]gotgbot.InlineKeyboardButton, 0, len(channels)+2)
	for _, ch := range channels {
		prefix := "⬜ "
		if selected[ch.ChannelID] {
			prefix = "✅ "
		}
		rows = append(rows, []gotgbot.InlineKeyboardButton{
			{
				Text:         prefix + ch.Title,
				CallbackData: fmt.Sprintf("wiz_ch_toggle:%d", ch.ChannelID),
			},
		})
	}
	rows = append(rows, []gotgbot.InlineKeyboardButton{
		{Text: "☑️ Select All", CallbackData: "wiz_ch_all"},
		{Text: "✅ Confirm & Generate Link", CallbackData: "wiz_ch_done"},
	})
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func ManageLinksList(links []db.Link, page, totalPages int) gotgbot.InlineKeyboardMarkup {
	rows := make([][]gotgbot.InlineKeyboardButton, 0, len(links)+1)
	for _, l := range links {
		status := "🟢"
		if !l.IsActive {
			status = "🔴"
		}
		restrict := ""
		if l.ProtectContent {
			restrict = " 🔒"
		}
		timer := ""
		if l.AutoDeleteMinutes > 0 {
			timer = fmt.Sprintf(" ⏳%dm", l.AutoDeleteMinutes)
		}
		name := l.Code
		if l.Title != "" {
			name = fmt.Sprintf("%s (%s)", l.Title, l.Code)
		}
		label := fmt.Sprintf("%s %s (%d items | %d opens%s%s)", status, name, l.ItemCount, l.Opens, restrict, timer)
		rows = append(rows, []gotgbot.InlineKeyboardButton{
			{Text: label, CallbackData: fmt.Sprintf("link_view:%s:%d", l.Code, page)},
		})
	}

	var nav []gotgbot.InlineKeyboardButton
	if page > 0 {
		nav = append(nav, gotgbot.InlineKeyboardButton{
			Text:         "⬅️ Prev",
			CallbackData: fmt.Sprintf("links_page:%d", page-1),
		})
	}
	if page+1 < totalPages {
		nav = append(nav, gotgbot.InlineKeyboardButton{
			Text:         "Next ➡️",
			CallbackData: fmt.Sprintf("links_page:%d", page+1),
		})
	}
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func LinkDetail(link *db.Link, page int) gotgbot.InlineKeyboardMarkup {
	protectLabel := "🔓 Restrict: OFF"
	if link.ProtectContent {
		protectLabel = "🔒 Restrict: ON"
	}
	activeLabel := "🔴 Disabled (Tap to Enable)"
	if link.IsActive {
		activeLabel = "🟢 Active (Tap to Disable)"
	}
	delLabel := "⏳ Auto-Delete: OFF"
	if link.AutoDeleteMinutes > 0 {
		delLabel = fmt.Sprintf("⏳ Auto-Delete: %dm", link.AutoDeleteMinutes)
	}
	maxLabel := "🔢 Max Opens: ∞"
	if link.MaxOpens > 0 {
		maxLabel = fmt.Sprintf("🔢 Max Opens: %d", link.MaxOpens)
	}
	expLabel := "⏰ Expiry: None"
	if link.ExpiresAt != nil {
		expLabel = "⏰ Expiry: Set"
	}

	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{Text: "👁️ Preview Items", CallbackData: fmt.Sprintf("link_preview:%s", link.Code)},
				{Text: "➕ Add More Items", CallbackData: fmt.Sprintf("link_add_items:%s:%d", link.Code, page)},
			},
			{
				{Text: protectLabel, CallbackData: fmt.Sprintf("link_toggle_protect:%s:%d", link.Code, page)},
				{Text: delLabel, CallbackData: fmt.Sprintf("link_edit_del:%s:%d", link.Code, page)},
			},
			{
				{Text: maxLabel, CallbackData: fmt.Sprintf("link_edit_max:%s:%d", link.Code, page)},
				{Text: expLabel, CallbackData: fmt.Sprintf("link_edit_exp:%s:%d", link.Code, page)},
			},
			{
				{Text: "📢 Edit Force-Join Channels", CallbackData: fmt.Sprintf("link_edit_ch:%s:%d", link.Code, page)},
			},
			{
				{Text: activeLabel, CallbackData: fmt.Sprintf("link_toggle_active:%s:%d", link.Code, page)},
			},
			{
				{Text: "🗑️ Delete Link", CallbackData: fmt.Sprintf("link_delete_ask:%s:%d", link.Code, page)},
				{Text: "⬅️ Back", CallbackData: fmt.Sprintf("links_page:%d", page)},
			},
		},
	}
}

func LinkDeleteConfirm(code string, page int) gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{
				{Text: "✅ Yes, Delete", CallbackData: fmt.Sprintf("link_delete_confirm:%s:%d", code, page)},
				{Text: "❌ Cancel", CallbackData: fmt.Sprintf("link_view:%s:%d", code, page)},
			},
		},
	}
}

func EditLinkChannels(code string, page int, allChannels []db.Channel, attached map[int64]bool) gotgbot.InlineKeyboardMarkup {
	rows := make([][]gotgbot.InlineKeyboardButton, 0, len(allChannels)+1)
	for _, ch := range allChannels {
		prefix := "⬜ "
		if attached[ch.ChannelID] {
			prefix = "✅ "
		}
		rows = append(rows, []gotgbot.InlineKeyboardButton{
			{
				Text:         prefix + ch.Title,
				CallbackData: fmt.Sprintf("link_ch_toggle:%s:%d:%d", code, ch.ChannelID, page),
			},
		})
	}
	rows = append(rows, []gotgbot.InlineKeyboardButton{
		{Text: "⬅️ Done / Back", CallbackData: fmt.Sprintf("link_view:%s:%d", code, page)},
	})
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func ManageChannels(channels []db.Channel) gotgbot.InlineKeyboardMarkup {
	rows := make([][]gotgbot.InlineKeyboardButton, 0, len(channels))
	for _, ch := range channels {
		status := "🟢"
		if !ch.IsActive {
			status = "🔴"
		}
		mode := "🚪"
		if ch.RequiresRequest {
			mode = "📩"
		}
		rows = append(rows, []gotgbot.InlineKeyboardButton{
			{Text: fmt.Sprintf("%s %s %s", status, mode, ch.Title), CallbackData: fmt.Sprintf("ch_toggle:%d", ch.ChannelID)},
			{Text: "🗑️ Delete", CallbackData: fmt.Sprintf("ch_delete:%d", ch.ChannelID)},
		})
	}
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func ManageAdmins(admins []db.Admin, isSuperAdminFn func(int64) bool, viewerID int64) gotgbot.InlineKeyboardMarkup {
	rows := make([][]gotgbot.InlineKeyboardButton, 0, len(admins)+1)
	rows = append(rows, []gotgbot.InlineKeyboardButton{
		{Text: "➕ Add Admin", CallbackData: "admin_add"},
	})
	for _, a := range admins {
		isSuper := isSuperAdminFn(a.UserID)
		if isSuper {
			rows = append(rows, []gotgbot.InlineKeyboardButton{
				{Text: fmt.Sprintf("👑 %d (Super Admin)", a.UserID), CallbackData: "noop"},
			})
			continue
		}
		if a.UserID == viewerID {
			rows = append(rows, []gotgbot.InlineKeyboardButton{
				{Text: fmt.Sprintf("👤 %d (You)", a.UserID), CallbackData: "noop"},
			})
			continue
		}
		rows = append(rows, []gotgbot.InlineKeyboardButton{
			{Text: fmt.Sprintf("🗑️ Remove %d", a.UserID), CallbackData: fmt.Sprintf("admin_remove:%d", a.UserID)},
		})
	}
	return gotgbot.InlineKeyboardMarkup{InlineKeyboard: rows}
}

func SettingsMenu() gotgbot.InlineKeyboardMarkup {
	return gotgbot.InlineKeyboardMarkup{
		InlineKeyboard: [][]gotgbot.InlineKeyboardButton{
			{{Text: "✏️ Edit Force-Sub Prompt", CallbackData: "settings_edit_prompt"}},
		},
	}
}
