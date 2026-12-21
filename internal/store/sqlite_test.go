package store

import (
	"context"
	"testing"

	"daily-reader/internal/domain"
)

func TestMarkTodayRead_PreservesMultipleReadsAfterClear(t *testing.T) {
	ctx := context.Background()
	st, err := NewSQLite(":memory:")
	if err != nil {
		t.Fatalf("NewSQLite: %v", err)
	}
	defer st.Close()

	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	seed := []domain.SeedTheme{
		{
			Name: "Systems",
			Articles: []domain.SeedArticle{
				{Topic: "A", Title: "One", URL: "https://example.com/1", SourceType: "docs", EstMinutes: 5},
				{Topic: "B", Title: "Two", URL: "https://example.com/2", SourceType: "blog", EstMinutes: 8},
			},
		},
	}
	if err := st.SeedIfEmpty(ctx, seed); err != nil {
		t.Fatalf("SeedIfEmpty: %v", err)
	}

	themes, err := st.ListThemes(ctx)
	if err != nil || len(themes) != 1 {
		t.Fatalf("ListThemes: %v (%d)", err, len(themes))
	}
	articles, err := st.UnreadArticlesByTheme(ctx, themes[0].ID)
	if err != nil || len(articles) != 2 {
		t.Fatalf("UnreadArticlesByTheme: %v (%d)", err, len(articles))
	}

	const day = "2026-12-21"
	if err := st.SaveDailyPick(ctx, day, themes[0].ID, articles[0].ID); err != nil {
		t.Fatalf("SaveDailyPick 1: %v", err)
	}
	// Mark twice to verify idempotency via unique index.
	if err := st.MarkTodayRead(ctx, day); err != nil {
		t.Fatalf("MarkTodayRead 1: %v", err)
	}
	if err := st.MarkTodayRead(ctx, day); err != nil {
		t.Fatalf("MarkTodayRead 1 repeat: %v", err)
	}

	// Read another clears daily_picks for today, then picks and reads article 2.
	if err := st.ClearTodayPick(ctx, day); err != nil {
		t.Fatalf("ClearTodayPick: %v", err)
	}
	if err := st.SaveDailyPick(ctx, day, themes[0].ID, articles[1].ID); err != nil {
		t.Fatalf("SaveDailyPick 2: %v", err)
	}
	if err := st.MarkTodayRead(ctx, day); err != nil {
		t.Fatalf("MarkTodayRead 2: %v", err)
	}

	act, err := st.ReadActivity(ctx, "2026-01-01")
	if err != nil {
		t.Fatalf("ReadActivity: %v", err)
	}
	if len(act) != 1 || act[0].Date != day || act[0].Count != 2 {
		t.Fatalf("expected 2 reads on %s, got %+v", day, act)
	}
}
