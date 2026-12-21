package main

import (
	"go/token"
	"strings"
	"unicode"
)

// initialisms are written in upper case in Go names, as Go code review
// comments ask: UserID, not UserId.
var initialisms = map[string]bool{
	"api": true, "html": true, "http": true, "id": true, "ip": true, "json": true, "rpc": true,
	"sql": true, "tcp": true, "ttl": true, "uri": true, "url": true, "uuid": true, "xml": true,
}

// words splits a name in any common style ("payment_methods",
// "payment-methods", "PaymentMethods", "paymentMethods", "HTTPServer") into
// lower-case words.
func words(s string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
			cur = nil
		}
	}
	rs := []rune(s)
	for i, r := range rs {
		switch {
		case r == '_' || r == '-' || r == ' ' || r == '.' || r == '/':
			flush()
		case unicode.IsUpper(r):
			if i > 0 && (unicode.IsLower(rs[i-1]) || unicode.IsDigit(rs[i-1]) ||
				(unicode.IsUpper(rs[i-1]) && i+1 < len(rs) && unicode.IsLower(rs[i+1]))) {
				flush()
			}
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	return out
}

func title(w string) string {
	if initialisms[w] {
		return strings.ToUpper(w)
	}
	return strings.ToUpper(w[:1]) + w[1:]
}

// camel returns the exported Go name: "payment_id" -> "PaymentID".
func camel(s string) string {
	var b strings.Builder
	for _, w := range words(s) {
		b.WriteString(title(w))
	}
	return b.String()
}

// lowerCamel returns the unexported Go name: "PaymentID" -> "paymentID",
// "ID" -> "id".
func lowerCamel(s string) string {
	ws := words(s)
	if len(ws) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(ws[0])
	for _, w := range ws[1:] {
		b.WriteString(title(w))
	}
	return b.String()
}

func snake(s string) string  { return strings.Join(words(s), "_") }
func kebab(s string) string  { return strings.Join(words(s), "-") }
func joined(s string) string { return strings.Join(words(s), "") }
func spaced(s string) string { return strings.Join(words(s), " ") }

// sqlcName is the Go name sqlc gives a column: each "_" part title-cased,
// with only "id" as an initialism (sqlc's default).
func sqlcName(column string) string {
	var b strings.Builder
	for p := range strings.SplitSeq(column, "_") {
		if p == "" {
			continue
		}
		if p == "id" {
			b.WriteString("ID")
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]) + p[1:])
	}
	return b.String()
}

// protoGoName is the Go name protoc-gen-go gives a proto field
// ("customer_id" -> "CustomerId"), following protogen.GoCamelCase.
func protoGoName(s string) string {
	var b []byte
	isLower := func(c byte) bool { return 'a' <= c && c <= 'z' }
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '_' && i == 0:
			b = append(b, 'X')
		case c == '_' && i+1 < len(s) && isLower(s[i+1]):
		case '0' <= c && c <= '9':
			b = append(b, c)
		default:
			if isLower(c) {
				c -= 'a' - 'A'
			}
			b = append(b, c)
			for ; i+1 < len(s) && isLower(s[i+1]); i++ {
				b = append(b, s[i+1])
			}
		}
	}
	return string(b)
}

// safeIdent returns name, or alt if name is a Go keyword or in taken.
func safeIdent(name, alt string, taken ...string) string {
	if name == "" || token.IsKeyword(name) {
		return alt
	}
	for _, t := range taken {
		if name == t {
			return alt
		}
	}
	return name
}
