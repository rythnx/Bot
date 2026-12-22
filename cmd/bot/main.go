package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"bot/internal/config"
	"bot/internal/db"
	"bot/internal/handlers"
	"bot/internal/scheduler"
	"bot/internal/state"
	"github.com/PaulSonOfLars/gotgbot/v2"
	"github.com/PaulSonOfLars/gotgbot/v2/ext"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := config.Load()
	if err != nil {
		log.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	store, err := db.Open(cfg.DBPath)
	if err != nil {
		log.Error("failed to open database", "path", cfg.DBPath, "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Error("failed to close database", "error", err)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := store.SeedSuperAdmins(ctx, cfg.SuperAdminIDs); err != nil {
		log.Error("failed to seed super admins", "error", err)
		os.Exit(1)
	}

	b, err := gotgbot.NewBot(cfg.BotToken, nil)
	if err != nil {
		log.Error("failed to initialize telegram bot", "error", err)
		os.Exit(1)
	}

	log.Info("bot authenticated", "username", b.Username, "id", b.Id)

	deleter := scheduler.NewDeleter(b, store, log)
	deleterDone := make(chan struct{})
	go func() {
		defer close(deleterDone)
		deleter.Run(ctx)
	}()

	dispatcher := ext.NewDispatcher(&ext.DispatcherOpts{
		Error: func(b *gotgbot.Bot, ctx *ext.Context, err error) ext.DispatcherAction {
			log.Error("handler error", "error", err)
			return ext.DispatcherActionNoop
		},
		MaxRoutines: ext.DefaultMaxRoutines,
	})

	stateMgr := state.NewManager()
	h := handlers.New(ctx, store, cfg, stateMgr, log, b.Username)
	h.Register(dispatcher)

	updater := ext.NewUpdater(dispatcher, nil)
	err = updater.StartPolling(b, &ext.PollingOpts{
		DropPendingUpdates: false,
		GetUpdatesOpts: &gotgbot.GetUpdatesOpts{
			Timeout:        30,
			AllowedUpdates: []string{"message", "callback_query", "chat_join_request"},
			RequestOpts: &gotgbot.RequestOpts{
				Timeout: 35 * time.Second,
			},
		},
	})
	if err != nil {
		log.Error("failed to start polling", "error", err)
		os.Exit(1)
	}

	log.Info("bot is running (press Ctrl+C to stop)")

	<-ctx.Done()
	log.Info("shutdown signal received, stopping...")

	if err := updater.Stop(); err != nil {
		log.Error("failed to stop updater cleanly", "error", err)
	}
	<-deleterDone
	log.Info("shutdown complete")
}
