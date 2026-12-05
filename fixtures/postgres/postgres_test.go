package postgres

import (
	"database/sql"
	"os"
	"testing"

	"gopkg.in/DATA-DOG/go-sqlmock.v1"

	"github.com/lamoda/gonkey/v2/internal/testutils"
)

func TestBuildInsertQuery(t *testing.T) {
	yml, err := os.ReadFile("../testdata/sql.yaml")
	testutils.Require(t).NoError(err)

	expected := "INSERT INTO \"public\".\"table\" AS row (\"field1\", \"field2\", \"field3\", \"field4\", \"field5\") VALUES " +
		"('value1', 1, default, default, default), " +
		"('value2', 2, 2.5699477736545666, default, default), " +
		"('\"', default, default, false, NULL), " +
		"('''', default, default, default, '[1,\"2\"]') " +
		"RETURNING row_to_json(row)"

	ctx := loadContext{
		refsDefinition: make(map[string]row),
		refsInserted:   make(map[string]row),
	}

	l := New(&sql.DB{}, "", false)
	err = l.loadYml(yml, &ctx)
	testutils.Require(t).NoError(err)

	query, err := l.buildInsertQuery(&ctx, newTableName("table"), ctx.tables[0].rows)
	testutils.Require(t).NoError(err)

	testutils.Require(t).Equal(expected, query)
}

func TestLoadTablesShouldResolveSchema(t *testing.T) {
	yml, err := os.ReadFile("../testdata/sql_schema.yaml")
	testutils.Require(t).NoError(err)

	db, mock, err := sqlmock.New()
	testutils.Require(t).NoError(err)
	defer func() { _ = db.Close() }()

	ctx := loadContext{
		refsDefinition: make(map[string]row),
		refsInserted:   make(map[string]row),
	}

	l := New(db, "", true)

	err = l.loadYml(yml, &ctx)
	testutils.Require(t).NoError(err)

	mock.ExpectBegin()

	mock.ExpectExec("^TRUNCATE TABLE \"schema1\".\"table1\",\"schema2\".\"table2\",\"public\".\"table3\" CASCADE$").
		WillReturnResult(sqlmock.NewResult(0, 0))

	q := `^INSERT INTO "schema1"."table1" AS row \("f1", "f2"\) VALUES ` +
		`\('value1', 'value2'\) ` +
		`RETURNING row_to_json\(row\)$`

	mock.ExpectQuery(q).
		WillReturnRows(
			sqlmock.NewRows([]string{"json"}).
				AddRow("{\"f1\":\"value1\",\"f2\":\"value2\"}"),
		)

	q = `^INSERT INTO "schema2"."table2" AS row \("f1", "f2"\) VALUES ` +
		`\('value3', 'value4'\) ` +
		`RETURNING row_to_json\(row\)$`

	mock.ExpectQuery(q).
		WillReturnRows(
			sqlmock.NewRows([]string{"json"}).
				AddRow("{\"f1\":\"value3\",\"f2\":\"value4\"}"),
		)

	q = `^INSERT INTO "public"."table3" AS row \("f1", "f2"\) VALUES ` +
		`\('value5', 'value6'\) ` +
		`RETURNING row_to_json\(row\)$`

	mock.ExpectQuery(q).
		WillReturnRows(
			sqlmock.NewRows([]string{"json"}).
				AddRow("{\"f1\":\"value5\",\"f2\":\"value6\"}"),
		)

	mock.ExpectExec("^DO").
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectCommit()

	err = l.loadTables(&ctx)
	testutils.Require(t).NoError(err)

	err = mock.ExpectationsWereMet()
	testutils.Require(t).NoError(err)
}

func TestLoadTablesShouldResolveRefs(t *testing.T) {
	yml, err := os.ReadFile("../testdata/sql_refs.yaml")
	testutils.Require(t).NoError(err)

	db, mock, err := sqlmock.New()
	testutils.Require(t).NoError(err)
	defer func() { _ = db.Close() }()

	ctx := loadContext{
		refsDefinition: make(map[string]row),
		refsInserted:   make(map[string]row),
	}

	l := New(db, "", true)

	err = l.loadYml(yml, &ctx)
	testutils.Require(t).NoError(err)

	mock.ExpectBegin()

	mock.ExpectExec("^TRUNCATE TABLE \"public\".\"table1\",\"public\".\"table2\",\"public\".\"table3\" CASCADE$").
		WillReturnResult(sqlmock.NewResult(0, 0))

	q := `^INSERT INTO "public"."table1" AS row \("f1", "f2"\) VALUES ` +
		`\('value1', 'value2'\) ` +
		`RETURNING row_to_json\(row\)$`

	mock.ExpectQuery(q).
		WillReturnRows(
			sqlmock.NewRows([]string{"json"}).
				AddRow("{\"f1\":\"value1\",\"f2\":\"value2\"}"),
		)

	q = `^INSERT INTO "public"."table2" AS row \("f1", "f2"\) VALUES ` +
		`\('value2', 'value1'\) ` +
		`RETURNING row_to_json\(row\)$`

	mock.ExpectQuery(q).
		WillReturnRows(
			sqlmock.NewRows([]string{"json"}).
				AddRow("{\"f1\":\"value2\",\"f2\":\"value1\"}"),
		)

	q = `^INSERT INTO "public"."table3" AS row \("f1", "f2"\) VALUES ` +
		`\('value1', 'value2'\) ` +
		`RETURNING row_to_json\(row\)$`

	mock.ExpectQuery(q).
		WillReturnRows(
			sqlmock.NewRows([]string{"json"}).
				AddRow("{\"f1\":\"value1\",\"f2\":\"value2\"}"),
		)

	mock.ExpectExec("^DO").
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectCommit()

	err = l.loadTables(&ctx)
	testutils.Require(t).NoError(err)

	err = mock.ExpectationsWereMet()
	testutils.Require(t).NoError(err)
}

func TestLoadTablesWithDeleteResetShouldUseDelete(t *testing.T) {
	yml, err := os.ReadFile("../testdata/sql_refs.yaml")
	testutils.Require(t).NoError(err)

	db, mock, err := sqlmock.New()
	testutils.Require(t).NoError(err)
	defer func() { _ = db.Close() }()

	ctx := loadContext{
		refsDefinition: make(map[string]row),
		refsInserted:   make(map[string]row),
	}

	l := New(db, "", true, WithDeleteReset())

	err = l.loadYml(yml, &ctx)
	testutils.Require(t).NoError(err)

	mock.ExpectBegin()

	mock.ExpectExec("^SET LOCAL session_replication_role = replica$").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`^DELETE FROM "public"\."table1"$`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`^DELETE FROM "public"\."table2"$`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`^DELETE FROM "public"\."table3"$`).
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec("^SET LOCAL session_replication_role = DEFAULT$").
		WillReturnResult(sqlmock.NewResult(0, 0))

	q := `^INSERT INTO "public"."table1" AS row \("f1", "f2"\) VALUES ` +
		`\('value1', 'value2'\) ` +
		`RETURNING row_to_json\(row\)$`
	mock.ExpectQuery(q).
		WillReturnRows(
			sqlmock.NewRows([]string{"json"}).
				AddRow("{\"f1\":\"value1\",\"f2\":\"value2\"}"),
		)

	q = `^INSERT INTO "public"."table2" AS row \("f1", "f2"\) VALUES ` +
		`\('value2', 'value1'\) ` +
		`RETURNING row_to_json\(row\)$`
	mock.ExpectQuery(q).
		WillReturnRows(
			sqlmock.NewRows([]string{"json"}).
				AddRow("{\"f1\":\"value2\",\"f2\":\"value1\"}"),
		)

	q = `^INSERT INTO "public"."table3" AS row \("f1", "f2"\) VALUES ` +
		`\('value1', 'value2'\) ` +
		`RETURNING row_to_json\(row\)$`
	mock.ExpectQuery(q).
		WillReturnRows(
			sqlmock.NewRows([]string{"json"}).
				AddRow("{\"f1\":\"value1\",\"f2\":\"value2\"}"),
		)

	mock.ExpectExec("^DO").
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectCommit()

	err = l.loadTables(&ctx)
	testutils.Require(t).NoError(err)

	err = mock.ExpectationsWereMet()
	testutils.Require(t).NoError(err)
}

func TestLoadTablesShouldExtendRows(t *testing.T) {
	yml, err := os.ReadFile("../testdata/sql_extend.yaml")
	testutils.Require(t).NoError(err)

	db, mock, err := sqlmock.New()
	testutils.Require(t).NoError(err)
	defer func() { _ = db.Close() }()

	ctx := loadContext{
		refsDefinition: make(map[string]row),
		refsInserted:   make(map[string]row),
	}

	l := New(db, "", true)

	err = l.loadYml(yml, &ctx)
	testutils.Require(t).NoError(err)

	mock.ExpectBegin()

	mock.ExpectExec("^TRUNCATE TABLE \"public\".\"table1\",\"public\".\"table2\",\"public\".\"table3\" CASCADE$").
		WillReturnResult(sqlmock.NewResult(0, 0))

	q := `^INSERT INTO "public"."table1" AS row \("f1", "f2"\) VALUES ` +
		`\('value1', 'value2'\) ` +
		`RETURNING row_to_json\(row\)$`

	mock.ExpectQuery(q).
		WillReturnRows(
			sqlmock.NewRows([]string{"json"}).
				AddRow("{\"f1\":\"value1\",\"f2\":\"value2\"}"),
		)

	q = `^INSERT INTO "public"."table2" AS row \("f1", "f2", "f3"\) VALUES ` +
		`\('value1 overwritten', 'value2', \(\"1\" \|\| \"2\" \|\| 3 \+ 5\)\) ` +
		`RETURNING row_to_json\(row\)$`

	mock.ExpectQuery(q).
		WillReturnRows(
			sqlmock.NewRows([]string{"json"}).
				AddRow("{\"f1\":\"value1 overwritten\",\"f2\":\"value2\",\"f3\":\"value3\"}"),
		)

	q = `^INSERT INTO "public"."table3" AS row \("f1", "f2", "f3"\) VALUES ` +
		`\('value1 overwritten', 'value2', \(\"1\" \|\| \"2\" \|\| 3 \+ 5\)\), ` +
		`\('tplVal1', 'tplVal2', default\) ` +
		`RETURNING row_to_json\(row\)$`

	mock.ExpectQuery(q).
		WillReturnRows(
			sqlmock.NewRows([]string{"json"}).
				AddRow("{\"f1\":\"value1 overwritten\",\"f2\":\"value2\",\"f3\":\"value3\"}").
				AddRow("{\"f1\":\"tplValue1\",\"f2\":\"tplValue2\",\"f3\":null}"),
		)

	mock.ExpectExec("^DO").
		WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectCommit()

	err = l.loadTables(&ctx)
	testutils.Require(t).NoError(err)

	err = mock.ExpectationsWereMet()
	testutils.Require(t).NoError(err)
}
