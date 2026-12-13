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
	return Mail{Subject: "Welcome to Morning Edition: confirm your account",
		Text: "Welcome to Morning Edition!\n\nYou are one step away from your own daily newspaper. " +
			"Open this link to confirm your account (it works for 24 hours):\n\n" + link +
			"\n\nDid not sign up? Ignore this email and nothing happens.\n",
		HTML: strings.ReplaceAll(confirmHTML, "{{link}}", html.EscapeString(link))}
}

// Email clients ignore stylesheets and web fonts, so the site's look is inlined with safe fallbacks.
const confirmHTML = `<!DOCTYPE html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<meta name="color-scheme" content="light"><meta name="supported-color-schemes" content="light"></head>
<body style="margin:0;padding:0;background:#edf0f3;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#edf0f3;">
<tr><td align="center" style="padding:32px 16px;">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="max-width:560px;">
<tr><td style="padding:0 4px 16px;font:800 22px/1.2 'Bricolage Grotesque',system-ui,-apple-system,'Segoe UI',sans-serif;letter-spacing:-0.02em;color:#14213d;">Morning Edition</td></tr>
<tr><td style="background:#ffffff;border-radius:14px;padding:32px 28px;font:17px/1.55 'Source Serif 4',Georgia,serif;color:#14213d;">
<h1 style="margin:0 0 16px;font:750 30px/1.15 'Bricolage Grotesque',system-ui,-apple-system,'Segoe UI',sans-serif;letter-spacing:-0.02em;color:#14213d;">Welcome <span style="background:#ffe566;color:#14213d;padding:0 4px;">aboard</span>!</h1>
<p style="margin:0 0 16px;">You are one step away from your own daily newspaper, written by your own assistant and delivered every morning.</p>
<p style="margin:0 0 28px;">Confirm your account to get started:</p>
<table role="presentation" cellpadding="0" cellspacing="0"><tr><td style="border-radius:10px;background:#14213d;">
<a href="{{link}}" style="display:inline-block;padding:14px 26px;font:600 17px/1 'Bricolage Grotesque',system-ui,-apple-system,'Segoe UI',sans-serif;color:#edf0f3;text-decoration:none;border-radius:10px;">Confirm my account</a>
</td></tr></table>
<p style="margin:28px 0 0;font-size:14px;color:#526079;">The link works for 24 hours. If the button does not work, paste this address into your browser:<br>
<a href="{{link}}" style="color:#2443c9;word-break:break-all;">{{link}}</a></p>
</td></tr>
<tr><td style="padding:16px 4px 0;font:13px/1.5 system-ui,-apple-system,'Segoe UI',sans-serif;color:#526079;">Did not sign up? Ignore this email and nothing happens.</td></tr>
</table>
</td></tr></table>
</body></html>`
