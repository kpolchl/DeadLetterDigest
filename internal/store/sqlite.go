package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"daily-reader/internal/domain"
	_ "modernc.org/sqlite"
)

type SQLiteStore struct {
	db *sql.DB
}

func NewSQLite(dbPath string) (*SQLiteStore, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)

	pragmas := `
		PRAGMA journal_mode = WAL;
		PRAGMA busy_timeout = 5000;
		PRAGMA foreign_keys = ON;
	`
	if _, err := db.Exec(pragmas); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("configure pragmas: %w", err)
	}

	return &SQLiteStore{db: db}, nil
}

func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

func (s *SQLiteStore) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

var migrations = []string{
	`CREATE TABLE IF NOT EXISTS themes (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		name        TEXT NOT NULL UNIQUE,
		enabled     INTEGER NOT NULL DEFAULT 1,
		last_picked TEXT NOT NULL DEFAULT '',
		prompts     TEXT NOT NULL DEFAULT '[]'
	);
	CREATE TABLE IF NOT EXISTS articles (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		theme_id    INTEGER NOT NULL REFERENCES themes(id) ON DELETE CASCADE,
		topic       TEXT NOT NULL,
		title       TEXT NOT NULL,
		url         TEXT NOT NULL UNIQUE,
		source_type TEXT NOT NULL DEFAULT 'docs',
		est_minutes INTEGER NOT NULL DEFAULT 8,
		summary     TEXT NOT NULL DEFAULT '',
		status      TEXT NOT NULL DEFAULT 'unread'
	);
	CREATE INDEX IF NOT EXISTS idx_articles_theme_status ON articles(theme_id, status);
	CREATE TABLE IF NOT EXISTS daily_picks (
		pick_date  TEXT PRIMARY KEY,
		article_id INTEGER NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
		picked_at  DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS read_log (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		article_id INTEGER NOT NULL REFERENCES articles(id) ON DELETE CASCADE,
		read_date  TEXT NOT NULL,
		read_at    DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE UNIQUE INDEX IF NOT EXISTS idx_read_log_date_article ON read_log(read_date, article_id);
	CREATE INDEX IF NOT EXISTS idx_read_log_date ON read_log(read_date);`,
}

func (s *SQLiteStore) Migrate(ctx context.Context) error {
	var currentVersion int
	if err := s.db.QueryRowContext(ctx, `PRAGMA user_version`).Scan(&currentVersion); err != nil {
		return err
	}

	for i := currentVersion; i < len(migrations); i++ {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", i+1)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// SeedIfEmpty syncs the embedded seed into the database on every start.
// It adds new themes and articles and refreshes theme prompts, while keeping
// read history, article status and theme toggles.
func (s *SQLiteStore) SeedIfEmpty(ctx context.Context, themes []domain.SeedTheme) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, t := range themes {
		promptsJSON, err := json.Marshal(t.Prompts)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO themes (name, prompts) VALUES (?, ?)
			 ON CONFLICT(name) DO UPDATE SET prompts = excluded.prompts`,
			t.Name, string(promptsJSON),
		); err != nil {
			return err
		}
		var themeID int64
		if err := tx.QueryRowContext(ctx,
			`SELECT id FROM themes WHERE name = ?`, t.Name,
		).Scan(&themeID); err != nil {
			return err
		}

		for _, a := range t.Articles {
			mins := a.EstMinutes
			if mins <= 0 {
				mins = 8
			}
			_, err := tx.ExecContext(ctx,
				`INSERT OR IGNORE INTO articles (theme_id, topic, title, url, source_type, est_minutes, summary)
				 VALUES (?, ?, ?, ?, ?, ?, ?)`,
				themeID, a.Topic, a.Title, a.URL, a.SourceType, mins, a.Summary,
			)
			if err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) GetPickByDate(ctx context.Context, date string) (domain.DailyView, error) {
	var view domain.DailyView
	view.PickDate = date
	var promptsRaw string

	err := s.db.QueryRowContext(ctx, `
		SELECT ar.id, ar.theme_id, th.name, ar.topic, ar.title, ar.url,
		       ar.source_type, ar.est_minutes, ar.summary, ar.status, th.prompts
		FROM daily_picks dp
		JOIN articles ar ON ar.id = dp.article_id
		JOIN themes th   ON th.id = ar.theme_id
		WHERE dp.pick_date = ?`, date,
	).Scan(
		&view.Article.ID, &view.Article.ThemeID, &view.Article.ThemeName,
		&view.Article.Topic, &view.Article.Title, &view.Article.URL,
		&view.Article.SourceType, &view.Article.EstMinutes,
		&view.Article.Summary, &view.Article.Status, &promptsRaw,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return view, domain.ErrNotFound
	}
	if err != nil {
		return view, err
	}
	_ = json.Unmarshal([]byte(promptsRaw), &view.Prompts)
	return view, nil
}

func (s *SQLiteStore) CandidateThemes(ctx context.Context, limit int) ([]int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT DISTINCT th.id
		FROM themes th
		JOIN articles ar ON ar.theme_id = th.id
		WHERE th.enabled = 1 AND ar.status = 'unread'
		ORDER BY th.last_picked ASC, RANDOM()
		LIMIT ?`, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *SQLiteStore) UnreadArticlesByTheme(ctx context.Context, themeID int) ([]domain.Article, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, theme_id, topic, title, url, source_type, est_minutes, summary, status
		FROM articles
		WHERE theme_id = ? AND status = 'unread'
		ORDER BY RANDOM()`, themeID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Article
	for rows.Next() {
		var a domain.Article
		if err := rows.Scan(&a.ID, &a.ThemeID, &a.Topic, &a.Title, &a.URL, &a.SourceType, &a.EstMinutes, &a.Summary, &a.Status); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) SaveDailyPick(ctx context.Context, date string, themeID, articleID int) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx,
		`INSERT OR IGNORE INTO daily_picks (pick_date, article_id) VALUES (?, ?)`,
		date, articleID,
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE themes SET last_picked = ? WHERE id = ?`,
		date, themeID,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) MarkTodayRead(ctx context.Context, date string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		UPDATE articles SET status = 'read'
		WHERE id = (SELECT article_id FROM daily_picks WHERE pick_date = ?)`, date,
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO read_log (article_id, read_date)
		SELECT article_id, ? FROM daily_picks WHERE pick_date = ?`, date, date,
	); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) SwapTodayPick(ctx context.Context, date string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `
		UPDATE articles SET status = 'skipped'
		WHERE id = (SELECT article_id FROM daily_picks WHERE pick_date = ?) AND status = 'unread'`, date,
	); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM daily_picks WHERE pick_date = ?`, date); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) ClearTodayPick(ctx context.Context, date string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM daily_picks WHERE pick_date = ?`, date)
	return err
}

func (s *SQLiteStore) SetArticleStatus(ctx context.Context, articleID int, status domain.ArticleStatus) error {
	_, err := s.db.ExecContext(ctx, `UPDATE articles SET status = ? WHERE id = ?`, status, articleID)
	return err
}

func (s *SQLiteStore) ListThemes(ctx context.Context) ([]domain.Theme, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, enabled, last_picked FROM themes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.Theme
	for rows.Next() {
		var t domain.Theme
		var enabled int
		if err := rows.Scan(&t.ID, &t.Name, &enabled, &t.LastPicked); err != nil {
			return nil, err
		}
		t.Enabled = enabled == 1
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *SQLiteStore) ToggleTheme(ctx context.Context, themeID int) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE themes SET enabled = CASE WHEN enabled = 1 THEN 0 ELSE 1 END WHERE id = ?`,
		themeID,
	)
	return err
}

func (s *SQLiteStore) AddArticle(ctx context.Context, in domain.NewArticleInput) error {
	res, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO articles (theme_id, topic, title, url, source_type, est_minutes, summary)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		in.ThemeID, in.Topic, in.Title, in.URL, in.SourceType, in.EstMinutes, in.Summary,
	)
	if err != nil {
		return err
	}
	rows, _ := res.RowsAffected()
	if rows == 0 {
		return domain.ErrDuplicateURL
	}
	return nil
}

func (s *SQLiteStore) GetStats(ctx context.Context) (domain.Stats, error) {
	var st domain.Stats
	err := s.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN status = 'read' THEN 1 ELSE 0 END), 0),
			COUNT(*)
		FROM articles`,
	).Scan(&st.ReadCount, &st.TotalCount)
	return st, err
}

func (s *SQLiteStore) ReadActivity(ctx context.Context, sinceDate string) ([]domain.DailyActivity, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT read_date, COUNT(*)
		FROM read_log
		WHERE read_date >= ?
		GROUP BY read_date
		ORDER BY read_date ASC`, sinceDate,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []domain.DailyActivity
	for rows.Next() {
		var a domain.DailyActivity
		if err := rows.Scan(&a.Date, &a.Count); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}