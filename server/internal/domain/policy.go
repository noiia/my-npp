package domain

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Policy is how and about what a reader wants to be alerted.
type Policy struct {
	Push        bool     `json:"push"`
	Email       bool     `json:"email"`
	Subjects    []string `json:"subjects"` // empty: every subject
	MinSeverity *string  `json:"minSeverity"`
	QuietStart  *string  `json:"quietStart"` // "HH:MM" in Timezone
	QuietEnd    *string  `json:"quietEnd"`
	Timezone    string   `json:"timezone"`
}

func DefaultPolicy() Policy {
	return Policy{Push: true, Subjects: []string{}, Timezone: "Europe/Paris"}
}

var hhmm = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

func ParsePolicy(data []byte) (Policy, error) {
	var raw struct {
		Push, Email                       *bool
		Subjects                          []string
		MinSeverity, QuietStart, QuietEnd *string
		Timezone                          string
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return Policy{}, fail("Invalid settings.")
	}
	if raw.Push == nil || raw.Email == nil {
		return Policy{}, fail("push and email must be true or false.")
	}
	if raw.Subjects == nil || len(raw.Subjects) > 30 {
		return Policy{}, fail("subjects must be a list of at most 30 names.")
	}
	subjects := []string{}
	for _, s := range raw.Subjects {
		if len([]rune(s)) > 40 {
			return Policy{}, fail("subjects must be a list of at most 30 names.")
		}
		if s = strings.TrimSpace(s); s != "" && !slices.Contains(subjects, s) {
			subjects = append(subjects, s)
		}
	}
	if raw.MinSeverity != nil && !slices.Contains(Severities, *raw.MinSeverity) {
		return Policy{}, fail("Unknown severity.")
	}
	for _, t := range []*string{raw.QuietStart, raw.QuietEnd} {
		if t != nil && !hhmm.MatchString(*t) {
			return Policy{}, fail("Quiet hours must be HH:MM.")
		}
	}
	if (raw.QuietStart == nil) != (raw.QuietEnd == nil) {
		return Policy{}, fail("Set both the start and the end of quiet hours.")
	}
	// LoadLocation reads "" as UTC and "Local" as the server's zone: neither is a choice a reader made.
	if _, err := time.LoadLocation(raw.Timezone); err != nil || raw.Timezone == "" || raw.Timezone == "Local" {
		return Policy{}, fail("Unknown time zone.")
	}
	return Policy{
		Push: *raw.Push, Email: *raw.Email, Subjects: subjects, MinSeverity: raw.MinSeverity,
		QuietStart: raw.QuietStart, QuietEnd: raw.QuietEnd, Timezone: raw.Timezone,
	}, nil
}

// Headline is the part of a story an alert is about.
type Headline struct {
	Title    string  `json:"title"`
	Subject  string  `json:"subject"`
	Severity *string `json:"severity"`
}

// Matching returns the stories of an edition this reader wants to be alerted about.
func (p Policy) Matching(items []Headline) []Headline {
	var out []Headline
	for _, i := range items {
		if len(p.Subjects) > 0 && !slices.ContainsFunc(p.Subjects, func(s string) bool { return strings.EqualFold(s, i.Subject) }) {
			continue
		}
		if p.MinSeverity != nil && (i.Severity == nil || slices.Index(Severities, *i.Severity) > slices.Index(Severities, *p.MinSeverity)) {
			continue
		}
		out = append(out, i)
	}
	return out
}

func (p Policy) IsQuiet(now time.Time) bool {
	if p.QuietStart == nil || p.QuietEnd == nil || *p.QuietStart == *p.QuietEnd {
		return false
	}
	loc, err := time.LoadLocation(p.Timezone)
	if err != nil {
		loc = time.UTC
	}
	t, start, end := now.In(loc).Format("15:04"), *p.QuietStart, *p.QuietEnd
	if start < end {
		return t >= start && t < end
	}
	return t >= start || t < end // spans midnight
}
