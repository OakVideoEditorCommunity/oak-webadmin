package postgres

import (
	"strings"
	"testing"
)

func validCatalog() map[string]*catalogTable {
	schema := map[string]*catalogTable{}
	for name, spec := range quercusSchema {
		table := &catalogTable{columns: map[string]catalogColumn{}, pk: strings.Join(spec.primaryKey, ",")}
		for _, column := range spec.columns {
			table.columns[column.name] = catalogColumn{dataType: column.dataType, notNull: column.notNull}
		}
		for _, unique := range spec.unique {
			table.uniques = append(table.uniques, strings.Join(unique, ","))
		}
		if spec.foreignKey {
			table.fk = &catalogForeignKey{columns: "project_id", refColumn: "id", cascade: true}
		}
		schema[name] = table
	}
	return schema
}

func TestEvaluateQuercusSchema(t *testing.T) {
	if err := evaluateQuercusSchema(validCatalog()); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		change func(map[string]*catalogTable)
	}{
		{"missing table", func(s map[string]*catalogTable) { delete(s, "journal") }},
		{"wrong type", func(s map[string]*catalogTable) {
			s["projects"].columns["id"] = catalogColumn{dataType: "integer", notNull: true}
		}},
		{"nullable column", func(s map[string]*catalogTable) {
			s["settings"].columns["value"] = catalogColumn{dataType: "text", notNull: false}
		}},
		{"missing unique", func(s map[string]*catalogTable) { s["projects"].uniques = nil }},
		{"wrong primary key", func(s map[string]*catalogTable) { s["journal"].pk = "project_id,seq" }},
		{"wrong foreign key", func(s map[string]*catalogTable) { s["snapshots"].fk.cascade = false }},
	} {
		t.Run(test.name, func(t *testing.T) {
			schema := validCatalog()
			test.change(schema)
			if err := evaluateQuercusSchema(schema); err == nil {
				t.Fatal("incompatible schema was accepted")
			}
		})
	}
}
