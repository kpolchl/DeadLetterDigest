package web

import (
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"daily-reader/internal/domain"
	"daily-reader/internal/picker"
)

type Handler struct {
	store  domain.Store
	picker *picker.Selector
	tmpl   *template.Template
	log    *slog.Logger
}

type PageData struct {
	TodayDisplay      string
	HasPick           bool
	Pick              domain.Article
	PickHost          string
	SourceLabel       string
	Prompts           []string
	Themes            []domain.Theme
	EnabledThemeCount int
	ReadCount         int
	TotalCount        int
	ProgressPct       int
	DoneToday         bool
	ErrorMsg          string
	Heatmap           HeatmapView
}

func NewHandler(store domain.Store, picker *picker.Selector, log *slog.Logger) (*Handler, error) {
	funcs := template.FuncMap{
		"padIndex": func(i int) string {
			return fmt.Sprintf("%02d", i+1)
		},
	}
	tmpl, err := template.New("index.html").Funcs(funcs).ParseFS(TemplateFS, "templates/index.html")
	if err != nil {
		return nil, err
	}
	return &Handler{
		store:  store,
		picker: picker,
		tmpl:   tmpl,
		log:    log,
	}, nil
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.handleHealth)
	mux.HandleFunc("GET /", h.handleHome)
	mux.HandleFunc("GET /open", h.handleOpenArticle)
	mux.HandleFunc("POST /read", h.handleMarkRead)
	mux.HandleFunc("POST /swap", h.handleSwap)
	mux.HandleFunc("POST /another", h.handleAnother)
	mux.HandleFunc("POST /themes/{id}/toggle", h.handleToggleTheme)
	mux.HandleFunc("POST /articles", h.handleAddArticle)
	return mux
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := h.store.Ping(r.Context()); err != nil {
		http.Error(w, "db down", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

func (h *Handler) handleHome(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	view, err := h.picker.GetOrPickToday(ctx)
	hasPick := err == nil
	if err != nil && !errors.Is(err, domain.ErrNoUnreadArticles) {
		h.log.Error("pick today", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	themes, err := h.store.ListThemes(ctx)
	if err != nil {
		h.log.Error("list themes", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	stats, _ := h.store.GetStats(ctx)
	activity, err := h.picker.GetActivity(ctx, 52)
	if err != nil {
		h.log.Error("get activity", "err", err)
	}

	enabledThemes := 0
	for _, t := range themes {
		if t.Enabled {
			enabledThemes++
		}
	}

	progressPct := 0
	if stats.TotalCount > 0 {
		progressPct = (stats.ReadCount * 100) / stats.TotalCount
		if progressPct > 100 {
			progressPct = 100
		}
	}

	data := PageData{
		TodayDisplay:      h.picker.TodayDisplay(),
		HasPick:           hasPick,
		Pick:              view.Article,
		PickHost:          extractHost(view.Article.URL),
		SourceLabel:       formatSourceLabel(view.Article.SourceType),
		Prompts:           view.Prompts,
		Themes:            themes,
		EnabledThemeCount: enabledThemes,
		ReadCount:         stats.ReadCount,
		TotalCount:        stats.TotalCount,
		ProgressPct:       progressPct,
		DoneToday:         hasPick && view.Article.Status == domain.StatusRead,
		ErrorMsg:          r.URL.Query().Get("err"),
		Heatmap:           buildHeatmap(activity, h.picker.TodayKey()),
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.tmpl.Execute(w, data); err != nil {
		h.log.Error("render template", "err", err)
	}
}

func (h *Handler) handleOpenArticle(w http.ResponseWriter, r *http.Request) {
	targetURL, err := h.picker.OpenToday(r.Context())
	if err != nil {
		h.log.Error("open article", "err", err)
		http.Redirect(w, r, "/?err="+url.QueryEscape("Could not open today's article"), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, targetURL, http.StatusSeeOther)
}

func (h *Handler) handleMarkRead(w http.ResponseWriter, r *http.Request) {
	if err := h.picker.MarkRead(r.Context()); err != nil {
		h.log.Error("mark read", "err", err)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) handleSwap(w http.ResponseWriter, r *http.Request) {
	if err := h.picker.SwapPick(r.Context()); err != nil {
		h.log.Error("swap pick", "err", err)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) handleAnother(w http.ResponseWriter, r *http.Request) {
	if err := h.picker.ReadAnother(r.Context()); err != nil {
		h.log.Error("read another", "err", err)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) handleToggleTheme(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err == nil && id > 0 {
		if err := h.store.ToggleTheme(r.Context(), id); err != nil {
			h.log.Error("toggle theme", "id", id, "err", err)
		}
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (h *Handler) handleAddArticle(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/?err="+url.QueryEscape("Could not read form submission"), http.StatusSeeOther)
		return
	}
	themeID, _ := strconv.Atoi(r.FormValue("theme_id"))
	estMinutes, _ := strconv.Atoi(r.FormValue("est_minutes"))

	err := h.picker.AddArticle(r.Context(), domain.NewArticleInput{
		ThemeID:    themeID,
		Topic:      r.FormValue("topic"),
		Title:      r.FormValue("title"),
		URL:        r.FormValue("url"),
		SourceType: r.FormValue("source_type"),
		EstMinutes: estMinutes,
		Summary:    r.FormValue("summary"),
	})
	if errors.Is(err, domain.ErrInvalidInput) {
		http.Redirect(w, r, "/?err="+url.QueryEscape("Theme, topic, and a valid http/https URL are required"), http.StatusSeeOther)
		return
	}
	if errors.Is(err, domain.ErrDuplicateURL) {
		http.Redirect(w, r, "/?err="+url.QueryEscape("That URL is already in your library"), http.StatusSeeOther)
		return
	}
	if err != nil {
		h.log.Error("add article", "err", err)
		http.Redirect(w, r, "/?err="+url.QueryEscape("Could not save the article"), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func extractHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

func formatSourceLabel(sourceType string) string {
	switch strings.ToLower(strings.TrimSpace(sourceType)) {
	case "docs":
		return "Docs"
	case "blog":
		return "Blog"
	case "paper":
		return "Paper"
	case "video":
		return "Video"
	default:
		return strings.TrimSpace(sourceType)
	}
}
