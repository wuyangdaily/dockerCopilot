package telegram

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCallReturnsTelegramAPIErrorWithoutResultTarget(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":false,"description":"callback query is too old"}`))
	}))
	defer server.Close()

	bot := New("test-token", "123")
	bot.apiBaseURL = server.URL
	bot.client = server.Client()

	err := bot.AnswerCallback(context.Background(), "callback-id", "done")
	if err == nil || !strings.Contains(err.Error(), "callback query is too old") {
		t.Fatalf("expected Telegram API error, got %v", err)
	}
}

func TestPollCallbacksRecoversAfterTelegramError(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/getUpdates") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if calls.Add(1) == 1 {
			http.Error(w, "temporary failure", http.StatusBadGateway)
			return
		}
		_, _ = fmt.Fprint(w, `{"ok":true,"result":[{"update_id":42,"callback_query":{"id":"cb-1","data":"home","from":{"id":123},"message":{"message_id":7,"chat":{"id":123}}}}]}`)
	}))
	defer server.Close()

	bot := New("test-token", "123")
	bot.apiBaseURL = server.URL
	bot.client = server.Client()
	bot.pollRetryMin = 5 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	out := make(chan Callback, 1)
	done := make(chan error, 1)
	go func() { done <- bot.PollCallbacks(ctx, out) }()

	select {
	case callback := <-out:
		if callback.ID != "cb-1" || callback.Data != "home" || callback.MessageID != 7 {
			t.Fatalf("unexpected callback: %+v", callback)
		}
		cancel()
	case <-time.After(2 * time.Second):
		t.Fatal("callback polling did not recover after a temporary error")
	}

	select {
	case err := <-done:
		if err != context.Canceled {
			t.Fatalf("expected context cancellation, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("callback polling did not stop after cancellation")
	}
}

func TestMultiChatAuthorization(t *testing.T) {
	bot := NewWithChatIDs("token", []string{"111", "-100222", "111", " telegram:333 "}, nil)
	if got := bot.ChatIDs(); len(got) != 3 || got[0] != "111" || got[1] != "-100222" || got[2] != "333" {
		t.Fatalf("ChatIDs = %#v", got)
	}
	if bot.PrimaryChatID() != "111" || !bot.Enabled() {
		t.Fatalf("primary/enabled = %q/%v", bot.PrimaryChatID(), bot.Enabled())
	}
	cases := []struct {
		chatID, userID string
		want           bool
	}{
		{"111", "111", true},
		{"333", "333", true},
		{"-100222", "999", true},  // authorized group chat
		{"-100999", "111", true},  // authorized user speaking in another group
		{"-100999", "999", false}, // stranger in unknown group
		{"999", "999", false},
		{"", "", false},
	}
	for _, tc := range cases {
		if got := bot.authorized(tc.chatID, tc.userID); got != tc.want {
			t.Errorf("authorized(%q,%q) = %v, want %v", tc.chatID, tc.userID, got, tc.want)
		}
	}
}

func TestSendMessageBroadcastAndTargeted(t *testing.T) {
	var sentTo []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload struct {
			ChatID string `json:"chat_id"`
		}
		_ = decodeJSONBody(r, &payload)
		sentTo = append(sentTo, payload.ChatID)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"ok":true,"result":{"message_id":42}}`)
	}))
	defer server.Close()

	bot := NewWithChatIDs("token", []string{"111", "222"}, server.Client())
	bot.apiBaseURL = server.URL

	// Broadcast (no originating chat): every authorized chat gets it.
	if _, err := bot.SendMessage(context.Background(), "hi", nil); err != nil {
		t.Fatalf("broadcast error = %v", err)
	}
	if len(sentTo) != 2 || sentTo[0] != "111" || sentTo[1] != "222" {
		t.Fatalf("broadcast sent to %#v", sentTo)
	}

	// Targeted reply: only the originating chat.
	sentTo = nil
	ctx := ContextWithChatID(context.Background(), "222")
	if _, err := bot.SendMessage(ctx, "reply", nil); err != nil {
		t.Fatalf("targeted error = %v", err)
	}
	if len(sentTo) != 1 || sentTo[0] != "222" {
		t.Fatalf("targeted sent to %#v", sentTo)
	}
}

func decodeJSONBody(r *http.Request, out any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(out)
}
