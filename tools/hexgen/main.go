// Command hexgen generates code that follows this template's layout: use
// cases, outbound repositories and inbound handlers, with their tests.
//
// It only creates files. It never edits a file that exists; instead it
// prints what to add to cmd/*/main.go. Run it from anywhere in the service:
//
//	go run ./tools/hexgen usecase payments                # new service
//	go run ./tools/hexgen usecase payments.Refund         # new use case
//	go run ./tools/hexgen repository payment -fields amount_cents:int64,currency:string
//	go run ./tools/hexgen handler http payments.Refund -route "POST /v1/payments/{id}/refund"
//	go run ./tools/hexgen handler rpc payments
//	go run ./tools/hexgen handler consumer payments.Refund -topic payments.v1.refund-requested
//	go run ./tools/hexgen handler cron payments.Refund
//
// See docs/guides/generate-code.md.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

const usage = `hexgen generates code in this template's layout. It only creates files.

Usage:
  hexgen usecase <service>                     new service in internal/core/service
          [-ports Port1,Port2]                 ports (interfaces in internal/core/service) it uses
  hexgen usecase <service>.<Method>            new use case (method + input/result + test)
  hexgen repository <entity>                   domain type, port, fake, contract suite,
          [-fields name:type,...]              migration, sqlc queries, Postgres adapter
          [-table name]                        (types: string int32 int64 bool float64 time)
  hexgen handler http <service>.<Method>       JSON over HTTP (net/http)
          [-route "POST /v1/x/{id}"]
  hexgen handler rpc <service>                 Connect / gRPC: .proto + server for every use case
  hexgen handler consumer <service>.<Method>   message handler
          [-topic name]
  hexgen handler cron <service>.<Method>       scheduled job
          [-name job-name]

Flags for every command:
  -dry-run   list the files without writing them
  -C dir     run in dir (default: the current folder)
`

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "hexgen:", err)
		os.Exit(1)
	}
}

// opts are the flags of every command; each command reads the ones it uses.
type opts struct {
	dryRun bool
	dir    string
	ports  string
	fields string
	table  string
	route  string
	topic  string
	name   string
}

func run(args []string, stdout io.Writer) error {
	var o opts
	fs := flag.NewFlagSet("hexgen", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.BoolVar(&o.dryRun, "dry-run", false, "")
	fs.StringVar(&o.dir, "C", ".", "")
	fs.StringVar(&o.ports, "ports", "", "")
	fs.StringVar(&o.fields, "fields", "", "")
	fs.StringVar(&o.table, "table", "", "")
	fs.StringVar(&o.route, "route", "", "")
	fs.StringVar(&o.topic, "topic", "", "")
	fs.StringVar(&o.name, "name", "", "")

	pos, err := parseInterleaved(fs, args)
	if errors.Is(err, flag.ErrHelp) || (err == nil && len(pos) == 0) {
		_, _ = fmt.Fprint(stdout, usage)
		return flag.ErrHelp
	}
	if err != nil {
		return fmt.Errorf("%w\n\n%s", err, usage)
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	allow := func(cmd string, names ...string) error {
		ok := map[string]bool{"dry-run": true, "C": true}
		for _, n := range names {
			ok[n] = true
		}
		for n := range set {
			if !ok[n] {
				return fmt.Errorf("%s does not take -%s", cmd, n)
			}
		}
		return nil
	}

	p, err := findProject(o.dir, stdout)
	if err != nil {
		return err
	}
	var pl *plan
	switch {
	case pos[0] == "usecase" && len(pos) == 2:
		if err := allow("usecase", "ports"); err != nil {
			return err
		}
		pl, err = p.usecase(pos[1], o.ports)
	case pos[0] == "repository" && len(pos) == 2:
		if err := allow("repository", "fields", "table"); err != nil {
			return err
		}
		pl, err = p.repository(pos[1], o.fields, o.table)
	case pos[0] == "handler" && len(pos) == 3:
		pl, err = p.handler(pos[1], pos[2], o, allow)
	default:
		return fmt.Errorf("unknown command %q\n\n%s", strings.Join(pos, " "), usage)
	}
	if err != nil {
		return err
	}
	return p.apply(pl, o.dryRun)
}

// parseInterleaved lets flags come before, between or after the
// positional arguments.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func (p *project) handler(kind, arg string, o opts, allow func(string, ...string) error) (*plan, error) {
	switch kind {
	case "http":
		if err := allow("handler http", "route"); err != nil {
			return nil, err
		}
		return p.httpHandler(arg, o.route)
	case "rpc":
		if err := allow("handler rpc"); err != nil {
			return nil, err
		}
		return p.rpcHandler(arg)
	case "consumer":
		if err := allow("handler consumer", "topic"); err != nil {
			return nil, err
		}
		return p.consumerHandler(arg, o.topic)
	case "cron":
		if err := allow("handler cron", "name"); err != nil {
			return nil, err
		}
		return p.cronHandler(arg, o.name)
	}
	return nil, fmt.Errorf("unknown handler kind %q: want http, rpc, consumer or cron", kind)
}
