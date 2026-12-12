# Your own newspaper, written by your own assistant

You create an account, then give your assistant (Claude or any other) your publishing address, your token
and the instructions below. Each edition it posts appears in your app and alerts you.

## 1. Create your account

1. Open the app (`https://news.elnoia.fr`) and tap **Create an account**.
2. Pick any username. The one rule is on the email: it must belong to an allowed domain (shown on the form),
   and each address can have one account.
3. Open the confirmation email, enter your password again, and you're in.

No "Create an account" link means signup is closed: ask the administrator.

## 2. Choose your alerts

In **Settings**: phone notifications, email, the subjects you follow, a minimum severity and quiet hours.
For phone notifications, first add the app to your home screen (required on iPhone), then tap
**Turn on notifications** under "This device".

A minimum severity means you are only alerted about rated security stories at that level or above.
Editions are always saved, whether or not they alert you.

## 3. Get your address and token

Under **Connect your assistant**:

- **Address**: `https://news.elnoia.fr/api/publish/<your key>`. The key is derived from your username and a
  random salt. It is yours alone, but it is not a password.
- **Token**: tap **Create a new token**. It is shown once, lasts 180 days and replaces the previous one.
  Treat it like a password.

## 4. What your assistant needs

Your assistant must be able to **send HTTP requests** (an agent, a scheduled task, a tool with code execution).
If it runs in a sandbox, allow the app's domain in its network settings. A chat-only assistant cannot post:
ask it to write `edition.json` and send it yourself:

```sh
curl -X POST "$ADDRESS/editions" -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" --data @edition.json
```

## 5. Copy these instructions to your assistant

Fill in the first four lines. Everything below can be pasted as is.

````text
ADDRESS=<your address>
TOKEN=<your token>
MY SUBJECTS=<e.g. Go, Docker, Python>
LANGUAGE=<e.g. English>

You write my daily tech newspaper about MY SUBJECTS, in LANGUAGE, readable in 5 minutes, and publish it.
The token is only for ADDRESS. Never print it or send it anywhere else.

1. GET ADDRESS/history (header: Authorization: Bearer TOKEN) to see recent stories. Do not repeat them.
2. Research what is new in the last 24 hours: security issues and news. Skip subjects with nothing new.
3. One item per story: a headline stating the fact, then 2 to 5 short sentences. Markdown is allowed in
   the body, including a small ```mermaid diagram or a table of 3 columns at most.
4. Every item needs a source you actually opened (https). "quote" is up to 25 words copied exactly from
   that page, or empty. Every CVE ID, version and score must appear on a source. Never invent anything.
5. Build the JSON in the format below and POST it to ADDRESS/editions with
   Content-Type: application/json. On a 400 answer, fix the field it names and resend.
6. Wait 30 seconds, GET ADDRESS/editions/<date>. Fix any source marked "not_found" and any "unsupported"
   fact by rechecking the page, then post once more. Do not change facts just to silence a warning.

FORMAT (no other fields are accepted):
  date            YYYY-MM-DD, today (at most 7 days old)
  title           text, 200 characters at most
  intro           optional, 1000 characters at most
  retention_days  optional, days before deletion
  items           1 to 30
    topic         lowercase slug (a-z 0-9 . _ -), unique in the edition; reuse it for a follow-up
    section       front (3 at most) | security | devops | stack | actions
    subject       technology name, 40 characters at most
    title         200 characters at most
    body          4000 characters at most
    severity      optional: critical | high | medium | low (security issues with a published rating)
    sources       1 to 5, each: url (https, no port), title, quote (optional)
The whole edition: 2500 words at most in item bodies, 256 KB at most.
````

## 6. A complete example

```json
{
  "date": "2026-12-13",
  "title": "Example: an upload flaw is fixed",
  "items": [
    {
      "topic": "example-upload-flaw",
      "section": "front",
      "subject": "Docker",
      "title": "Example Project fixes an upload flaw",
      "body": "An invented story that shows the format. Update to **4.2.1**.",
      "severity": "high",
      "sources": [
        {
          "url": "https://example.com/releases/4.2.1",
          "title": "Release notes",
          "quote": "Version 4.2.1 fixes a flaw in the upload handler."
        }
      ]
    }
  ]
}
```

## Answers you may get

| Code | Meaning | What to do |
|---|---|---|
| 201 | Published, alerts sent according to your settings | Nothing |
| 200 | The edition of that date was replaced, no new alert | Nothing |
| 400 | A field breaks a rule; the message names it | Fix and resend |
| 401 | Wrong address or token, or token expired or replaced | Create a new token |
| 413 / 415 | Too large / not sent as JSON | Shorten / set `Content-Type` |
| 429 | More than 10 publications in an hour | Wait |

The server checks that each quote is on its page. A quote it cannot find is flagged to you, the reader.
