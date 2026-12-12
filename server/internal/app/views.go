package app

import "newspaper/internal/domain"

// Read models, as the API returns them.

type Source struct {
	URL         string  `json:"url"`
	Title       string  `json:"title"`
	Quote       string  `json:"quote"`
	Status      string  `json:"status"`
	Site        *string `json:"site"`
	Description *string `json:"description"`
}

type Previous struct {
	Date  string `json:"date"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

type Item struct {
	ID          int64     `json:"id"`
	Topic       string    `json:"topic"`
	Section     string    `json:"section"`
	Subject     string    `json:"subject"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	Severity    *string   `json:"severity"`
	Unsupported []string  `json:"unsupported"` // null: not checked yet
	Previous    *Previous `json:"previous"`
	Sources     []Source  `json:"sources"`
}

type Edition struct {
	Date      string `json:"date"`
	Title     string `json:"title"`
	Intro     string `json:"intro"`
	ExpiresAt string `json:"expiresAt"`
	Items     []Item `json:"items"`
}

type Match struct {
	Title   string `json:"title"`
	Subject string `json:"subject"`
	Snippet string `json:"snippet"`
}

type Summary struct {
	Date      string            `json:"date"`
	Title     string            `json:"title"`
	Intro     string            `json:"intro"`
	ExpiresAt string            `json:"expiresAt"`
	ItemCount int               `json:"itemCount"`
	Subjects  []string          `json:"subjects"`
	Headlines []domain.Headline `json:"headlines"`
	Matches   []Match           `json:"matches"`
}

type HistoryItem struct {
	Topic   string `json:"topic"`
	Subject string `json:"subject"`
	Title   string `json:"title"`
}

type HistoryEdition struct {
	Date  string        `json:"date"`
	Title string        `json:"title"`
	Items []HistoryItem `json:"items"`
}

type Profile struct {
	Username       string        `json:"username"`
	Email          string        `json:"email"`
	Policy         domain.Policy `json:"policy"`
	EmailAvailable bool          `json:"emailAvailable"`
	Endpoint       string        `json:"endpoint"`
}

type Published struct {
	Date      string `json:"date"`
	URL       string `json:"url"`
	ExpiresAt string `json:"expiresAt"`
}
