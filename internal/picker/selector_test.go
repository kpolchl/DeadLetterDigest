package picker

import (
	"context"
	"testing"
	"time"

	"daily-reader/internal/domain"
)

type fakeStore struct {
	picks    map[string]domain.DailyView
	articles []domain.Article
	broken   []int
	readLog  []domain.DailyActivity
	readIDs  []int
}

func (f *fakeStore) Ping(context.Context) error                            { return nil }
func (f *fakeStore) Migrate(context.Context) error                         { return nil }
func (f *fakeStore) SeedIfEmpty(context.Context, []domain.SeedTheme) error { return nil }
func (f *fakeStore) GetPickByDate(_ context.Context, date string) (domain.DailyView, error) {
	v, ok := f.picks[date]
	if !ok {
		return domain.DailyView{}, domain.ErrNotFound
	}
	return v, nil
}
func (f *fakeStore) CandidateThemes(context.Context, int) ([]int, error) {
	for _, a := range f.articles {
		if a.Status == domain.StatusUnread {
			return []int{a.ThemeID}, nil
		}
	}
	return nil, nil
}
func (f *fakeStore) UnreadArticlesByTheme(_ context.Context, themeID int) ([]domain.Article, error) {
	var out []domain.Article
	for _, a := range f.articles {
		if a.ThemeID == themeID && a.Status == domain.StatusUnread {
			out = append(out, a)
		}
	}
	return out, nil
}
func (f *fakeStore) SaveDailyPick(_ context.Context, date string, _ int, articleID int) error {
	for _, a := range f.articles {
		if a.ID == articleID {
			f.picks[date] = domain.DailyView{PickDate: date, Article: a}
			return nil
		}
	}
	return domain.ErrNotFound
}
func (f *fakeStore) MarkTodayRead(_ context.Context, date string) error {
	if v, ok := f.picks[date]; ok {
		f.readIDs = append(f.readIDs, v.Article.ID)
	}
	return nil
}
func (f *fakeStore) SwapTodayPick(context.Context, string) error  { return nil }
func (f *fakeStore) ClearTodayPick(context.Context, string) error { return nil }
func (f *fakeStore) SetArticleStatus(_ context.Context, id int, st domain.ArticleStatus) error {
	for i := range f.articles {
		if f.articles[i].ID == id {
			f.articles[i].Status = st
			if st == domain.StatusBroken {
				f.broken = append(f.broken, id)
			}
		}
	}
	return nil
}
func (f *fakeStore) ListThemes(context.Context) ([]domain.Theme, error)       { return nil, nil }
func (f *fakeStore) ToggleTheme(context.Context, int) error                   { return nil }
func (f *fakeStore) AddArticle(context.Context, domain.NewArticleInput) error { return nil }
func (f *fakeStore) GetStats(context.Context) (domain.Stats, error)           { return domain.Stats{}, nil }
func (f *fakeStore) ReadActivity(_ context.Context, sinceDate string) ([]domain.DailyActivity, error) {
	var out []domain.DailyActivity
	for _, a := range f.readLog {
		if a.Date >= sinceDate {
			out = append(out, a)
		}
	}
	return out, nil
}

// fakeInspector reports LinkUnknown for any URL it has no status for.
type fakeInspector struct {
	status map[string]domain.LinkStatus
}

func (i *fakeInspector) Check(_ context.Context, rawURL string) domain.LinkStatus {
	return i.status[rawURL]
}
func (i *fakeInspector) Inspect(context.Context, string) (string, int) {
	return "Title", 6
}

func TestGetOrPickToday_SkipsBrokenAndStaysDeterministic(t *testing.T) {
	st := &fakeStore{
		picks: make(map[string]domain.DailyView),
		articles: []domain.Article{
			{ID: 1, ThemeID: 1, URL: "https://dead.example", Status: domain.StatusUnread},
			{ID: 2, ThemeID: 1, URL: "https://good.example", Status: domain.StatusUnread},
		},
	}
	insp := &fakeInspector{
		status: map[string]domain.LinkStatus{
			"https://dead.example": domain.LinkGone,
			"https://good.example": domain.LinkOK,
		},
	}

	sel := NewSelector(st, insp, time.UTC)
	sel.nowFn = func() time.Time { return time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC) }

	view1, err := sel.GetOrPickToday(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if view1.Article.ID != 2 {
		t.Fatalf("expected article 2, got %d", view1.Article.ID)
	}
	if len(st.broken) != 1 || st.broken[0] != 1 {
		t.Fatalf("expected article 1 marked broken, got %v", st.broken)
	}

	view2, err := sel.GetOrPickToday(context.Background())
	if err != nil || view2.Article.ID != 2 {
		t.Fatalf("expected deterministic repeat pick 2, got %+v (err=%v)", view2, err)
	}
}

func TestGetOrPickToday_UnreachableLinksAreNotMarkedBroken(t *testing.T) {
	st := &fakeStore{
		picks: make(map[string]domain.DailyView),
		articles: []domain.Article{
			{ID: 1, ThemeID: 1, URL: "https://one.example", Status: domain.StatusUnread},
			{ID: 2, ThemeID: 1, URL: "https://two.example", Status: domain.StatusUnread},
		},
	}
	sel := NewSelector(st, &fakeInspector{}, time.UTC)

	view, err := sel.GetOrPickToday(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if view.Article.ID != 1 {
		t.Fatalf("expected fallback article 1, got %d", view.Article.ID)
	}
	if len(st.broken) != 0 {
		t.Fatalf("expected nothing marked broken, got %v", st.broken)
	}
}

func TestOpenToday_MarksReadAndReturnsURL(t *testing.T) {
	st := &fakeStore{
		picks: map[string]domain.DailyView{
			"2026-12-21": {
				PickDate: "2026-12-21",
				Article:  domain.Article{ID: 7, URL: "https://man7.org/linux/man-pages/man7/signal.7.html"},
			},
		},
	}
	sel := NewSelector(st, &fakeInspector{}, time.UTC)
	sel.nowFn = func() time.Time { return time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC) }

	got, err := sel.OpenToday(context.Background())
	if err != nil {
		t.Fatalf("OpenToday: %v", err)
	}
	if got != "https://man7.org/linux/man-pages/man7/signal.7.html" {
		t.Fatalf("unexpected url: %s", got)
	}
	if len(st.readIDs) != 1 || st.readIDs[0] != 7 {
		t.Fatalf("expected article 7 marked read, got %v", st.readIDs)
	}
}

func TestOpenToday_RejectsNonHTTPScheme(t *testing.T) {
	st := &fakeStore{
		picks: map[string]domain.DailyView{
			"2026-12-21": {
				PickDate: "2026-12-21",
				Article:  domain.Article{ID: 8, URL: "javascript:alert(1)"},
			},
		},
	}
	sel := NewSelector(st, &fakeInspector{}, time.UTC)
	sel.nowFn = func() time.Time { return time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC) }

	if _, err := sel.OpenToday(context.Background()); err != domain.ErrInvalidInput {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
	if len(st.readIDs) != 0 {
		t.Fatalf("should not mark read on invalid scheme")
	}
}

func TestGetActivity_StreakAndTotals(t *testing.T) {
	st := &fakeStore{
		readLog: []domain.DailyActivity{
			{Date: "2026-12-18", Count: 1},
			{Date: "2026-12-19", Count: 2},
			{Date: "2026-12-20", Count: 1},
		},
	}
	sel := NewSelector(st, &fakeInspector{}, time.UTC)
	sel.nowFn = func() time.Time { return time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC) }

	// Before reading today, streak should still reflect consecutive days ending yesterday.
	sum, err := sel.GetActivity(context.Background(), 52)
	if err != nil {
		t.Fatalf("GetActivity: %v", err)
	}
	if sum.Streak != 3 || sum.ActiveDays != 3 || sum.ReadsInWindow != 4 || sum.ReadsToday != 0 {
		t.Fatalf("unexpected summary before today: %+v", sum)
	}

	// Reading twice today extends streak to 4 and increments reads today.
	st.readLog = append(st.readLog, domain.DailyActivity{Date: "2026-12-21", Count: 2})
	sum, err = sel.GetActivity(context.Background(), 52)
	if err != nil {
		t.Fatalf("GetActivity: %v", err)
	}
	if sum.Streak != 4 || sum.ActiveDays != 4 || sum.ReadsInWindow != 6 || sum.ReadsToday != 2 {
		t.Fatalf("unexpected summary after today: %+v", sum)
	}
}
