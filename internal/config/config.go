package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	BotToken      string
	SuperAdminIDs []int64
	DBPath        string
}

func Load() (*Config, error) {

	_ = godotenv.Load()

	token := strings.TrimSpace(os.Getenv("BOT_TOKEN"))
	if token == "" {
		return nil, fmt.Errorf("BOT_TOKEN is required")
	}

	rawAdmins := strings.TrimSpace(os.Getenv("SUPER_ADMIN_IDS"))
	var superAdmins []int64
	if rawAdmins != "" {
		for _, part := range strings.Split(rawAdmins, ",") {
			trimmed := strings.TrimSpace(part)
			if trimmed == "" {
				continue
			}
			id, err := strconv.ParseInt(trimmed, 10, 64)
			if err != nil {
				return nil, fmt.Errorf("invalid SUPER_ADMIN_IDS entry %q: %w", trimmed, err)
			}
			superAdmins = append(superAdmins, id)
		}
	}
	if len(superAdmins) == 0 {
		return nil, fmt.Errorf("SUPER_ADMIN_IDS must contain at least one valid Telegram user ID")
	}

	dbPath := strings.TrimSpace(os.Getenv("DB_PATH"))
	if dbPath == "" {
		dbPath = "bot.db"
	}

	return &Config{
		BotToken:      token,
		SuperAdminIDs: superAdmins,
		DBPath:        dbPath,
	}, nil
}

func (c *Config) IsSuperAdmin(userID int64) bool {
	for _, id := range c.SuperAdminIDs {
		if id == userID {
			return true
		}
	}
	return false
}
