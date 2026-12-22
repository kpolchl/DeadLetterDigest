package domain

import (
	"context"
	"errors"
)

var (
	ErrNotFound         = errors.New("not found")
	ErrDuplicateURL     = errors.New("article url already exists")
	ErrInvalidInput     = errors.New("invalid input")
	ErrNoUnreadArticles = errors.New("no unread articles in enabled themes")
)

type ArticleStatus string

const (
	StatusUnread  ArticleStatus = "unread"
	StatusRead    ArticleStatus = "read"
	StatusSkipped ArticleStatus = "skipped"
	StatusBroken  ArticleStatus = "broken"
)

// LinkStatus is the result of checking whether an article URL is reachable.
type LinkStatus int

const (
	LinkUnknown LinkStatus = iota // timeout, 403, 429, 5xx: try again later
	LinkOK
	LinkGone // 404 or 410
)

type Theme struct {
	ID         int
	Name       string
	Enabled    bool
	LastPicked string
	Prompts    []string
}

type Article struct {
	ID         int
	ThemeID    int
	ThemeName  string
	Topic      string
	Title      string
	URL        string
	SourceType string
	EstMinutes int
	Summary    string
	Status     ArticleStatus
}

func (a Article) LengthTag() string {
	switch {
	case a.EstMinutes <= 5:
		return "Quick"
	case a.EstMinutes <= 15:
		return "Standard"
	default:
		return "Deep Dive"
	}
}

type DailyView struct {
	PickDate string
	Article  Article
	Prompts  []string
}

type NewArticleInput struct {
	ThemeID    int
	Topic      string
	Title      string
	URL        string
	SourceType string
	EstMinutes int
	Summary    string
}

type SeedTheme struct {
	Name     string        `json:"name"`
	Prompts  []string      `json:"prompts"`
	Articles []SeedArticle `json:"articles"`
}

type SeedArticle struct {
	Topic      string `json:"topic"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	SourceType string `json:"source_type"`
	EstMinutes int    `json:"est_minutes"`
	Summary    string `json:"summary"`
}

type Stats struct {
	ReadCount  int
	TotalCount int
}

type DailyActivity struct {
	Date  string
	Count int
}

type ActivitySummary struct {
	Days          []DailyActivity
	Streak        int
	ActiveDays    int
	ReadsInWindow int
	ReadsToday    int
}

type Store interface {
	Ping(ctx context.Context) error
	Migrate(ctx context.Context) error
	SeedIfEmpty(ctx context.Context, themes []SeedTheme) error

	GetPickByDate(ctx context.Context, date string) (DailyView, error)
	CandidateThemes(ctx context.Context, limit int) ([]int, error)
	UnreadArticlesByTheme(ctx context.Context, themeID int) ([]Article, error)
	SaveDailyPick(ctx context.Context, date string, themeID, articleID int) error

	MarkTodayRead(ctx context.Context, date string) error
	SwapTodayPick(ctx context.Context, date string) error
	ClearTodayPick(ctx context.Context, date string) error
	SetArticleStatus(ctx context.Context, articleID int, status ArticleStatus) error

	ListThemes(ctx context.Context) ([]Theme, error)
	ToggleTheme(ctx context.Context, themeID int) error
	AddArticle(ctx context.Context, in NewArticleInput) error
	GetStats(ctx context.Context) (Stats, error)
	ReadActivity(ctx context.Context, sinceDate string) ([]DailyActivity, error)
}

type PageInspector interface {
	Check(ctx context.Context, rawURL string) LinkStatus
	Inspect(ctx context.Context, rawURL string) (title string, estMinutes int)
}