package handlers

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"bot/internal/db"
	"bot/internal/keyboards"
	"bot/internal/state"
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

func (h *Handler) startCreateLinkWizard(b *gotgbot.Bot, ctx *ext.Context) error {
	userID := ctx.EffectiveUser.Id
	h.state.Set(userID, &state.AdminSession{
		Step: state.StepCreateCollect,
		CreateDraft: &state.CreateLinkDraft{
			ChannelIDs: make(map[int64]bool),
		},
	})

	_, err := b.SendMessage(ctx.EffectiveChat.Id,
		"📦 <b>Step 1: Collect Content</b>\n<i>Send everything you want to include in this link (videos, photos, documents, audio, stickers, or text). Press <b>✅ Done</b> when finished.</i>",
		&gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.CreateCollect(),
		},
	)
	return err
}

func (h *Handler) handleCreateWizardStep(b *gotgbot.Bot, ctx *ext.Context, sess *state.AdminSession) error {
	userID := ctx.EffectiveUser.Id
	chatID := ctx.EffectiveChat.Id
	msg := ctx.EffectiveMessage
	text := strings.TrimSpace(msg.Text)

	switch sess.Step {
	case state.StepCreateCollect:
		if text == keyboards.BtnDone {
			if sess.CreateDraft == nil || len(sess.CreateDraft.Items) == 0 {
				_, err := b.SendMessage(chatID, "⚠️ Please send at least 1 item before pressing <b>✅ Done</b>.", &gotgbot.SendMessageOpts{
					ParseMode: "HTML",
				})
				return err
			}
			h.state.Update(userID, func(s *state.AdminSession) {
				s.Step = state.StepCreateTitle
			})
			_, err := b.SendMessage(chatID,
				fmt.Sprintf("📦 Collected <b>%d</b> item(s).\n\n🏷️ <b>Link Title (Optional)</b>\n<i>Send a title/label for this link (e.g., Avengers Pack), or tap ⏭️ Skip:</i>", len(sess.CreateDraft.Items)),
				&gotgbot.SendMessageOpts{
					ParseMode:   "HTML",
					ReplyMarkup: keyboards.SkipCancel(),
				},
			)
			return err
		}

		item, ok := extractDraftItem(msg)
		if !ok {
			_, err := b.SendMessage(chatID, "⚠️ Unsupported message type. Send photos, videos, documents, audio, stickers, or text.", nil)
			return err
		}
		var count int
		h.state.Update(userID, func(s *state.AdminSession) {
			if s.CreateDraft == nil {
				s.CreateDraft = &state.CreateLinkDraft{ChannelIDs: make(map[int64]bool)}
			}
			s.CreateDraft.Items = append(s.CreateDraft.Items, item)
			count = len(s.CreateDraft.Items)
		})

		_, err := b.SendMessage(chatID, fmt.Sprintf("✅ Added item #%d (%s). Send more or press <b>✅ Done</b>.", count, item.MessageType), &gotgbot.SendMessageOpts{
			ParseMode: "HTML",
		})
		return err

	case state.StepCreateTitle:
		title := ""
		if text != keyboards.BtnSkip {
			if text == "" {
				_, err := b.SendMessage(chatID, "⚠️ <b>Invalid Title</b>\n<i>Send a text title or tap ⏭️ Skip.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
				return err
			}
			title = text
		}
		h.state.Update(userID, func(s *state.AdminSession) {
			s.CreateDraft.Title = title
			s.Step = state.StepCreateCustomCode
		})
		_, err := b.SendMessage(chatID,
			"🔗 <b>Custom Short Code (Optional)</b>\n<i>Send a custom code (3–32 chars: letters, numbers, _ or -), or tap ⏭️ Skip to auto-generate:</i>",
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.SkipCancel(),
			},
		)
		return err

	case state.StepCreateCustomCode:
		customCode := ""
		if text != keyboards.BtnSkip {
			if !isValidCustomCode(text) {
				_, err := b.SendMessage(chatID, "⚠️ <b>Invalid Code</b>\n<i>Use 3–32 characters (letters, numbers, _ or -), or tap ⏭️ Skip.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
				return err
			}
			if _, err := h.store.GetLink(h.ctx, text); err != db.ErrNotFound {
				_, err := b.SendMessage(chatID, "⚠️ <b>Code Already Taken</b>\n<i>That custom code is already in use. Try another or tap ⏭️ Skip.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
				return err
			}
			customCode = text
		}
		h.state.Update(userID, func(s *state.AdminSession) {
			s.CreateDraft.CustomCode = customCode
			s.Step = state.StepCreateRestrict
		})
		_, err := b.SendMessage(chatID,
			"🔒 <b>Restrict Content</b>\n<i>Restrict content? (If Yes, users cannot forward, copy, or save these messages)</i>",
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.YesNoCancel(),
			},
		)
		return err

	case state.StepCreateRestrict:
		switch text {
		case keyboards.BtnYes:
			h.state.Update(userID, func(s *state.AdminSession) {
				s.CreateDraft.ProtectContent = true
				s.Step = state.StepCreateAutoDeleteChoice
			})
		case keyboards.BtnNo:
			h.state.Update(userID, func(s *state.AdminSession) {
				s.CreateDraft.ProtectContent = false
				s.Step = state.StepCreateAutoDeleteChoice
			})
		default:
			_, err := b.SendMessage(chatID, "Please choose <b>✅ Yes</b> or <b>❌ No</b>.", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
			return err
		}
		_, err := b.SendMessage(chatID, "🔒 <b>Auto-Delete</b>\n<i>Enable auto-delete for this link?</i>", &gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.YesNoCancel(),
		})
		return err

	case state.StepCreateAutoDeleteChoice:
		switch text {
		case keyboards.BtnYes:
			h.state.Update(userID, func(s *state.AdminSession) {
				s.Step = state.StepCreateAutoDeleteMinutes
			})
			_, err := b.SendMessage(chatID, "⏳ <b>Auto-Delete Timer</b>\n<i>Send the auto-delete time in minutes (e.g., 15, 30, 60):</i>", &gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.CancelOnly(),
			})
			return err
		case keyboards.BtnNo:
			h.state.Update(userID, func(s *state.AdminSession) {
				s.CreateDraft.AutoDeleteMinutes = 0
				s.Step = state.StepCreateMaxOpens
			})
			return h.promptMaxOpensStep(b, chatID)
		default:
			_, err := b.SendMessage(chatID, "Please choose <b>✅ Yes</b> or <b>❌ No</b>.", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
			return err
		}

	case state.StepCreateAutoDeleteMinutes:
		mins, err := strconv.Atoi(text)
		if err != nil || mins <= 0 {
			_, err := b.SendMessage(chatID, "⚠️ <b>Invalid Minutes</b>\n<i>Please send a valid positive integer (e.g., 15, 30, 60).</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
			return err
		}
		h.state.Update(userID, func(s *state.AdminSession) {
			s.CreateDraft.AutoDeleteMinutes = mins
			s.Step = state.StepCreateMaxOpens
		})
		return h.promptMaxOpensStep(b, chatID)

	case state.StepCreateMaxOpens:
		var maxOpens int64
		if text != keyboards.BtnSkip {
			n, err := strconv.ParseInt(text, 10, 64)
			if err != nil || n <= 0 {
				_, err := b.SendMessage(chatID, "⚠️ <b>Invalid Number</b>\n<i>Send a positive integer (e.g., 50), or tap ⏭️ Skip for unlimited.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
				return err
			}
			maxOpens = n
		}
		h.state.Update(userID, func(s *state.AdminSession) {
			s.CreateDraft.MaxOpens = maxOpens
			s.Step = state.StepCreateExpiry
		})
		_, err := b.SendMessage(chatID,
			"⏰ <b>Link Expiry (Optional)</b>\n<i>Send expiry duration in <b>hours</b> (e.g., 24, 72), or tap ⏭️ Skip for no expiry:</i>",
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.SkipCancel(),
			},
		)
		return err

	case state.StepCreateExpiry:
		var expHours int
		if text != keyboards.BtnSkip {
			hNum, err := strconv.Atoi(text)
			if err != nil || hNum <= 0 {
				_, err := b.SendMessage(chatID, "⚠️ <b>Invalid Hours</b>\n<i>Send a positive integer in hours (e.g., 24), or tap ⏭️ Skip.</i>", &gotgbot.SendMessageOpts{ParseMode: "HTML"})
				return err
			}
			expHours = hNum
		}
		h.state.Update(userID, func(s *state.AdminSession) {
			s.CreateDraft.ExpiryHours = expHours
			s.Step = state.StepCreateChannelsMenu
		})
		return h.promptForceJoinStep(b, chatID)

	case state.StepCreateChannelsMenu:
		switch text {
		case keyboards.BtnSkipForceJoin:
			h.state.Update(userID, func(s *state.AdminSession) {
				s.CreateDraft.ChannelIDs = make(map[int64]bool)
			})
			return h.finalizeCreateLink(b, chatID, userID)

		case keyboards.BtnDone:
			return h.finalizeCreateLink(b, chatID, userID)

		case keyboards.BtnUseSavedCh:
			channels, err := h.store.ListChannels(h.ctx, true)
			if err != nil {
				h.log.Error("failed to list channels", "error", err)
				_, _ = b.SendMessage(chatID, "⚠️ Failed to load saved channels.", nil)
				return err
			}
			if len(channels) == 0 {
				_, err := b.SendMessage(chatID, "ℹ️ No active saved channels found. Tap <b>➕ Add New Channel</b> or <b>⏭️ Skip (No Force-Join)</b>.", &gotgbot.SendMessageOpts{
					ParseMode: "HTML",
				})
				return err
			}
			var selected map[int64]bool
			h.state.Update(userID, func(s *state.AdminSession) {
				if len(s.CreateDraft.ChannelIDs) == 0 {
					for _, ch := range channels {
						s.CreateDraft.ChannelIDs[ch.ChannelID] = true
					}
				}
				selected = make(map[int64]bool, len(s.CreateDraft.ChannelIDs))
				for k, v := range s.CreateDraft.ChannelIDs {
					selected[k] = v
				}
			})
			_, err = b.SendMessage(chatID,
				"📢 Toggle the channels required for this link, then tap <b>✅ Confirm & Generate Link</b>:",
				&gotgbot.SendMessageOpts{
					ParseMode:   "HTML",
					ReplyMarkup: keyboards.WizardChannelSelect(channels, selected),
				},
			)
			return err

		case keyboards.BtnAddNewCh:
			h.state.Update(userID, func(s *state.AdminSession) {
				s.Step = state.StepCreateChannelsAddNew
			})
			_, err := b.SendMessage(chatID,
				"➕ Send any of the following:\n• Forward a message from the channel\n• Channel <code>@username</code> or <code>https://t.me/username</code>\n• <code>-1001234567890 https://t.me/+InviteLink</code>\n\n<i>Make sure the bot is an Admin in that channel.</i>",
				&gotgbot.SendMessageOpts{
					ParseMode:   "HTML",
					ReplyMarkup: keyboards.CancelOnly(),
				},
			)
			return err

		default:
			_, err := b.SendMessage(chatID, "Please select one of the Force-Join options below.", nil)
			return err
		}

	case state.StepCreateChannelsAddNew:
		chID, inviteLink, errMsg, ok := resolveChannelInput(b, msg)
		if !ok {
			_, err := b.SendMessage(chatID, errMsg, &gotgbot.SendMessageOpts{
				ParseMode: "HTML",
			})
			return err
		}

		title, _, err := verifyBotChannelAdmin(b, chID)
		if err != nil {
			_, err := b.SendMessage(chatID, fmt.Sprintf("❌ %s", escapeHTML(err.Error())), &gotgbot.SendMessageOpts{
				ParseMode: "HTML",
			})
			return err
		}

		h.state.Update(userID, func(s *state.AdminSession) {
			s.Step = state.StepCreateChannelsAddJoinType
			s.CreateDraft.PendingChannelID = chID
			s.CreateDraft.PendingChannelTitle = title
			s.CreateDraft.PendingChannelInvite = inviteLink
		})
		_, err = b.SendMessage(chatID,
			fmt.Sprintf("✅ Verified bot is Admin in <b>%s</b>.\n\nHow should users join this channel?\n• <b>🚪 Direct Join:</b> User must join directly.\n• <b>📩 Request to Join:</b> Private channel where user sends a join request and clicks Verify.", escapeHTML(title)),
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.ChannelJoinType(),
			},
		)
		return err

	case state.StepCreateChannelsAddJoinType:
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

		chID := sess.CreateDraft.PendingChannelID
		title := sess.CreateDraft.PendingChannelTitle
		inviteLink := resolveChannelInviteLink(b, chID, sess.CreateDraft.PendingChannelInvite, reqJoin)

		if inviteLink == "" || !isValidInviteURL(inviteLink) {
			h.state.Update(userID, func(s *state.AdminSession) {
				s.Step = state.StepCreateChannelsAddInvite
				s.CreateDraft.PendingChannelRequest = reqJoin
			})
			_, err := b.SendMessage(chatID,
				fmt.Sprintf("Now send the invite link for <b>%s</b> (e.g., <code>https://t.me/+...</code>):", escapeHTML(title)),
				&gotgbot.SendMessageOpts{
					ParseMode:   "HTML",
					ReplyMarkup: keyboards.CancelOnly(),
				},
			)
			return err
		}

		return h.saveWizardChannelAndContinue(b, chatID, userID, chID, title, inviteLink, reqJoin)

	case state.StepCreateChannelsAddInvite:
		if !isValidInviteURL(text) {
			_, err := b.SendMessage(chatID, "⚠️ Please send a valid Telegram invite link starting with <code>https://t.me/</code>.", &gotgbot.SendMessageOpts{
				ParseMode: "HTML",
			})
			return err
		}
		chID := sess.CreateDraft.PendingChannelID
		title := sess.CreateDraft.PendingChannelTitle
		reqJoin := sess.CreateDraft.PendingChannelRequest
		return h.saveWizardChannelAndContinue(b, chatID, userID, chID, title, text, reqJoin)
	}

	return nil
}

func (h *Handler) saveWizardChannelAndContinue(b *gotgbot.Bot, chatID, userID, chID int64, title, inviteLink string, requiresRequest bool) error {
	if err := h.store.UpsertChannel(h.ctx, db.Channel{
		ChannelID:       chID,
		Title:           title,
		InviteLink:      inviteLink,
		RequiresRequest: requiresRequest,
		IsActive:        true,
		AddedBy:         userID,
	}); err != nil {
		h.log.Error("failed to save channel in wizard", "error", err)
		_, _ = b.SendMessage(chatID, "⚠️ Failed to save channel to database.", nil)
		return err
	}

	var attachedCount int
	h.state.Update(userID, func(s *state.AdminSession) {
		s.CreateDraft.ChannelIDs[chID] = true
		s.CreateDraft.PendingChannelID = 0
		s.CreateDraft.PendingChannelTitle = ""
		s.CreateDraft.PendingChannelInvite = ""
		s.CreateDraft.PendingChannelRequest = false
		s.Step = state.StepCreateChannelsMenu
		attachedCount = len(s.CreateDraft.ChannelIDs)
	})

	_, err := b.SendMessage(chatID,
		fmt.Sprintf("✅ Channel <b>%s</b> saved & attached! (%d channel(s) attached to this link)\n\nYou can add another channel, tap <b>📢 Use Saved Channels</b> to review/finish, or tap <b>✅ Done</b> to generate the link.", escapeHTML(title), attachedCount),
		&gotgbot.SendMessageOpts{
			ParseMode: "HTML",
			ReplyMarkup: &gotgbot.ReplyKeyboardMarkup{
				Keyboard: [][]gotgbot.KeyboardButton{
					{{Text: keyboards.BtnDone}, {Text: keyboards.BtnUseSavedCh}},
					{{Text: keyboards.BtnAddNewCh}, {Text: keyboards.BtnSkipForceJoin}},
					{{Text: keyboards.BtnCancel}},
				},
				ResizeKeyboard: true,
			},
		},
	)
	return err
}

func (h *Handler) promptMaxOpensStep(b *gotgbot.Bot, chatID int64) error {
	_, err := b.SendMessage(chatID,
		"🔢 <b>Max Unlocks Limit (Optional)</b>\n<i>Send the maximum number of unlocks allowed (e.g., 50), or tap ⏭️ Skip for unlimited:</i>",
		&gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.SkipCancel(),
		},
	)
	return err
}

func (h *Handler) promptForceJoinStep(b *gotgbot.Bot, chatID int64) error {
	_, err := b.SendMessage(chatID,
		"📢 <b>Force-Join Setup</b>\n<i>Do you want to force users to join channels before unlocking this link?</i>",
		&gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.CreateChannelsMenu(),
		},
	)
	return err
}

func (h *Handler) handleWizardChannelCallback(b *gotgbot.Bot, ctx *ext.Context, data string) error {
	cq := ctx.CallbackQuery
	userID := ctx.EffectiveUser.Id
	chatID := cq.Message.GetChat().Id

	sess := h.state.Get(userID)
	if sess.CreateDraft == nil || (sess.Step != state.StepCreateChannelsMenu && sess.Step != state.StepCreateChannelsAddNew) {
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "⚠️ This wizard session has expired.",
			ShowAlert: true,
		})
		return nil
	}

	channels, err := h.store.ListChannels(h.ctx, true)
	if err != nil {
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "⚠️ Error loading channels.", ShowAlert: true})
		return err
	}

	switch {
	case strings.HasPrefix(data, "wiz_ch_toggle:"):
		idStr := strings.TrimPrefix(data, "wiz_ch_toggle:")
		chID, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			_, _ = cq.Answer(b, nil)
			return nil
		}
		var selected map[int64]bool
		h.state.Update(userID, func(s *state.AdminSession) {
			if s.CreateDraft.ChannelIDs[chID] {
				delete(s.CreateDraft.ChannelIDs, chID)
			} else {
				s.CreateDraft.ChannelIDs[chID] = true
			}
			selected = make(map[int64]bool, len(s.CreateDraft.ChannelIDs))
			for k, v := range s.CreateDraft.ChannelIDs {
				selected[k] = v
			}
		})
		_, _ = cq.Answer(b, nil)
		_, _, err = cq.Message.EditReplyMarkup(b, &gotgbot.EditMessageReplyMarkupOpts{
			ReplyMarkup: keyboards.WizardChannelSelect(channels, selected),
		})
		return err

	case data == "wiz_ch_all":
		var selected map[int64]bool
		h.state.Update(userID, func(s *state.AdminSession) {
			for _, ch := range channels {
				s.CreateDraft.ChannelIDs[ch.ChannelID] = true
			}
			selected = make(map[int64]bool, len(s.CreateDraft.ChannelIDs))
			for k, v := range s.CreateDraft.ChannelIDs {
				selected[k] = v
			}
		})
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "All active channels selected"})
		_, _, err = cq.Message.EditReplyMarkup(b, &gotgbot.EditMessageReplyMarkupOpts{
			ReplyMarkup: keyboards.WizardChannelSelect(channels, selected),
		})
		return err

	case data == "wiz_ch_done":
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{Text: "Generating link..."})
		_, _ = b.DeleteMessage(chatID, cq.Message.GetMessageId(), nil)
		return h.finalizeCreateLink(b, chatID, userID)
	}

	return nil
}

func (h *Handler) finalizeCreateLink(b *gotgbot.Bot, chatID, userID int64) error {
	sess := h.state.Get(userID)
	if sess.CreateDraft == nil || len(sess.CreateDraft.Items) == 0 {
		h.state.Clear(userID)
		_, err := b.SendMessage(chatID, "⚠️ No items found in draft. Cancelled.", &gotgbot.SendMessageOpts{
			ReplyMarkup: keyboards.AdminHome(),
		})
		return err
	}

	code := sess.CreateDraft.CustomCode
	if code == "" {
		for i := 0; i < 5; i++ {
			c, err := generateShortCode(8)
			if err != nil {
				return err
			}
			if _, err := h.store.GetLink(h.ctx, c); err == db.ErrNotFound {
				code = c
				break
			}
		}
	}
	if code == "" {
		return fmt.Errorf("failed to generate unique short code")
	}

	items := make([]db.LinkItem, len(sess.CreateDraft.Items))
	for i, d := range sess.CreateDraft.Items {
		items[i] = db.LinkItem{
			LinkCode:     code,
			Position:     i,
			MessageType:  d.MessageType,
			FileID:       d.FileID,
			Text:         d.Text,
			Caption:      d.Caption,
			MediaGroupID: d.MediaGroupID,
		}
	}

	channelIDs := make([]int64, 0, len(sess.CreateDraft.ChannelIDs))
	for cid, on := range sess.CreateDraft.ChannelIDs {
		if on {
			channelIDs = append(channelIDs, cid)
		}
	}

	var expiresAt *time.Time
	if sess.CreateDraft.ExpiryHours > 0 {
		t := time.Now().UTC().Add(time.Duration(sess.CreateDraft.ExpiryHours) * time.Hour)
		expiresAt = &t
	}

	link := db.Link{
		Code:              code,
		Title:             sess.CreateDraft.Title,
		ProtectContent:    sess.CreateDraft.ProtectContent,
		AutoDeleteMinutes: sess.CreateDraft.AutoDeleteMinutes,
		MaxOpens:          sess.CreateDraft.MaxOpens,
		ExpiresAt:         expiresAt,
		CreatedBy:         userID,
		IsActive:          true,
	}

	if err := h.store.CreateLink(h.ctx, link, items, channelIDs); err != nil {
		h.log.Error("failed to save link", "error", err)
		_, _ = b.SendMessage(chatID, "⚠️ <b>Error</b>\n<i>Failed to save link to database.</i>", &gotgbot.SendMessageOpts{
			ParseMode:   "HTML",
			ReplyMarkup: keyboards.AdminHome(),
		})
		h.state.Clear(userID)
		return err
	}

	h.state.Clear(userID)

	restrictText := "No"
	if link.ProtectContent {
		restrictText = "Yes (Protected)"
	}
	autoDelText := "Off"
	if link.AutoDeleteMinutes > 0 {
		autoDelText = fmt.Sprintf("%d min", link.AutoDeleteMinutes)
	}
	maxOpensText := "Unlimited"
	if link.MaxOpens > 0 {
		maxOpensText = fmt.Sprintf("%d", link.MaxOpens)
	}
	expiryText := "Never"
	if link.ExpiresAt != nil {
		expiryText = fmt.Sprintf("%dh (%s UTC)", sess.CreateDraft.ExpiryHours, link.ExpiresAt.Format("2006-01-02 15:04"))
	}
	titleLine := ""
	if link.Title != "" {
		titleLine = fmt.Sprintf("🏷️ <b>Title:</b> <i>%s</i>\n", escapeHTML(link.Title))
	}

	shareURL := fmt.Sprintf("https://t.me/%s?start=%s", h.botUsername, code)
	summary := fmt.Sprintf(
		"🎉 <b>Link Created Successfully!</b>\n\n"+
			"%s"+
			"🔗 <b>Share URL:</b>\n<code>%s</code>\n\n"+
			"📦 <b>Items:</b> %d\n"+
			"🔒 <b>Restricted:</b> <i>%s</i>\n"+
			"⏳ <b>Auto-Delete:</b> <i>%s</i>\n"+
			"🔢 <b>Max Unlocks:</b> <i>%s</i>\n"+
			"⏰ <b>Expires:</b> <i>%s</i>\n"+
			"📢 <b>Force-Join Channels:</b> %d",
		titleLine,
		escapeHTML(shareURL),
		len(items),
		restrictText,
		autoDelText,
		maxOpensText,
		expiryText,
		len(channelIDs),
	)

	_, err := b.SendMessage(chatID, summary, &gotgbot.SendMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: keyboards.AdminHome(),
	})
	return err
}
