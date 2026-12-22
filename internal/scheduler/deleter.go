package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"bot/internal/db"
	"github.com/PaulSonOfLars/gotgbot/v2"
)

const (
	deleteInterval = 10 * time.Second
	batchSize      = 100
)

type Deleter struct {
	bot   *gotgbot.Bot
	store *db.Store
	log   *slog.Logger
}

func NewDeleter(bot *gotgbot.Bot, store *db.Store, log *slog.Logger) *Deleter {
	return &Deleter{
		bot:   bot,
		store: store,
		log:   log,
	}
}

func (d *Deleter) Run(ctx context.Context) {
	ticker := time.NewTicker(deleteInterval)
	defer ticker.Stop()

	d.log.Info("auto-delete scheduler started", "interval", deleteInterval.String())

	d.processBatch(ctx)

	for {
		select {
		case <-ctx.Done():
			d.log.Info("auto-delete scheduler stopped")
			return
		case <-ticker.C:
			d.processBatch(ctx)
		}
	}
}

func (d *Deleter) processBatch(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}

		due, err := d.store.GetDueDeletions(ctx, time.Now().UTC(), batchSize)
		if err != nil {
			d.log.Error("failed to query due deletions", "error", err)
			return
		}
		if len(due) == 0 {
			return
		}

		completed := make([]int64, 0, len(due))
		for _, item := range due {
			if ctx.Err() != nil {
				break
			}

			_, err := d.bot.DeleteMessage(item.ChatID, item.MessageID, nil)
			if err != nil {
				var tgErr *gotgbot.TelegramError
				if errors.As(err, &tgErr) {
					if tgErr.Code == 429 && tgErr.ResponseParams != nil && tgErr.ResponseParams.RetryAfter > 0 {
						wait := time.Duration(tgErr.ResponseParams.RetryAfter) * time.Second
						d.log.Warn("rate limited during auto-delete, backing off", "retry_after", wait)
						select {
						case <-ctx.Done():
							return
						case <-time.After(wait):
						}

						_, err = d.bot.DeleteMessage(item.ChatID, item.MessageID, nil)
					}
				}
			}

			if err != nil && !isIgnorableDeleteError(err) {
				d.log.Warn("deleteMessage failed",
					"chat_id", item.ChatID,
					"message_id", item.MessageID,
					"error", err,
				)

				var tgErr *gotgbot.TelegramError
				if errors.As(err, &tgErr) && (tgErr.Code == 400 || tgErr.Code == 403) {
					completed = append(completed, item.ID)
				}
			} else {
				completed = append(completed, item.ID)
			}
		}

		if len(completed) > 0 {
			if err := d.store.DeleteScheduledDeletions(ctx, completed); err != nil {
				d.log.Error("failed to clear completed deletions", "error", err)
				return
			}
			d.log.Debug("processed scheduled deletions", "count", len(completed))
		}

		if len(due) < batchSize {
			return
		}
	}
}

func isIgnorableDeleteError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "message to delete not found") ||
		strings.Contains(msg, "message can't be deleted") ||
		strings.Contains(msg, "message_id_invalid")
}
