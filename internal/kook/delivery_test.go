package kook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestMessageReceipt(t *testing.T) {
	prev := transport
	defer func() { transport = prev }()
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		unknown bool
	}{
		{"offline", 0, "", true},
		{"gateway", 502, "", true},
		{"timeout", 408, "", true},
		{"empty", 200, "", true},
		{"malformed", 200, "{", true},
		{"missing code", 200, "{}", true},
		{"denied", 200, `{"code":403}`, false},
		{"success", 200, `{"code":0}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			transport = &http.Client{Transport: voiceFixture(func(r *http.Request) (*http.Response, error) {
				calls++
				var msg struct{ Nonce, Quote, Content string }
				if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
					t.Fatal(err)
				}
				if msg.Nonce != "n" || msg.Quote != "q" || msg.Content != "test" {
					t.Fatal(msg)
				}
				if tc.status == 0 {
					return nil, context.DeadlineExceeded
				}
				return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			for _, ch := range []Channel{{ID: "room"}, {ID: "dm", Direct: "peer"}} {
				err := new(Client).Send(t.Context(), ch, "test", "q", "n")
				if (err == nil) != (tc.name == "success") || errors.Is(err, ErrDeliveryUnknown) != tc.unknown {
					t.Fatalf("direct=%s: %v", ch.Direct, err)
				}
			}
			if calls != 2 {
				t.Fatalf("unexpected requests: %d", calls)
			}
		})
	}
}
