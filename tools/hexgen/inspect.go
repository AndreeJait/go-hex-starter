package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// pkg is a parsed package (test files excluded).
type pkg struct {
	name    string // package name: "service", "domain", "coretest"
	files   []*ast.File
	types   map[string]*ast.TypeSpec
	funcs   map[string]*ast.FuncDecl
	methods map[string]map[string]*ast.FuncDecl // receiver type -> method name
}

func (p *project) load(rel string) (*pkg, error) {
	pk := &pkg{
		name:    filepath.Base(rel),
		types:   map[string]*ast.TypeSpec{},
		funcs:   map[string]*ast.FuncDecl{},
		methods: map[string]map[string]*ast.FuncDecl{},
	}
	entries, err := os.ReadDir(p.path(rel))
	if errors.Is(err, fs.ErrNotExist) {
		return pk, nil
	}
	if err != nil {
		return nil, err
	}
	fset := token.NewFileSet()
	for _, e := range entries {
		n := e.Name()
		if e.IsDir() || !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(p.path(rel), n), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		pk.files = append(pk.files, f)
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.GenDecl:
				for _, s := range d.Specs {
					if ts, ok := s.(*ast.TypeSpec); ok {
						pk.types[ts.Name.Name] = ts
					}
				}
			case *ast.FuncDecl:
				if d.Recv == nil {
					pk.funcs[d.Name.Name] = d
					continue
				}
				recv := recvType(d)
				if pk.methods[recv] == nil {
					pk.methods[recv] = map[string]*ast.FuncDecl{}
				}
				pk.methods[recv][d.Name.Name] = d
			}
		}
	}
	return pk, nil
}

func recvType(d *ast.FuncDecl) string {
	t := d.Recv.List[0].Type
	if s, ok := t.(*ast.StarExpr); ok {
		t = s.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func (pk *pkg) isStruct(name string) bool {
	ts := pk.types[name]
	if ts == nil {
		return false
	}
	_, ok := ts.Type.(*ast.StructType)
	return ok
}

func (pk *pkg) isInterface(name string) bool {
	ts := pk.types[name]
	if ts == nil {
		return false
	}
	_, ok := ts.Type.(*ast.InterfaceType)
	return ok
}

// embeds reports whether struct typ has an embedded field of type name.
func (pk *pkg) embeds(typ, name string) bool {
	ts := pk.types[typ]
	if ts == nil {
		return false
	}
	st, ok := ts.Type.(*ast.StructType)
	if !ok || st.Fields == nil {
		return false
	}
	for _, f := range st.Fields.List {
		if id, ok := f.Type.(*ast.Ident); ok && len(f.Names) == 0 && id.Name == name {
			return true
		}
	}
	return false
}

// recvName is the receiver name the type's methods use, "s" by default.
func (pk *pkg) recvName(typ string) string {
	for _, m := range pk.methods[typ] {
		if names := m.Recv.List[0].Names; len(names) == 1 && names[0].Name != "_" {
			return names[0].Name
		}
	}
	return "s"
}

// core holds the parsed core packages.
type core struct {
	service, domain, coretest *pkg
}

func (p *project) loadCore() (*core, error) {
	var c core
	var err error
	if c.service, err = p.load(dirService); err != nil {
		return nil, err
	}
	if c.domain, err = p.load(dirDomain); err != nil {
		return nil, err
	}
	if c.coretest, err = p.load(dirCoretest); err != nil {
		return nil, err
	}
	return &c, nil
}

// basics are the types the adapters can map to JSON, proto or SQL.
var basics = map[string]bool{
	"string": true, "bool": true, "int": true, "int32": true, "int64": true,
	"uint": true, "uint32": true, "uint64": true, "float32": true, "float64": true,
	"time.Time": true, "time.Duration": true,
}

// typ is a Go type as seen from an adapter package.
type typ struct {
	Qual   string // qualified type: "string", "time.Time", "domain.Status", "service.CreateOrder"
	Basic  string // the basic type it is or is based on; "" if none
	Struct bool   // a struct type of package service or domain
}

// Named reports whether the type is a named type over a basic one
// (domain.Status over string), so values need a conversion.
func (t typ) Named() bool { return t.Basic != "" && t.Qual != t.Basic }

// resolve qualifies expr, written in package from ("service" or "domain").
func (c *core) resolve(expr ast.Expr, from string) (typ, error) {
	switch e := expr.(type) {
	case *ast.Ident:
		if basics[e.Name] {
			return typ{Qual: e.Name, Basic: e.Name}, nil
		}
		return c.named(from, e.Name)
	case *ast.SelectorExpr:
		x, ok := e.X.(*ast.Ident)
		if !ok {
			break
		}
		switch x.Name {
		case "time":
			q := "time." + e.Sel.Name
			if basics[q] {
				return typ{Qual: q, Basic: q}, nil
			}
			return typ{Qual: q}, nil
		case "domain", "service":
			return c.named(x.Name, e.Sel.Name)
		}
	}
	return typ{Qual: exprString(expr, from)}, nil
}

func (c *core) named(pkgName, name string) (typ, error) {
	pk := c.service
	if pkgName == "domain" {
		pk = c.domain
	}
	ts := pk.types[name]
	if ts == nil {
		return typ{}, fmt.Errorf("type %s.%s not found", pkgName, name)
	}
	q := pkgName + "." + name
	switch u := ts.Type.(type) {
	case *ast.StructType:
		return typ{Qual: q, Struct: true}, nil
	case *ast.Ident:
		if basics[u.Name] {
			return typ{Qual: q, Basic: u.Name}, nil
		}
	case *ast.SelectorExpr:
		if x, ok := u.X.(*ast.Ident); ok && x.Name == "time" && basics["time."+u.Sel.Name] {
			return typ{Qual: q, Basic: "time." + u.Sel.Name}, nil
		}
	}
	return typ{Qual: q}, nil
}

// exprString writes a type expression qualified for an adapter package.
func exprString(expr ast.Expr, from string) string {
	switch e := expr.(type) {
	case *ast.Ident:
		if basics[e.Name] || e.Name == "error" || e.Name == "any" || e.Name == "byte" || e.Name == "rune" {
			return e.Name
		}
		return from + "." + e.Name
	case *ast.SelectorExpr:
		if x, ok := e.X.(*ast.Ident); ok {
			return x.Name + "." + e.Sel.Name
		}
	case *ast.StarExpr:
		return "*" + exprString(e.X, from)
	case *ast.ArrayType:
		if e.Len == nil {
			return "[]" + exprString(e.Elt, from)
		}
	case *ast.MapType:
		return "map[" + exprString(e.Key, from) + "]" + exprString(e.Value, from)
	}
	return "unsupported"
}

// field is one value a use case takes or returns: a struct field, or a
// parameter of the method.
type field struct {
	Name string // Go name: field name, or the parameter name in camel case
	Key  string // snake_case name for JSON, proto and SQL
	Typ  typ
	Skip string // why this field is not mapped; "" if it is
}

func mapped(fs []field) []field {
	var out []field
	for _, f := range fs {
		if f.Skip == "" {
			out = append(out, f)
		}
	}
	return out
}

// structFields returns the fields of a struct type of service or domain.
func (c *core) structFields(t typ) ([]field, error) {
	pkgName, name, _ := strings.Cut(t.Qual, ".")
	pk := c.service
	if pkgName == "domain" {
		pk = c.domain
	}
	st, ok := pk.types[name].Type.(*ast.StructType)
	if !ok {
		return nil, fmt.Errorf("%s is not a struct", t.Qual)
	}
	var out []field
	for _, f := range st.Fields.List {
		ft, err := c.resolve(f.Type, pkgName)
		if err != nil {
			return nil, err
		}
		for _, n := range f.Names {
			fl := field{Name: n.Name, Key: snake(n.Name), Typ: ft}
			switch {
			case !n.IsExported():
				fl.Skip = "unexported"
			case ft.Basic == "":
				fl.Skip = "type " + ft.Qual + " is not mapped by hexgen"
			}
			out = append(out, fl)
		}
	}
	return out, nil
}

// useCase is a method of a service, as the inbound adapters call it.
type useCase struct {
	Svc     string // service type: "Orders"
	Method  string // "Create"
	Display string // "orders.Create", for messages
	Params  []param
	InMode  string // "none", "struct" (one struct parameter) or "params"
	In      typ    // the struct type, in struct mode
	Fields  []field
	OutMode string // "error", "struct" or "value"
	Out     typ
	OutFlds []field // struct fields of the result, in struct mode
}

type param struct {
	Name string // as declared, or p1, p2...
	Typ  typ
	Expr string // qualified type expression
}

// useCase reads <Svc>.<Method>(ctx context.Context, ...) (..., error).
func (c *core) useCase(svc, method string) (*useCase, error) {
	if !c.service.isStruct(svc) {
		return nil, fmt.Errorf("service %s not found in %s (create it with: hexgen usecase %s)", svc, dirService, kebab(svc))
	}
	d := c.service.methods[svc][method]
	if d == nil {
		var have []string
		for m := range c.service.methods[svc] {
			if ast.IsExported(m) {
				have = append(have, m)
			}
		}
		sort.Strings(have)
		return nil, fmt.Errorf("%s has no method %s (it has: %s)", svc, method, strings.Join(have, ", "))
	}
	uc := &useCase{Svc: svc, Method: method, Display: lowerCamel(svc) + "." + method}
	bad := func(why string) error {
		return fmt.Errorf("%s: %s; hexgen handles methods shaped like "+
			"Method(ctx context.Context, in Input) (Result, error), or with basic-typed parameters, "+
			"or returning only an error. Write this adapter by hand", uc.Display, why)
	}

	ps := d.Type.Params.List
	if len(ps) == 0 || !isContext(ps[0].Type) || len(ps[0].Names) > 1 {
		return nil, bad("the first parameter must be ctx context.Context")
	}
	n := 0
	for _, p := range ps[1:] {
		if _, ok := p.Type.(*ast.Ellipsis); ok {
			return nil, bad("variadic parameters are not supported")
		}
		t, err := c.resolve(p.Type, "service")
		if err != nil {
			return nil, err
		}
		names := p.Names
		if len(names) == 0 {
			names = []*ast.Ident{nil}
		}
		for _, nm := range names {
			n++
			name := fmt.Sprintf("p%d", n)
			if nm != nil && nm.Name != "_" {
				name = nm.Name
			}
			uc.Params = append(uc.Params, param{Name: name, Typ: t, Expr: exprString(p.Type, "service")})
		}
	}
	switch {
	case len(uc.Params) == 0:
		uc.InMode = "none"
	case len(uc.Params) == 1 && uc.Params[0].Typ.Struct:
		uc.InMode, uc.In = "struct", uc.Params[0].Typ
		fs, err := c.structFields(uc.In)
		if err != nil {
			return nil, err
		}
		uc.Fields = fs
	default:
		uc.InMode = "params"
		for _, p := range uc.Params {
			f := field{Name: camel(p.Name), Key: snake(p.Name), Typ: p.Typ}
			if p.Typ.Basic == "" {
				f.Skip = "type " + p.Typ.Qual + " is not mapped by hexgen"
			}
			uc.Fields = append(uc.Fields, f)
		}
	}

	var rs []*ast.Field
	if d.Type.Results != nil {
		rs = d.Type.Results.List
	}
	var results []ast.Expr
	for _, r := range rs {
		k := max(len(r.Names), 1)
		for range k {
			results = append(results, r.Type)
		}
	}
	switch len(results) {
	case 1:
		if !isError(results[0]) {
			return nil, bad("the last result must be an error")
		}
		uc.OutMode = "error"
	case 2:
		if !isError(results[1]) {
			return nil, bad("the last result must be an error")
		}
		t, err := c.resolve(results[0], "service")
		if err != nil {
			return nil, err
		}
		uc.Out = t
		switch {
		case t.Struct:
			uc.OutMode = "struct"
			if uc.OutFlds, err = c.structFields(t); err != nil {
				return nil, err
			}
		case t.Basic != "":
			uc.OutMode = "value"
		default:
			return nil, bad("result type " + t.Qual + " is not a struct or a basic type")
		}
	default:
		return nil, bad("it must return (Result, error) or error")
	}
	return uc, nil
}

func (uc *useCase) paramsMappable() error {
	if uc.InMode != "params" {
		return nil
	}
	for _, f := range uc.Fields {
		if f.Skip != "" {
			return fmt.Errorf("%s: parameter %s has type %s, which hexgen cannot map; write this adapter by hand",
				uc.Display, lowerCamel(f.Name), f.Typ.Qual)
		}
	}
	return nil
}

// exportedMethods lists the methods of svc in source order of their names.
func (c *core) exportedMethods(svc string) []string {
	var out []string
	for m := range c.service.methods[svc] {
		if ast.IsExported(m) {
			out = append(out, m)
		}
	}
	sort.Strings(out)
	return out
}

func isContext(e ast.Expr) bool {
	s, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	x, ok := s.X.(*ast.Ident)
	return ok && x.Name == "context" && s.Sel.Name == "Context"
}

func isError(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "error"
}

// fakes maps port names to the coretest expression that builds a fake:
// coretest declares var _ service.Port = (*Fake)(nil) or = Fake{}.
func (c *core) fakes() map[string]string {
	out := map[string]string{}
	for _, f := range c.coretest.files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, s := range gd.Specs {
				vs := s.(*ast.ValueSpec)
				if len(vs.Names) != 1 || vs.Names[0].Name != "_" || len(vs.Values) != 1 {
					continue
				}
				sel, ok := vs.Type.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				port := sel.Sel.Name
				switch v := vs.Values[0].(type) {
				case *ast.CallExpr: // (*Fake)(nil)
					if par, ok := v.Fun.(*ast.ParenExpr); ok {
						if st, ok := par.X.(*ast.StarExpr); ok {
							if id, ok := st.X.(*ast.Ident); ok {
								out[port] = c.newFake(id.Name, true)
							}
						}
					}
				case *ast.CompositeLit: // Fake{}
					if id, ok := v.Type.(*ast.Ident); ok {
						out[port] = c.newFake(id.Name, false)
					}
				}
			}
		}
	}
	return out
}

func (c *core) newFake(name string, pointer bool) string {
	if f := c.coretest.funcs["New"+name]; f != nil && f.Type.Params.NumFields() == 0 {
		return "coretest.New" + name + "()"
	}
	if pointer {
		return "&coretest." + name + "{}"
	}
	return "coretest." + name + "{}"
}

// newService returns an expression that builds svc for a test: its
// constructor with a coretest fake for each port (the zero value if there is
// no fake).
func (c *core) newService(svc string) string {
	ctor := c.service.funcs["New"+svc]
	if ctor == nil {
		return "&service." + svc + "{}"
	}
	fakes := c.fakes()
	var args []string
	for _, p := range ctor.Type.Params.List {
		if _, ok := p.Type.(*ast.Ellipsis); ok {
			continue
		}
		arg := c.zero(p.Type)
		if id, ok := p.Type.(*ast.Ident); ok && c.service.isInterface(id.Name) {
			arg = "nil"
			if f, ok := fakes[id.Name]; ok {
				arg = f
			}
		}
		for range max(len(p.Names), 1) {
			args = append(args, arg)
		}
	}
	return "service.New" + svc + "(" + strings.Join(args, ", ") + ")"
}

// zero returns the zero value of a parameter type of package service, as
// an adapter test writes it.
func (c *core) zero(expr ast.Expr) string {
	t, err := c.resolve(expr, "service")
	q := exprString(expr, "service")
	switch {
	case err != nil:
		return "*new(" + q + ")"
	case t.Struct, t.Basic == "time.Time" && !t.Named():
		return q + "{}"
	case t.Basic == "string":
		return `""`
	case t.Basic == "bool":
		return "false"
	case t.Basic != "":
		return "0"
	}
	switch expr.(type) {
	case *ast.StarExpr, *ast.ArrayType, *ast.MapType, *ast.FuncType, *ast.ChanType, *ast.InterfaceType:
		return "nil"
	}
	if id, ok := expr.(*ast.Ident); ok && c.service.isInterface(id.Name) {
		return "nil"
	}
	return "*new(" + q + ")"
}

// splitUseCase parses "payments.Refund" into ("Payments", "Refund").
func splitUseCase(arg string) (svc, method string, err error) {
	s, m, ok := strings.Cut(arg, ".")
	if !ok || s == "" || m == "" {
		return "", "", fmt.Errorf("%q: want <service>.<Method>, like payments.Refund", arg)
	}
	if !ast.IsExported(m) {
		m = camel(m)
	}
	return camel(s), m, nil
}
