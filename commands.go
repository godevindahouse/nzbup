package main

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

func (app *application) postCmd(ctx context.Context, b *bot.Bot, update *models.Update) {
	msg := update.Message
	chatID := msg.Chat.ID
	messageID := msg.ID

	dlURL := strings.TrimSpace(strings.Replace(msg.Text, "/post", "", 1))
	if dlURL == "" {
		app.sendMessage(ctx, b, chatID, "Download url must be provided!!!", messageID)
		return
	}

	id := randomString(10)

	resp, err := app.aria2c.Add(id, dlURL)
	if err != nil {
		app.sendMessage(ctx, b, chatID, err.Error(), messageID)
		return
	}

	err = app.models.Nzbs.Add(resp.ID, resp.Result, chatID, msg.From.ID, messageID)
	if err != nil {
		app.sendMessage(ctx, b, chatID, err.Error(), messageID)
		return
	}

	successMsg := fmt.Sprintf("Downloading...\nCheck status: <code>/status %s</code>", resp.Result)
	app.sendMessage(ctx, b, chatID, successMsg, messageID)
}

func (app *application) helpCmd(ctx context.Context, b *bot.Bot, update *models.Update) {
	var msg strings.Builder
	msg.WriteString("Use this bot to upload contents to usenet")
	msg.WriteString("\n\n")
	msg.WriteString("<b>Bot usage:</b>")
	msg.WriteString("\n")
	msg.WriteString("<code>/post https://example.com/downloadurl</code>")
	msg.WriteString("\n")
	msg.WriteString("Check status for your downloads & uploads: <code>/status</code>")

	app.sendMessage(ctx, b, update.Message.Chat.ID, msg.String(), update.Message.ID)
}

func (app *application) statusCmd(ctx context.Context, b *bot.Bot, update *models.Update) {
	msg := update.Message
	chatID := msg.Chat.ID
	messageID := msg.ID

	gid := strings.TrimSpace(strings.Replace(msg.Text, "/status", "", 1))
	if gid == "" {
		app.sendMessage(ctx, b, chatID, "status id must be provided!!!", messageID)
		return
	}

	nzb, err := app.models.Nzbs.GetByGID(gid)
	if err != nil {
		app.sendMessage(ctx, b, chatID, fmt.Sprintf("Error: %s", err.Error()), messageID)
		return
	}

	// Send initial status message
	initialMsg, err := b.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:    chatID,
		Text:      "⏳ Fetching download status...",
		ParseMode: models.ParseModeHTML,
		ReplyParameters: &models.ReplyParameters{
			MessageID: messageID,
		},
	})
	if err != nil {
		return
	}

	// Start ticker for updates every 20 seconds
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	// Update immediately, then on each tick
	updateCount := 0
	maxUpdates := 100 // Prevent infinite loop

	for {
		status, err := app.aria2c.GetStatusByID(nzb.ID, nzb.GID)
		if err != nil {
			app.editMessage(ctx, b, chatID, initialMsg.ID, fmt.Sprintf("❌ Failed to get status: %s", err.Error()))
			return
		}

		statusText := app.formatStatusMessage(nzb, status)

		// Edit the message with updated status
		_, err = b.EditMessageText(ctx, &bot.EditMessageTextParams{
			ChatID:    chatID,
			MessageID: initialMsg.ID,
			Text:      statusText,
			ParseMode: models.ParseModeHTML,
		})
		if err != nil {
			log.Printf("failed to edit message error: %v", err)
		}

		// Stop updating if download is complete, error, or removed
		if status.Result.Status == string(StatusComplete) ||
			status.Result.Status == string(StatusError) ||
			status.Result.Status == string(StatusRemoved) {
			break
		}

		updateCount++
		if updateCount >= maxUpdates {
			break
		}

		// Wait for next tick
		select {
		case <-ticker.C:
			continue
		case <-ctx.Done():
			return
		}
	}
}
func (app *application) cancelCmd(ctx context.Context, b *bot.Bot, update *models.Update) {
	msg := update.Message
	chatID := msg.Chat.ID
	messageID := msg.ID

	gid := strings.TrimSpace(strings.Replace(msg.Text, "/cancel", "", 1))
	if gid == "" {
		app.sendMessage(ctx, b, chatID, "❌ GID must be provided!\n\nUsage: <code>/cancel [GID]</code>", messageID)
		return
	}

	// Get download info from database
	nzb, err := app.models.Nzbs.GetByGID(gid)
	if err != nil {
		app.sendMessage(ctx, b, chatID, fmt.Sprintf("❌ Error: %s", err.Error()), messageID)
		return
	}

	// Verify the user owns this download
	if nzb.UserID != msg.From.ID {
		app.sendMessage(ctx, b, chatID, "❌ You don't have permission to cancel this download.", messageID)
		return
	}

	app.sendMessage(ctx, b, chatID, fmt.Sprintf("🗑️ Cancelling download <code>%s</code>...", gid), messageID)

	// Remove from aria2 queue
	_, err = app.aria2c.Remove(nzb.ID, gid, true) // true = force remove
	if err != nil {
		app.logger.Error("failed to remove from aria2", "error", err, "gid", gid)
	} else {
		app.logger.Info("removed from aria2 queue", "gid", gid)
	}
	app.logger.Info("download cancelled successfully", "gid", gid, "chat_id", chatID)
	app.sendMessage(ctx, b, chatID, fmt.Sprintf("✅ Download <code>%s</code> cancelled and cleaned up.", gid), messageID)
}
