package domain

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	Sections   = []string{"front", "security", "devops", "stack", "actions"}
	Severities = []string{"critical", "high", "medium", "low"} // most to least severe
)

const (
	MaxItems      = 30
	MaxFront      = 3
	MaxSources    = 5
	MaxQuoteWords = 25
	MaxTotalWords = 2500
	MaxEditionLen = 256 * 1024 // bytes of JSON
	DaysBack      = 7
	DaysAhead     = 1
)

type SourceInput struct{ URL, Title, Quote string }

type ItemInput struct {
	Topic, Section, Subject, Title, Body string
	Severity                             *string
	Sources                              []SourceInput
}

type EditionInput struct {
	Date, Title, Intro string
	RetentionDays      *int
	Items              []ItemInput
}

var (
	dateRe  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	topicRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)
)

func IsDate(s string) bool {
	if !dateRe.MatchString(s) {
		return false
	}
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func Words(s string) int { return len(strings.Fields(s)) }

func fail(format string, args ...any) error { return Errorf(Invalid, format, args...) }

// obj accepts an object with known fields only, so a misspelled field is an error and not silently lost.
func obj(v any, at string, fields ...string) (map[string]any, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fail("%s must be an object", at)
	}
	for k := range m {
		if !slices.Contains(fields, k) {
			if len(k) > 40 {
				k = k[:40]
			}
			return nil, fail("%s has unknown field %q. Allowed: %s", at, k, strings.Join(fields, ", "))
		}
	}
	return m, nil
}

func str(v any, at string, max, min int) (string, error) {
	if v == nil && min == 0 {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fail("%s must be a string", at)
	}
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n < min {
		return "", fail("%s is required", at)
	}
	if n > max {
		return "", fail("%s is longer than %d characters", at, max)
	}
	return s, nil
}

func list(v any, at string, min, max int) ([]any, error) {
	l, ok := v.([]any)
	if !ok || len(l) < min || len(l) > max {
		return nil, fail("%s must be a list of %d to %d entries", at, min, max)
	}
	return l, nil
}

// ParseEdition validates what an assistant publishes. Messages name the faulty field so it can fix and resend.
func ParseEdition(data []byte, maxRetention int, now time.Time) (EditionInput, error) {
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return EditionInput{}, fail("invalid JSON")
	}
	var e EditionInput
	m, err := obj(raw, "body", "date", "title", "intro", "retention_days", "items")
	if err != nil {
		return e, err
	}
	if e.Date, err = str(m["date"], "date", 10, 1); err != nil {
		return e, err
	}
	if !IsDate(e.Date) {
		return e, fail("date must be YYYY-MM-DD")
	}
	date, _ := time.Parse(time.DateOnly, e.Date)
	today, _ := time.Parse(time.DateOnly, now.UTC().Format(time.DateOnly))
	if age := int(today.Sub(date).Hours() / 24); age > DaysBack || age < -DaysAhead {
		return e, fail("date must be at most %d days old and %d day ahead", DaysBack, DaysAhead)
	}

	if r := m["retention_days"]; r != nil {
		n, ok := r.(float64)
		if !ok || n != math.Trunc(n) || n < 1 || n > float64(maxRetention) {
			return e, fail("retention_days must be 1 to %d", maxRetention)
		}
		days := int(n)
		e.RetentionDays = &days
	}

	rawItems, err := list(m["items"], "items", 1, MaxItems)
	if err != nil {
		return e, err
	}
	topics := map[string]bool{}
	front, totalWords := 0, 0
	for i, rawItem := range rawItems {
		it, err := parseItem(rawItem, fmt.Sprintf("items[%d]", i), topics)
		if err != nil {
			return e, err
		}
		if it.Section == "front" {
			front++
		}
		totalWords += Words(it.Body)
		e.Items = append(e.Items, it)
	}
	if front > MaxFront {
		return e, fail(`at most %d items in "front"`, MaxFront)
	}
	if totalWords > MaxTotalWords {
		return e, fail("the edition is longer than %d words", MaxTotalWords)
	}
	if e.Title, err = str(m["title"], "title", 200, 1); err != nil {
		return e, err
	}
	e.Intro, err = str(m["intro"], "intro", 1000, 0)
	return e, err
}

func parseItem(raw any, at string, topics map[string]bool) (it ItemInput, err error) {
	m, err := obj(raw, at, "topic", "section", "subject", "title", "body", "severity", "sources")
	if err != nil {
		return it, err
	}
	if it.Topic, err = str(m["topic"], at+".topic", 80, 1); err != nil {
		return it, err
	}
	if !topicRe.MatchString(it.Topic) {
		return it, fail(`%s.topic must be a lowercase slug such as "cve-2026-1234"`, at)
	}
	if topics[it.Topic] {
		return it, fail(`%s.topic %q is used twice: one item per story`, at, it.Topic)
	}
	topics[it.Topic] = true
	if it.Section, err = str(m["section"], at+".section", 20, 1); err != nil {
		return it, err
	}
	if !slices.Contains(Sections, it.Section) {
		return it, fail("%s.section must be one of %s", at, strings.Join(Sections, ", "))
	}
	if m["severity"] != nil {
		s, err := str(m["severity"], at+".severity", 10, 1)
		if err != nil {
			return it, err
		}
		if !slices.Contains(Severities, s) {
			return it, fail("%s.severity must be one of %s", at, strings.Join(Severities, ", "))
		}
		it.Severity = &s
	}
	rawSources, err := list(m["sources"], at+".sources", 1, MaxSources)
	if err != nil {
		return it, err
	}
	for j, rs := range rawSources {
		s, err := parseSource(rs, fmt.Sprintf("%s.sources[%d]", at, j))
		if err != nil {
			return it, err
		}
		it.Sources = append(it.Sources, s)
	}
	if it.Subject, err = str(m["subject"], at+".subject", 40, 1); err != nil {
		return it, err
	}
	if it.Title, err = str(m["title"], at+".title", 200, 1); err != nil {
		return it, err
	}
	it.Body, err = str(m["body"], at+".body", 4000, 1)
	return it, err
}

func parseSource(raw any, at string) (s SourceInput, err error) {
	m, err := obj(raw, at, "url", "title", "quote")
	if err != nil {
		return s, err
	}
	if s.URL, err = str(m["url"], at+".url", 2000, 1); err != nil {
		return s, err
	}
	u, perr := url.Parse(s.URL)
	if perr != nil || u.Host == "" {
		return s, fail("%s.url is not a URL", at)
	}
	if u.Scheme != "https" {
		return s, fail("%s.url must use https", at)
	}
	if u.Port() != "" || u.User != nil {
		return s, fail("%s.url must not contain a port or credentials", at)
	}
	if s.Quote, err = str(m["quote"], at+".quote", 300, 0); err != nil {
		return s, err
	}
	if Words(s.Quote) > MaxQuoteWords {
		return s, fail("%s.quote is longer than %d words", at, MaxQuoteWords)
	}
	s.Title, err = str(m["title"], at+".title", 300, 1)
	return s, err
}
