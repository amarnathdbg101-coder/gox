# `botx` — Fast, Zero-Dependency Bot Engine, Router & FSM

A lightweight, platform-agnostic bot core for **Telegram, Discord, WhatsApp, or CLI bots** (`github.com/amarnathdbg101-coder/gox/botx`).  
Handles $O(1)$ command routing, inline callback prefix matching, multi-step conversations (FSM), anti-spam rate limiting, and webhook deduplication — **zero external dependencies**.

---

## 🚀 Complete Feature & Method Reference

### 1. Command & Callback Routing (`Command`, `Callback`)
```go
bot := botx.New(
	botx.WithLogger(logger),
	botx.WithSessionTTL(15 * time.Minute),
)

// 1. Slash commands with positional arguments (/pay 100 INR)
bot.Command("pay", func(ctx context.Context, c *botx.Ctx) error {
	amount := c.Arg(0)   // "100"
	currency := c.Arg(1) // "INR"
	return c.Reply(ctx, fmt.Sprintf("Processing %s %s...", amount, currency))
})

// 2. Exact & Longest-Prefix Callback matching (buy:pro:42)
bot.Callback("buy:", func(ctx context.Context, c *botx.Ctx) error {
	return c.Reply(ctx, "Selected item: " + c.Update.CallbackData)
})
```

### 2. Multi-Step Conversation FSM (`State`, `SetState`, `ClearState`)
```go
// Step 1: Start registration & enter FSM step
bot.Command("register", func(ctx context.Context, c *botx.Ctx) error {
	c.SetState("awaiting_email", map[string]any{"started_at": time.Now()})
	return c.Reply(ctx, "Please enter your email address:")
})

// Step 2: Handle user response for active step
bot.State("awaiting_email", func(ctx context.Context, c *botx.Ctx) error {
	email := c.Update.Text
	data := c.StateData() // Retrieve temporary session data
	c.ClearState()        // Reset conversation state
	return c.Reply(ctx, "Successfully registered: " + email)
})
```

### 3. Built-In Hardened Middlewares (`Recover`, `Deduplicate`, `RateLimit`, `AdminOnly`)
```go
// Global bot middleware chain
bot.Use(
	botx.Recover(logger),              // Panic shield prevents bot process crashes
	botx.Deduplicate(5 * time.Minute), // $O(1)$ Webhook retry deduplication
	botx.RateLimit(2, 5),              // Per-user Token Bucket anti-spam (2 rps, 5 burst)
)

// Per-route admin guard
bot.Command("stats", func(ctx context.Context, c *botx.Ctx) error {
	return c.Reply(ctx, "System operational")
}, botx.AdminOnly(123456789, 987654321))
```

### 4. Custom Event Handlers (`OnText`, `OnUnknown`, `OnJoinRequest`)
```go
// Plain text fallback (when no command or FSM state active)
bot.OnText(func(ctx context.Context, c *botx.Ctx) error {
	return c.Reply(ctx, "I received: " + c.Update.Text)
})

// Unknown slash command fallback (/xyz)
bot.OnUnknown(func(ctx context.Context, c *botx.Ctx) error {
	return c.Reply(ctx, "Unknown command: /" + c.Command)
})

// Private channel / group join request gatekeeper
bot.OnJoinRequest(func(ctx context.Context, c *botx.Ctx) error {
	return c.Reply(ctx, "Welcome to the group!")
})
```

---

## 📋 API Function & Option Cheat Sheet

| Function / Method | Description |
| :--- | :--- |
| `botx.New(opts...)` | Creates a new platform-agnostic bot router engine |
| `botx.WithSessionTTL(duration)` | Sets TTL duration for in-memory FSM conversation sessions |
| `botx.WithLogger(slog.Logger)` | Sets structured `slog` logger for bot events |
| `bot.Use(mws...)` | Registers global middlewares (Recover, Logger, Deduplicate, RateLimit) |
| `bot.Command("name", h, mws...)` | Registers slash command handler (`/start`, `/pay`) |
| `bot.Callback("prefix:", h, mws...)` | Registers exact or longest-prefix inline callback handler |
| `bot.State("step_name", h, mws...)` | Registers multi-step FSM conversation step handler |
| `bot.OnText(h, mws...)` | Fallback handler for plain text messages |
| `bot.OnUnknown(h, mws...)` | Fallback handler for unrecognized slash commands |
| `bot.OnJoinRequest(h, mws...)` | Handler for private channel/group join requests |
| `bot.Handle(ctx, update)` | Dispatches incoming platform `Update` to middlewares & handlers |
| `c.Arg(index)` | Returns whitespace-separated argument at `index` (or `""`) |
| `c.Args()` | Returns all positional command arguments slice `[]string` |
| `c.Reply(ctx, text)` | Helper executing `Update.ReplyFunc` |
| `c.SetState(step, data)` | Sets user conversation step & temporary session data |
| `c.State()` | Returns user's current active FSM conversation step |
| `c.StateData()` | Returns user's temporary FSM session data map |
| `c.ClearState()` | Resets user's FSM conversation state |
| `botx.Recover(logger)` | Middleware shielding bot handlers from panics |
| `botx.Logger(logger)` | Middleware logging user_id, chat_id, command, and latency |
| `botx.Deduplicate(ttl)` | Middleware preventing duplicate webhook delivery ($O(1)$) |
| `botx.RateLimit(rps, burst)` | Middleware restricting per-user request rate |
| `botx.AdminOnly(userIDs...)` | Middleware restricting route execution to authorized admin IDs |
