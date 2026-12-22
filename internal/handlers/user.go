package handlers

import (
	"errors"
	"fmt"
	"time"

	"bot/internal/db"
	"bot/internal/keyboards"
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

const userCooldown = 5 * time.Second

func (h *Handler) showPublicChannels(b *gotgbot.Bot, chatID int64) error {
	channels, err := h.store.ListChannels(h.ctx, true)
	if err != nil {
		h.log.Error("failed to list public channels", "error", err)
		_, _ = b.SendMessage(chatID, "⚠️ Could not load channels right now.", nil)
		return err
	}
	if len(channels) == 0 {
		_, err := b.SendMessage(chatID, "📢 <b>Our Channels</b>\n\n<i>No channels are listed yet.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
		return err
	}
	_, err = b.SendMessage(chatID,
		"📢 <b>Our Channels</b>\n\nJoin our channels below:",
		&gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.ChannelsDirectory(channels),
		},
	)
	return err
}

func (h *Handler) showUserHelp(b *gotgbot.Bot, chatID int64) error {
	_, err := b.SendMessage(chatID,
		"❓ <b>How to Use This Bot</b>\n\n"+
			"1. Open any content link shared with you (<code>t.me/"+escapeHTML(h.botUsername)+"?start=...</code>).\n"+
			"2. If required, join (or request to join) the listed channels.\n"+
			"3. Tap <b>✅ Verify / Joined</b> to unlock and receive your content immediately.",
		&gotgbot.SendMessageOpts{ParseMode: "HTML"},
	)
	return err
}

func (h *Handler) handleDeepLink(b *gotgbot.Bot, ctx *ext.Context, code string) error {
	userID := ctx.EffectiveUser.Id
	chatID := ctx.EffectiveChat.Id

	if allowed, rem := h.state.CheckAndSetCooldown(userID, userCooldown); !allowed {
		_, err := b.SendMessage(chatID,
			fmt.Sprintf("⏳ <b>Please wait</b> <i>%d seconds</i> before trying again.", int(rem.Seconds())+1),
			&gotgbot.SendMessageOpts{ParseMode: "HTML"},
		)
		return err
	}

	link, err := h.store.GetLink(h.ctx, code)
	if errors.Is(err, db.ErrNotFound) || (link != nil && !link.IsActive) {
		_, err := b.SendMessage(chatID, "❌ <b>Invalid Link</b>\n<i>This link is invalid or has been disabled.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
		return err
	}
	if err != nil {
		h.log.Error("failed to get link", "code", code, "error", err)
		_, _ = b.SendMessage(chatID, "⚠️ <b>Error</b>\n<i>Something went wrong. Please try again later.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
		return err
	}
	if link.ExpiresAt != nil && time.Now().UTC().After(*link.ExpiresAt) {
		_, err := b.SendMessage(chatID, "⏰ <b>Link Expired</b>\n<i>This link has expired.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
		return err
	}
	if link.MaxOpens > 0 && link.Opens >= link.MaxOpens {
		_, err := b.SendMessage(chatID, "🚫 <b>Limit Reached</b>\n<i>This link has reached its maximum unlock limit.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
		return err
	}

	missing, err := h.getMissingChannels(b, userID, code)
	if err != nil {
		h.log.Error("failed to check force-join channels", "code", code, "error", err)
		_, _ = b.SendMessage(chatID, "⚠️ <b>Error</b>\n<i>Could not verify channel membership. Please try again later.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
		return err
	}

	if len(missing) > 0 {
		prompt, err := h.store.GetSetting(h.ctx, db.SettingForceSubPrompt)
		if err != nil || prompt == "" {
			prompt = db.DefaultForceSubPrompt
		}
		_, err = b.SendMessage(chatID, fmt.Sprintf("🔒 <b>Access Locked</b>\n\n<i>%s</i>", escapeHTML(prompt)), &gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.ForceJoinPrompt(missing, code),
		})
		return err
	}

	return h.deliverLink(b, chatID, link)
}

func (h *Handler) handleVerifyCallback(b *gotgbot.Bot, ctx *ext.Context, code string) error {
	cq := ctx.CallbackQuery
	userID := ctx.EffectiveUser.Id
	chatID := cq.Message.GetChat().Id

	if allowed, rem := h.state.CheckAndSetCooldown(userID, userCooldown); !allowed {
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
			Text:      fmt.Sprintf("⏳ Please wait %ds before retrying.", int(rem.Seconds())+1),
			ShowAlert: true,
		})
		return nil
	}

	link, err := h.store.GetLink(h.ctx, code)
	if errors.Is(err, db.ErrNotFound) || (link != nil && !link.IsActive) {
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "❌ This link is no longer active.",
			ShowAlert: true,
		})
		return nil
	}
	if err != nil {
		h.log.Error("verify callback get link error", "code", code, "error", err)
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "⚠️ Error verifying link.",
			ShowAlert: true,
		})
		return nil
	}
	if link.ExpiresAt != nil && time.Now().UTC().After(*link.ExpiresAt) {
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "⏰ This link has expired.",
			ShowAlert: true,
		})
		return nil
	}
	if link.MaxOpens > 0 && link.Opens >= link.MaxOpens {
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "🚫 This link has reached its maximum unlock limit.",
			ShowAlert: true,
		})
		return nil
	}

	missing, err := h.getMissingChannels(b, userID, code)
	if err != nil {
		h.log.Error("verify callback check channels error", "code", code, "error", err)
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "⚠️ Could not check membership. Try again.",
			ShowAlert: true,
		})
		return nil
	}

	if len(missing) > 0 {
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "❌ You haven't joined all required channels yet!",
			ShowAlert: true,
		})
		return nil
	}

	_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
		Text: "✅ Verified! Sending your content...",
	})

	_, _ = b.DeleteMessage(chatID, cq.Message.GetMessageId(), nil)

	return h.deliverLink(b, chatID, link)
}

func (h *Handler) handleChatJoinRequest(b *gotgbot.Bot, ctx *ext.Context) error {
	req := ctx.ChatJoinRequest
	if req == nil {
		return nil
	}
	if err := h.store.SaveJoinRequest(h.ctx, req.Chat.Id, req.From.Id); err != nil {
		h.log.Error("failed to save join request",
			"channel_id", req.Chat.Id,
			"user_id", req.From.Id,
			"error", err,
		)
	}
	return nil
}

func (h *Handler) getMissingChannels(b *gotgbot.Bot, userID int64, code string) ([]db.Channel, error) {
	channels, err := h.store.GetLinkChannels(h.ctx, code)
	if err != nil {
		return nil, err
	}
	if len(channels) == 0 {
		return nil, nil
	}

	var missing []db.Channel
	for _, ch := range channels {
		member, err := b.GetChatMember(ch.ChannelID, userID, nil)
		if err == nil && isMemberStatus(member.GetStatus()) {
			continue
		}
		if ch.RequiresRequest {
			hasReq, reqErr := h.store.HasJoinRequest(h.ctx, ch.ChannelID, userID)
			if reqErr == nil && hasReq {
				continue
			}
		}
		if err != nil {
			h.log.Warn("getChatMember failed", "channel_id", ch.ChannelID, "user_id", userID, "error", err)
		}
		missing = append(missing, ch)
	}
	return missing, nil
}

func (h *Handler) deliverLink(b *gotgbot.Bot, chatID int64, link *db.Link) error {
	items, err := h.store.GetLinkItems(h.ctx, link.Code)
	if err != nil {
		h.log.Error("failed to load link items", "code", link.Code, "error", err)
		_, _ = b.SendMessage(chatID, "⚠️ Failed to load content.", nil)
		return err
	}
	if len(items) == 0 {
		_, err := b.SendMessage(chatID, "⚠️ <b>Empty Link</b>\n<i>This link has no items.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
		return err
	}

	if err := h.store.IncrementLinkOpens(h.ctx, link.Code); err != nil {
		h.log.Warn("failed to increment link opens", "code", link.Code, "error", err)
	}

	sentIDs, err := sendLinkItems(b, chatID, items, link.ProtectContent)
	if err != nil {
		h.log.Error("failed to send some link items", "code", link.Code, "error", err)
	}

	if link.AutoDeleteMinutes > 0 && len(sentIDs) > 0 {
		notice, err := b.SendMessage(chatID,
			fmt.Sprintf("⚠️ <b>Auto-Delete Notice</b>\n<i>This content will be automatically deleted in %d minutes.</i>", link.AutoDeleteMinutes),
			&gotgbot.SendMessageOpts{ParseMode: "HTML"},
		)
		if err == nil && notice != nil {
			sentIDs = append(sentIDs, notice.MessageId)
		}
		deleteAt := time.Now().UTC().Add(time.Duration(link.AutoDeleteMinutes) * time.Minute)
		if err := h.store.AddScheduledDeletions(h.ctx, chatID, sentIDs, deleteAt); err != nil {
			h.log.Error("failed to schedule deletions", "code", link.Code, "error", err)
		}
	}

	return nil
}
