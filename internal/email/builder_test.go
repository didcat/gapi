package email

import (
	"strings"
	"testing"
)

func TestBuildMessage(t *testing.T) {
	b := Builder{
		Language: "en",
		Title:    "A < B",
		Author:   &Author{Name: "A & B", Avatar: "https://example.com/avatar"},
		Blocks: []Block{
			{Kind: Title, Text: "Daily report"},
			{Kind: Paragraph, Text: "<team>"},
			{Kind: Link, URL: "https://example.com/?x=1&y=2"},
			{Kind: Space, Size: 25},
		},
	}

	msg, err := b.Render()
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"Daily report", "&lt;team&gt;", "A &amp; B", "?x=1&amp;y=2", "height:25px"} {
		if !strings.Contains(msg.HTML, want) {
			t.Errorf("HTML missing %q", want)
		}
	}

	if msg.Subject != "A < B" || !strings.Contains(msg.Text, "Daily report\n\n<team>\n\nhttps://example.com/?x=1&y=2") {
		t.Fatal("subject or plain text mismatch")
	}
}

func TestRejectInvalidComponent(t *testing.T) {
	for _, block := range []Block{
		{Kind: Button, URL: "javascript:alert(1)"},
		{Kind: Link, URL: "/relative"},
		{Kind: Image, URL: "mailto:x@example.com"},
		{Kind: Space, Size: -1},
		{Kind: "other"},
	} {
		b := Builder{Blocks: []Block{block}}
		if _, err := b.Render(); err == nil {
			t.Errorf("accepted invalid %s component", block.Kind)
		}
	}
}
