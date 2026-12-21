package seed

import (
	_ "embed"
	"encoding/json"

	"daily-reader/internal/domain"
)

//go:embed seed.json
var rawSeed []byte

type fileSchema struct {
	Themes []domain.SeedTheme `json:"themes"`
}

func Load() ([]domain.SeedTheme, error) {
	var f fileSchema
	if err := json.Unmarshal(rawSeed, &f); err != nil {
		return nil, err
	}
	return f.Themes, nil
}
