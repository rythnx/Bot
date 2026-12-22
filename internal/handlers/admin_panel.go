package handlers

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"bot/internal/db"
	"bot/internal/keyboards"
	"bot/internal/state"
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

func (h *Handler) handleAddChannelInput(b *gotgbot.Bot, ctx *ext.Context) error {
	userID := ctx.EffectiveUser.Id
	chatID := ctx.EffectiveChat.Id
	msg := ctx.EffectiveMessage

	chID, inviteLink, errMsg, ok := resolveChannelInput(b, msg)
	if !ok {
		_, err := b.SendMessage(chatID, errMsg, &gotgbot.SendMessageOpts{ParseMode: "HTML"})
		return err
	}

	title, _, err := verifyBotChannelAdmin(b, chID)
	if err != nil {
		_, err := b.SendMessage(chatID, fmt.Sprintf("❌ %s", escapeHTML(err.Error())), &gotgbot.SendMessageOpts{
			ParseMode: "HTML",
		})
		return err
	}

	h.state.Set(userID, &state.AdminSession{
		Step:                 state.StepAddChannelJoinType,
		PendingChannelID:     chID,
		PendingChannelTitle:  title,
		PendingChannelInvite: inviteLink,
	})
	_, err = b.SendMessage(chatID,
		fmt.Sprintf("✅ Verified bot is Admin in <b>%s</b>.\n\nHow should users join this channel?\n• <b>🚪 Direct Join:</b> User must join directly.\n• <b>📩 Request to Join:</b> Private channel where user sends a join request and clicks Verify.", escapeHTML(title)),
		&gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.ChannelJoinType(),
		},
	)
	return err
}

func (h *Handler) handleAddChannelJoinType(b *gotgbot.Bot, ctx *ext.Context, sess *state.AdminSession) error {
	userID := ctx.EffectiveUser.Id
	chatID := ctx.EffectiveChat.Id
	text := strings.TrimSpace(ctx.EffectiveMessage.Text)

	var reqJoin bool
	switch text {
	case keyboards.BtnDirectJoin:
		reqJoin = false
	case keyboards.BtnRequestJoin:
		reqJoin = true
	default:
		_, err := b.SendMessage(chatID, "Please choose <b>🚪 Direct Join</b> or <b>📩 Request to Join</b>.", &gotgbot.SendMessageOpts{
			ParseMode: "HTML",
		})
		return err
	}

	inviteLink := resolveChannelInviteLink(b, sess.PendingChannelID, sess.PendingChannelInvite, reqJoin)
	if inviteLink == "" || !isValidInviteURL(inviteLink) {
		h.state.Set(userID, &state.AdminSession{
			Step:                  state.StepAddChannelInvite,
			PendingChannelID:      sess.PendingChannelID,
			PendingChannelTitle:   sess.PendingChannelTitle,
			PendingChannelRequest: reqJoin,
		})
		_, err := b.SendMessage(chatID,
			fmt.Sprintf("Now send the invite link for <b>%s</b> (e.g., <code>https://t.me/+...</code>):", escapeHTML(sess.PendingChannelTitle)),
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.CancelOnly(),
			},
		)
		return err
	}

	return h.saveGlobalChannel(b, chatID, userID, sess.PendingChannelID, sess.PendingChannelTitle, inviteLink, reqJoin)
}

func (h *Handler) handleAddChannelInviteInput(b *gotgbot.Bot, ctx *ext.Context, sess *state.AdminSession) error {
	text := strings.TrimSpace(ctx.EffectiveMessage.Text)
	if !isValidInviteURL(text) {
		_, err := b.SendMessage(ctx.EffectiveChat.Id,
			"⚠️ Please send a valid Telegram invite link starting with <code>https://t.me/</code>.",
			&gotgbot.SendMessageOpts{ParseMode: "HTML"},
		)
		return err
	}
	return h.saveGlobalChannel(b, ctx.EffectiveChat.Id, ctx.EffectiveUser.Id, sess.PendingChannelID, sess.PendingChannelTitle, text, sess.PendingChannelRequest)
}

func (h *Handler) saveGlobalChannel(b *gotgbot.Bot, chatID, userID, chID int64, title, inviteLink string, requiresRequest bool) error {
	if err := h.store.UpsertChannel(h.ctx, db.Channel{
		ChannelID:       chID,
		Title:           title,
		InviteLink:      inviteLink,
		RequiresRequest: requiresRequest,
		IsActive:        true,
		AddedBy:         userID,
	}); err != nil {
		h.log.Error("failed to save channel", "error", err)
		_, _ = b.SendMessage(chatID, "⚠️ Failed to save channel.", nil)
		return err
	}

	mode := "🚪 Direct Join"
	if requiresRequest {
		mode = "📩 Request to Join"
	}
	h.state.Clear(userID)
	_, err := b.SendMessage(chatID,
		fmt.Sprintf("✅ Channel <b>%s</b> (<code>%d</code>) added!\nMode: <b>%s</b>", escapeHTML(title), chID, mode),
		&gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.AdminPanel(),
		},
	)
	return err
}

func (h *Handler) showManageChannels(b *gotgbot.Bot, chatID, editMsgID int64) error {
	channels, err := h.store.ListChannels(h.ctx, false)
	if err != nil {
		h.log.Error("failed to list channels", "error", err)
		_, _ = b.SendMessage(chatID, "⚠️ Failed to load channels.", nil)
		return err
	}
	if len(channels) == 0 {
		text := "🗑️ <b>Manage Channels</b>\n\nNo saved channels yet. Use <b>➕ Add Channel</b> to add one."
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

	text := "🗑️ <b>Manage Channels</b>\nTap a channel name to toggle active/inactive, or <b>🗑️ Delete</b> to remove it:"
	markup := keyboards.ManageChannels(channels)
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

func (h *Handler) handleChannelCallback(b *gotgbot.Bot, ctx *ext.Context, data string) error {
	cq := ctx.CallbackQuery
	chatID := cq.Message.GetChat().Id
	msgID := cq.Message.GetMessageId()

	switch {
	case strings.HasPrefix(data, "ch_toggle:"):
		chID, err := strconv.ParseInt(strings.TrimPrefix(data, "ch_toggle:"), 10, 64)
		if err != nil {
			_, _ = cq.Answer(b, nil)
			return nil
		}
		active, err := h.store.ToggleChannel(h.ctx, chID)
		if err != nil {
			_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "⚠️ Error toggling channel.", ShowAlert: true})
			return err
		}
		status := "disabled"
		if active {
			status = "enabled"
		}
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "Channel " + status})
		return h.showManageChannels(b, chatID, msgID)

	case strings.HasPrefix(data, "ch_delete:"):
		chID, err := strconv.ParseInt(strings.TrimPrefix(data, "ch_delete:"), 10, 64)
		if err != nil {
			_, _ = cq.Answer(b, nil)
			return nil
		}
		if err := h.store.DeleteChannel(h.ctx, chID); err != nil {
			_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "⚠️ Error deleting channel.", ShowAlert: true})
			return err
		}
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "🗑️ Channel deleted."})
		return h.showManageChannels(b, chatID, msgID)
	}

	return nil
}

func (h *Handler) showManageAdmins(b *gotgbot.Bot, chatID, viewerID, editMsgID int64) error {
	admins, err := h.store.ListAdmins(h.ctx)
	if err != nil {
		h.log.Error("failed to list admins", "error", err)
		_, _ = b.SendMessage(chatID, "⚠️ Failed to load admins.", nil)
		return err
	}

	text := fmt.Sprintf("👥 <b>Manage Admins</b> (Total: %d)\n\nSuper Admins cannot be removed.", len(admins))
	markup := keyboards.ManageAdmins(admins, h.cfg.IsSuperAdmin, viewerID)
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

func (h *Handler) handleAdminCallback(b *gotgbot.Bot, ctx *ext.Context, data string) error {
	cq := ctx.CallbackQuery
	viewerID := ctx.EffectiveUser.Id
	chatID := cq.Message.GetChat().Id
	msgID := cq.Message.GetMessageId()

	if data == "admin_add" {
		h.state.Set(viewerID, &state.AdminSession{Step: state.StepAddAdmin})
		_, _ = cq.Answer(b, nil)
		_, err := b.SendMessage(chatID,
			"👤 Send the Telegram <b>User ID</b> of the new admin, or <b>forward a message</b> from them:",
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.CancelOnly(),
			},
		)
		return err
	}

	if strings.HasPrefix(data, "admin_remove:") {
		targetID, err := strconv.ParseInt(strings.TrimPrefix(data, "admin_remove:"), 10, 64)
		if err != nil {
			_, _ = cq.Answer(b, nil)
			return nil
		}
		if h.cfg.IsSuperAdmin(targetID) {
			_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
				Text:      "⛔ Super Admins cannot be removed.",
				ShowAlert: true,
			})
			return nil
		}
		if targetID == viewerID {
			_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
				Text:      "⚠️ You cannot remove yourself.",
				ShowAlert: true,
			})
			return nil
		}
		if err := h.store.RemoveAdmin(h.ctx, targetID); err != nil {
			_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "⚠️ Failed to remove admin.", ShowAlert: true})
			return err
		}
		h.state.Clear(targetID)
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: fmt.Sprintf("Removed admin %d", targetID)})
		return h.showManageAdmins(b, chatID, viewerID, msgID)
	}

	return nil
}

func (h *Handler) handleAddAdminInput(b *gotgbot.Bot, ctx *ext.Context) error {
	msg := ctx.EffectiveMessage
	var targetID int64

	if msg.ForwardOrigin != nil {
		if uOrigin, ok := msg.ForwardOrigin.(gotgbot.MessageOriginUser); ok {
			targetID = uOrigin.SenderUser.Id
		}
	}
	if targetID == 0 {
		id, err := strconv.ParseInt(strings.TrimSpace(msg.Text), 10, 64)
		if err != nil || id <= 0 {
			_, err := b.SendMessage(ctx.EffectiveChat.Id,
				"⚠️ Invalid User ID. Send a numeric Telegram User ID or forward a message from a user with visible forward privacy.",
				nil,
			)
			return err
		}
		targetID = id
	}

	if err := h.store.AddAdmin(h.ctx, targetID, ctx.EffectiveUser.Id); err != nil {
		_, _ = b.SendMessage(ctx.EffectiveChat.Id, "⚠️ Failed to add admin.", nil)
		return err
	}

	h.state.Clear(ctx.EffectiveUser.Id)
	_, err := b.SendMessage(ctx.EffectiveChat.Id,
		fmt.Sprintf("✅ User <code>%d</code> has been added as an Admin!", targetID),
		&gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.AdminPanel(),
		},
	)
	return err
}

func (h *Handler) showStats(b *gotgbot.Bot, chatID int64) error {
	st, err := h.store.GetStats(h.ctx)
	if err != nil {
		h.log.Error("failed to get stats", "error", err)
		_, _ = b.SendMessage(chatID, "⚠️ Failed to load statistics.", nil)
		return err
	}

	text := fmt.Sprintf(
		"📊 <b>Bot Statistics</b>\n\n"+
			"👥 <b>Total Users:</b> %d\n"+
			"🟢 <b>Active Users:</b> %d\n"+
			"📅 <b>Active Today (24h):</b> %d\n"+
			"🔗 <b>Total Links:</b> %d\n"+
			"📢 <b>Total Channels:</b> %d\n"+
			"🔓 <b>Total Unlocks:</b> %d",
		st.TotalUsers,
		st.ActiveUsers,
		st.ActiveToday,
		st.TotalLinks,
		st.TotalChannels,
		st.TotalUnlocks,
	)
	_, err = b.SendMessage(chatID, text, &gotgbot.SendMessageOpts{ParseMode: "HTML"})
	return err
}

func (h *Handler) handleBroadcastContent(b *gotgbot.Bot, ctx *ext.Context) error {
	userID := ctx.EffectiveUser.Id
	chatID := ctx.EffectiveChat.Id
	msg := ctx.EffectiveMessage

	userIDs, err := h.store.ListActiveUserIDs(h.ctx)
	if err != nil {
		_, _ = b.SendMessage(chatID, "⚠️ Failed to load active users.", nil)
		return err
	}
	if len(userIDs) == 0 {
		h.state.Clear(userID)
		_, err := b.SendMessage(chatID, "ℹ️ There are no active users to broadcast to.", &gotgbot.SendMessageOpts{
			ReplyMarkup: keyboards.AdminPanel(),
		})
		return err
	}

	h.state.Set(userID, &state.AdminSession{
		Step: state.StepBroadcastConfirm,
		BroadcastDraft: &state.BroadcastDraft{
			FromChatID: chatID,
			MessageID:  msg.MessageId,
		},
	})

	_, err = b.SendMessage(chatID,
		fmt.Sprintf("📣 Ready to broadcast this message to <b>%d</b> active user(s).\n\nTap <b>✅ Send Broadcast</b> to start or <b>❌ Cancel</b> to abort.", len(userIDs)),
		&gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.BroadcastConfirm(),
		},
	)
	return err
}

func (h *Handler) handleBroadcastConfirm(b *gotgbot.Bot, ctx *ext.Context, sess *state.AdminSession) error {
	if strings.TrimSpace(ctx.EffectiveMessage.Text) != keyboards.BtnConfirmBcast {
		_, err := b.SendMessage(ctx.EffectiveChat.Id, "Tap <b>✅ Send Broadcast</b> or <b>❌ Cancel</b>.", &gotgbot.SendMessageOpts{
			ParseMode: "HTML",
		})
		return err
	}

	if sess.BroadcastDraft == nil {
		h.state.Clear(ctx.EffectiveUser.Id)
		return nil
	}

	draft := *sess.BroadcastDraft
	adminChatID := ctx.EffectiveChat.Id
	h.state.Clear(ctx.EffectiveUser.Id)

	_, _ = b.SendMessage(adminChatID,
		"🚀 <b>Broadcast Started</b>\n<i>Running in the background! You will receive a final report when finished.</i>",
		&gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.AdminPanel(),
		},
	)

	go h.runBroadcast(b, adminChatID, draft)
	return nil
}

func (h *Handler) runBroadcast(b *gotgbot.Bot, adminChatID int64, draft state.BroadcastDraft) {
	userIDs, err := h.store.ListActiveUserIDs(h.ctx)
	if err != nil {
		h.log.Error("broadcast failed to load users", "error", err)
		_, _ = b.SendMessage(adminChatID, "⚠️ Broadcast aborted: failed to load users.", nil)
		return
	}

	const (
		workerCount = 5
		ratePerSec  = 25
	)

	jobs := make(chan int64, len(userIDs))
	for _, uid := range userIDs {
		jobs <- uid
	}
	close(jobs)

	rateTicker := time.NewTicker(time.Second / ratePerSec)
	defer rateTicker.Stop()

	var sentCount, failedCount, blockedCount atomic.Int64
	var wg sync.WaitGroup

	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for uid := range jobs {
				select {
				case <-h.ctx.Done():
					return
				case <-rateTicker.C:
				}

				err := h.copyBroadcastMessage(b, uid, draft.FromChatID, draft.MessageID)
				if err == nil {
					sentCount.Add(1)
					continue
				}

				if isUserBlockedError(err) {
					blockedCount.Add(1)
					_ = h.store.MarkUserInactive(h.ctx, uid)
				} else {
					failedCount.Add(1)
					h.log.Warn("broadcast send failed", "user_id", uid, "error", err)
				}
			}
		}()
	}

	wg.Wait()

	report := fmt.Sprintf(
		"📣 <b>Broadcast Complete</b>\n\n"+
			"👥 <b>Targeted:</b> %d\n"+
			"✅ <b>Delivered:</b> %d\n"+
			"🚫 <b>Blocked/Inactive:</b> %d\n"+
			"⚠️ <b>Failed:</b> %d",
		len(userIDs),
		sentCount.Load(),
		blockedCount.Load(),
		failedCount.Load(),
	)
	_, _ = b.SendMessage(adminChatID, report, &gotgbot.SendMessageOpts{ParseMode: "HTML"})
}

func (h *Handler) copyBroadcastMessage(b *gotgbot.Bot, toChatID, fromChatID, msgID int64) error {
	_, err := b.CopyMessage(toChatID, fromChatID, msgID, nil)
	if err == nil {
		return nil
	}
	var tgErr *gotgbot.TelegramError
	if errors.As(err, &tgErr) && tgErr.Code == 429 && tgErr.ResponseParams != nil && tgErr.ResponseParams.RetryAfter > 0 {
		wait := time.Duration(tgErr.ResponseParams.RetryAfter) * time.Second
		select {
		case <-h.ctx.Done():
			return h.ctx.Err()
		case <-time.After(wait):
		}
		_, err = b.CopyMessage(toChatID, fromChatID, msgID, nil)
	}
	return err
}

func isUserBlockedError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "bot was blocked by the user") ||
		strings.Contains(msg, "user is deactivated") ||
		strings.Contains(msg, "chat not found") ||
		strings.Contains(msg, "bot can't initiate conversation")
}

func (h *Handler) showSettings(b *gotgbot.Bot, chatID, editMsgID int64) error {
	prompt, err := h.store.GetSetting(h.ctx, db.SettingForceSubPrompt)
	if err != nil || prompt == "" {
		prompt = db.DefaultForceSubPrompt
	}

	text := fmt.Sprintf(
		"⚙️ <b>Settings</b>\n\n<b>Current Force-Sub Prompt:</b>\n<i>%s</i>",
		escapeHTML(prompt),
	)
	markup := keyboards.SettingsMenu()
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

func (h *Handler) handleSettingsCallback(b *gotgbot.Bot, ctx *ext.Context) error {
	cq := ctx.CallbackQuery
	h.state.Set(ctx.EffectiveUser.Id, &state.AdminSession{Step: state.StepSettingsForceSubPrompt})
	_, _ = cq.Answer(b, nil)
	_, err := b.SendMessage(cq.Message.GetChat().Id,
		"✏️ <b>Edit Force-Sub Prompt</b>\n<i>Send the new default Force-Sub prompt message:</i>",
		&gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.CancelOnly(),
		},
	)
	return err
}

func (h *Handler) handleSettingsPromptInput(b *gotgbot.Bot, ctx *ext.Context) error {
	text := strings.TrimSpace(ctx.EffectiveMessage.Text)
	if text == "" {
		_, err := b.SendMessage(ctx.EffectiveChat.Id, "⚠️ Please send a non-empty text message.", nil)
		return err
	}
	if err := h.store.SetSetting(h.ctx, db.SettingForceSubPrompt, text); err != nil {
		_, _ = b.SendMessage(ctx.EffectiveChat.Id, "⚠️ Failed to save setting.", nil)
		return err
	}
	h.state.Clear(ctx.EffectiveUser.Id)
	_, err := b.SendMessage(ctx.EffectiveChat.Id,
		"✅ Force-Sub prompt updated!",
		&gotgbot.SendMessageOpts{ReplyMarkup: keyboards.AdminPanel()},
	)
	return err
}
