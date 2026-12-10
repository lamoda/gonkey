package clickhouse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/internal/yamlcompat"
)

// Execer executes ClickHouse commands. clickhouse.Conn implements it.
type Execer interface {
	Exec(ctx context.Context, query string, args ...any) error
}

type loader struct {
	ctx      context.Context
	db       Execer
	location string
	debug    bool
}

type fixture struct {
	Inherits []string
	Tables   yamlcompat.MapSlice
}

type tableFixture struct {
	table string
	rows  string
}

// NewLoader loads ClickHouse fixtures and truncates each listed table before inserting rows.
func NewLoader(ctx context.Context, db Execer, location string, debug bool) fixtures.Loader {
	return &loader{ctx: ctx, db: db, location: location, debug: debug}
}

func (l *loader) Load(names []string) error {
	var tables []tableFixture
	seen := make(map[string]bool)
	for _, name := range names {
		if err := l.loadFile(name, seen, &tables); err != nil {
			return err
		}
	}

	truncated := make(map[string]bool, len(tables))
	for _, table := range tables {
		if truncated[table.table] {
			continue
		}
		if err := l.exec("TRUNCATE TABLE "+table.table+" SYNC", table.table); err != nil {
			return err
		}
		truncated[table.table] = true
	}

	for _, table := range tables {
		if table.rows == "" {
			continue
		}
		query := "INSERT INTO " + table.table +
			" SETTINGS async_insert = 0, input_format_defaults_for_omitted_fields = 1 FORMAT JSONEachRow\n"
		if err := l.exec(query+table.rows, table.table); err != nil {
			return err
		}
	}

	return nil
}

func (l *loader) loadFile(name string, seen map[string]bool, tables *[]tableFixture) error {
	file, data, err := readFixture(l.location, name)
	if err != nil {
		return fmt.Errorf("read ClickHouse fixture %q: %w", name, err)
	}
	if seen[file] {
		return nil
	}
	seen[file] = true
	if l.debug {
		fmt.Println("Loading", file)
	}

	var content fixture
	if err := yamlcompat.Unmarshal(data, &content); err != nil {
		return fmt.Errorf("parse ClickHouse fixture %q: %w", file, err)
	}
	for _, inherit := range content.Inherits {
		if err := l.loadFile(inherit, seen, tables); err != nil {
			return fmt.Errorf("load inherited fixture from %q: %w", file, err)
		}
	}
	for _, entry := range content.Tables {
		table, err := encodeTable(entry)
		if err != nil {
			return fmt.Errorf("parse ClickHouse fixture %q: %w", file, err)
		}
		*tables = append(*tables, table)
	}

	return nil
}

func readFixture(location, name string) (path string, data []byte, err error) {
	for _, suffix := range []string{"", ".yml", ".yaml"} {
		file := filepath.Join(location, name+suffix)
		data, err := os.ReadFile(file)
		if !errors.Is(err, os.ErrNotExist) {
			return file, data, err
		}
	}

	return "", nil, os.ErrNotExist
}

func encodeTable(entry yamlcompat.MapItem) (tableFixture, error) {
	name, ok := entry.Key.(string)
	if !ok {
		return tableFixture{}, fmt.Errorf("expected a table name, got %v", entry.Key)
	}
	table, err := quoteTable(name)
	if err != nil {
		return tableFixture{}, err
	}
	rows, ok := entry.Value.([]any)
	if !ok {
		return tableFixture{}, fmt.Errorf("expected a row list for table %q", name)
	}

	var data strings.Builder
	encode := json.NewEncoder(&data)
	for i, value := range rows {
		row, ok := yamlcompat.Normalize(value).(map[string]any)
		if !ok {
			return tableFixture{}, fmt.Errorf("expected an object for row %d of table %q", i+1, name)
		}
		if err := encode.Encode(row); err != nil {
			return tableFixture{}, fmt.Errorf("encode row %d of table %q: %w", i+1, name, err)
		}
	}

	return tableFixture{table: table, rows: data.String()}, nil
}

func quoteTable(name string) (string, error) {
	parts := strings.Split(name, ".")
	if len(parts) > 2 {
		return "", fmt.Errorf("invalid ClickHouse table name %q: expected table or database.table", name)
	}
	for i, part := range parts {
		if part == "" {
			return "", fmt.Errorf("invalid ClickHouse table name %q: empty identifier", name)
		}
		part = strings.ReplaceAll(part, `\`, `\\`)
		part = strings.ReplaceAll(part, "`", "\\`")
		parts[i] = "`" + part + "`"
	}

	return strings.Join(parts, "."), nil
}

func (l *loader) exec(query, table string) error {
	if l.debug {
		fmt.Println("Issuing SQL:", query)
	}
	if err := l.db.Exec(l.ctx, query); err != nil {
		return fmt.Errorf("load ClickHouse table %s: %w", table, err)
	}

	return nil
}
