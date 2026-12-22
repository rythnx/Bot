package handlers

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"bot/internal/config"
	"bot/internal/db"
	"bot/internal/keyboards"
	"bot/internal/state"
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/callbackquery"
	"github.com/PaulSonOfLars/gotgbot/v2/ext/handlers/filters/message"
)

type Handler struct {
	ctx         context.Context
	store       *db.Store
	cfg         *config.Config
	state       *state.Manager
	log         *slog.Logger
	botUsername string
}

func New(ctx context.Context, store *db.Store, cfg *config.Config, stateMgr *state.Manager, log *slog.Logger, botUsername string) *Handler {
	return &Handler{
		ctx:         ctx,
		store:       store,
		cfg:         cfg,
		state:       stateMgr,
		log:         log,
		botUsername: botUsername,
	}
}

func (h *Handler) Register(d *ext.Dispatcher) {
	d.AddHandler(handlers.NewCommand("start", h.handleStart))
	d.AddHandler(handlers.NewMessage(message.Private, h.handlePrivateMessage))
	d.AddHandler(handlers.NewCallback(callbackquery.All, h.handleCallback))
	d.AddHandler(handlers.NewChatJoinRequest(nil, h.handleChatJoinRequest))
}

func (h *Handler) isAdmin(userID int64) bool {
	if h.cfg.IsSuperAdmin(userID) {
		return true
	}
	ok, err := h.store.IsAdmin(h.ctx, userID)
	if err != nil {
		h.log.Error("failed to check admin status", "user_id", userID, "error", err)
		return false
	}
	return ok
}

func (h *Handler) handleStart(b *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveChat.Type != "private" || ctx.EffectiveUser == nil {
		return nil
	}
	user := ctx.EffectiveUser
	if err := h.store.UpsertUser(h.ctx, user.Id, user.Username, user.FirstName); err != nil {
		h.log.Error("failed to upsert user", "user_id", user.Id, "error", err)
	}

	h.state.Clear(user.Id)

	args := ctx.Args()
	if len(args) > 1 && strings.TrimSpace(args[1]) != "" {
		code := strings.TrimSpace(args[1])
		return h.handleDeepLink(b, ctx, code)
	}

	name := escapeHTML(user.FirstName)
	if name == "" {
		name = "there"
	}
	welcome := fmt.Sprintf("👋 Welcome, <b>%s</b>!\n\nUse a valid content link to unlock files, or explore the options below.", name)

	markup := keyboards.UserHome()
	if h.isAdmin(user.Id) {
		markup = keyboards.AdminHome()
	}

	_, err := b.SendMessage(ctx.EffectiveChat.Id, welcome, &gotgbot.SendMessageOpts{
		ParseMode:   "HTML",
		ReplyMarkup: markup,
	})
	return err
}

func (h *Handler) handlePrivateMessage(b *gotgbot.Bot, ctx *ext.Context) error {
	if ctx.EffectiveUser == nil || ctx.EffectiveMessage == nil {
		return nil
	}
	user := ctx.EffectiveUser
	msg := ctx.EffectiveMessage

	if err := h.store.UpsertUser(h.ctx, user.Id, user.Username, user.FirstName); err != nil {
		h.log.Error("failed to upsert user", "user_id", user.Id, "error", err)
	}

	text := strings.TrimSpace(msg.Text)
	isAdm := h.isAdmin(user.Id)

	if !isAdm || h.state.Get(user.Id).Step == state.StepNone {
		switch text {
		case keyboards.BtnUserChannels:
			return h.showPublicChannels(b, ctx.EffectiveChat.Id)
		case keyboards.BtnUserHelp:
			return h.showUserHelp(b, ctx.EffectiveChat.Id)
		}
	}

	if !isAdm {
		_, err := b.SendMessage(ctx.EffectiveChat.Id,
			"ℹ️ <b>Access Content</b>\n<i>Please open a valid content link to access files, or use the menu below.</i>",
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.UserHome(),
			},
		)
		return err
	}

	sess := h.state.Get(user.Id)

	if text == keyboards.BtnCancel && sess.Step != state.StepNone {
		h.state.Clear(user.Id)
		_, err := b.SendMessage(ctx.EffectiveChat.Id,
			"❌ <b>Cancelled</b>\n<i>Action cancelled.</i>",
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.AdminPanel(),
			},
		)
		return err
	}

	if sess.Step != state.StepNone {
		return h.routeAdminSession(b, ctx, sess)
	}

	switch text {
	case keyboards.BtnAdminPage:
		_, err := b.SendMessage(ctx.EffectiveChat.Id,
			"🛠 <b>Admin Panel</b>\nChoose an action below:",
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.AdminPanel(),
			},
		)
		return err

	case keyboards.BtnBackToHome:
		_, err := b.SendMessage(ctx.EffectiveChat.Id,
			"🏠 <b>Home</b>\n<i>Returned to Home.</i>",
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.AdminHome(),
			},
		)
		return err

	case keyboards.BtnCreateLink:
		return h.startCreateLinkWizard(b, ctx)

	case keyboards.BtnManageLinks:
		return h.showManageLinks(b, ctx.EffectiveChat.Id, 0, 0)

	case keyboards.BtnAddChannel:
		h.state.Set(user.Id, &state.AdminSession{Step: state.StepAddChannel})
		_, err := b.SendMessage(ctx.EffectiveChat.Id,
			"➕ <b>Add Channel</b>\n\nSend any of the following:\n• Forward a message from the channel\n• Channel <code>@username</code> or <code>https://t.me/username</code>\n• <code>-1001234567890 https://t.me/+InviteLink</code>\n\n<i>Make sure the bot is already an Admin in that channel.</i>",
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.CancelOnly(),
			},
		)
		return err

	case keyboards.BtnRemoveChannel:
		return h.showManageChannels(b, ctx.EffectiveChat.Id, 0)

	case keyboards.BtnManageAdmins:
		return h.showManageAdmins(b, ctx.EffectiveChat.Id, user.Id, 0)

	case keyboards.BtnStats:
		return h.showStats(b, ctx.EffectiveChat.Id)

	case keyboards.BtnBroadcast:
		h.state.Set(user.Id, &state.AdminSession{Step: state.StepBroadcastContent})
		_, err := b.SendMessage(ctx.EffectiveChat.Id,
			"📣 <b>Broadcast</b>\n\nSend the message (text, photo, video, document, etc.) you want to broadcast to all active users.",
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.CancelOnly(),
			},
		)
		return err

	case keyboards.BtnSettings:
		return h.showSettings(b, ctx.EffectiveChat.Id, 0)

	default:
		_, err := b.SendMessage(ctx.EffectiveChat.Id,
			"Use the buttons below or tap <b>Admin Page</b>.",
			&gotgbot.SendMessageOpts{
				ParseMode:   "HTML",
				ReplyMarkup: keyboards.AdminHome(),
			},
		)
		return err
	}
}

func (h *Handler) routeAdminSession(b *gotgbot.Bot, ctx *ext.Context, sess *state.AdminSession) error {
	switch sess.Step {
	case state.StepCreateCollect,
		state.StepCreateTitle,
		state.StepCreateCustomCode,
		state.StepCreateRestrict,
		state.StepCreateAutoDeleteChoice,
		state.StepCreateAutoDeleteMinutes,
		state.StepCreateMaxOpens,
		state.StepCreateExpiry,
		state.StepCreateChannelsMenu,
		state.StepCreateChannelsAddNew,
		state.StepCreateChannelsAddJoinType,
		state.StepCreateChannelsAddInvite:
		return h.handleCreateWizardStep(b, ctx, sess)

	case state.StepAddChannel:
		return h.handleAddChannelInput(b, ctx)

	case state.StepAddChannelJoinType:
		return h.handleAddChannelJoinType(b, ctx, sess)

	case state.StepAddChannelInvite:
		return h.handleAddChannelInviteInput(b, ctx, sess)

	case state.StepAddAdmin:
		return h.handleAddAdminInput(b, ctx)

	case state.StepBroadcastContent:
		return h.handleBroadcastContent(b, ctx)

	case state.StepBroadcastConfirm:
		return h.handleBroadcastConfirm(b, ctx, sess)

	case state.StepSettingsForceSubPrompt:
		return h.handleSettingsPromptInput(b, ctx)

	case state.StepEditLinkAutoDelete:
		return h.handleEditLinkAutoDeleteInput(b, ctx, sess)

	case state.StepEditLinkAddItems:
		return h.handleEditLinkAddItemsInput(b, ctx, sess)

	case state.StepEditLinkMaxOpens:
		return h.handleEditLinkMaxOpensInput(b, ctx, sess)

	case state.StepEditLinkExpiry:
		return h.handleEditLinkExpiryInput(b, ctx, sess)

	default:
		h.state.Clear(ctx.EffectiveUser.Id)
		return nil
	}
}

func (h *Handler) handleCallback(b *gotgbot.Bot, ctx *ext.Context) error {
	cq := ctx.CallbackQuery
	if cq == nil || ctx.EffectiveUser == nil {
		return nil
	}
	data := cq.Data

	if data == "noop" {
		_, _ = cq.Answer(b, nil)
		return nil
	}

	if strings.HasPrefix(data, "verify:") {
		code := strings.TrimPrefix(data, "verify:")
		return h.handleVerifyCallback(b, ctx, code)
	}

	if !h.isAdmin(ctx.EffectiveUser.Id) {
		_, _ = cq.Answer(b, &gotgbot.AnswerCallbackQueryOpts{
			Text:      "⛔ Admin access required.",
			ShowAlert: true,
		})
		return nil
	}

	switch {
	case strings.HasPrefix(data, "wiz_ch_"):
		return h.handleWizardChannelCallback(b, ctx, data)
	case strings.HasPrefix(data, "links_page:"),
		strings.HasPrefix(data, "link_view:"),
		strings.HasPrefix(data, "link_preview:"),
		strings.HasPrefix(data, "link_add_items:"),
		strings.HasPrefix(data, "link_toggle_protect:"),
		strings.HasPrefix(data, "link_edit_del:"),
		strings.HasPrefix(data, "link_edit_max:"),
		strings.HasPrefix(data, "link_edit_exp:"),
		strings.HasPrefix(data, "link_edit_ch:"),
		strings.HasPrefix(data, "link_ch_toggle:"),
		strings.HasPrefix(data, "link_toggle_active:"),
		strings.HasPrefix(data, "link_delete_ask:"),
		strings.HasPrefix(data, "link_delete_confirm:"):
		return h.handleManageLinksCallback(b, ctx, data)
	case strings.HasPrefix(data, "ch_toggle:"),
		strings.HasPrefix(data, "ch_delete:"):
		return h.handleChannelCallback(b, ctx, data)
	case data == "admin_add" || strings.HasPrefix(data, "admin_remove:"):
		return h.handleAdminCallback(b, ctx, data)
	case data == "settings_edit_prompt":
		return h.handleSettingsCallback(b, ctx)
	default:
		_, _ = cq.Answer(b, nil)
		return nil
	}
}
