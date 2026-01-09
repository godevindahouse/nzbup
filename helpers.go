package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
	"github.com/gorilla/websocket"
)

// Start a WebSocket listener when your app starts.
func (app *application) startAria2Listener(ctx context.Context) {
	app.logger.Info("connecting to websocket", "url", app.cfg.Aria2.WebSocket)

	conn, _, err := websocket.DefaultDialer.Dial(app.cfg.Aria2.WebSocket, nil)
	if err != nil {
		app.logger.Error("failed to connect to aria2 websocket", "error", err)
		panic("aria2 websocket connection failed - exiting application")
	}
	defer conn.Close()

	for {
		select {
		case <-ctx.Done():
			return
		default:
			_, message, err := conn.ReadMessage()
			if err != nil {
				app.logger.Error("websocket read error", "error", err)
				continue
			}

			var notification struct {
				Method string `json:"method"`
				Params []struct {
					Gid string `json:"gid"`
				} `json:"params"`
			}

			if err := json.Unmarshal(message, &notification); err != nil {
				app.logger.Error("could not unmarshall", "error", err)
				continue
			}

			// Handle notification
			switch notification.Method {
			case MethodOnDownloadComplete:
				gid := notification.Params[0].Gid
				go app.handleUpload(gid) // Process in background
			default:
				fmt.Println(notification)
			}
		}
	}
}

func (app *application) handleUpload(gid string) {
	// Get the download info from database
	nzb, err := app.models.Nzbs.GetByGID(gid)
	if err != nil {
		app.logger.Error("failed to get nzb", "error", err)
		return
	}

	// Get file path from aria2
	status, err := app.aria2c.GetStatusByID(nzb.ID, gid)
	if err != nil {
		app.logger.Error("failed to get status", "error", err)
		return
	}

	ctx := context.Background()

	statusMsg := fmt.Sprintf("⬆️ <b>Upload started</b>\n\nGID: <code>%s</code>\n\nCompressing and uploading to Usenet...", nzb.GID)
	app.sendMessage(ctx, app.bot, nzb.ChatID, statusMsg, nzb.MessageID)

	if len(status.Result.Files) == 0 {
		return
	}

	filePath := status.Result.Files[0].Path
	fileName := filepath.Base(filePath)

	app.logger.Info("starting upload", "gid", gid, "file", filePath)

	nzbPath, err := app.upload(filePath, fileName)
	if err != nil {
		app.logger.Error("upload failed", "error", err, "file", filePath)

		msg := fmt.Sprintf("❌ <b>Upload to Usenet failed</b>\n\nFile: <code>%s</code>\nError: %s", fileName, err.Error())
		app.sendMessage(ctx, app.bot, nzb.ChatID, msg, nzb.MessageID)
		return
	}
	app.logger.Info("upload completed successfully",
		"gid", gid,
		"file", fileName,
		"nzb", nzbPath)

	app.sendNzbToUser(ctx, nzb, fileName, nzbPath)

	// Delete files after upload
	if err := os.Remove(filePath); err != nil {
		app.logger.Warn("failed to delete source file", "error", err, "path", filePath)
		return
	}
	app.logger.Info("deleted source file", "path", filePath)

	// Also delete the nzbfile
	if err := os.Remove(nzbPath); err != nil {
		app.logger.Warn("failed to nzb file", "error", err, "path", filePath)
		return
	}

	app.logger.Info("deleted nzb file", "path", nzbPath)
}

func (app *application) upload(filePath, fileName string) (string, error) {
	// Generate output NZB file path
	nzbFileName := fmt.Sprintf("%s.nzb", strings.TrimSuffix(fileName, filepath.Ext(fileName)))
	nzbPath := filepath.Join(app.cfg.Usenet.NzbDir, nzbFileName)

	// ngPost command arguments
	args := []string{
		"-c", app.cfg.Usenet.Config, // config file
		"-i", filePath, // input file
		"-o", nzbPath, // output nzb file
		"--compress",              // compress the file
		"--gen_name",              // generate random archive name
		"--gen_par2",              // generate par2
		"--disp_progress", "NONE", // quiet mode for automation
		"-x",
	}

	app.logger.Info("executing ngPost",
		"command", app.cfg.Usenet.NgPostPath,
		"file", filePath,
		"output", nzbPath)

	cmd := exec.Command(app.cfg.Usenet.NgPostPath, args...)

	// Capture stdout and stderr
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		app.logger.Error("ngPost failed",
			"error", err,
			"stdout", stdout.String(),
			"stderr", stderr.String())
		return "", fmt.Errorf("ngPost execution failed: %w - stderr: %s", err, stderr.String())
	}

	// Check if NZB file was created
	if _, err := os.Stat(nzbPath); os.IsNotExist(err) {
		return "", fmt.Errorf("nzb file was not created: %s", nzbPath)
	}

	app.logger.Info("upload completed successfully",
		"nzb_path", nzbPath,
		"stdout", stdout.String())

	return nzbPath, nil
}

func (app *application) sendNzbToUser(ctx context.Context, nzb *Nzb, fileName, nzbPath string) {
	// Open NZB file
	nzbFile, err := os.Open(nzbPath)
	if err != nil {
		app.logger.Error("failed to open nzb file", "error", err)

		app.sendMessage(ctx, app.bot, nzb.ChatID, "❌ Failed to read NZB file", nzb.MessageID)
		return
	}
	defer nzbFile.Close()

	// Send NZB file to user
	msg, err := app.bot.SendDocument(ctx, &bot.SendDocumentParams{
		ChatID: app.cfg.Telegram.NzbDumpChannel,
		Document: &models.InputFileUpload{
			Filename: filepath.Base(nzbPath),
			Data:     nzbFile,
		},
		Caption: fmt.Sprintf(
			"✅ <b>Upload Complete!</b>\n\n"+
				"📄 File: <code>%s</code>\n"+
				"👤 User: <code>%d</code>",
			fileName,
			nzb.UserID,
		),
		ParseMode: models.ParseModeHTML,
	})

	if err != nil {
		app.logger.Error("failed to send nzb file", "error", err, "gid", nzb.GID)

		app.sendMessage(ctx, app.bot, nzb.ChatID, "⚠️ Upload completed but failed to send NZB file. Please contact admin.", nzb.MessageID)
		return
	}

	// Create message link to the dump channel
	// Format: https://t.me/c/<channel_id_without_-100>/<message_id>
	channelID := app.cfg.Telegram.NzbDumpChannel
	messageID := msg.ID

	// Remove -100 prefix from channel ID if present
	channelIDStr := fmt.Sprintf("%d", channelID)
	if strings.HasPrefix(channelIDStr, "-100") {
		channelIDStr = strings.TrimPrefix(channelIDStr, "-100")
	}

	messageLink := fmt.Sprintf("https://t.me/c/%s/%d", channelIDStr, messageID)

	// Send message link to user
	app.sendMessage(ctx, app.bot, nzb.ChatID, fmt.Sprintf(
		"✅ <b>Upload Complete!</b>\n\n"+
			"📄 File: <code>%s</code>\n"+
			"🆔 GID: <code>%s</code>\n"+
			"🔗 <a href=\"%s\">Download NZB File</a>",
		fileName,
		nzb.GID,
		messageLink,
	), nzb.MessageID)

	app.logger.Info("nzb file sent to dump channel",
		"gid", nzb.GID,
		"chat_id", nzb.ChatID,
		"message_link", messageLink)

}

func randomString(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, length)
	rand.Read(b)
	for i := range length {
		b[i] = charset[int(b[i])%len(charset)]
	}
	return string(b)
}

// sendMessage is a helper function to send messages to Telegram.
func (app *application) sendMessage(ctx context.Context, b *bot.Bot, chatID any, text string, replyToMessageID ...int) {
	params := &bot.SendMessageParams{
		ChatID:    chatID,
		Text:      text,
		ParseMode: models.ParseModeHTML,
	}

	// Add reply parameters if message ID is provided
	if len(replyToMessageID) > 0 && replyToMessageID[0] > 0 {
		params.ReplyParameters = &models.ReplyParameters{
			MessageID: replyToMessageID[0],
		}
	}

	b.SendMessage(ctx, params)
}
func (app *application) formatStatusMessage(nzb *Nzb, status *Status) string {
	var sb strings.Builder

	// Get status emoji
	var statusEmoji string
	switch StatusName(status.Result.Status) {
	case StatusActive:
		statusEmoji = "⬇️ Downloading"
	case StatusWaiting:
		statusEmoji = "⏳ Waiting"
	case StatusPaused:
		statusEmoji = "⏸️ Paused"
	case StatusError:
		statusEmoji = "❌ Error"
	case StatusComplete:
		statusEmoji = "✅ Complete"
	case StatusRemoved:
		statusEmoji = "🗑️ Removed"
	default:
		statusEmoji = status.Result.Status
	}

	sb.WriteString("<b>📥 Download Status</b>\n\n")
	sb.WriteString(fmt.Sprintf("GID: <code>%s</code>\n", nzb.GID))
	sb.WriteString(fmt.Sprintf("Status: %s\n\n", statusEmoji))

	// File information
	if len(status.Result.Files) > 0 {
		file := status.Result.Files[0]
		fileName := filepath.Base(file.Path)
		sb.WriteString(fmt.Sprintf("📄 File: <code>%s</code>\n\n", fileName))
	}

	// Parse sizes and calculate progress
	completed, _ := strconv.ParseInt(status.Result.CompletedLength, 10, 64)
	total, _ := strconv.ParseInt(status.Result.TotalLength, 10, 64)
	speed, _ := strconv.ParseInt(status.Result.DownloadSpeed, 10, 64)

	// Progress bar
	if total > 0 {
		percentage := float64(completed) / float64(total) * 100
		sb.WriteString(fmt.Sprintf("Progress: %.2f%%\n", percentage))
		sb.WriteString(app.createProgressBar(percentage) + "\n\n")
	}

	// Size information
	sb.WriteString(fmt.Sprintf("Downloaded: %s / %s\n", formatBytes(completed), formatBytes(total)))

	// Speed (only if active)
	if status.Result.Status == string(StatusActive) && speed > 0 {
		sb.WriteString(fmt.Sprintf("Speed: %s/s\n", formatBytes(speed)))

		// ETA calculation
		if speed > 0 && total > completed {
			remainingBytes := total - completed
			etaSeconds := remainingBytes / speed
			sb.WriteString(fmt.Sprintf("ETA: %s\n", formatDuration(time.Duration(etaSeconds)*time.Second)))
		}
	}

	sb.WriteString(fmt.Sprintf("\n⏰ Created: %s", nzb.CreatedAt.Format("2006-01-02 15:04:05")))

	// Add cancel command hint
	sb.WriteString(fmt.Sprintf("\n\n🗑️ To cancel: <code>/cancel %s</code>", nzb.GID))

	return sb.String()
}

func (app *application) createProgressBar(percentage float64) string {
	barLength := 20
	filledLength := int(percentage / 100 * float64(barLength))

	bar := ""
	for i := range barLength {
		if i < filledLength {
			bar += "█"
		} else {
			bar += "░"
		}
	}
	return bar
}

func formatBytes(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	h := d / time.Hour
	d -= h * time.Hour
	m := d / time.Minute
	d -= m * time.Minute
	s := d / time.Second

	if h > 0 {
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func (app *application) editMessage(ctx context.Context, b *bot.Bot, chatID any, messageID int, text string) {
	b.EditMessageText(ctx, &bot.EditMessageTextParams{
		ChatID:    chatID,
		MessageID: messageID,
		Text:      text,
		ParseMode: models.ParseModeHTML,
	})
}
