package email

import (
	"errors"
	"fmt"
	"time"
)

type registrationCopy struct {
	title       string
	instruction string
	button      string
	expires     string
	ignore      string
}

var registrationCopies = map[string]registrationCopy{
	"en": {
		title:       "Verify your email",
		instruction: "Confirm your email address to continue to didcat.",
		button:      "Verify email",
		expires:     "This link expires in %s.",
		ignore:      "If you didn't request this email, you can ignore it.",
	},
	"pt": {
		title:       "Confirme seu e-mail",
		instruction: "Confirme seu endereço de e-mail para acessar a didcat.",
		button:      "Confirmar e-mail",
		expires:     "Este link expira em %s.",
		ignore:      "Se você não solicitou este e-mail, pode ignorá-lo.",
	},
	"ca": {
		title:       "Verifica el teu correu electrònic",
		instruction: "Confirma la teva adreça electrònica per accedir a didcat.",
		button:      "Verifica el correu electrònic",
		expires:     "Aquest enllaç caduca d'aquí a %s.",
		ignore:      "Si no has sol·licitat aquest correu, el pots ignorar.",
	},
}

func Registration(locale, link string, ttl time.Duration) (Message, error) {
	copy, ok := registrationCopies[locale]
	if !ok {
		return Message{}, errors.New("unsupported email locale")
	}

	if ttl <= 0 || !validURL(link, false) {
		return Message{}, errors.New("invalid registration link or lifetime")
	}

	expiry := fmt.Sprintf(copy.expires, formatDuration(ttl, locale))

	return Builder{
		Language:  locale,
		Title:     copy.title,
		Preheader: expiry,
		Author: &Author{
			Name:   "Ari",
			Label:  "didcat",
			Avatar: "https://static.did.cat/characters/ari.png",
		},
		Blocks: []Block{
			{Kind: Title, Text: copy.title},
			{Kind: Paragraph, Text: copy.instruction},
			{Kind: Button, Text: copy.button, URL: link},
			{Kind: Sidenote, Text: expiry},
			{Kind: Sidenote, Text: copy.ignore},
		},
	}.Render()
}
