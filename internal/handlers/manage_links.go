package handlers

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"bot/internal/db"
	"bot/internal/keyboards"
	"bot/internal/state"
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

const linksPerPage = 8

func (h *Handler) showManageLinks(b *gotgbot.Bot, chatID int64, page int, editMsgID int64) error {
	if page < 0 {
		page = 0
	}
	links, total, err := h.store.ListLinks(h.ctx, linksPerPage, page*linksPerPage)
	if err != nil {
		h.log.Error("failed to list links", "error", err)
		_, _ = b.SendMessage(chatID, "⚠️ Failed to load links.", nil)
		return err
	}

	if total == 0 {
		text := "📂 <b>Manage Links</b>\n\nNo links created yet. Tap <b>🔗 Create Link</b> to make one."
		if editMsgID > 0 {
			_, _, err := b.EditMessageText(&gotgbot.EditMessageTextOpts{
				Text:      text,
				ChatId:    chatID,
				MessageId: editMsgID,
				ParseMode: "HTML",
			})
			return err
		}
		_, err := b.SendMessage(chatID, text, &gotgbot.SendMessageOpts{ParseMode: "HTML"})
		return err
	}

	totalPages := (total + linksPerPage - 1) / linksPerPage
	if page >= totalPages {
		page = totalPages - 1
		links, total, err = h.store.ListLinks(h.ctx, linksPerPage, page*linksPerPage)
		if err != nil {
			return err
		}
	}

	text := fmt.Sprintf("📂 <b>Manage Links</b> (Total: %d | Page %d/%d)\nTap a link to view or edit:", total, page+1, totalPages)
	markup := keyboards.ManageLinksList(links, page, totalPages)

	if editMsgID > 0 {
		_, _, err := b.EditMessageText(&gotgbot.EditMessageTextOpts{
			Text:        text,
			ChatId:      chatID,
			MessageId:   editMsgID,
			ParseMode:   "HTML",
			ReplyMarkup: markup,
		})
		return err
	}
	_, err = b.SendMessage(chatID, text, &gotgbot.SendMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: markup,
	})
	return err
}

func (h *Handler) showLinkDetail(b *gotgbot.Bot, chatID int64, code string, page int, editMsgID int64) error {
	link, err := h.store.GetLink(h.ctx, code)
	if errors.Is(err, db.ErrNotFound) {
		return h.showManageLinks(b, chatID, page, editMsgID)
	}
	if err != nil {
		return err
	}

	channels, err := h.store.GetLinkChannels(h.ctx, code)
	if err != nil {
		channels = nil
	}

	status := "🟢 Active"
	if !link.IsActive {
		status = "🔴 Disabled"
	}
	restrict := "No"
	if link.ProtectContent {
		restrict = "Yes (Protected)"
	}
	autoDel := "Off"
	if link.AutoDeleteMinutes > 0 {
		autoDel = fmt.Sprintf("%d min", link.AutoDeleteMinutes)
	}

	shareURL := fmt.Sprintf("https://t.me/%s?start=%s", h.botUsername, link.Code)
	text := fmt.Sprintf(
		"🔗 <b>Link Details: %s</b>\n\n"+
			"📋 <b>URL:</b> <code>%s</code>\n"+
			"📊 <b>Status:</b> %s\n"+
			"👁️ <b>Opens:</b> %d\n"+
			"📦 <b>Items:</b> %d\n"+
			"🔒 <b>Restricted:</b> %s\n"+
			"⏳ <b>Auto-Delete:</b> %s\n"+
			"📢 <b>Force-Join Channels:</b> %d",
		escapeHTML(link.Code),
		escapeHTML(shareURL),
		status,
		link.Opens,
		link.ItemCount,
		restrict,
		autoDel,
		len(channels),
	)

	markup := keyboards.LinkDetail(link, page)
	if editMsgID > 0 {
		_, _, err := b.EditMessageText(&gotgbot.EditMessageTextOpts{
			Text:        text,
			ChatId:      chatID,
			MessageId:   editMsgID,
			ParseMode:   "HTML",
			ReplyMarkup: markup,
		})
		return err
	}
	_, err = b.SendMessage(chatID, text, &gotgbot.SendMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: markup,
	})
	return err
}

func (h *Handler) handleManageLinksCallback(b *gotgbot.Bot, ctx *ext.Context, data string) error {
	cq := ctx.CallbackQuery
	chatID := cq.Message.GetChat().Id
	msgID := cq.Message.GetMessageId()
	parts := strings.Split(data, ":")

	switch parts[0] {
	case "links_page":
		if len(parts) < 2 {
			return nil
		}
		page, _ := strconv.Atoi(parts[1])
		_, _ = cq.Answer(b, nil)
		return h.showManageLinks(b, chatID, page, msgID)

	case "link_view":
		if len(parts) < 3 {
			return nil
		}
		page, _ := strconv.Atoi(parts[2])
		_, _ = cq.Answer(b, nil)
		return h.showLinkDetail(b, chatID, parts[1], page, msgID)

	case "link_preview":
		if len(parts) < 2 {
			return nil
		}
		code := parts[1]
		items, err := h.store.GetLinkItems(h.ctx, code)
		if err != nil || len(items) == 0 {
			_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "No items to preview.", ShowAlert: true})
			return nil
		}
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: fmt.Sprintf("Sending %d preview item(s)...", len(items))})
		for _, it := range items {
			_, _ = sendLinkItem(b, chatID, it, false)
		}
		return nil

	case "link_toggle_protect":
		if len(parts) < 3 {
			return nil
		}
		code := parts[1]
		page, _ := strconv.Atoi(parts[2])
		if err := h.store.ToggleLinkProtect(h.ctx, code); err != nil {
			_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "⚠️ Error updating link.", ShowAlert: true})
			return err
		}
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "Updated content protection."})
		return h.showLinkDetail(b, chatID, code, page, msgID)

	case "link_toggle_active":
		if len(parts) < 3 {
			return nil
		}
		code := parts[1]
		page, _ := strconv.Atoi(parts[2])
		if err := h.store.ToggleLinkActive(h.ctx, code); err != nil {
			_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "⚠️ Error updating link.", ShowAlert: true})
			return err
		}
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "Updated link status."})
		return h.showLinkDetail(b, chatID, code, page, msgID)

	case "link_edit_del":
		if len(parts) < 2 {
			return nil
		}
		code := parts[1]
		h.state.Set(ctx.EffectiveUser.Id, &state.AdminSession{
			Step:            state.StepEditLinkAutoDelete,
			EditingLinkCode: code,
		})
		_, _ = cq.Answer(b, nil)
		_, err := b.SendMessage(chatID,
			fmt.Sprintf("⏳ Send the new auto-delete time in minutes for <code>%s</code> (send <code>0</code> to disable):", escapeHTML(code)),
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.CancelOnly(),
			},
		)
		return err

	case "link_edit_ch":
		if len(parts) < 3 {
			return nil
		}
		code := parts[1]
		page, _ := strconv.Atoi(parts[2])
		return h.showEditLinkChannels(b, cq, chatID, msgID, code, page)

	case "link_ch_toggle":
		if len(parts) < 4 {
			return nil
		}
		code := parts[1]
		chID, err := strconv.ParseInt(parts[2], 10, 64)
		page, _ := strconv.Atoi(parts[3])
		if err != nil {
			_, _ = cq.Answer(b, nil)
			return nil
		}
		if _, err := h.store.ToggleLinkChannel(h.ctx, code, chID); err != nil {
			_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "⚠️ Error toggling channel.", ShowAlert: true})
			return err
		}
		return h.showEditLinkChannels(b, cq, chatID, msgID, code, page)

	case "link_delete_ask":
		if len(parts) < 3 {
			return nil
		}
		code := parts[1]
		page, _ := strconv.Atoi(parts[2])
		_, _ = cq.Answer(b, nil)
		_, _, err := b.EditMessageText(&gotgbot.EditMessageTextOpts{
			Text:        fmt.Sprintf("🗑️ Are you sure you want to permanently delete link <code>%s</code>?", escapeHTML(code)),
			ChatId:      chatID,
			MessageId:   msgID,
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.LinkDeleteConfirm(code, page),
		})
		return err

	case "link_delete_confirm":
		if len(parts) < 3 {
			return nil
		}
		code := parts[1]
		page, _ := strconv.Atoi(parts[2])
		if err := h.store.DeleteLink(h.ctx, code); err != nil {
			_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "⚠️ Failed to delete link.", ShowAlert: true})
			return err
		}
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "🗑️ Link deleted."})
		return h.showManageLinks(b, chatID, page, msgID)
	}

	return nil
}

func (h *Handler) showEditLinkChannels(b *gotgbot.Bot, cq *gotgbot.CallbackQuery, chatID, msgID int64, code string, page int) error {
	allChannels, err := h.store.ListChannels(h.ctx, true)
	if err != nil {
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "⚠️ Failed to load channels.", ShowAlert: true})
		return err
	}
	if len(allChannels) == 0 {
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "No active channels saved. Use ➕ Add Channel first.",
			ShowAlert: true,
		})
		return nil
	}

	attachedList, err := h.store.GetLinkChannels(h.ctx, code)
	if err != nil {
		return err
	}
	attached := make(map[int64]bool, len(attachedList))
	for _, ch := range attachedList {
		attached[ch.ChannelID] = true
	}

	_, _ = cq.Answer(b, nil)
	_, _, err = b.EditMessageText(&gotgbot.EditMessageTextOpts{
		Text:        fmt.Sprintf("📢 <b>Edit Force-Join Channels</b> for <code>%s</code>:", escapeHTML(code)),
		ChatId:      chatID,
		MessageId:   msgID,
		ParseMode:   "HTML",
		ReplyMarkup: keyboards.EditLinkChannels(code, page, allChannels, attached),
	})
	return err
}

func (h *Handler) handleEditLinkAutoDeleteInput(b *gotgbot.Bot, ctx *ext.Context, sess *state.AdminSession) error {
	mins, err := strconv.Atoi(strings.TrimSpace(ctx.EffectiveMessage.Text))
	if err != nil || mins < 0 {
		_, err := b.SendMessage(ctx.EffectiveChat.Id,
			"⚠️ <b>Invalid Input</b>\n<i>Please send <code>0</code> (to disable) or a positive integer.</i>",
			&gotgbot.SendMessageOpts{ParseMode: "HTML"},
		)
		return err
	}

	code := sess.EditingLinkCode
	if err := h.store.UpdateLinkAutoDelete(h.ctx, code, mins); err != nil {
		_, _ = b.SendMessage(ctx.EffectiveChat.Id, "⚠️ Failed to update auto-delete timer.", nil)
		return err
	}

	h.state.Clear(ctx.EffectiveUser.Id)
	_, err = b.SendMessage(ctx.EffectiveChat.Id,
		fmt.Sprintf("✅ Updated auto-delete for <code>%s</code> to <b>%d</b> minutes.", escapeHTML(code), mins),
		&gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.AdminPanel(),
		},
	)
	return err
}
