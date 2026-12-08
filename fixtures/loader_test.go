package fixtures_test

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"strings"
	"testing"

	"gopkg.in/DATA-DOG/go-sqlmock.v1"

	"github.com/lamoda/gonkey/v2/fixtures"
	"github.com/lamoda/gonkey/v2/fixtures/multidb"
	"github.com/lamoda/gonkey/v2/fixtures/postgres"
	"github.com/lamoda/gonkey/v2/models"
)

const fixtureDir = "testdata"

func TestMySQLBuildInsertValues(t *testing.T) {
	db, mock := newMockDB(t)

	loader := fixtures.NewLoader(&fixtures.Config{
		DB:       db,
		DbType:   fixtures.Mysql,
		Location: fixtureDir,
	})

	mock.ExpectBegin()
	mock.ExpectExec("^TRUNCATE TABLE `table`$").WillReturnResult(sqlmock.NewResult(0, 0))
	expectMySQLInsert(t, mock, "table", []string{"field1", "field2"}, "\\('value1', 1\\)", []string{"value1", "1"})
	expectMySQLInsert(t, mock, "table", []string{"field1", "field2", "field3"}, "\\('value2', 2, 2.5699477736545666\\)", []string{"value2", "2", "2.5699477736545666"})
	expectMySQLInsert(t, mock, "table", []string{"field1", "field4", "field5"}, `\('"', false, NULL\)`, []string{`"`, "false", "NULL"})
	expectMySQLInsert(t, mock, "table", []string{"field1", "field5"}, `\('''', '\[1,"2"\]'\)`, []string{"'", `[1,"2"]`})
	mock.ExpectCommit()
	loadAndCheck(t, loader, mock, []string{"sql"})
}

func TestMySQLResolvesReferences(t *testing.T) {
	db, mock := newMockDB(t)
	loader := fixtures.NewLoader(&fixtures.Config{DB: db, DbType: fixtures.Mysql, Location: fixtureDir})
	mock.ExpectBegin()
	for _, table := range []string{"table1", "table2", "table3"} {
		mock.ExpectExec("^TRUNCATE TABLE `" + table + "`$").WillReturnResult(sqlmock.NewResult(0, 0))
	}
	expectMySQLInsert(t, mock, "table1", []string{"f1", "f2"}, "\\('value1', 'value2'\\)", []string{"value1", "value2"})
	expectMySQLInsert(t, mock, "table2", []string{"f1", "f2"}, "\\('value2', 'value1'\\)", []string{"value2", "value1"})
	expectMySQLInsert(t, mock, "table3", []string{"f1", "f2"}, "\\('value1', 'value2'\\)", []string{"value1", "value2"})
	mock.ExpectCommit()
	loadAndCheck(t, loader, mock, []string{"sql_refs"})
}

func TestMySQLExtendsRows(t *testing.T) {
	db, mock := newMockDB(t)
	loader := fixtures.NewLoader(&fixtures.Config{DB: db, DbType: fixtures.Mysql, Location: fixtureDir})
	mock.ExpectBegin()
	for _, table := range []string{"table1", "table2", "table3"} {
		mock.ExpectExec("^TRUNCATE TABLE `" + table + "`$").WillReturnResult(sqlmock.NewResult(0, 0))
	}
	expectMySQLInsert(t, mock, "table1", []string{"f1", "f2"}, "\\('value1', 'value2'\\)", []string{"value1", "value2"})
	expectMySQLInsert(t, mock, "table2", []string{"f1", "f2", "f3"}, "\\('value1 overwritten', 'value2', \\(\"1\" \\|\\| \"2\" \\|\\| 3 \\+ 5\\)\\)", []string{"value1 overwritten", "value2", "1"})
	expectMySQLInsert(t, mock, "table3", []string{"f1", "f2", "f3"}, "\\('value1 overwritten', 'value2', \\(\"1\" \\|\\| \"2\" \\|\\| 3 \\+ 5\\)\\)", []string{"value1 overwritten", "value2", "1"})
	expectMySQLInsert(t, mock, "table3", []string{"f1", "f2"}, "\\('tplVal1', 'tplVal2'\\)", []string{"tplVal1", "tplVal2"})
	mock.ExpectCommit()
	loadAndCheck(t, loader, mock, []string{"sql_extend"})
}

func TestPostgresBuildInsertValues(t *testing.T) {
	db, mock := newMockDB(t)
	loader := fixtures.NewLoader(&fixtures.Config{DB: db, DbType: fixtures.Postgres, Location: fixtureDir})
	mock.ExpectBegin()
	mock.ExpectExec(`^TRUNCATE TABLE "public"\."table" CASCADE$`).WillReturnResult(sqlmock.NewResult(0, 0))
	query := `^INSERT INTO "public"\."table" AS row \("field1", "field2", "field3", "field4", "field5"\) VALUES ` +
		`\('value1', 1, default, default, default\), ` +
		`\('value2', 2, 2\.5699477736545666, default, default\), ` +
		`\('"', default, default, false, NULL\), ` +
		`\('''', default, default, default, '\[1,"2"\]'\) RETURNING row_to_json\(row\)$`
	mock.ExpectQuery(query).WillReturnRows(sqlmock.NewRows([]string{"json"}).
		AddRow(`{"field1":"value1","field2":1}`).
		AddRow(`{"field1":"value2","field2":2,"field3":2.5699477736545666}`).
		AddRow(`{"field1":"\"","field4":false,"field5":null}`).
		AddRow(`{"field1":"'","field5":"[1,\"2\"]"}`))
	mock.ExpectExec("^DO").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	loadAndCheck(t, loader, mock, []string{"sql"})
}

func TestPostgresResolvesSchemas(t *testing.T) {
	db, mock := newMockDB(t)
	loader := fixtures.NewLoader(&fixtures.Config{DB: db, DbType: fixtures.Postgres, Location: fixtureDir})
	mock.ExpectBegin()
	mock.ExpectExec(`^TRUNCATE TABLE "schema1"\."table1","schema2"\."table2","public"\."table3" CASCADE$`).WillReturnResult(sqlmock.NewResult(0, 0))
	for _, entry := range []struct{ table, values, result string }{
		{`"schema1"\."table1"`, `\('value1', 'value2'\)`, `{"f1":"value1","f2":"value2"}`},
		{`"schema2"\."table2"`, `\('value3', 'value4'\)`, `{"f1":"value3","f2":"value4"}`},
		{`"public"\."table3"`, `\('value5', 'value6'\)`, `{"f1":"value5","f2":"value6"}`},
	} {
		q := `^INSERT INTO ` + entry.table + ` AS row \("f1", "f2"\) VALUES ` + entry.values + ` RETURNING row_to_json\(row\)$`
		mock.ExpectQuery(q).WillReturnRows(sqlmock.NewRows([]string{"json"}).AddRow(entry.result))
	}
	mock.ExpectExec("^DO").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	loadAndCheck(t, loader, mock, []string{"sql_schema"})
}

func TestPostgresResolvesReferences(t *testing.T) {
	db, mock := newMockDB(t)
	loader := fixtures.NewLoader(&fixtures.Config{DB: db, DbType: fixtures.Postgres, Location: fixtureDir})
	mock.ExpectBegin()
	mock.ExpectExec(`^TRUNCATE TABLE "public"\."table1","public"\."table2","public"\."table3" CASCADE$`).WillReturnResult(sqlmock.NewResult(0, 0))
	expectPostgresReferenceInserts(mock)
	mock.ExpectExec("^DO").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	loadAndCheck(t, loader, mock, []string{"sql_refs"})
}

func TestPostgresDeleteReset(t *testing.T) {
	db, mock := newMockDB(t)
	loader := postgres.New(db, fixtureDir, false, postgres.WithDeleteReset())
	mock.ExpectBegin()
	mock.ExpectExec("^SET LOCAL session_replication_role = replica$").WillReturnResult(sqlmock.NewResult(0, 0))
	for _, table := range []string{"table1", "table2", "table3"} {
		mock.ExpectExec(`^DELETE FROM "public"\."` + table + `"$`).WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectExec("^SET LOCAL session_replication_role = DEFAULT$").WillReturnResult(sqlmock.NewResult(0, 0))
	expectPostgresReferenceInserts(mock)
	mock.ExpectExec("^DO").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	loadAndCheck(t, loader, mock, []string{"sql_refs"})
}

func TestPostgresExtendsRows(t *testing.T) {
	db, mock := newMockDB(t)
	loader := fixtures.NewLoader(&fixtures.Config{DB: db, DbType: fixtures.Postgres, Location: fixtureDir})
	mock.ExpectBegin()
	mock.ExpectExec(`^TRUNCATE TABLE "public"\."table1","public"\."table2","public"\."table3" CASCADE$`).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`^INSERT INTO "public"\."table1" AS row \("f1", "f2"\) VALUES \('value1', 'value2'\) RETURNING row_to_json\(row\)$`).WillReturnRows(pgRows(`{"f1":"value1","f2":"value2"}`))
	mock.ExpectQuery(`^INSERT INTO "public"\."table2" AS row \("f1", "f2", "f3"\) VALUES \('value1 overwritten', 'value2', \("1" \|\| "2" \|\| 3 \+ 5\)\) RETURNING row_to_json\(row\)$`).WillReturnRows(pgRows(`{"f1":"value1 overwritten","f2":"value2","f3":"value3"}`))
	mock.ExpectQuery(`^INSERT INTO "public"\."table3" AS row \("f1", "f2", "f3"\) VALUES \('value1 overwritten', 'value2', \("1" \|\| "2" \|\| 3 \+ 5\)\), \('tplVal1', 'tplVal2', default\) RETURNING row_to_json\(row\)$`).WillReturnRows(pgRows(`{"f1":"value1 overwritten","f2":"value2","f3":"value3"}`, `{"f1":"tplValue1","f2":"tplValue2","f3":null}`))
	mock.ExpectExec("^DO").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectCommit()
	loadAndCheck(t, loader, mock, []string{"sql_extend"})
}

func TestMultiDBLoader(t *testing.T) {
	mysqlDB, mysqlMock := newMockDB(t)
	pgDB, pgMock := newMockDB(t)
	mysqlMock.ExpectBegin()
	mysqlMock.ExpectExec("^TRUNCATE TABLE `table1`$").WillReturnResult(sqlmock.NewResult(0, 0))
	expectMySQLInsert(t, mysqlMock, "table1", []string{"field1", "field2"}, "\\('value1', 2\\)", []string{"value1", "2"})
	mysqlMock.ExpectCommit()
	pgMock.ExpectBegin()
	pgMock.ExpectExec(`^TRUNCATE TABLE "public"\."table2" CASCADE$`).WillReturnResult(sqlmock.NewResult(0, 0))
	pgMock.ExpectQuery(`^INSERT INTO "public"\."table2" AS row \("field3", "field4"\) VALUES \('value3', 4\) RETURNING row_to_json\(row\)$`).WillReturnRows(pgRows(`{"f1":"value1","f2":"value2"}`))
	pgMock.ExpectExec("^DO").WillReturnResult(sqlmock.NewResult(0, 0))
	pgMock.ExpectCommit()
	loader := multidb.New(map[string]fixtures.Loader{
		"mysql": fixtures.NewLoader(&fixtures.Config{DB: mysqlDB, DbType: fixtures.Mysql, Location: fixtureDir}),
		"pg":    fixtures.NewLoader(&fixtures.Config{DB: pgDB, DbType: fixtures.Postgres, Location: fixtureDir}),
	})
	err := loader.Load(models.FixturesMultiDb{
		{DbName: "mysql", Files: []string{"simple1"}},
		{DbName: "pg", Files: []string{"simple2"}},
	})
	if err != nil {
		t.Fatalf("load fixtures: %v", err)
	}
	checkExpectations(t, mysqlMock)
	checkExpectations(t, pgMock)
}

// Helpers.
func newMockDB(t *testing.T) (*sql.DB, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("create sqlmock DB: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return db, mock
}

func loadAndCheck(t *testing.T, loader fixtures.Loader, mock sqlmock.Sqlmock, names []string) {
	t.Helper()
	if err := loader.Load(names); err != nil {
		t.Fatalf("load fixtures: %v", err)
	}
	checkExpectations(t, mock)
}

func checkExpectations(t *testing.T, mock sqlmock.Sqlmock) {
	t.Helper()
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func expectMySQLInsert(t *testing.T, mock sqlmock.Sqlmock, table string, fields []string, valuesPattern string, values []string) {
	t.Helper()
	ids := nextID
	nextID++
	quoted := make([]string, len(fields))
	for i, field := range fields {
		quoted[i] = "`" + field + "`"
	}
	mock.ExpectExec(fmt.Sprintf("^INSERT INTO `%s` \\(%s\\) VALUES %s$", table, strings.Join(quoted, ", "), valuesPattern)).WillReturnResult(sqlmock.NewResult(ids, 1))
	if values == nil {
		return
	}
	row := make([]driver.Value, len(values))
	for i, value := range values {
		row[i] = value
	}
	mock.ExpectQuery(fmt.Sprintf("^SELECT \\* FROM `%s` WHERE `id` = \\?$", table)).WithArgs(ids).WillReturnRows(sqlmock.NewRows(fields).AddRow(row...))
}

var nextID int64 = 1

func pgRows(values ...string) *sqlmock.Rows {
	rows := sqlmock.NewRows([]string{"json"})
	for _, value := range values {
		rows.AddRow(value)
	}

	return rows
}

func expectPostgresReferenceInserts(mock sqlmock.Sqlmock) {
	queries := []string{
		`^INSERT INTO "public"\."table1" AS row \("f1", "f2"\) VALUES \('value1', 'value2'\) RETURNING row_to_json\(row\)$`,
		`^INSERT INTO "public"\."table2" AS row \("f1", "f2"\) VALUES \('value2', 'value1'\) RETURNING row_to_json\(row\)$`,
		`^INSERT INTO "public"\."table3" AS row \("f1", "f2"\) VALUES \('value1', 'value2'\) RETURNING row_to_json\(row\)$`,
	}
	results := []string{
		`{"f1":"value1","f2":"value2"}`,
		`{"f1":"value2","f2":"value1"}`,
		`{"f1":"value1","f2":"value2"}`,
	}
	for i, query := range queries {
		mock.ExpectQuery(query).WillReturnRows(pgRows(results[i]))
	}
}
