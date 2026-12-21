package store

import (
	"fmt"
	"strings"
)

type FactoryFunc func(dbPath, replayDir string) (*Bundle, error)

var registry = map[string]FactoryFunc{}

func Register(mode string, fn FactoryFunc) {
	registry[strings.ToLower(mode)] = fn
}

func Open(mode, dbPath, replayDir string) (*Bundle, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		m = "standalone"
	}
	fn, ok := registry[m]
	if !ok {
		if m == "cloud" {
			return nil, fmt.Errorf("%w: MODE=cloud requires registering Postgres/ClickHouse/S3 adapters", ErrUnsupported)
		}
		return nil, fmt.Errorf("%w: unknown storage mode %q", ErrUnsupported, mode)
	}
	return fn(dbPath, replayDir)
}
