package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

type columnSpec struct {
	name, dataType string
	notNull        bool
}

type tableSpec struct {
	columns    []columnSpec
	primaryKey []string
	unique     [][]string
	foreignKey bool
}

var quercusSchema = map[string]tableSpec{
	"projects": {
		columns:    []columnSpec{{"id", "bigint", true}, {"uuid", "text", true}, {"name", "text", true}, {"schema_ver", "integer", true}, {"created_at", "timestamp without time zone", true}, {"modified_at", "timestamp without time zone", true}, {"command_seq", "bigint", true}},
		primaryKey: []string{"id"}, unique: [][]string{{"uuid"}},
	},
	"project_leases": {
		columns:    []columnSpec{{"project_id", "bigint", true}, {"session_id", "text", true}, {"owner_name", "text", true}, {"expires_at", "bigint", true}},
		primaryKey: []string{"project_id"}, foreignKey: true,
	},
	"settings": {
		columns:    []columnSpec{{"project_id", "bigint", true}, {"key", "text", true}, {"value", "text", true}},
		primaryKey: []string{"project_id", "key"}, foreignKey: true,
	},
	"snapshots": {
		columns:    []columnSpec{{"project_id", "bigint", true}, {"command_seq", "bigint", true}, {"payload", "text", true}, {"written_at", "timestamp without time zone", true}},
		primaryKey: []string{"project_id", "command_seq"}, foreignKey: true,
	},
	"journal": {
		columns:    []columnSpec{{"project_id", "bigint", true}, {"seq", "bigint", true}, {"node_identity", "bigint", true}, {"kind", "text", true}, {"old_xml", "text", false}, {"new_xml", "text", false}, {"at", "timestamp without time zone", true}},
		primaryKey: []string{"project_id", "seq", "node_identity"}, foreignKey: true,
	},
}

const catalogSQL = `
WITH tables AS (
 SELECT oid, relname::text AS tbl FROM pg_catalog.pg_class
 WHERE relname IN ('projects','settings','project_leases','snapshots','journal')
 AND relkind IN ('r','p') AND pg_catalog.pg_table_is_visible(oid)
)
SELECT t.tbl, 'column' AS kind, a.attname::text AS cols,
 pg_catalog.format_type(a.atttypid,-1) AS data_type, a.attnotnull AS required,
 NULL::text AS ref_column, false AS cascade
FROM tables t JOIN pg_catalog.pg_attribute a ON a.attrelid=t.oid
WHERE a.attnum>0 AND NOT a.attisdropped
UNION ALL
SELECT t.tbl,k.contype::text,
 (SELECT string_agg(a.attname,',' ORDER BY u.pos) FROM unnest(k.conkey) WITH ORDINALITY AS u(num,pos)
 JOIN pg_catalog.pg_attribute a ON a.attrelid=t.oid AND a.attnum=u.num),
 NULL,false,r.attname::text,k.confdeltype='c'
FROM tables t JOIN pg_catalog.pg_constraint k ON k.conrelid=t.oid
LEFT JOIN pg_catalog.pg_attribute r ON r.attrelid=k.confrelid AND r.attnum=k.confkey[1]
WHERE k.contype IN ('p','u') OR (k.contype='f' AND k.confrelid=to_regclass('projects'))`

type catalogColumn struct {
	dataType string
	notNull  bool
}

type catalogForeignKey struct {
	columns, refColumn string
	cascade            bool
}

type catalogTable struct {
	columns map[string]catalogColumn
	pk      string
	uniques []string
	fk      *catalogForeignKey
}

func validateQuercusSchema(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, catalogSQL)
	if err != nil {
		return err
	}
	schema := map[string]*catalogTable{}
	for rows.Next() {
		var table, kind, columns string
		var dataType, refColumn *string
		var required, cascade bool
		if err := rows.Scan(&table, &kind, &columns, &dataType, &required, &refColumn, &cascade); err != nil {
			rows.Close()
			return err
		}
		entry := schema[table]
		if entry == nil {
			entry = &catalogTable{columns: map[string]catalogColumn{}}
			schema[table] = entry
		}
		switch kind {
		case "column":
			if dataType != nil {
				entry.columns[columns] = catalogColumn{dataType: *dataType, notNull: required}
			}
		case "p":
			entry.pk = columns
		case "u":
			entry.uniques = append(entry.uniques, columns)
		case "f":
			ref := ""
			if refColumn != nil {
				ref = *refColumn
			}
			entry.fk = &catalogForeignKey{columns: columns, refColumn: ref, cascade: cascade}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	return evaluateQuercusSchema(schema)
}

func evaluateQuercusSchema(schema map[string]*catalogTable) error {
	for name, spec := range quercusSchema {
		table := schema[name]
		if table == nil {
			return fmt.Errorf("Quercus 表 %s 缺失", name)
		}
		for _, expected := range spec.columns {
			actual, ok := table.columns[expected.name]
			if !ok {
				return fmt.Errorf("Quercus 列 %s.%s 缺失", name, expected.name)
			}
			if actual.dataType != expected.dataType || actual.notNull != expected.notNull {
				return fmt.Errorf("Quercus 列 %s.%s 类型或空值约束不兼容", name, expected.name)
			}
		}
		if table.pk != strings.Join(spec.primaryKey, ",") {
			return fmt.Errorf("Quercus 表 %s 主键不兼容", name)
		}
		for _, unique := range spec.unique {
			expected := strings.Join(unique, ",")
			found := false
			for _, actual := range table.uniques {
				found = found || actual == expected
			}
			if !found {
				return fmt.Errorf("Quercus 表 %s 唯一约束不兼容", name)
			}
		}
		if spec.foreignKey && (table.fk == nil || table.fk.columns != "project_id" || table.fk.refColumn != "id" || !table.fk.cascade) {
			return fmt.Errorf("Quercus 表 %s 外键不兼容", name)
		}
	}
	return nil
}
