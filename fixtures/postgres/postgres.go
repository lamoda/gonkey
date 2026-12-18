package postgres

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/lamoda/gonkey/v2/internal/fixtureengine"
	"github.com/lamoda/gonkey/v2/variables"
)

type LoaderPostgres struct {
	begin           func() (Transaction, error)
	location        string
	debug           bool
	resetWithDelete bool
}

type tableName struct {
	name   string
	schema string
}

func newTableName(source string) tableName {
	parts := strings.SplitN(source, ".", 2)
	switch {
	case len(parts) == 1:
		parts = append(parts, parts[0])

		fallthrough
	case parts[0] == "":
		parts[0] = "public"
	}
	lt := tableName{schema: parts[0], name: parts[1]}

	return lt
}

func (t tableName) getFullName() string {
	return quoteIdentifier(t.schema) + "." + quoteIdentifier(t.name)
}

func quoteIdentifier(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}

// Option configures optional LoaderPostgres behaviour.
type Option func(*LoaderPostgres)

// WithDeleteReset makes the loader clear tables with DELETE FROM under
// session_replication_role = replica instead of TRUNCATE ... CASCADE.
//
// For the small, mostly-empty tables typical of fixtures this avoids the
// relfilenode churn and ACCESS EXCLUSIVE locks of TRUNCATE and can be
// noticeably faster. It requires the connection role to be allowed to set
// session_replication_role (superuser or a role with bypassrls) and is meant
// for ephemeral test databases. Sequences are not reset here — fixtures use
// explicit ids and fixSequences realigns sequences after load.
func WithDeleteReset() Option {
	return func(l *LoaderPostgres) {
		l.resetWithDelete = true
	}
}

func (f *LoaderPostgres) Load(names []string) error {
	return f.LoadWithVariables(names, variables.New())
}

func (f *LoaderPostgres) LoadWithVariables(names []string, vars *variables.Variables) error {
	plan, err := fixtureengine.Prepare(f.location, names, vars)
	if err != nil {
		return err
	}
	if len(plan.Tables) == 0 {
		return plan.Run(nil)
	}
	tx, err := f.begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := f.truncateTables(tx, plan.Tables...); err != nil {
		return err
	}
	if err := plan.Run(func(name string, rows []fixtureengine.Record) ([]fixtureengine.Row, error) {
		return f.insert(tx, newTableName(name), rows)
	}); err != nil {
		return err
	}
	if err := f.fixSequences(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	plan.Publish(vars)

	return nil
}

// truncateTables truncates table.
func (f *LoaderPostgres) truncateTables(tx Transaction, tables ...string) error {
	set := make(map[string]struct{})
	tablesToTruncate := make([]string, 0, len(tables))
	for _, t := range tables {
		tableName := newTableName(t).getFullName()
		if _, ok := set[tableName]; ok {
			// already truncated
			continue
		}

		tablesToTruncate = append(tablesToTruncate, tableName)
		set[tableName] = struct{}{}
	}

	if f.resetWithDelete {
		return f.deleteTables(tx, tablesToTruncate)
	}

	query := fmt.Sprintf("TRUNCATE TABLE %s CASCADE", strings.Join(tablesToTruncate, ","))
	if f.debug {
		fmt.Println("Issuing SQL:", query)
	}
	err := tx.Exec(query)
	if err != nil {
		return err
	}

	return nil
}

// deleteTables clears the given tables with DELETE FROM instead of TRUNCATE.
// session_replication_role = replica (scoped to the transaction) disables FK
// triggers so tables can be cleared in any order without CASCADE; the role is
// then restored so the subsequent inserts still enforce foreign keys.
func (f *LoaderPostgres) deleteTables(tx Transaction, tables []string) error {
	if err := tx.Exec("SET LOCAL session_replication_role = replica"); err != nil {
		return err
	}

	for _, table := range tables {
		query := "DELETE FROM " + table
		if f.debug {
			fmt.Println("Issuing SQL:", query)
		}
		if err := tx.Exec(query); err != nil {
			return err
		}
	}

	return tx.Exec("SET LOCAL session_replication_role = DEFAULT")
}

type parameterQuery interface {
	QueryArgs(string, ...any) (Rows, error)
}

func (f *LoaderPostgres) insert(tx Transaction, t tableName, rows []fixtureengine.Record) ([]fixtureengine.Row, error) {
	if len(rows) > 1 && onlyDefaults(rows) {
		var out []fixtureengine.Row
		for _, r := range rows {
			result, err := f.insert(tx, t, []fixtureengine.Record{r})
			if err != nil {
				return nil, err
			}
			out = append(out, result...)
		}

		return out, nil
	}
	binder, bind := tx.(parameterQuery)
	var args []any
	query, err := buildInsertQuery(t, rows, bind, &args)
	if err != nil {
		return nil, err
	}
	if f.debug && bind {
		fmt.Println("Issuing SQL:", query)
	}
	var result Rows
	if bind {
		result, err = binder.QueryArgs(query, args...)
	} else {
		result, err = tx.Query(query)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = result.Close() }()
	var out []fixtureengine.Row
	for result.Next() {
		var values fixtureengine.Row
		if i := len(out); i < len(rows) && rows[i].Name != "" {
			var data string
			if err := result.Scan(&data); err != nil {
				return nil, err
			}
			decoder := json.NewDecoder(strings.NewReader(data))
			decoder.UseNumber()
			if err := decoder.Decode(&values); err != nil {
				return nil, err
			}
		}
		out = append(out, values)
	}

	return out, result.Err()
}

func onlyDefaults(rows []fixtureengine.Record) bool {
	return !slices.ContainsFunc(rows, func(r fixtureengine.Record) bool { return len(r.Values) > 0 })
}

func (f *LoaderPostgres) fixSequences(tx Transaction) error {
	query := `
DO $$
DECLARE
    r record;
BEGIN
    FOR r IN (
        SELECT 'SELECT SETVAL(' || quote_literal(quote_ident(seq_ns.nspname) || '.' || quote_ident(seq.relname))
            || ', COALESCE(MAX(' || quote_ident(col.attname) || '), 1) ) FROM '
            || quote_ident(tbl_ns.nspname) || '.' || quote_ident(tbl.relname) AS q
        FROM pg_class seq
            JOIN pg_namespace seq_ns ON (seq.relnamespace = seq_ns.oid)
            JOIN pg_depend dep ON (dep.objid = seq.oid)
            JOIN pg_class tbl ON (dep.refobjid = tbl.oid)
            JOIN pg_namespace tbl_ns ON (tbl.relnamespace = tbl_ns.oid)
            JOIN pg_attribute col ON (col.attrelid = tbl.oid AND dep.refobjsubid = col.attnum)
        WHERE
            seq.relkind = 'S'
        ORDER BY seq.relname
    ) LOOP
        EXECUTE r.q;
    END LOOP;
END$$
`
	if f.debug {
		fmt.Println("Issuing SQL:", query)
	}

	return tx.Exec(query)
}

// buildInsertQuery builds SQL query for data insertion
// based on values read from yaml.
func buildInsertQuery(t tableName, rows []fixtureengine.Record, bind bool, args *[]any) (string, error) {
	// first pass, collecting all the fields
	var fields []string
	fieldPresence := make(map[string]bool)
	for _, row := range rows {
		for name := range row.Values {
			if _, ok := fieldPresence[name]; !ok {
				fieldPresence[name] = true
				fields = append(fields, name)
			}
		}
	}
	sort.Strings(fields)

	if len(fields) == 0 {
		return fmt.Sprintf("INSERT INTO %s AS row DEFAULT VALUES RETURNING row_to_json(row)", t.getFullName()), nil
	}
	// second pass, collecting values
	dbValues := make([]string, len(rows))
	for i, row := range rows {
		dbValuesRow := make([]string, len(fields))
		for k, name := range fields {
			value, present := row.Values[name]
			if !present {
				dbValuesRow[k] = "default" // default is a PostgreSQL keyword

				continue
			}

			if eval, ok := value.(fixtureengine.Eval); ok {
				dbValuesRow[k] = "(" + string(eval) + ")"
				continue
			}
			if bind {
				var arg any
				if value != nil {
					arg = variables.Text(value)
				}
				*args = append(*args, arg)
				dbValuesRow[k] = "$" + strconv.Itoa(len(*args))

				continue
			}
			dbValue, err := toDbValue(value)
			if err != nil {
				return "", fmt.Errorf("unable to process %s value (row %d of %s): %s", name, i, t.getFullName(), err.Error())
			}
			dbValuesRow[k] = dbValue
		}
		dbValues[i] = "(" + strings.Join(dbValuesRow, ", ") + ")"
	}
	// quote fields
	for i, field := range fields {
		fields[i] = quoteIdentifier(field)
	}

	query := "INSERT INTO %s AS row (%s) VALUES %s RETURNING row_to_json(row)"

	return fmt.Sprintf(query, t.getFullName(), strings.Join(fields, ", "), strings.Join(dbValues, ", ")), nil
}

// toDbValue prepares value to be passed in SQL query
// with respect to its type and converts it to string.
func toDbValue(value any) (string, error) {
	if value == nil {
		return "NULL", nil
	}
	if value, ok := value.(string); ok {
		return quoteLiteral(value), nil
	}
	if value, ok := value.(int); ok {
		return strconv.Itoa(value), nil
	}
	if value, ok := value.(uint64); ok {
		return strconv.FormatUint(value, 10), nil
	}
	if value, ok := value.(float64); ok {
		return strconv.FormatFloat(value, 'g', -1, 64), nil
	}
	if value, ok := value.(bool); ok {
		return strconv.FormatBool(value), nil
	}
	// the value is either slice or map, so insert it as JSON string
	// fixme: marshaller doesn't know how to encode map[interface{}]interface{}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}

	return quoteLiteral(string(encoded)), nil
}

// quoteLiteral properly escapes string to be safely
// passed as a value in SQL query.
func quoteLiteral(s string) string {
	var p string
	if strings.Contains(s, `\`) {
		p = "E"
	}
	s = strings.ReplaceAll(s, `'`, `''`)
	s = strings.ReplaceAll(s, `\`, `\\`)

	return p + `'` + s + `'`
}
