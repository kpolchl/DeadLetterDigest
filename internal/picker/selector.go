package picker

import (
	"context"
	"errors"
	"math/rand"
	"strings"
	"sync"
	"time"

	"daily-reader/internal/domain"
)

type Selector struct {
	store     domain.Store
	inspector domain.PageInspector
	loc       *time.Location
	nowFn     func() time.Time
	mu        sync.Mutex
}

func NewSelector(store domain.Store, inspector domain.PageInspector, loc *time.Location) *Selector {
	return &Selector{
		store:     store,
		inspector: inspector,
		loc:       loc,
		nowFn:     time.Now,
	}
}

func (s *Selector) TodayKey() string {
	return s.nowFn().In(s.loc).Format("2006-01-02")
}

func (s *Selector) TodayDisplay() string {
	return s.nowFn().In(s.loc).Format("Monday, Jan 2, 2006")
}

func (s *Selector) GetOrPickToday(ctx context.Context) (domain.DailyView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	today := s.TodayKey()
	view, err := s.store.GetPickByDate(ctx, today)
	if err == nil {
		return view, nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return view, err
	}

	for attempt := 0; attempt < 18; attempt++ {
		themeIDs, err := s.store.CandidateThemes(ctx, 3)
		if err != nil {
			return view, err
		}
		if len(themeIDs) == 0 {
			return view, domain.ErrNoUnreadArticles
		}

		chosenThemeID := themeIDs[rand.Intn(len(themeIDs))]
		articles, err := s.store.UnreadArticlesByTheme(ctx, chosenThemeID)
		if err != nil {
			return view, err
		}

		for _, art := range articles {
			if s.inspector.IsAlive(ctx, art.URL) {
				if err := s.store.SaveDailyPick(ctx, today, chosenThemeID, art.ID); err != nil {
					return view, err
				}
				return s.store.GetPickByDate(ctx, today)
			}
			_ = s.store.SetArticleStatus(ctx, art.ID, domain.StatusBroken)
		}
	}

	return view, domain.ErrNoUnreadArticles
}

func (s *Selector) MarkRead(ctx context.Context) error {
	return s.store.MarkTodayRead(ctx, s.TodayKey())
}

func (s *Selector) OpenToday(ctx context.Context) (string, error) {
	today := s.TodayKey()
	view, err := s.store.GetPickByDate(ctx, today)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(view.Article.URL, "http://") && !strings.HasPrefix(view.Article.URL, "https://") {
		return "", domain.ErrInvalidInput
	}
	if err := s.store.MarkTodayRead(ctx, today); err != nil {
		return "", err
	}
	return view.Article.URL, nil
}

func (s *Selector) GetActivity(ctx context.Context, weeks int) (domain.ActivitySummary, error) {
	if weeks <= 0 {
		weeks = 52
	}
	now := s.nowFn().In(s.loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, s.loc)
	daysBack := (weeks-1)*7 + int(today.Weekday())
	start := today.AddDate(0, 0, -daysBack)

	rows, err := s.store.ReadActivity(ctx, start.Format("2006-01-02"))
	if err != nil {
		return domain.ActivitySummary{}, err
	}

	counts := make(map[string]int, len(rows))
	for _, r := range rows {
		counts[r.Date] = r.Count
	}

	var summary domain.ActivitySummary
	totalDays := daysBack + 1
	summary.Days = make([]domain.DailyActivity, 0, totalDays)
	for i := 0; i < totalDays; i++ {
		key := start.AddDate(0, 0, i).Format("2006-01-02")
		c := counts[key]
		summary.Days = append(summary.Days, domain.DailyActivity{
			Date:  key,
			Count: c,
		})
		if c > 0 {
			summary.ActiveDays++
			summary.ReadsInWindow += c
		}
	}

	todayKey := today.Format("2006-01-02")
	summary.ReadsToday = counts[todayKey]

	// Streak counts consecutive days ending today, or yesterday if today isn't read yet.
	cursor := today
	if summary.ReadsToday == 0 {
		cursor = today.AddDate(0, 0, -1)
	}
	for {
		key := cursor.Format("2006-01-02")
		if counts[key] == 0 {
			break
		}
		summary.Streak++
		cursor = cursor.AddDate(0, 0, -1)
	}

	return summary, nil
}

func (s *Selector) SwapPick(ctx context.Context) error {
	return s.store.SwapTodayPick(ctx, s.TodayKey())
}

func (s *Selector) ReadAnother(ctx context.Context) error {
	return s.store.ClearTodayPick(ctx, s.TodayKey())
}

func (s *Selector) AddArticle(ctx context.Context, in domain.NewArticleInput) error {
	in.Topic = strings.TrimSpace(in.Topic)
	in.Title = strings.TrimSpace(in.Title)
	in.URL = strings.TrimSpace(in.URL)
	in.Summary = strings.TrimSpace(in.Summary)
	in.SourceType = strings.TrimSpace(in.SourceType)

	if in.ThemeID <= 0 || in.Topic == "" || (!strings.HasPrefix(in.URL, "http://") && !strings.HasPrefix(in.URL, "https://")) {
		return domain.ErrInvalidInput
	}
	if in.SourceType == "" {
		in.SourceType = "blog"
	}

	if in.Title == "" || in.EstMinutes <= 0 {
		fetchedTitle, fetchedMins := s.inspector.Inspect(ctx, in.URL)
		if in.Title == "" {
			in.Title = fetchedTitle
		}
		if in.Title == "" {
			in.Title = in.URL
		}
		if in.EstMinutes <= 0 {
			in.EstMinutes = fetchedMins
		}
	}

	return s.store.AddArticle(ctx, in)
}
