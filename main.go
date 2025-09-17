// Package main implements an RSS feed reader that sends new posts to a webhook.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/mmcdole/gofeed"
	"go.uber.org/fx"
	"go.uber.org/zap"
	"gorm.io/gorm"

	"github.com/tvanriel/cloudsdk/hclconfig"
	"github.com/tvanriel/cloudsdk/logging"
	"github.com/tvanriel/cloudsdk/mysql"
)

// Config represents the HCL configuration structure.
type Config struct {
	fx.Out

	Subscriptions []Subscription        `hcl:"subscription,block"`
	MySQL         mysql.Configuration   `hcl:"mysql,block"`
	Logging       logging.Configuration `hcl:"logging,block"`
}

// Subscription holds a Discord webhook URL and its associated RSS feeds.
type Subscription struct {
	Target string `hcl:"target"`
	Feeds  []Feed `hcl:"feed,block"`
}

// Feed holds an RSS feed URL.
type Feed struct {
	URL string `hcl:"url"`
}

// PostedItem represents the posted_items table schema.
type PostedItem struct {
	ID        uint      `gorm:"primaryKey;autoIncrement"`
	GUID      string    `gorm:"type:varchar(500);unique;not null"`
	Title     string    `gorm:"type:varchar(500)"`
	Link      string    `gorm:"type:varchar(500)"`
	Published time.Time `gorm:"default:CURRENT_TIMESTAMP"`
}

// NewConfig loads the configuration from an HCL file.
func NewConfig() (Config, error) {
	c := Config{}

	err := hclconfig.HclConfiguration(&c, "discord-rss")
	if err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}

	return c, nil
}

const defaultTimeout = 10 * time.Second
const defaultRateLimit = 5 * time.Second

// DiscordPayload represents the JSON payload for Discord webhook.
type DiscordPayload struct {
	Content string `json:"content"`
}

// PostToDiscord sends a message to the Discord webhook.
func PostToDiscord(ctx context.Context, logger *zap.Logger, webhookURL, title, link string) error {
	payload := DiscordPayload{
		Content: fmt.Sprintf("**New RSS Item: %s**\n%s", title, link),
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		logger.Error("Failed to marshal Discord payload", zap.Error(err), zap.String("title", title))

		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(jsonData))
	if err != nil {
		logger.Error("Failed to create HTTP request", zap.Error(err), zap.String("webhook", webhookURL))

		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: defaultTimeout}

	resp, err := client.Do(req)
	if err != nil {
		logger.Error("Failed to send HTTP request", zap.Error(err), zap.String("webhook", webhookURL))

		return fmt.Errorf("failed to send request: %w", err)
	}

	defer resp.Body.Close() //nolint:errcheck // I don't care.

	if resp.StatusCode != http.StatusNoContent {
		//nolint:err113 // we'll fix it someday.
		err := fmt.Errorf("discord webhook failed with status: %d", resp.StatusCode)
		logger.Error("Discord webhook request failed", zap.Error(err), zap.Int("status_code", resp.StatusCode))

		return err
	}

	return nil
}

// EnsureTable creates the posted_items table if it doesn't exist.
func EnsureTable(db *gorm.DB, logger *zap.Logger) error {
	err := db.AutoMigrate(&PostedItem{})
	if err != nil {
		logger.Error("Failed to auto-migrate posted_items table", zap.Error(err))

		return fmt.Errorf("automigrate tables failed: %w", err)
	}

	return nil
}

// ProcessFeeds processes RSS feeds for a subscription, posts new items, and updates the DB.
//
//nolint:gocognit,cyclop,funlen // todo, clean up.
func ProcessFeeds(ctx context.Context, db *gorm.DB, subscriptions []Subscription, logger *zap.Logger) error {
	fp := gofeed.NewParser()
	fp.UserAgent = "RSS-Discord-Bot/1.0" // Polite user agent.

	for _, sub := range subscriptions {
		if sub.Target == "" {
			logger.Warn("Skipping subscription with empty webhook URL")

			continue
		}

		for _, feed := range sub.Feeds {
			if feed.URL == "" {
				logger.Warn("Skipping empty feed URL in subscription", zap.String("webhook", sub.Target))

				continue
			}

			logger.Info("Fetching subscription", zap.String("url", feed.URL))

			feedData, err := fp.ParseURL(feed.URL)
			if err != nil {
				logger.Error("Error parsing RSS feed", zap.String("feed_url", feed.URL), zap.Error(err))

				continue
			}

			for _, item := range feedData.Items {
				guid := item.GUID
				if guid == "" {
					guid = item.Link // Fallback to link if no GUID.
				}

				if guid == "" {
					logger.Warn("Skipping item without GUID or link", zap.String("feed_url", feed.URL))

					continue
				}

				var count int64

				err = db.Model(&PostedItem{}).Where("guid = ?", guid).Count(&count).Error
				if err != nil {
					logger.Error("DB query error for item", zap.String("guid", guid), zap.Error(err))

					continue
				}

				if count == 0 {
					// Post to Discord.
					err := PostToDiscord(ctx, logger, sub.Target, item.Title, item.Link)
					if err != nil {
						logger.Error("Error posting item to webhook",
							zap.String("title", item.Title),
							zap.String("webhook", sub.Target),
							zap.Error(err))

						continue
					}

					// Insert into DB.
					newItem := PostedItem{
						GUID:  guid,
						Title: item.Title,
						Link:  item.Link,
					}

					err = db.Create(&newItem).Error
					if err != nil {
						logger.Error("Error inserting item into DB",
							zap.String("title", item.Title),
							zap.Error(err))

						continue
					}

					logger.Info("Posted new item",
						zap.String("title", item.Title),
						zap.String("link", item.Link),
						zap.String("webhook", sub.Target))

					time.Sleep(defaultRateLimit) // No spamming
				}
			}
		}
	}

	return nil
}

// RunService processes the feeds and exits, suitable for a CronJob.
func RunService(lc fx.Lifecycle, subscriptions []Subscription, db *gorm.DB, logger *zap.Logger) {
	lc.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			// Ensure table exists.
			err := EnsureTable(db, logger)
			if err != nil {
				logger.Error("Failed to ensure table exists", zap.Error(err))

				return fmt.Errorf("failed to ensure table: %w", err)
			}

			// Process feeds once.
			//nolint:contextcheck // Parent context closes in 3 seconds. as it is to boot a process.
			err = ProcessFeeds(context.TODO(), db, subscriptions, logger)
			if err != nil {
				logger.Error("Error processing feeds", zap.Error(err))

				return err
			}

			return nil
		},
		OnStop: func(_ context.Context) error {
			logger.Info("Shutting down")
			_ = logger.Sync() // Flush logs before exit.
			sqlDB, err := db.DB()
			if err != nil {
				logger.Error("Failed to get underlying sql.DB", zap.Error(err))

				return fmt.Errorf("failed to get sql.DB: %w", err)
			}

			return sqlDB.Close()
		},
	})
}

func main() {
	app := fx.New(
		// Include the cloud sdk modules.
		mysql.Module,
		logging.Module,
		logging.FXLogger(),

		fx.Provide(
			NewConfig,
		),

		// Invoke the service runner.
		fx.Invoke(RunService),
	)

	// Run the app and exit.
	err := app.Start(context.Background())
	if err != nil {
		// Since logger isn't available yet, use fmt.
		fmt.Fprintf(os.Stderr, "Application failed: %v\n", err)
		os.Exit(1)
	}
}
