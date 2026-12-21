package web

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"daily-reader/internal/domain"
)

func TestRenderStates(t *testing.T) {
	h, err := NewHandler(nil, nil, slog.Default())
	if err != nil {
		t.Fatalf("NewHandler: %v", err)
	}

	themes := []domain.Theme{
		{ID: 1, Name: "Linux Memory, Storage & Diagnostics", Enabled: true},
		{ID: 2, Name: "Networking, DNS, HTTP & TLS", Enabled: false},
	}

	hm := buildHeatmap(domain.ActivitySummary{
		Days: []domain.DailyActivity{
			{Date: "2026-12-19", Count: 0},
			{Date: "2026-12-20", Count: 2},
			{Date: "2026-12-21", Count: 4},
		},
		Streak:        2,
		ActiveDays:    2,
		ReadsInWindow: 6,
		ReadsToday:    4,
	}, "2026-12-21")

	cases := []struct {
		name     string
		data     PageData
		contains []string
		excludes []string
	}{
		{
			name: "active pick",
			data: PageData{
				TodayDisplay: "Monday, Dec 21, 2026",
				HasPick:      true,
				Pick: domain.Article{
					ID:         1,
					ThemeName:  "Linux Memory, Storage & Diagnostics",
					Topic:      "Process Memory Maps & /proc",
					Title:      "Linux Kernel Docs: The /proc Filesystem",
					URL:        "https://docs.kernel.org/filesystems/proc.html",
					SourceType: "docs",
					EstMinutes: 18,
					Summary:    "Kernel reference for /proc/<PID>/maps, /proc/meminfo, and sysctl tunables.",
					Status:     domain.StatusUnread,
				},
				PickHost:          extractHost("https://www.brendangregg.com/usemethod.html"),
				SourceLabel:       formatSourceLabel("docs"),
				Prompts:           []string{"First prompt", "Second prompt"},
				Themes:            themes,
				EnabledThemeCount: 1,
				ReadCount:         12,
				TotalCount:        50,
				ProgressPct:       24,
				Heatmap:           hm,
			},
			contains: []string{
				"Dead Letter Digest",
				"width: 24%",
				"brendangregg.com",
				"01",
				"02",
				"1 / 2 active",
				`href="/open"`,
				"data-open-article",
				"Open article",
				"Swap pick",
				"Reading activity",
				"hm-l0",
				"hm-l2",
				"hm-l4 hm-today",
				"6 reads in the last 52 weeks",
				"Dec 21, 2026: 4 reads",
				"w-full h-auto",
			},
			excludes: []string{
				"Daily Tech Read",
				"Mark as read",
				"overflow-x-auto",
			},
		},
		{
			name: "done today with error",
			data: PageData{
				TodayDisplay:      "Monday, Dec 21, 2026",
				HasPick:           true,
				DoneToday:         true,
				ErrorMsg:          "That URL is already in your library",
				Pick:              domain.Article{Title: "Sample", URL: "https://example.com/article", EstMinutes: 5},
				Themes:            themes,
				EnabledThemeCount: 1,
				ReadCount:         13,
				TotalCount:        50,
				ProgressPct:       26,
				Heatmap:           hm,
			},
			contains: []string{
				"Done for today",
				"Read another",
				`href="https://example.com/article"`,
				"That URL is already in your library",
				"width: 26%",
			},
			excludes: []string{
				"data-open-article",
			},
		},
		{
			name: "empty state",
			data: PageData{
				TodayDisplay:      "Monday, Dec 21, 2026",
				HasPick:           false,
				Themes:            themes,
				EnabledThemeCount: 1,
				ReadCount:         50,
				TotalCount:        50,
				ProgressPct:       100,
				Heatmap:           hm,
			},
			contains: []string{
				"No unread articles in active themes",
				"width: 100%",
				"Reading activity",
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := h.tmpl.Execute(&buf, tc.data); err != nil {
				t.Fatalf("execute: %v", err)
			}
			html := buf.String()
			if strings.Contains(html, "ZgotmplZ") {
				t.Fatalf("template output contains ZgotmplZ escaping sentinel")
			}
			for _, want := range tc.contains {
				if !strings.Contains(html, want) {
					t.Errorf("expected output to contain %q", want)
				}
			}
			for _, forbid := range tc.excludes {
				if strings.Contains(html, forbid) {
					t.Errorf("did not expect output to contain %q", forbid)
				}
			}
		})
	}
}
