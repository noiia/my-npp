package domain

import (
	"html"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// Source check statuses.
const (
	SourcePending     = "pending"
	SourceUnreachable = "unreachable"
	SourceNoQuote     = "no_quote"
	SourceFound       = "found"
	SourceNotFound    = "not_found"
)

var (
	skipped = map[string]bool{"script": true, "style": true, "noscript": true, "svg": true, "template": true}
	inline  = map[string]bool{"a": true, "abbr": true, "b": true, "code": true, "em": true, "i": true, "kbd": true,
		"mark": true, "small": true, "span": true, "strong": true, "sub": true, "sup": true, "u": true, "var": true}
	tagNameRe = regexp.MustCompile(`^/?([a-z][a-z0-9-]*)`)
)

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// scan makes one forward pass over a page. Pages are chosen by users, so it must stay linear.
func scan(page string, onTag func(name, tag string)) string {
	lower := asciiLower(page) // same byte offsets as page
	var out strings.Builder
	at := 0
	for at < len(page) {
		open := strings.IndexByte(page[at:], '<')
		if open < 0 {
			break
		}
		open += at
		out.WriteString(page[at:open])
		if strings.HasPrefix(page[open:], "<!--") {
			end := strings.Index(page[open+4:], "-->")
			at = len(page)
			if end >= 0 {
				at = open + 4 + end + 3
			}
			out.WriteByte(' ')
			continue
		}
		close := strings.IndexByte(page[open+1:], '>')
		if close < 0 {
			at = open
			break
		}
		close += open + 1
		tag := lower[open+1 : min(close, open+40)]
		name := ""
		if m := tagNameRe.FindStringSubmatch(tag); m != nil {
			name = m[1]
		}
		at = close + 1
		if skipped[name] && tag[0] != '/' {
			at = len(page)
			if end := strings.Index(lower[close+1:], "</"+name); end >= 0 {
				end += close + 1
				if after := strings.IndexByte(page[end:], '>'); after >= 0 {
					at = end + after + 1
				}
			}
		} else if onTag != nil && close-open < 2000 {
			onTag(name, page[open:close+1])
		}
		if !inline[name] {
			out.WriteByte(' ')
		}
	}
	out.WriteString(page[at:])
	return out.String()
}

func HTMLToText(page string) string { return html.UnescapeString(scan(page, nil)) }

var (
	punctSpace = regexp.MustCompile(` ([.,;:!?)\]])`)
	quoteFold  = strings.NewReplacer("‘", "'", "’", "'", "‚", "'", "′", "'", "“", `"`, "”", `"`, "„", `"`, "″", `"`)
)

// Normalize folds the typographic differences between a quote and the page it was copied from.
func Normalize(s string) string {
	s = quoteFold.Replace(strings.ToLower(norm.NFKC.String(s)))
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= 0x2010 && r <= 0x2015:
			return '-'
		case r >= 0x200B && r <= 0x200D, r == 0xAD:
			return -1
		}
		return r
	}, s)
	return punctSpace.ReplaceAllString(strings.Join(strings.Fields(s), " "), "$1")
}

var (
	metaKeyRe = map[string]*regexp.Regexp{}
	contentRe = regexp.MustCompile(`(?i)content\s*=\s*(?:"([^"]*)"|'([^']*)')`)
)

func init() {
	for _, k := range []string{"og:site_name", "og:description", "description"} {
		metaKeyRe[k] = regexp.MustCompile(`(?i)(property|name)\s*=\s*["']` + regexp.QuoteMeta(k) + `["']`)
	}
}

// PageMeta returns the site name and description a page declares, if any.
func PageMeta(page string) (site, description *string) {
	var tags []string
	scan(page, func(name, tag string) {
		if name == "meta" && len(tags) < 200 {
			tags = append(tags, tag)
		}
	})
	find := func(key string) *string {
		for _, tag := range tags {
			if !metaKeyRe[key].MatchString(tag) {
				continue
			}
			if m := contentRe.FindStringSubmatch(tag); m != nil {
				v := []rune(strings.TrimSpace(html.UnescapeString(m[1] + m[2])))
				if len(v) > 0 {
					s := string(v[:min(len(v), 300)])
					return &s
				}
			}
		}
		return nil
	}
	site, description = find("og:site_name"), find("og:description")
	if description == nil {
		description = find("description")
	}
	return site, description
}

var (
	fenceRe = regexp.MustCompile("(?s)```.*?```")
	linkRe  = regexp.MustCompile(`\]\([^)]*\)`)
	urlRe   = regexp.MustCompile(`https?://\S+`)
	factRe  = regexp.MustCompile(`(?i)CVE-\d{4}-\d{4,}|GHSA(?:-[0-9a-z]{4}){3}|\b[v]?\d+(?:\.\d+)+\b`)
)

// ExtractFacts lists the checkable facts in a summary: CVE and GHSA ids, version numbers and scores.
func ExtractFacts(text string) []string {
	prose := urlRe.ReplaceAllString(linkRe.ReplaceAllString(fenceRe.ReplaceAllString(text, " "), "]"), " ")
	var facts []string
	seen := map[string]bool{}
	for _, f := range factRe.FindAllString(prose, -1) {
		if (f[0] == 'v' || f[0] == 'V') && len(f) > 1 && isDigit(f[1]) {
			f = f[1:]
		}
		if !seen[f] {
			seen[f] = true
			facts = append(facts, f)
		}
	}
	return facts
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

// ContainsFact finds fact in haystack as a whole number: "1.36" is not in "11.36" nor in "1.36.2".
func ContainsFact(haystack, fact string) bool {
	fact = strings.ToLower(fact)
	for from := 0; ; {
		i := strings.Index(haystack[from:], fact)
		if i < 0 {
			return false
		}
		i += from
		j := i + len(fact)
		before := i > 0 && isDigit(haystack[i-1]) || i > 1 && haystack[i-1] == '.' && isDigit(haystack[i-2])
		after := j < len(haystack) && isDigit(haystack[j]) || j+1 < len(haystack) && haystack[j] == '.' && isDigit(haystack[j+1])
		if !before && !after {
			return true
		}
		from = i + 1
	}
}
