package app

import (
	"fmt"
	"html"
	"strings"

	"newspaper/internal/domain"
)

func editionMail(title string, items []domain.Headline, link string) Mail {
	var text, list strings.Builder
	for _, i := range items {
		fmt.Fprintf(&text, "- %s (%s)\n", i.Title, i.Subject)
		fmt.Fprintf(&list, "<li>%s <small>(%s)</small></li>", html.EscapeString(i.Title), html.EscapeString(i.Subject))
	}
	return Mail{
		Subject: title,
		Text:    fmt.Sprintf("%s\n\n%s\nRead it: %s\n", title, text.String(), link),
		HTML: fmt.Sprintf(`<h2>%s</h2><ul>%s</ul><p><a href="%s">Read the edition</a></p>`,
			html.EscapeString(title), list.String(), html.EscapeString(link)),
	}
}

// confirmMail deliberately carries no text chosen by the person signing up.
func confirmMail(link string) Mail {
	const line = "Confirm your Morning Edition account. The link works for 24 hours. Ignore this if you did not sign up."
	return Mail{Subject: "Confirm your account", Text: line + "\n\n" + link + "\n",
		HTML: fmt.Sprintf(`<p>%s</p><p><a href="%s">Confirm</a></p>`, line, html.EscapeString(link))}
}
