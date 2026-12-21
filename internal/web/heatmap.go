package web

import (
	"fmt"
	"time"

	"daily-reader/internal/domain"
)

type HeatmapCell struct {
	X       int
	Y       int
	Level   int
	IsToday bool
	Title   string
}

type HeatmapMonth struct {
	X     int
	Label string
}

type HeatmapView struct {
	Width         int
	Height        int
	CellSize      int
	DayLabelY     [3]int // Mon, Wed, Fri baseline Y positions
	Cells         []HeatmapCell
	Months        []HeatmapMonth
	Streak        int
	ActiveDays    int
	ReadsInWindow int
	ReadsToday    int
}

func buildHeatmap(summary domain.ActivitySummary, todayKey string) HeatmapView {
	const (
		cellSize = 9
		gap      = 2
		pitch    = cellSize + gap
		leftPad  = 24
		topPad   = 16
	)

	if len(summary.Days) == 0 {
		return HeatmapView{
			Width:    leftPad + 2,
			Height:   topPad + 7*pitch,
			CellSize: cellSize,
		}
	}

	view := HeatmapView{
		CellSize: cellSize,
		DayLabelY: [3]int{
			topPad + 1*pitch + 7, // Mon (row 1)
			topPad + 3*pitch + 7, // Wed (row 3)
			topPad + 5*pitch + 7, // Fri (row 5)
		},
		Cells:         make([]HeatmapCell, 0, len(summary.Days)),
		Streak:        summary.Streak,
		ActiveDays:    summary.ActiveDays,
		ReadsInWindow: summary.ReadsInWindow,
		ReadsToday:    summary.ReadsToday,
	}

	lastCol := 0
	lastMonthCol := -4
	prevMonth := time.Month(0)

	for i, d := range summary.Days {
		col := i / 7
		row := i % 7
		if col > lastCol {
			lastCol = col
		}

		x := leftPad + col*pitch
		y := topPad + row*pitch

		parsed, err := time.Parse("2006-01-02", d.Date)
		labelDate := d.Date
		if err == nil {
			labelDate = parsed.Format("Jan 2, 2006")
			if parsed.Month() != prevMonth && (prevMonth == 0 || parsed.Day() <= 7) {
				if col-lastMonthCol >= 3 {
					view.Months = append(view.Months, HeatmapMonth{
						X:     x,
						Label: parsed.Format("Jan"),
					})
					lastMonthCol = col
				}
				prevMonth = parsed.Month()
			}
		}

		title := fmt.Sprintf("%s: no reads", labelDate)
		if d.Count == 1 {
			title = fmt.Sprintf("%s: 1 read", labelDate)
		} else if d.Count > 1 {
			title = fmt.Sprintf("%s: %d reads", labelDate, d.Count)
		}

		view.Cells = append(view.Cells, HeatmapCell{
			X:       x,
			Y:       y,
			Level:   activityLevel(d.Count),
			IsToday: d.Date == todayKey,
			Title:   title,
		})
	}

	view.Width = leftPad + (lastCol+1)*pitch - gap + 2
	view.Height = topPad + 7*pitch - gap + 2
	return view
}

func activityLevel(count int) int {
	switch {
	case count <= 0:
		return 0
	case count == 1:
		return 1
	case count == 2:
		return 2
	case count == 3:
		return 3
	default:
		return 4
	}
}
