package botx

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
)

func TestCommandArgsAndGroupMention(t *testing.T) {
	bot := New()
	var gotCmd, arg0, arg1, reply string

	bot.Command("pay", func(ctx context.Context, c *Ctx) error {
		gotCmd = c.Command
		arg0 = c.Arg(0)
		arg1 = c.Arg(1)
		return c.Reply(ctx, "paid "+arg0)
	})

	err := bot.Handle(context.Background(), Update{
		UpdateID: 1,
		ChatID:   10,
		UserID:   99,
		Text:     "/pay@ShopBot 500 INR",
		ReplyFunc: func(_ context.Context, text string) error {
			reply = text
			return nil
		},
	})
	if err != nil {
		t.Fatalf("Handle failed: %v", err)
	}
	if gotCmd != "pay" || arg0 != "500" || arg1 != "INR" || reply != "paid 500" {
		t.Fatalf("unexpected command parse: cmd=%q args=(%q,%q) reply=%q", gotCmd, arg0, arg1, reply)
	}
}

func TestCallbackExactAndLongestPrefix(t *testing.T) {
	bot := New()
	var matched string

	bot.Callback("buy:", func(ctx context.Context, c *Ctx) error {
		matched = "buy"
		return nil
	})
	bot.Callback("buy:pro:", func(ctx context.Context, c *Ctx) error {
		matched = "buy:pro"
		return nil
	})
	bot.Callback("cancel", func(ctx context.Context, c *Ctx) error {
		matched = "exact-cancel"
		return nil
	})

	_ = bot.Handle(context.Background(), Update{IsCallback: true, CallbackData: "buy:pro:42"})
	if matched != "buy:pro" {
		t.Fatalf("expected longest prefix 'buy:pro', got %q", matched)
	}

	_ = bot.Handle(context.Background(), Update{IsCallback: true, CallbackData: "cancel"})
	if matched != "exact-cancel" {
		t.Fatalf("expected exact match 'exact-cancel', got %q", matched)
	}
}

func TestFSMMultiStepConversationAndTTL(t *testing.T) {
	bot := New(WithSessionTTL(60 * time.Millisecond))
	var finalReply string

	bot.Command("register", func(ctx context.Context, c *Ctx) error {
		c.SetState("awaiting_name", nil)
		return nil
	})
	bot.State("awaiting_name", func(ctx context.Context, c *Ctx) error {
		c.SetState("awaiting_email", map[string]any{"name": c.Update.Text})
		return nil
	})
	bot.State("awaiting_email", func(ctx context.Context, c *Ctx) error {
		name := c.StateData()["name"].(string)
		finalReply = name + ":" + c.Update.Text
		c.ClearState()
		return nil
	})

	_ = bot.Handle(context.Background(), Update{ChatID: 1, UserID: 7, Text: "/register"})
	_ = bot.Handle(context.Background(), Update{ChatID: 1, UserID: 7, Text: "Aman"})
	_ = bot.Handle(context.Background(), Update{ChatID: 1, UserID: 7, Text: "aman@go.dev"})

	if finalReply != "Aman:aman@go.dev" {
		t.Fatalf("FSM flow failed, got %q", finalReply)
	}

	// Verify TTL expiry clears abandoned state
	_ = bot.Handle(context.Background(), Update{ChatID: 1, UserID: 8, Text: "/register"})
	time.Sleep(80 * time.Millisecond)
	if _, ok := bot.sessions.Get(1, 8); ok {
		t.Fatal("expected abandoned FSM session to expire after TTL")
	}
}

func TestMiddlewaresDeduplicateRateLimitAdminAndRecover(t *testing.T) {
	silent := slog.New(slog.NewTextHandler(io.Discard, nil))
	bot := New(WithLogger(silent))

	var count int
	bot.Use(Recover(silent), Deduplicate(time.Minute), RateLimit(1, 2))
	bot.Command("ping", func(ctx context.Context, c *Ctx) error {
		count++
		return nil
	})
	bot.Command("admin", func(ctx context.Context, c *Ctx) error {
		count++
		return nil
	}, AdminOnly(100))
	bot.Command("panic", func(ctx context.Context, c *Ctx) error {
		panic("bot boom")
	})

	// Duplicate UpdateID=55 -> runs only once
	_ = bot.Handle(context.Background(), Update{UpdateID: 55, UserID: 1, Text: "/ping"})
	_ = bot.Handle(context.Background(), Update{UpdateID: 55, UserID: 1, Text: "/ping"})
	if count != 1 {
		t.Fatalf("expected duplicate update skipped, count=%d", count)
	}

	// AdminOnly blocks user 1, allows user 100
	_ = bot.Handle(context.Background(), Update{UpdateID: 56, UserID: 1, Text: "/admin"})
	if count != 1 {
		t.Fatalf("expected non-admin blocked")
	}
	_ = bot.Handle(context.Background(), Update{UpdateID: 57, UserID: 100, Text: "/admin"})
	if count != 2 {
		t.Fatalf("expected admin allowed, count=%d", count)
	}

	// RateLimit burst=2 for user 2 -> 3rd request blocked
	_ = bot.Handle(context.Background(), Update{UpdateID: 58, UserID: 2, Text: "/ping"})
	_ = bot.Handle(context.Background(), Update{UpdateID: 59, UserID: 2, Text: "/ping"})
	_ = bot.Handle(context.Background(), Update{UpdateID: 60, UserID: 2, Text: "/ping"})
	if count != 4 {
		t.Fatalf("expected 3rd rapid request to be rate-limited, count=%d", count)
	}

	// Recover catches panic cleanly
	if err := bot.Handle(context.Background(), Update{UpdateID: 61, UserID: 3, Text: "/panic"}); err == nil {
		t.Fatal("expected Recover to return panic error")
	}
}

func BenchmarkBotHandleCommand(b *testing.B) {
	bot := New()
	bot.Command("start", func(ctx context.Context, c *Ctx) error {
		return nil
	})
	upd := Update{ChatID: 1, UserID: 1, Text: "/start"}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := bot.Handle(context.Background(), upd); err != nil {
			b.Fatal(err)
		}
	}
}

func TestAuditBotxEdgeCases(t *testing.T) {
	bot := New()
	var cmd string
	bot.Command("start", func(ctx context.Context, c *Ctx) error {
		cmd = c.Command
		return nil
	})

	// Leading whitespace before slash command
	if err := bot.Handle(context.Background(), Update{Text: "  /start"}); err != nil {
		t.Fatal(err)
	}
	if cmd != "start" {
		t.Fatalf("expected 'start' with leading spaces, got %q", cmd)
	}
}
