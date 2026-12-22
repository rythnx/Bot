package handlers

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"html"
	"math/big"
	"strconv"
	"strings"

	"bot/internal/db"
	"bot/internal/state"
	"github.com/PaulSonOfLars/gotgbot/v2"
)

const codeAlphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func generateShortCode(length int) (string, error) {
	b := make([]byte, length)
	max := big.NewInt(int64(len(codeAlphabet)))
	for i := range b {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b[i] = codeAlphabet[n.Int64()]
	}
	return string(b), nil
}

func escapeHTML(s string) string {
	return html.EscapeString(s)
}

func isMemberStatus(status string) bool {
	return status == "member" || status == "administrator" || status == "creator"
}

func extractDraftItem(msg *gotgbot.Message) (state.DraftItem, bool) {
	if msg == nil {
		return state.DraftItem{}, false
	}

	mgID := msg.MediaGroupId

	switch {
	case len(msg.Photo) > 0:
		best := msg.Photo[len(msg.Photo)-1]
		return state.DraftItem{
			MessageType:  "photo",
			FileID:       best.FileId,
			Caption:      msg.Caption,
			MediaGroupID: mgID,
		}, true
	case msg.Video != nil:
		return state.DraftItem{
			MessageType:  "video",
			FileID:       msg.Video.FileId,
			Caption:      msg.Caption,
			MediaGroupID: mgID,
		}, true
	case msg.Document != nil:
		return state.DraftItem{
			MessageType:  "document",
			FileID:       msg.Document.FileId,
			Caption:      msg.Caption,
			MediaGroupID: mgID,
		}, true
	case msg.Audio != nil:
		return state.DraftItem{
			MessageType:  "audio",
			FileID:       msg.Audio.FileId,
			Caption:      msg.Caption,
			MediaGroupID: mgID,
		}, true
	case msg.Voice != nil:
		return state.DraftItem{
			MessageType: "voice",
			FileID:      msg.Voice.FileId,
			Caption:     msg.Caption,
		}, true
	case msg.Animation != nil:
		return state.DraftItem{
			MessageType: "animation",
			FileID:      msg.Animation.FileId,
			Caption:     msg.Caption,
		}, true
	case msg.VideoNote != nil:
		return state.DraftItem{
			MessageType: "video_note",
			FileID:      msg.VideoNote.FileId,
		}, true
	case msg.Sticker != nil:
		return state.DraftItem{
			MessageType: "sticker",
			FileID:      msg.Sticker.FileId,
		}, true
	case strings.TrimSpace(msg.Text) != "":
		return state.DraftItem{
			MessageType: "text",
			Text:        msg.Text,
		}, true
	default:
		return state.DraftItem{}, false
	}
}

func isValidCustomCode(code string) bool {
	if len(code) < 3 || len(code) > 32 {
		return false
	}
	for _, r := range code {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func mediaGroupKind(msgType string) string {
	switch msgType {
	case "photo", "video":
		return "pv"
	case "document":
		return "doc"
	case "audio":
		return "audio"
	default:
		return ""
	}
}

func toInputMedia(item db.LinkItem) (gotgbot.InputMedia, bool) {
	switch item.MessageType {
	case "photo":
		return gotgbot.InputMediaPhoto{
			Media:   gotgbot.InputFileByID(item.FileID),
			Caption: item.Caption,
		}, true
	case "video":
		return gotgbot.InputMediaVideo{
			Media:   gotgbot.InputFileByID(item.FileID),
			Caption: item.Caption,
		}, true
	case "document":
		return gotgbot.InputMediaDocument{
			Media:   gotgbot.InputFileByID(item.FileID),
			Caption: item.Caption,
		}, true
	case "audio":
		return gotgbot.InputMediaAudio{
			Media:   gotgbot.InputFileByID(item.FileID),
			Caption: item.Caption,
		}, true
	default:
		return nil, false
	}
}

func sendLinkItems(b *gotgbot.Bot, chatID int64, items []db.LinkItem, protect bool) ([]int64, error) {
	sentIDs := make([]int64, 0, len(items))
	var firstErr error

	for i := 0; i < len(items); {
		cur := items[i]
		kind := mediaGroupKind(cur.MessageType)
		if cur.MediaGroupID != "" && kind != "" {
			j := i + 1
			for j < len(items) && j-i < 10 &&
				items[j].MediaGroupID == cur.MediaGroupID &&
				mediaGroupKind(items[j].MessageType) == kind {
				j++
			}
			if j-i >= 2 {
				group := make([]gotgbot.InputMedia, 0, j-i)
				for k := i; k < j; k++ {
					if im, ok := toInputMedia(items[k]); ok {
						group = append(group, im)
					}
				}
				if len(group) >= 2 {
					msgs, err := b.SendMediaGroup(chatID, group, &gotgbot.SendMediaGroupOpts{
						ProtectContent: protect,
					})
					if err == nil {
						for _, m := range msgs {
							sentIDs = append(sentIDs, m.MessageId)
						}
						i = j
						continue
					}
					if firstErr == nil {
						firstErr = err
					}
				}
			}
		}

		msgID, err := sendLinkItem(b, chatID, cur, protect)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
		} else {
			sentIDs = append(sentIDs, msgID)
		}
		i++
	}

	return sentIDs, firstErr
}

func sendLinkItem(b *gotgbot.Bot, chatID int64, item db.LinkItem, protect bool) (int64, error) {
	var sent *gotgbot.Message
	var err error

	switch item.MessageType {
	case "photo":
		sent, err = b.SendPhoto(chatID, gotgbot.InputFileByID(item.FileID), &gotgbot.SendPhotoOpts{
			Caption:        item.Caption,
			ProtectContent: protect,
		})
	case "video":
		sent, err = b.SendVideo(chatID, gotgbot.InputFileByID(item.FileID), &gotgbot.SendVideoOpts{
			Caption:        item.Caption,
			ProtectContent: protect,
		})
	case "document":
		sent, err = b.SendDocument(chatID, gotgbot.InputFileByID(item.FileID), &gotgbot.SendDocumentOpts{
			Caption:        item.Caption,
			ProtectContent: protect,
		})
	case "audio":
		sent, err = b.SendAudio(chatID, gotgbot.InputFileByID(item.FileID), &gotgbot.SendAudioOpts{
			Caption:        item.Caption,
			ProtectContent: protect,
		})
	case "voice":
		sent, err = b.SendVoice(chatID, gotgbot.InputFileByID(item.FileID), &gotgbot.SendVoiceOpts{
			Caption:        item.Caption,
			ProtectContent: protect,
		})
	case "animation":
		sent, err = b.SendAnimation(chatID, gotgbot.InputFileByID(item.FileID), &gotgbot.SendAnimationOpts{
			Caption:        item.Caption,
			ProtectContent: protect,
		})
	case "video_note":
		sent, err = b.SendVideoNote(chatID, gotgbot.InputFileByID(item.FileID), &gotgbot.SendVideoNoteOpts{
			ProtectContent: protect,
		})
	case "sticker":
		sent, err = b.SendSticker(chatID, gotgbot.InputFileByID(item.FileID), &gotgbot.SendStickerOpts{
			ProtectContent: protect,
		})
	case "text":
		sent, err = b.SendMessage(chatID, item.Text, &gotgbot.SendMessageOpts{
			ProtectContent: protect,
		})
	default:
		return 0, fmt.Errorf("unsupported message type: %s", item.MessageType)
	}
	if err != nil {
		return 0, err
	}
	return sent.MessageId, nil
}

func verifyBotChannelAdmin(b *gotgbot.Bot, channelID int64) (string, string, error) {
	member, err := b.GetChatMember(channelID, b.Id, nil)
	if err != nil {
		return "", "", fmt.Errorf("could not access chat %d (make sure the bot is added as an Admin): %w", channelID, err)
	}
	status := member.GetStatus()
	if status != "administrator" && status != "creator" {
		return "", "", fmt.Errorf("bot is not an administrator in chat %d (status: %s)", channelID, status)
	}

	chat, err := b.GetChat(channelID, nil)
	if err != nil {
		return "", "", fmt.Errorf("failed to fetch chat info: %w", err)
	}

	title := chat.Title
	if title == "" {
		title = fmt.Sprintf("Channel %d", channelID)
	}

	inviteLink := chat.InviteLink
	if inviteLink == "" && chat.Username != "" {
		inviteLink = "https://t.me/" + chat.Username
	}
	if inviteLink == "" {
		if exported, err := b.ExportChatInviteLink(channelID, nil); err == nil && exported != "" {
			inviteLink = exported
		}
	}

	return title, inviteLink, nil
}

func resolveChannelInviteLink(b *gotgbot.Bot, channelID int64, providedInvite string, requiresRequest bool) string {
	if providedInvite != "" && isValidInviteURL(providedInvite) {
		return providedInvite
	}
	if requiresRequest {
		link, err := b.CreateChatInviteLink(channelID, &gotgbot.CreateChatInviteLinkOpts{
			CreatesJoinRequest: true,
		})
		if err == nil && link != nil && link.InviteLink != "" {
			return link.InviteLink
		}
	}
	_, detected, err := verifyBotChannelAdmin(b, channelID)
	if err == nil && isValidInviteURL(detected) {
		return detected
	}
	return ""
}

func resolveChannelInput(b *gotgbot.Bot, msg *gotgbot.Message) (int64, string, string, bool) {
	if msg.ForwardOrigin != nil {
		if chOrigin, ok := msg.ForwardOrigin.(gotgbot.MessageOriginChannel); ok {
			return chOrigin.Chat.Id, "", "", true
		}
	}

	text := strings.TrimSpace(msg.Text)
	if text == "" {
		return 0, "", "⚠️ Please forward a message from the channel, or send its <code>@username</code>, <code>https://t.me/username</code>, or <code>-100... https://t.me/+...</code>.", false
	}

	fields := strings.Fields(text)
	first := fields[0]

	if id, err := strconv.ParseInt(first, 10, 64); err == nil {
		var invite string
		if len(fields) >= 2 {
			invite = strings.TrimSpace(fields[1])
		}
		return id, invite, "", true
	}

	if strings.Contains(first, "t.me/+") || strings.Contains(first, "t.me/joinchat/") {
		return 0, "", "⚠️ Private invite links (<code>t.me/+...</code>) don't include the channel ID.\n\nPlease <b>forward any message</b> from that channel, or send:\n<code>-1001234567890 " + escapeHTML(first) + "</code>", false
	}

	username := ""
	if strings.HasPrefix(first, "@") {
		username = strings.TrimPrefix(first, "@")
	} else if strings.HasPrefix(first, "https://t.me/") {
		username = strings.TrimPrefix(first, "https://t.me/")
	} else if strings.HasPrefix(first, "http://t.me/") {
		username = strings.TrimPrefix(first, "http://t.me/")
	}
	username = strings.SplitN(username, "/", 2)[0]
	username = strings.TrimSpace(username)

	if username != "" && !strings.HasPrefix(username, "+") {
		raw, err := b.Request("getChat", map[string]any{"chat_id": "@" + username}, nil)
		if err != nil {
			return 0, "", fmt.Sprintf("❌ Could not find <code>@%s</code> (make sure the channel exists and the bot is added as Admin): %s", escapeHTML(username), escapeHTML(err.Error())), false
		}
		var chatInfo struct {
			Id int64 `json:"id"`
		}
		if err := json.Unmarshal(raw, &chatInfo); err != nil || chatInfo.Id == 0 {
			return 0, "", "⚠️ Failed to parse channel info from Telegram.", false
		}
		invite := "https://t.me/" + username
		if len(fields) >= 2 && isValidInviteURL(fields[1]) {
			invite = fields[1]
		}
		return chatInfo.Id, invite, "", true
	}

	return 0, "", "⚠️ Invalid input. Forward a message from the channel, or send <code>@username</code>, <code>https://t.me/username</code>, or <code>-1001234567890 https://t.me/+InviteLink</code>.", false
}

func isValidInviteURL(u string) bool {
	return strings.HasPrefix(u, "https://t.me/") || strings.HasPrefix(u, "http://t.me/") || strings.HasPrefix(u, "tg://")
}
