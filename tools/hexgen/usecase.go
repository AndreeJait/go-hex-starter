package main

import (
	"fmt"
	"go/ast"
	"strings"
)

type serviceData struct {
	Svc     string // "Payments"
	Arg     string // "payments", as typed on the command line
	Display string // "payments"
	Ports   []portField
	Spans   bool // the core has the spans type: embed it
}

type portField struct{ Field, Type string }

type methodData struct {
	Svc, Method, Recv, In, Out, Display string
	NewExpr                             string // builds the service in the test
	Spans                               bool   // the service embeds spans: start a use-case span
}

// usecase creates a service ("payments") or a use case ("payments.Refund").
func (p *project) usecase(arg, ports string) (*plan, error) {
	c, err := p.loadCore()
	if err != nil {
		return nil, err
	}
	pl := &plan{}
	svcArg, method, hasMethod := strings.Cut(arg, ".")
	svc := camel(svcArg)
	if svc == "" || !ast.IsExported(svc) {
		return nil, fmt.Errorf("%q: not a valid service name", svcArg)
	}
	if hasMethod && ports != "" {
		return nil, fmt.Errorf("flag -ports is for a new service (hexgen usecase %s -ports A,B), not a use case", svcArg)
	}

	newService := !c.service.isStruct(svc)
	if !newService && !hasMethod {
		return nil, fmt.Errorf("service %s exists; add a use case with: hexgen usecase %s.<Method>", svc, svcArg)
	}
	if newService {
		if c.service.types[svc] != nil {
			return nil, fmt.Errorf("%s exists in %s and is not a struct", svc, dirService)
		}
		d := serviceData{Svc: svc, Arg: kebab(svc), Display: spaced(svc), Spans: c.service.isStruct("spans")}
		for _, port := range splitList(ports) {
			port = camel(port)
			if !c.service.isInterface(port) {
				return nil, fmt.Errorf("port %s: no such interface in %s (make one with: hexgen repository <entity>)", port, dirService)
			}
			d.Ports = append(d.Ports, portField{Field: safeIdent(lowerCamel(port), "port"+port), Type: port})
		}
		if err := pl.add(p, dirService+"/"+snake(svc)+".go", "usecase/service.go.tmpl", d); err != nil {
			return nil, err
		}
		// A test file only comes with the first use case; the new service
		// has no behaviour to test yet.
		st := &ast.StructType{Fields: &ast.FieldList{}}
		if d.Spans {
			st.Fields.List = []*ast.Field{{Type: ast.NewIdent("spans")}}
		}
		c.service.types[svc] = &ast.TypeSpec{Name: ast.NewIdent(svc), Type: st}
		if len(d.Ports) > 0 {
			params := make([]*ast.Field, len(d.Ports))
			for i, pt := range d.Ports {
				params[i] = &ast.Field{Names: []*ast.Ident{ast.NewIdent(pt.Field)}, Type: ast.NewIdent(pt.Type)}
			}
			c.service.funcs["New"+svc] = &ast.FuncDecl{Type: &ast.FuncType{Params: &ast.FieldList{List: params}}}
		} else {
			c.service.funcs["New"+svc] = &ast.FuncDecl{Type: &ast.FuncType{Params: &ast.FieldList{}}}
		}
		if !hasMethod {
			pl.note("Pass it what it needs in cmd/*/main.go (\"// Core.\" section):\n\n\t%[1]s := service.New%[2]s(%[3]s)%[4]s",
				lowerCamel(svc), svc, portArgs(d.Ports), setTracer(lowerCamel(svc), d.Spans))
			pl.note("Add a use case:\n\n\tgo run ./tools/hexgen usecase %s.<Method>", kebab(svc))
			return pl, nil
		}
	}

	if !ast.IsExported(method) {
		method = camel(method)
	}
	if method == "" {
		return nil, fmt.Errorf("%q: not a valid method name", arg)
	}
	if c.service.methods[svc][method] != nil {
		return nil, fmt.Errorf("%s already has a method %s", svc, method)
	}
	d := methodData{
		Svc: svc, Method: method, Recv: c.service.recvName(svc),
		In: svc + method + "Input", Out: svc + method + "Result",
		Display: lowerCamel(svc) + "." + method,
		NewExpr: c.newService(svc),
		Spans:   c.service.embeds(svc, "spans"),
	}
	for _, t := range []string{d.In, d.Out} {
		if c.service.types[t] != nil {
			return nil, fmt.Errorf("type %s exists in %s", t, dirService)
		}
	}
	base := dirService + "/" + snake(svc) + "_" + snake(method)
	if err := pl.add(p, base+".go", "usecase/method.go.tmpl", d); err != nil {
		return nil, err
	}
	if err := pl.add(p, base+"_test.go", "usecase/method_test.go.tmpl", d); err != nil {
		return nil, err
	}
	if newService {
		pl.note("Pass the new service what it needs in cmd/*/main.go (\"// Core.\" section):\n\n\t%[1]s := service.New%[2]s()%[3]s",
			lowerCamel(svc), svc, setTracer(lowerCamel(svc), d.Spans))
	}
	if !d.Spans {
		pl.note("%s does not embed spans, so %s starts no span. To trace its use cases, add the field\n\n\tspans\n\n"+
			"to the %s struct, start one in each use case (see Orders) and call SetTracer in cmd/*.", svc, d.Display, svc)
	}
	pl.note("Write %s in %s.go, then replace the stub test with real cases.", d.Display, base)
	pl.note("Serve it with one of:\n\n"+
		"\tgo run ./tools/hexgen handler http %[1]s\n"+
		"\tgo run ./tools/hexgen handler consumer %[1]s\n"+
		"\tgo run ./tools/hexgen handler cron %[1]s\n"+
		"\tgo run ./tools/hexgen handler rpc %[2]s", kebab(svc)+"."+method, kebab(svc))
	return pl, nil
}

// setTracer is the wiring line for a traced service, or "".
func setTracer(v string, spans bool) string {
	if !spans {
		return ""
	}
	return "\n\t" + v + ".SetTracer(tracing.New())"
}

func portArgs(ps []portField) string {
	var out []string
	for _, p := range ps {
		out = append(out, "<"+p.Type+">")
	}
	return strings.Join(out, ", ")
}

func splitList(s string) []string {
	var out []string
	for p := range strings.SplitSeq(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
