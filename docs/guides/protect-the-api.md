# Validate, page and limit requests

What the API does with a request before your use case runs, and how to do the same for your own
endpoints. The `orders` endpoints show each part.

!!! success "Checked"
    The end-to-end tests run the built binaries: `TestValidationListAndCORS`,
    `TestRateLimitIsShared` (two API instances, one limit) and `TestAPIWorksWithoutRedis`.

## Validation

A wrong request gets one answer that lists **every** wrong field:

```sh
curl -s -XPOST localhost:8080/v1/orders -H 'content-type: application/json' -d '{"currency":"usd"}'
```

```json
{"error":{"code":"invalid","message":"customer_id is required, amount_cents must be at least 1, currency must be 3 upper-case letters, like USD",
  "fields":[
    {"field":"customer_id","message":"is required"},
    {"field":"amount_cents","message":"must be at least 1"},
    {"field":"currency","message":"must be 3 upper-case letters, like USD"}]}}
```

Connect and gRPC clients get `invalid_argument` with the same list as `google.rpc.BadRequest`
details.

The rules are in `internal/adapter/inbound/request`, shared by both APIs:

```go
func CheckCreateOrder(in service.CreateOrder) error {
	var v validate.Validator
	v.Check("customer_id", validate.Required(in.CustomerID), validate.MaxLen(in.CustomerID, 64))
	v.Check("amount_cents", validate.Min(in.AmountCents, 1))
	...
	return v.Err()
}
```

A handler made by [hexgen](generate-code.md) has a `Validate` method that requires every string and
time. Change its rules to fit.

**Request checks do not replace domain rules.** The domain checks its own rules again, because the
consumer and the jobs call it too. The core cannot import `validate`: it stays free of
other modules.

## Lists in pages

`GET /v1/orders` returns the newest orders first, 20 at a time (`page_size` up to 100):

```sh
curl -s 'localhost:8080/v1/orders?page_size=2'
# {"items":[...],"next_cursor":"kX0c..."}
curl -s 'localhost:8080/v1/orders?page_size=2&cursor=kX0c...'
```

The last page has no `next_cursor`. The cursor holds the position of the last order (its
`created_at` and `id`), so late pages are as fast as the first, and orders added meanwhile do
not shift the next page.

Cursors are signed with `CURSOR_SECRET` (at least 16 characters, the same in every instance). A
changed cursor is a 400. They are signed, not encrypted: clients can read what is inside.

To add a list for another type, copy these parts:

| Part | Orders example |
|---|---|
| Port and use case: a position and a limit | `service.OrderRepository.List`, `Orders.List` |
| Contract test: pages have no gaps or repeats | `ListInPages` in `coretest/contract.go` |
| Query on the sort columns, ending in a unique one | `ListOrders` in `db/queries/orders.sql` |
| Index on the same columns | `db/migrations/00003_orders_list.sql` |
| Cursor and page size | `request.OrderPages` |

## Rate limit

Each client IP may send `RATE_LIMIT_PER_MINUTE` requests (default 600), counted in Redis for all
instances and both APIs together. All of them may come at once; after that, one comes back every
1/600 of a minute. Over the limit the answer is `429` with `Retry-After` in seconds
(`resource_exhausted` over Connect). `/livez` and `/readyz` are not limited.

| Setting | Meaning |
|---|---|
| `RATE_LIMIT_PER_MINUTE=0` | No limit |
| `TRUSTED_PROXIES=10.0.0.0/8` | Networks of your load balancers. **Set it behind a proxy**: without it, all clients behind the proxy share one limit |

**If Redis is down, requests go through** without a limit, with an error in the log for each. Redis
gets 100 ms to answer, so requests are a little slower, and it is not part of `/readyz`.

To count by user instead of by IP, change the key in `cmd/api/ratelimit.go`, for example with
`httpx.RateLimitBy` and the token's subject after `httpx.Authenticate`.

## Browsers

`CORS_ALLOWED_ORIGINS=https://app.example.com` lets pages on that origin call the API. Empty means
none. CORS only tells browsers what a page may read: it does not protect the API from other
clients. Every response also has `X-Content-Type-Options`, `X-Frame-Options` and
`Referrer-Policy`.
