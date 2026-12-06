package email

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestResend(t *testing.T) {
	msg := Message{Subject: "Report", HTML: "<p>Report</p>", Text: "Report"}

	for _, status := range []int{200, 307, 422, 503} {
		sender := NewSender("test", "Reports <reports@example.com>")
		sender.client.Transport = transport(func(req *http.Request) (*http.Response, error) {
			if req.Method != http.MethodPost || req.URL.String() != "https://api.resend.com/emails" ||
				req.Header.Get("Authorization") != "Bearer test" || req.Header.Get("Content-Type") != "application/json" {
				t.Fatal("bad provider request")
			}

			var payload struct {
				From    string
				To      []string
				Subject string
				Text    string
				HTML    string
			}

			if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}

			if payload.From != sender.from || len(payload.To) != 1 || payload.To[0] != "reader@example.com" ||
				payload.Subject != msg.Subject || payload.HTML != msg.HTML || payload.Text != msg.Text {
				t.Fatal("bad provider payload")
			}

			return &http.Response{
				StatusCode: status,
				Header:     http.Header{"Location": {"https://other.example.com"}},
				Body:       io.NopCloser(strings.NewReader("sensitive provider response")),
			}, nil
		})

		err := sender.Send(context.Background(), "reader@example.com", msg)
		if status == 200 && err != nil {
			t.Fatal(err)
		}

		if status != 200 && (err == nil || strings.Contains(err.Error(), "sensitive")) {
			t.Fatalf("expected redacted error for %d", status)
		}
	}
}
