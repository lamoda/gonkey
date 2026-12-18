package response_db

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

func queryMySQLRows(ctx context.Context, query string, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	columns, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}

	values := make([]any, len(columns))
	dest := make([]any, len(columns))
	for i := range values {
		dest[i] = &values[i]
	}
	row := make(map[string]any, len(columns))
	var response []string
	for rows.Next() {
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		for i, column := range columns {
			row[column.Name()] = mysqlJSONValue(values[i], column.DatabaseTypeName())
		}
		data, err := json.Marshal(row)
		if err != nil {
			return nil, err
		}
		response = append(response, string(data))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return response, nil
}

func mysqlJSONValue(value any, dbType string) any {
	var text string
	switch v := value.(type) {
	case []byte:
		text = string(v)
	case string:
		text = v
	default:
		return value
	}

	// MySQL drivers can return text, numbers and JSON as bytes.
	switch strings.TrimPrefix(dbType, "UNSIGNED ") {
	case "JSON":
		return json.RawMessage(text)
	case "TINYINT", "SMALLINT", "MEDIUMINT", "INT", "BIGINT", "YEAR", "FLOAT", "DOUBLE", "DECIMAL":
		return json.Number(text)
	case "BINARY", "VARBINARY", "TINYBLOB", "BLOB", "MEDIUMBLOB", "LONGBLOB", "BIT", "GEOMETRY":
		return value
	default:
		return text
	}
}
