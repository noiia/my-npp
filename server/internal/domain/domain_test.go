package domain

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

func edition(date string) map[string]any {
	return map[string]any{
		"date": date, "title": "Edition " + date,
		"items": []any{map[string]any{
			"topic": "docker-engine", "section": "security", "subject": "Docker", "title": "Engine update", "body": "Text.",
			"severity": "high", "sources": []any{map[string]any{"url": "https://example.com/a", "title": "Notes", "quote": "q"}},
		}},
	}
}

func item(e map[string]any) map[string]any { return e["items"].([]any)[0].(map[string]any) }

func TestPublishingRulesAreStrict(t *testing.T) {
	now := time.Now()
	today := now.Format(time.DateOnly)
	parse := func(e map[string]any) error {
		b, _ := json.Marshal(e)
		_, err := ParseEdition(b, 90, now)
		return err
	}
	if err := parse(edition(today)); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		change func(map[string]any)
		want   string
	}{
		{func(e map[string]any) { e["extra"] = 1 }, `unknown field "extra"`},
		{func(e map[string]any) { item(e)["sevrity"] = "high" }, "unknown field"},
		{func(e map[string]any) { e["date"] = now.AddDate(0, 0, -30).Format(time.DateOnly) }, "date must be"},
		{func(e map[string]any) { e["date"] = "2026-02-31" }, "YYYY-MM-DD"},
		{func(e map[string]any) { e["retention_days"] = 365 }, "retention_days"},
		{func(e map[string]any) { e["retention_days"] = 1.5 }, "retention_days"},
		{func(e map[string]any) { item(e)["sources"].([]any)[0].(map[string]any)["url"] = "http://example.com" }, "https"},
		{func(e map[string]any) {
			item(e)["sources"].([]any)[0].(map[string]any)["url"] = "https://example.com:8443/"
		}, "port"},
		{func(e map[string]any) {
			item(e)["sources"].([]any)[0].(map[string]any)["quote"] = strings.Repeat("w ", 26)
		}, "25 words"},
		{func(e map[string]any) { e["items"] = append(e["items"].([]any), item(e)) }, "used twice"},
		{func(e map[string]any) {
			var items []any
			for _, n := range []string{"1", "2", "3", "4"} {
				it := map[string]any{}
				for k, v := range item(e) {
					it[k] = v
				}
				it["topic"], it["section"] = "t"+n, "front"
				items = append(items, it)
			}
			e["items"] = items
		}, "at most 3"},
	}
	for _, c := range cases {
		e := edition(today)
		c.change(e)
		if err := parse(e); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("want error containing %q, got %v", c.want, err)
		}
	}
}

func TestTutorialExampleIsAccepted(t *testing.T) {
	doc, err := os.ReadFile("../../../TUTORIAL.md")
	if err != nil {
		t.Skip("TUTORIAL.md not found")
	}
	block := regexp.MustCompile("(?s)```json\n(.*?)\n```").FindSubmatch(doc)
	if block == nil {
		t.Fatal("no json example in TUTORIAL.md")
	}
	example := strings.Replace(string(block[1]), "2026-12-13", time.Now().Format(time.DateOnly), 1)
	e, err := ParseEdition([]byte(example), 90, time.Now())
	if err != nil || len(e.Items) != 1 {
		t.Fatal(e, err)
	}
}

func ptr(s string) *string { return &s }

func TestQuietHoursFollowTimeZoneAndSpanMidnight(t *testing.T) {
	p := DefaultPolicy()
	p.QuietStart, p.QuietEnd = ptr("22:00"), ptr("07:00")
	for at, want := range map[string]bool{"2026-12-13T05:36:00Z": true, "2026-12-13T06:00:00Z": false, "2026-12-13T21:00:00Z": true} {
		now, _ := time.Parse(time.RFC3339, at)
		if p.IsQuiet(now) != want {
			t.Errorf("%s: want %v", at, want)
		}
	}
	p = DefaultPolicy()
	p.MinSeverity = ptr("high")
	if got := p.Matching([]Headline{{Subject: "Go", Title: "t"}, {Subject: "Go", Severity: ptr("critical")}}); len(got) != 1 {
		t.Error(got)
	}
}

func TestPolicyValidation(t *testing.T) {
	base := `"push":true,"email":false,"subjects":[],"minSeverity":null,`
	for _, bad := range []string{
		`{` + base + `"quietStart":"25:00","quietEnd":"07:00","timezone":"UTC"}`,
		`{` + base + `"quietStart":"22:00","quietEnd":null,"timezone":"UTC"}`,
		`{` + base + `"quietStart":null,"quietEnd":null,"timezone":"Mars/Base"}`,
		`{` + base + `"quietStart":null,"quietEnd":null,"timezone":"Local"}`,
		`{"push":true,"email":false,"subjects":"Go","timezone":"UTC"}`,
	} {
		if _, err := ParsePolicy([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	p, err := ParsePolicy([]byte(`{` + base + `"subjects":[" Go ","Go",""],"quietStart":null,"quietEnd":null,"timezone":"UTC"}`))
	if err != nil || !slices.Equal(p.Subjects, []string{"Go"}) {
		t.Error(p, err)
	}
}

func TestFactMatchingDoesNotAcceptPartialVersions(t *testing.T) {
	if got := ExtractFacts("v1.36 and CVSS 9.8, CVE-2026-12345\n```\n2.0\n```"); !slices.Equal(got, []string{"1.36", "9.8", "CVE-2026-12345"}) {
		t.Error(got)
	}
	if ContainsFact("release 11.36.0", "1.36") || ContainsFact("v1.36.2", "1.36") || !ContainsFact("kubernetes 1.36.", "1.36") {
		t.Error("partial version matched")
	}
}

func TestHostilePagesAreReadInLinearTime(t *testing.T) {
	if got := Normalize(HTMLToText("<P>Fixed in <code>2.1</code>.<SCRIPT>bad()</SCRIPT><!-- no --></p>")); got != "fixed in 2.1." {
		t.Errorf("%q", got)
	}
	if got := Normalize(HTMLToText(`<p>Fixed in &ldquo;<code>29.1.2</code>&rdquo; today.</p>`)); got != Normalize(`Fixed in “29.1.2” today.`) {
		t.Errorf("%q", got)
	}
	started := time.Now()
	for _, piece := range []string{"<!--", "<script>", "<", "<a ", "&a", "<meta "} {
		HTMLToText(strings.Repeat(piece, 1_000_000/len(piece)))
		PageMeta(strings.Repeat(piece, 1_000_000/len(piece)))
	}
	if time.Since(started) > 3*time.Second {
		t.Error("too slow")
	}
	site, desc := PageMeta(`<meta property="og:site_name" content="Docker &amp; Co"><META name='description' content='About'>`)
	if site == nil || *site != "Docker & Co" || desc == nil || *desc != "About" {
		t.Error(site, desc)
	}
}

func TestUsernamesAndEmails(t *testing.T) {
	if e, err := CleanEmail(" Sam@Example.org "); err != nil || e != "sam@example.org" {
		t.Error(e, err)
	}
	if _, err := CleanUsername("a​b"); err == nil {
		t.Error("accepted a format character")
	}
	if DomainAllowed("sam@sub.example.org", []string{"example.org"}) || !DomainAllowed("a@b.c", []string{"*"}) {
		t.Error("domain rule")
	}
}
