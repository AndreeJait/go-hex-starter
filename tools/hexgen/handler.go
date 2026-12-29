package main

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

// xfield is a field of a request, response or message type an adapter
// declares for a use case.
type xfield struct {
	Name string // Go name
	Type string // Go type (basic: string, int64, time.Time...)
	Key  string // snake_case name
	Tag  string // json tag value
	Note string // TODO comment for fields hexgen does not map
}

// mapping is what every inbound adapter needs to call a use case.
type mapping struct {
	Name     string // adapter function or type prefix: "PaymentsRefund"
	Svc      string // "Payments"
	SvcVar   string // "payments", the variable in cmd/*/main.go
	Method   string
	Display  string   // "payments.Refund"
	In       []xfield // request / message fields
	InTODO   []xfield // input fields hexgen does not map
	Out      []xfield // response fields
	OutTODO  []xfield
	Args     string // ", service.X{A: req.A}" with src = req
	Assign   string // "out, err :=", "_, err :=" or "err :="
	OutValue string // response literal body, braces included: "{A: out.A}"
	HasOut   bool   // the use case returns a value
	NewExpr  string // builds the service in tests
}

// newMapping reads <svc>.<Method> and maps its input from src (the request
// variable) and its result from out.
func (p *project) newMapping(arg, src string) (*useCase, *mapping, error) {
	svc, method, err := splitUseCase(arg)
	if err != nil {
		return nil, nil, err
	}
	c, err := p.loadCore()
	if err != nil {
		return nil, nil, err
	}
	uc, err := c.useCase(svc, method)
	if err != nil {
		return nil, nil, err
	}
	if err := uc.paramsMappable(); err != nil {
		return nil, nil, err
	}
	m := &mapping{
		Name: svc + method, Svc: svc, SvcVar: lowerCamel(svc), Method: method,
		Display: uc.Display, NewExpr: c.newService(svc),
	}
	for _, f := range uc.Fields {
		if f.Skip == "unexported" {
			continue // internal to the core: not the adapter's business
		}
		if f.Skip != "" {
			m.InTODO = append(m.InTODO, xfield{Name: f.Name, Note: fmt.Sprintf("%s (%s): %s; set it by hand", f.Name, f.Typ.Qual, f.Skip)})
			continue
		}
		m.In = append(m.In, xfield{Name: f.Name, Type: f.Typ.Basic, Key: f.Key, Tag: f.Key})
	}
	m.Args = callArgs(uc, func(f field) string { return toCore(f.Typ, src+"."+f.Name) })

	switch uc.OutMode {
	case "error":
		m.Assign = "err :="
	case "value":
		m.Assign, m.HasOut = "out, err :=", true
		m.Out = []xfield{{Name: "Result", Type: uc.Out.Basic, Key: "result", Tag: "result"}}
		m.OutValue = literal([]string{"Result: " + fromCore(uc.Out, "out")})
	case "struct":
		m.HasOut = true
		var vals []string
		for _, f := range uc.OutFlds {
			if f.Skip == "unexported" {
				continue
			}
			if f.Skip != "" {
				m.OutTODO = append(m.OutTODO, xfield{Name: f.Name, Note: fmt.Sprintf("%s (%s): %s", f.Name, f.Typ.Qual, f.Skip)})
				continue
			}
			m.Out = append(m.Out, xfield{Name: f.Name, Type: f.Typ.Basic, Key: f.Key, Tag: f.Key})
			vals = append(vals, f.Name+": "+fromCore(f.Typ, "out."+f.Name))
		}
		m.OutValue = literal(vals)
		m.Assign = "out, err :="
		if len(vals) == 0 {
			m.Assign = "_, err :="
		}
	}
	return uc, m, nil
}

// callArgs is the argument list after ctx: the input struct literal, or
// the parameters, each from value(field).
func callArgs(uc *useCase, value func(field) string) string {
	switch uc.InMode {
	case "struct":
		var kv []string
		for _, f := range mapped(uc.Fields) {
			kv = append(kv, f.Name+": "+value(f))
		}
		return ", " + uc.In.Qual + literal(kv)
	case "params":
		var vs []string
		for _, f := range uc.Fields {
			vs = append(vs, value(f))
		}
		return ", " + strings.Join(vs, ", ")
	}
	return ""
}

// toCore converts a value of the basic type to t (domain.Status(x)).
func toCore(t typ, v string) string {
	if t.Named() {
		return t.Qual + "(" + v + ")"
	}
	return v
}

// fromCore converts a value of type t to its basic type (string(x)).
func fromCore(t typ, v string) string {
	if t.Named() {
		return t.Basic + "(" + v + ")"
	}
	return v
}

type httpData struct {
	*mapping
	Route        string // "POST /v1/payments/refund"
	Verb         string
	SamplePath   string // the path with wildcards filled in, for the test
	Body         bool   // the request body is JSON
	FromPath     []xfield
	FromQuery    []xfield
	HasReq       bool
	Required     []xfield // checked by the generated Validate: strings and times
	RequiredBody []xfield // the ones read from the JSON body
}

var wildcard = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)(\.\.\.)?\}`)

func (p *project) httpHandler(arg, route string) (*plan, error) {
	_, m, err := p.newMapping(arg, "req")
	if err != nil {
		return nil, err
	}
	if route == "" {
		route = "POST /v1/" + kebab(m.Svc) + "/" + kebab(m.Method)
	}
	verb, path, ok := strings.Cut(strings.TrimSpace(route), " ")
	path = strings.TrimSpace(path)
	if !ok || !strings.HasPrefix(path, "/") || strings.ToUpper(verb) != verb {
		return nil, fmt.Errorf(`-route %q: want "<METHOD> /path", like "POST /v1/payments/{id}/refund"`, route)
	}
	d := httpData{mapping: m, Route: verb + " " + path, Verb: verb, HasReq: len(m.In) > 0}
	d.Body = verb == http.MethodPost || verb == http.MethodPut || verb == http.MethodPatch

	byKey := map[string]int{}
	for i, f := range m.In {
		byKey[f.Key] = i
	}
	fromPath := map[string]bool{}
	for _, w := range wildcard.FindAllStringSubmatch(path, -1) {
		key := snake(w[1])
		i, ok := byKey[key]
		if !ok {
			return nil, fmt.Errorf("-route: wildcard {%s} matches no input field of %s (fields: %s)", w[1], m.Display, keys(m.In))
		}
		if m.In[i].Type != "string" {
			return nil, fmt.Errorf("-route: wildcard {%s} is a %s field; only string fields can come from the path", w[1], m.In[i].Type)
		}
		fromPath[key] = true
		m.In[i].Tag = "-"
		d.FromPath = append(d.FromPath, xfield{Name: m.In[i].Name, Key: w[1]})
	}
	d.SamplePath = wildcard.ReplaceAllString(path, "x")
	if !d.Body {
		for i, f := range m.In {
			if fromPath[f.Key] {
				continue
			}
			m.In[i].Tag = "-"
			if f.Type == "string" {
				d.FromQuery = append(d.FromQuery, xfield{Name: f.Name, Key: f.Key})
				continue
			}
			m.InTODO = append(m.InTODO, xfield{Name: f.Name,
				Note: fmt.Sprintf("%s (%s): parse it from r.URL.Query().Get(%q)", f.Name, f.Type, f.Key)})
		}
	}
	if d.Body && len(d.FromPath) == len(m.In) && len(m.InTODO) == 0 {
		d.Body = false // nothing to read from the body
	}
	for _, f := range m.In {
		if f.Type != "string" && f.Type != "time.Time" {
			continue // 0 and false may be fine
		}
		d.Required = append(d.Required, f)
		if !fromPath[f.Key] {
			d.RequiredBody = append(d.RequiredBody, f)
		}
	}

	pl := &plan{}
	base := dirHTTP + "/" + snake(m.Svc) + "_" + snake(m.Method)
	if err := pl.add(p, base+".go", "handler/http.go.tmpl", d); err != nil {
		return nil, err
	}
	if err := pl.add(p, base+"_test.go", "handler/http_test.go.tmpl", d); err != nil {
		return nil, err
	}
	pl.note("Register the route in cmd/api/main.go, next to httpapi.NewHandler(orders, pages).Register(rest):\n\n\trest.Handle(%q, httpapi.%s(%s))",
		d.Route, m.Name, m.SvcVar)
	if !strings.HasPrefix(path, "/v1/") {
		pl.note("Note: cmd/api mounts the rest mux under /v1/. Mount %s on mux yourself, or use a /v1/ route.", path)
	}
	if d.Body {
		pl.note("Change the rules in %sRequest.Validate to fit: hexgen only requires strings and times.", m.Name)
	}
	pl.note("Add test cases for the request and response mapping in %s_test.go.", base)
	return pl, nil
}

func keys(fs []xfield) string {
	var ks []string
	for _, f := range fs {
		ks = append(ks, f.Key)
	}
	if len(ks) == 0 {
		return "none"
	}
	return strings.Join(ks, ", ")
}

type consumerData struct {
	*mapping
	Topic string
}

func (p *project) consumerHandler(arg, topic string) (*plan, error) {
	_, m, err := p.newMapping(arg, "m")
	if err != nil {
		return nil, err
	}
	if topic == "" {
		topic = joined(m.Svc) + ".v1." + kebab(m.Method)
	}
	if m.Assign == "out, err :=" {
		m.Assign = "_, err :="
	}
	d := consumerData{mapping: m, Topic: topic}
	pl := &plan{}
	base := dirConsumer + "/" + snake(m.Svc) + "_" + snake(m.Method)
	if err := pl.add(p, base+".go", "handler/consumer.go.tmpl", d); err != nil {
		return nil, err
	}
	if err := pl.add(p, base+"_test.go", "handler/consumer_test.go.tmpl", d); err != nil {
		return nil, err
	}
	pl.note("If the publisher has a payload type in api/events, use it instead of %sMessage.", m.Name)
	pl.note(`Subscribe in cmd/worker/main.go, with the same middleware as ConfirmOrders:

	handle%[1]s := pubsub.Chain(consumer.%[1]s(%[2]s),
		otelkit.Consume(),
		middleware.Log(log),
		middleware.DeadLetter(kafkaPub),
		middleware.Retry(retryPolicy),
		middleware.Idempotent(idempg.New(pool), cfg.IdempotencyTTL),
		middleware.Recover(),
	)
	a.Add("consume %[3]s", app.ComponentFunc(func(ctx context.Context) error {
		return sub.Subscribe(ctx, %[3]q, handle%[1]s)
	}))`, m.Name, m.SvcVar, topic)
	return pl, nil
}

type cronData struct {
	*mapping
	JobName  string
	Params   string // ", in service.X" or ", maxAge time.Duration, limit int"
	ZeroArgs string // ", *new(service.X)" for the test
	CallArgs string
	LogOut   bool
}

func (p *project) cronHandler(arg, name string) (*plan, error) {
	uc, m, err := p.newMapping(arg, "in")
	if err != nil {
		return nil, err
	}
	if name == "" {
		name = kebab(m.Svc) + "-" + kebab(m.Method)
	}
	d := cronData{mapping: m, JobName: name}
	// A job takes the use case's input as constructor arguments, like
	// cron.ExpirePending(orders, every, maxAge, batch, log).
	taken := []string{"svc", "every", "log", "ctx", "err", "out"}
	var params, zeros, args []string
	switch uc.InMode {
	case "struct":
		params, zeros, args = []string{"in " + uc.In.Qual}, []string{uc.In.Qual + "{}"}, []string{"in"}
	case "params":
		for _, pa := range uc.Params {
			n := safeIdent(pa.Name, pa.Name+"Arg", taken...)
			params = append(params, n+" "+pa.Expr)
			zeros = append(zeros, zeroOf(pa))
			args = append(args, n)
		}
	}
	join := func(s []string) string {
		if len(s) == 0 {
			return ""
		}
		return ", " + strings.Join(s, ", ")
	}
	d.Params, d.ZeroArgs, d.CallArgs = join(params), join(zeros), join(args)
	// The job logs the result, whatever its type.
	d.LogOut = uc.OutMode != "error"
	if d.LogOut {
		m.Assign = "out, err :="
	}

	pl := &plan{}
	base := dirCron + "/" + snake(m.Svc) + "_" + snake(m.Method)
	if err := pl.add(p, base+".go", "handler/cron.go.tmpl", d); err != nil {
		return nil, err
	}
	if err := pl.add(p, base+"_test.go", "handler/cron_test.go.tmpl", d); err != nil {
		return nil, err
	}
	argHint := strings.TrimPrefix(d.CallArgs, ", ")
	if argHint != "" {
		argHint = ", <" + strings.ReplaceAll(argHint, ", ", ">, <") + ">"
	}
	pl.note("Add the job in cmd/scheduler/main.go, next to cron.ExpirePending (add a Config field for its schedule):\n\n"+
		"\tif err := sched.Add(cron.%s(%s, every%s, log)); err != nil {\n\t\treturn err\n\t}", m.Name, m.SvcVar, argHint)
	return pl, nil
}

// zeroOf is the zero value of a use-case parameter, for adapter tests.
func zeroOf(pa param) string {
	switch {
	case pa.Typ.Struct, pa.Typ.Basic == "time.Time" && !pa.Typ.Named():
		return pa.Expr + "{}"
	case pa.Typ.Basic == "string":
		return `""`
	case pa.Typ.Basic == "bool":
		return "false"
	case pa.Typ.Basic != "":
		return "0"
	case strings.HasPrefix(pa.Expr, "*"), strings.HasPrefix(pa.Expr, "[]"), strings.HasPrefix(pa.Expr, "map["):
		return "nil"
	}
	return "*new(" + pa.Expr + ")"
}

// literal is the body of a composite literal: on one line for up to two
// fields, else one field per line.
func literal(kv []string) string {
	if len(kv) <= 2 {
		return "{" + strings.Join(kv, ", ") + "}"
	}
	return "{\n" + strings.Join(kv, ",\n") + ",\n}"
}
