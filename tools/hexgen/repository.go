package main

import (
	"fmt"
	"go/ast"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// sqlTypes maps the field types a repository can store to PostgreSQL types
// that sqlc maps back to the same Go type (sqlc.yaml maps timestamptz to
// time.Time).
var sqlTypes = map[string]string{
	"string":    "text",
	"int32":     "integer",
	"int64":     "bigint",
	"bool":      "boolean",
	"float64":   "double precision",
	"time.Time": "timestamptz",
}

type repoField struct {
	Name     string // Go field name in the domain type
	Column   string // SQL column
	Sqlc     string // sqlc's Go name for the column
	GoType   string // type as written in package domain: "string", "time.Time", "Status"
	Qual     string // type qualified for other packages: "domain.Status"
	Basic    string
	SQLType  string
	Sample   string // a value for the contract test
	Sample2  string // a different value, for the update test
	ToSQL    string // expression that converts item.<Name> for sqlc
	FromSQL  string // expression that converts row.<Sqlc> for the domain
	IsTime   bool
	Writable bool // set by Update (all but ID and CreatedAt)
}

type repoData struct {
	Entity    string // "Payment"
	Display   string // "payment"
	Var       string // variable for one entity: "payment"
	Table     string
	Port      string // "PaymentRepository"
	Fields    []repoField
	NewType   bool // the domain type is generated too
	HasTime   bool
	HasCreate bool // the type has CreatedAt, which Update keeps
	Version   string
}

func (d repoData) Writable() []repoField {
	var out []repoField
	for _, f := range d.Fields {
		if f.Writable {
			out = append(out, f)
		}
	}
	return out
}

func (d repoData) Columns() string {
	var cs []string
	for _, f := range d.Fields {
		cs = append(cs, f.Column)
	}
	return strings.Join(cs, ", ")
}

func (d repoData) Placeholders() string {
	var ps []string
	for i := range d.Fields {
		ps = append(ps, "$"+strconv.Itoa(i+1))
	}
	return strings.Join(ps, ", ")
}

// SetList is "a = $2, b = $3" for the writable fields; $1 is the id.
func (d repoData) SetList() string {
	var ps []string
	for i, f := range d.Writable() {
		ps = append(ps, fmt.Sprintf("%s = $%d", f.Column, i+2))
	}
	return strings.Join(ps, ", ")
}

var fieldTypeNames = map[string]string{
	"string": "string", "int32": "int32", "int64": "int64", "bool": "bool",
	"float64": "float64", "time": "time.Time", "time.Time": "time.Time",
}

// repository creates the port, fake, contract suite, SQL and Postgres
// adapter for entity, and the domain type if it does not exist.
func (p *project) repository(entityArg, fieldsArg, table string) (*plan, error) {
	c, err := p.loadCore()
	if err != nil {
		return nil, err
	}
	entity := camel(entityArg)
	if entity == "" || !ast.IsExported(entity) {
		return nil, fmt.Errorf("%q: not a valid entity name", entityArg)
	}
	if table == "" {
		table = snake(entity) + "s"
	}
	if !regexp.MustCompile(`^[a-z_][a-z0-9_]*$`).MatchString(table) {
		return nil, fmt.Errorf("-table %q: use lower_snake_case", table)
	}
	d := repoData{
		Entity: entity, Display: spaced(entity), Table: table, Port: entity + "Repository",
		Var: safeIdent(lowerCamel(entity), "item", "ctx", "t", "r", "id", "ok", "err", "repo", "row", "n",
			"domain", "service", "coretest", "postgres", "sqlcgen", "time", "errors", "fmt", "base", "want", "got"),
	}
	if c.service.types[d.Port] != nil {
		return nil, fmt.Errorf("%s exists in %s", d.Port, dirService)
	}
	if c.coretest.types[d.Port] != nil || c.coretest.funcs["Run"+d.Port] != nil {
		return nil, fmt.Errorf("%s or Run%s exists in %s", d.Port, d.Port, dirCoretest)
	}

	var fields []field
	if ts := c.domain.types[entity]; ts != nil {
		if fieldsArg != "" {
			return nil, fmt.Errorf("domain.%s exists: its fields are used, so -fields is not allowed", entity)
		}
		if !c.domain.isStruct(entity) {
			return nil, fmt.Errorf("domain.%s exists and is not a struct", entity)
		}
		if fields, err = c.structFields(typ{Qual: "domain." + entity, Struct: true}); err != nil {
			return nil, err
		}
	} else {
		d.NewType = true
		fields = append(fields, field{Name: "ID", Typ: typ{Qual: "string", Basic: "string"}})
		for _, spec := range splitList(fieldsArg) {
			name, t, ok := strings.Cut(spec, ":")
			gt := fieldTypeNames[strings.TrimSpace(t)]
			if !ok || gt == "" {
				return nil, fmt.Errorf("-fields %q: want name:type, type one of string int32 int64 bool float64 time", spec)
			}
			fields = append(fields, field{Name: camel(name), Typ: typ{Qual: gt, Basic: gt}})
		}
		for _, n := range []string{"CreatedAt", "UpdatedAt"} {
			if !slices.ContainsFunc(fields, func(f field) bool { return f.Name == n }) {
				fields = append(fields, field{Name: n, Typ: typ{Qual: "time.Time", Basic: "time.Time"}})
			}
		}
	}

	seen := map[string]bool{}
	for i, f := range fields {
		if f.Skip != "" {
			return nil, fmt.Errorf("domain.%s.%s: %s; a repository stores only fields of type string, int32, int64, bool, float64, time.Time (or named types over them)", entity, f.Name, f.Skip)
		}
		sqlType := sqlTypes[f.Typ.Basic]
		if sqlType == "" {
			return nil, fmt.Errorf("domain.%s.%s has type %s; a repository stores only string, int32, int64, bool, float64 and time.Time", entity, f.Name, f.Typ.Qual)
		}
		col := snake(f.Name)
		if seen[col] {
			return nil, fmt.Errorf("two fields map to column %s", col)
		}
		seen[col] = true
		goType, _ := strings.CutPrefix(f.Typ.Qual, "domain.")
		rf := repoField{
			Name: f.Name, Column: col, Sqlc: sqlcName(col), GoType: goType, Qual: f.Typ.Qual, Basic: f.Typ.Basic,
			SQLType: sqlType, IsTime: f.Typ.Basic == "time.Time",
			Writable: f.Name != "ID" && f.Name != "CreatedAt",
		}
		rf.Sample, rf.Sample2 = samples(f.Typ.Basic, i)
		rf.ToSQL, rf.FromSQL = d.Var+"."+f.Name, "row."+rf.Sqlc
		if f.Typ.Named() {
			rf.ToSQL = f.Typ.Basic + "(" + rf.ToSQL + ")"
			rf.FromSQL = f.Typ.Qual + "(" + rf.FromSQL + ")"
		}
		if rf.IsTime {
			rf.FromSQL += ".UTC()"
		}
		d.HasTime = d.HasTime || rf.IsTime
		d.HasCreate = d.HasCreate || f.Name == "CreatedAt"
		d.Fields = append(d.Fields, rf)
	}
	if len(d.Fields) == 0 || d.Fields[0].Name != "ID" || d.Fields[0].Basic != "string" || d.Fields[0].GoType != "string" {
		return nil, fmt.Errorf("domain.%s needs ID string as its first field", entity)
	}
	if len(d.Writable()) == 0 {
		return nil, fmt.Errorf("domain.%s needs a field besides ID and CreatedAt", entity)
	}

	version, err := p.nextMigration()
	if err != nil {
		return nil, err
	}
	d.Version = version
	for _, rel := range []string{dirQueries + "/" + table + ".sql"} {
		if p.exists(rel) {
			return nil, fmt.Errorf("%s exists: is there a table %s already? Pick another with -table", rel, table)
		}
	}
	if p.migrationFor(table) {
		return nil, fmt.Errorf("a migration in %s already creates %s; pick another table with -table", dirMigrations, table)
	}

	pl := &plan{}
	name := snake(entity)
	steps := []struct{ rel, tmpl string }{
		{dirService + "/" + name + "_repository.go", "repository/port.go.tmpl"},
		{dirCoretest + "/" + name + "_repository.go", "repository/fake.go.tmpl"},
		{dirCoretest + "/" + name + "_repository_contract.go", "repository/contract.go.tmpl"},
		{dirCoretest + "/" + name + "_repository_test.go", "repository/fake_test.go.tmpl"},
		{dirMigrations + "/" + version + "_" + table + ".sql", "repository/migration.sql.tmpl"},
		{dirQueries + "/" + table + ".sql", "repository/queries.sql.tmpl"},
		{dirPostgres + "/" + name + ".go", "repository/postgres.go.tmpl"},
		{dirPostgres + "/" + name + "_test.go", "repository/postgres_test.go.tmpl"},
	}
	if d.NewType {
		steps = append([]struct{ rel, tmpl string }{{dirDomain + "/" + name + ".go", "repository/domain.go.tmpl"}}, steps...)
	}
	for _, s := range steps {
		if err := pl.add(p, s.rel, s.tmpl, d); err != nil {
			return nil, err
		}
	}
	pl.note("Generate the sqlc code (the Postgres adapter does not build before this):\n\n\tmake generate")
	pl.note("Apply the migration locally and run the tests (the Postgres test needs Docker):\n\n\tmake migrate && make test")
	pl.note("Build it in cmd/*/main.go (\"// Outbound adapters.\" section):\n\n\t%sRepo := postgres.New%s(txm)",
		lowerCamel(entity), d.Port)
	pl.note("Give it to a service:\n\n\tgo run ./tools/hexgen usecase <service> -ports %s", d.Port)
	return pl, nil
}

// samples returns two different values of a basic type for the contract
// test; i makes values of different fields differ.
func samples(basic string, i int) (string, string) {
	switch basic {
	case "string":
		return strconv.Quote("a" + strconv.Itoa(i)), strconv.Quote("b" + strconv.Itoa(i))
	case "int32", "int64":
		return strconv.Itoa(i + 1), strconv.Itoa(i + 101)
	case "float64":
		return strconv.Itoa(i+1) + ".5", strconv.Itoa(i+101) + ".25"
	case "bool":
		return "true", "false"
	case "time.Time":
		return "base", "base.Add(time.Hour)"
	}
	return "", ""
}

var migrationName = regexp.MustCompile(`^(\d+)_.*\.sql$`)

// nextMigration returns the next goose version, zero-padded like the
// existing files (00003).
func (p *project) nextMigration() (string, error) {
	entries, err := os.ReadDir(p.path(dirMigrations))
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	last, width := 0, 5
	for _, e := range entries {
		m := migrationName.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		if n > last {
			last, width = n, len(m[1])
		}
	}
	return fmt.Sprintf("%0*d", width, last+1), nil
}

func (p *project) migrationFor(table string) bool {
	entries, _ := os.ReadDir(p.path(dirMigrations))
	re := regexp.MustCompile(`(?i)CREATE TABLE\s+(IF NOT EXISTS\s+)?` + regexp.QuoteMeta(table) + `\b`)
	for _, e := range entries {
		b, err := os.ReadFile(p.path(dirMigrations + "/" + e.Name()))
		if err == nil && re.Match(b) {
			return true
		}
	}
	return false
}
