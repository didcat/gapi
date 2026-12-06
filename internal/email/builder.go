package email

import (
	_ "embed"
	"errors"
	"fmt"
	"html/template"
	"net/url"
	"strings"
)

type Message struct {
	Subject string
	HTML    string
	Text    string
}

type Author struct {
	Name   string
	Label  string
	Avatar string
}

type Builder struct {
	Language  string
	Title     string
	Preheader string
	Author    *Author
	Blocks    []Block
}

type Block struct {
	Kind Kind
	Text string
	URL  string
	Size int
}

type Kind string

const (
	Title     Kind = "title"
	Paragraph Kind = "paragraph"
	Note      Kind = "note"
	Sidenote  Kind = "sidenote"
	Code      Kind = "code"
	Button    Kind = "button"
	Link      Kind = "link"
	Image     Kind = "image"
	Divider   Kind = "divider"
	Space     Kind = "space"
)

//go:embed layout.html
var layout string

var frame = template.Must(template.New("email").Parse(layout))

func (b Builder) Render() (Message, error) {
	if b.Preheader == "" {
		b.Preheader = b.Title
	}

	if b.Author != nil && b.Author.Avatar != "" && !validURL(b.Author.Avatar, false) {
		return Message{}, errors.New("invalid author image URL")
	}

	var plain strings.Builder

	for _, block := range b.Blocks {
		line, err := block.plain()
		if err != nil {
			return Message{}, err
		}

		plain.WriteString(line)
		plain.WriteString("\n\n")
	}

	var markup strings.Builder

	if err := frame.Execute(&markup, b); err != nil {
		return Message{}, errors.New("cannot render email")
	}

	return Message{
		Subject: b.Title,
		HTML:    markup.String(),
		Text:    strings.TrimSpace(plain.String()) + "\n\n— didcat · psst@did.cat\n",
	}, nil
}

func (b Block) plain() (string, error) {
	switch b.Kind {
	case Title, Paragraph, Note, Sidenote, Code:
		return b.Text, nil

	case Button, Link, Image:
		if !validURL(b.URL, b.Kind != Image) {
			return "", errors.New("invalid email component URL")
		}

		if b.Text == "" {
			return b.URL, nil
		}

		return b.Text + " (" + b.URL + ")", nil

	case Divider:
		return "---", nil

	case Space:
		if b.Size < 0 || b.Size > 200 {
			return "", errors.New("invalid spacer size")
		}

		return "", nil

	default:
		return "", fmt.Errorf("unknown email component %q", b.Kind)
	}
}

func validURL(raw string, mailto bool) bool {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || strings.ContainsAny(raw, " \t\n\r\\") {
		return false
	}

	if mailto && u.Scheme == "mailto" {
		return u.Opaque != ""
	}

	return (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}
