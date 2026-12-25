# `tgx` — High-Performance Telegram Bot API Client

A zero-dependency, rate-paced Telegram Bot API client for Go featuring robust rate-limiting (`429 FLOOD_WAIT` auto-handling), multipart media streaming, and anti-piracy invite link generators (`github.com/amarnathdbg101-coder/gox/tgx`).

---

## 🚀 Complete Feature & Method Reference

```go
tg, err := tgx.New(botToken,
	tgx.WithBaseURL("https://api.telegram.org"),
	tgx.WithRatePacer(25, time.Second),
)

// 1. Send text message with HTML parsing and inline keyboard
msgID, err := tg.SendMessage(ctx, chatID, "<b>Hello Student!</b>", tgx.WithHTML())

// 2. Stream local video file with duration, dimensions, and thumbnail
msgID, err := tg.SendVideoFile(ctx, channelID, "video.mp4", "thumb.jpg", 120, 1280, 720, "Lesson 1")

// 3. Send photo / document
tg.SendPhotoFile(ctx, chatID, "photo.jpg", "caption")
tg.SendDocumentFile(ctx, chatID, "notes.pdf", "Study Notes")

// 4. Instant send via file_id (zero server bandwidth!)
tg.SendVideoID(ctx, chatID, "BAACAgUAAxkBAA...")

// 5. Anti-Piracy Join Request Links (users cannot share link without bot approval)
link, err := tg.CreateJoinRequestLink(ctx, channelID, time.Now().Add(24*time.Hour), "Batch 1")
tg.ApproveJoinRequest(ctx, channelID, userID)
tg.DeclineJoinRequest(ctx, channelID, userID)
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Option | Description |
| :--- | :--- |
| `tgx.New(token, opts...)` | Creates rate-paced Telegram Bot client |
| `WithRatePacer(rps, interval)` | Customizes global RPS and per-chat pacing |
| `SendMessage(ctx, chatID, text, opts...)` | Sends text message returning message ID |
| `EditMessage(ctx, chatID, msgID, text, opts...)` | Edits existing bot message |
| `SendVideoFile(ctx, chatID, path, thumb, dur, w, h, caption)` | Streams local video file with thumbnail & metadata |
| `SendDocumentFile(ctx, chatID, path, caption)` | Streams local document/PDF file |
| `SendPhotoFile(ctx, chatID, path, caption)` | Streams local photo/image |
| `SendVideoID` / `SendDocumentID` / `SendPhotoID` | Sends media instantly using cached Telegram `file_id` |
| `CreateInviteLink` / `CreateJoinRequestLink` | Generates secure channel invite links |
| `ApproveJoinRequest` / `DeclineJoinRequest` | Approves or declines channel join requests |
