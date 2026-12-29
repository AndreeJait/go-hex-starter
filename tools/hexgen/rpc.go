package main

import (
	"fmt"
	"strings"
)

// protoTypes maps basic Go types to proto3 scalar types. Times and
// durations travel as strings (RFC 3339, Go duration), like the JSON API.
var protoTypes = map[string]string{
	"string": "string", "bool": "bool", "int": "int64", "int64": "int64", "int32": "int32",
	"uint": "uint64", "uint64": "uint64", "uint32": "uint32", "float64": "double", "float32": "float",
	"time.Time": "string", "time.Duration": "string",
}

type pfield struct {
	Type  string // proto type
	Name  string // proto field name (snake_case)
	Value string // Go expression for the response field (response only)
	GoID  string // Go field name in the generated message
}

type rpcMethod struct {
	Name      string
	Req       []pfield
	Resp      []pfield
	ReqVar    string   // "req", or "_" when the request has no fields
	Prelude   []string // statements that parse times and durations
	Assign    string
	Args      string
	RespValue string // the response literal's body, braces included
	TODO      []string
	Required  []pfield // string fields, checked before the use case runs
}

type rpcData struct {
	Svc       string // "Payments"
	SvcVar    string
	Display   string
	ProtoPkg  string // "payments" (package payments.v1)
	Service   string // "PaymentsService"
	PbPkg     string // "paymentsv1"
	ConnPkg   string // "paymentsv1connect"
	Methods   []rpcMethod
	NewExpr   string
	ProtoPath string
}

func (p *project) rpcHandler(arg string) (*plan, error) {
	if strings.Contains(arg, ".") {
		return nil, fmt.Errorf("%q: handler rpc takes a service (like payments) and serves all its use cases", arg)
	}
	c, err := p.loadCore()
	if err != nil {
		return nil, err
	}
	svc := camel(arg)
	if !c.service.isStruct(svc) {
		return nil, fmt.Errorf("service %s not found in %s (create it with: hexgen usecase %s)", svc, dirService, kebab(svc))
	}
	d := rpcData{
		Svc: svc, SvcVar: lowerCamel(svc), Display: spaced(svc), ProtoPkg: joined(svc),
		Service: svc + "Service", NewExpr: c.newService(svc),
	}
	d.PbPkg = d.ProtoPkg + "v1"
	d.ConnPkg = d.PbPkg + "connect"
	d.ProtoPath = dirProto + "/" + d.ProtoPkg + "/v1/" + d.ProtoPkg + ".proto"

	pl := &plan{}
	for _, name := range c.exportedMethods(svc) {
		if name == "Handler" {
			pl.note("Skipped %s.Handler: the server type has a Handler method of its own.", svc)
			continue
		}
		uc, err := c.useCase(svc, name)
		if err == nil {
			err = uc.paramsMappable()
		}
		if err != nil {
			pl.note("Skipped: %v", err)
			continue
		}
		d.Methods = append(d.Methods, rpcMethodFor(uc))
	}
	if len(d.Methods) == 0 {
		return nil, fmt.Errorf("%s has no use case hexgen can serve over RPC (add one with: hexgen usecase %s.<Method>)", svc, kebab(svc))
	}

	base := dirRPC + "/" + snake(svc)
	if err := pl.add(p, d.ProtoPath, "handler/rpc.proto.tmpl", d); err != nil {
		return nil, err
	}
	// The server imports code buf generates from the .proto (make generate).
	if err := pl.add(p, base+".go", "handler/rpc.go.tmpl", d); err != nil {
		return nil, err
	}
	if err := pl.add(p, base+"_test.go", "handler/rpc_test.go.tmpl", d); err != nil {
		return nil, err
	}
	pl.note("Generate the protobuf and Connect code (the server does not build before this):\n\n\tmake generate")
	pl.note(`Serve it in cmd/api/main.go, next to rpc.NewServer(orders, pages):

	mux.Handle(rpc.New%[1]sServer(%[2]s).Handler(
		connect.WithInterceptors(otelInt),
		connectkit.ServerOptions(log, cfg.RequestTimeout),
		limitRPC,
	))

and add %[3]s.%[4]sName to connectkit.MountHealthAndReflection.`, svc, d.SvcVar, d.ConnPkg, d.Service)
	return pl, nil
}

func rpcMethodFor(uc *useCase) rpcMethod {
	m := rpcMethod{Name: uc.Method, ReqVar: "_"}
	taken := []string{"ctx", "req", "out", "err", "s", "v", "validate"}
	errDeclared := false
	value := map[string]string{} // field name -> Go expression of the core type
	for _, f := range uc.Fields {
		if f.Skip == "unexported" {
			continue
		}
		if f.Skip != "" {
			m.TODO = append(m.TODO, fmt.Sprintf("%s (%s): %s; set it by hand", f.Name, f.Typ.Qual, f.Skip))
			continue
		}
		m.ReqVar = "req"
		m.Req = append(m.Req, pfield{Type: protoTypes[f.Typ.Basic], Name: f.Key})
		raw := "req.Get" + protoGoName(f.Key) + "()"
		if f.Typ.Basic == "string" {
			m.Required = append(m.Required, pfield{Name: f.Key, Value: raw})
		}
		v := raw
		switch f.Typ.Basic {
		case "int":
			v = "int(" + raw + ")"
		case "uint":
			v = "uint(" + raw + ")"
		case "time.Time", "time.Duration":
			v = safeIdent(lowerCamel(f.Name), lowerCamel(f.Name)+"Value", taken...)
			taken = append(taken, v)
			parse := "time.Parse(time.RFC3339Nano, " + raw + ")"
			if f.Typ.Basic == "time.Duration" {
				parse = "time.ParseDuration(" + raw + ")"
			}
			m.Prelude = append(m.Prelude,
				v+", err := "+parse,
				"if err != nil {",
				fmt.Sprintf("\treturn nil, apierr.From(fmt.Errorf(\"%%w: %s: %%w\", domain.ErrInvalid, err))", f.Key), // two %w: both errors stay matchable
				"}")
			errDeclared = true
		}
		value[f.Name] = toCore(f.Typ, v)
	}
	m.Args = callArgs(uc, func(f field) string { return value[f.Name] })

	toProto := func(t typ, v string) string {
		b := fromCore(t, v)
		switch t.Basic {
		case "int":
			return "int64(" + b + ")"
		case "uint":
			return "uint64(" + b + ")"
		case "time.Time":
			return b + ".Format(time.RFC3339Nano)"
		case "time.Duration":
			return b + ".String()"
		}
		return b
	}
	switch uc.OutMode {
	case "value":
		m.Resp = []pfield{{Type: protoTypes[uc.Out.Basic], Name: "result", GoID: "Result", Value: toProto(uc.Out, "out")}}
	case "struct":
		for _, f := range uc.OutFlds {
			if f.Skip == "unexported" {
				continue
			}
			if f.Skip != "" {
				m.TODO = append(m.TODO, fmt.Sprintf("result %s (%s): %s", f.Name, f.Typ.Qual, f.Skip))
				continue
			}
			m.Resp = append(m.Resp, pfield{Type: protoTypes[f.Typ.Basic], Name: f.Key,
				GoID: protoGoName(f.Key), Value: toProto(f.Typ, "out."+f.Name)})
		}
	}
	var kv []string
	for _, f := range m.Resp {
		kv = append(kv, f.GoID+": "+f.Value)
	}
	m.RespValue = literal(kv)
	op := ":="
	switch {
	case len(m.Resp) > 0:
		m.Assign = "out, err :="
	case uc.OutMode == "error":
		if errDeclared {
			op = "="
		}
		m.Assign = "err " + op
	default:
		if errDeclared {
			op = "="
		}
		m.Assign = "_, err " + op
	}
	return m
}
