# Accounts API

`cmd/accounts` is the HTTP service that owns player accounts. It creates
accounts, checks passwords, and issues the JWTs that identify players. Its data
lives in Postgres: see [database.md](database.md).

**Status.** Signup, login, the leaderboard and the health checks are
implemented. Creating characters and the game server's auth check are not built
yet.

## Running it

Needs Docker and the [goose](https://github.com/pressly/goose) CLI.

```sh
docker run -d --name redoubt-db -e POSTGRES_PASSWORD=dev -e POSTGRES_DB=redoubt \
  -p 5432:5432 postgres:18

export DATABASE_URL='postgres://postgres:dev@localhost:5432/redoubt?sslmode=disable'
export JWT_SECRET='dev-secret'

GOOSE_DRIVER=postgres GOOSE_DBSTRING="$DATABASE_URL" goose -dir sql/migrations up
go run ./cmd/accounts
```

The service listens on `:8080`. It refuses to start if `DATABASE_URL` or
`JWT_SECRET` is unset, or if it can't reach the database.

## Conventions

- Request and response bodies are JSON. Timestamps are RFC 3339 in UTC.
- Request bodies are limited to 4 KiB, and unknown fields are rejected.
- Errors raised by the handlers have one shape: `{"error": "message"}`.
- A 500 Internal Server Error never includes the cause. That goes to the server log.

## `POST /accounts`

Creates an account.

```sh
curl localhost:8080/accounts -d '{"username":"mike","password":"password"}'
```

**201 Created**

```json
{
  "id": "96179bd6-66cd-4930-af98-ca85f71fcd2d",
  "username": "mike",
  "created_at": "2026-12-17T04:36:53.44952Z"
}
```

| Status | `error` | When |
|---|---|---|
| 400 Bad Request | `invalid request body` | Malformed JSON, an unknown field, or a body over 4 KiB |
| 400 Bad Request | `password must be between 8 and 72 characters` | Length is counted in bytes. 72 is bcrypt's input limit |
| 400 Bad Request | `username must be between 1 and 20 characters with no leading or trailing spaces` | |
| 400 Bad Request | `username contains invalid characters` | Control characters, zero-width characters, and any space other than the normal one. Letters in any language are allowed |
| 409 Conflict | `username taken` | Usernames are unique regardless of case: `Mike` conflicts with `mike` |

The handler checks the username's characters before it hashes the password or
runs a query. The other username rules are database constraints: the handler
inserts the row and maps the violated constraint's name to a response. There is
no "is this name free?" query first, so two simultaneous signups can't both
pass a check and then collide.

## `POST /tokens`

Exchanges a username and password for a token. The username is not
case-sensitive.

```sh
curl localhost:8080/tokens -d '{"username":"mike","password":"password"}'
```

**200 OK**

```json
{
  "token": "eyJhbGciOiJIUzI1NiIs...",
  "expires_at": "2026-12-18T04:36:53Z"
}
```

| Status | `error` | When |
|---|---|---|
| 400 Bad Request | `invalid request body` | Same rules as signup |
| 401 Unauthorized | `incorrect username or password` | Unknown username, wrong password, or a username signup would reject for its characters |

Every 401 case returns the same response, so its contents don't reveal whether a
username exists.

The token is an HS256 JWT, valid for 24 hours, carrying `account_id`,
`username` and `exp`. `expires_at` is the token's own `exp`, so the two can't
disagree. `internal/authtoken` issues and verifies tokens.

The game server won't accept this token directly. **Planned:** a client will
exchange it here for a join ticket, a JWT valid for about 60 seconds that names
one character, after this service checks that the account owns it. The game
server will verify the ticket locally with the same package and `JWT_SECRET`,
so it needs neither the accounts database nor a call back to this service.

## `GET /leaderboard`

Lists characters by XP, highest first, 20 per page. On an XP tie, whoever
reached it first ranks higher. No token is needed.

```sh
curl localhost:8080/leaderboard
curl "localhost:8080/leaderboard?cursor=$NEXT_CURSOR"
```

**200 OK** (entries shortened to one)

```json
{
  "entries": [
    { "username": "brian", "name": "Borin", "level": 49, "xp": 126000 }
  ],
  "next_cursor": "eyJ4cCI6MTA3MDAwLCJ4cF91cGRhdGVkX2F0Ijoi..."
}
```

- `entries` is `[]` when there are no characters, never `null`.
- `next_cursor` is present only when there is another page. Pass it back
  unchanged as `cursor` to get that page. Without `cursor`, or with an empty
  one, the response is the first page.
- There is no rank field. An entry's rank is its position in the list, counted
  from the first page.

| Status | `error` | When |
|---|---|---|
| 400 Bad Request | `invalid cursor` | The cursor isn't base64, doesn't contain JSON, or has no character ID or timestamp |

**How the cursor works.** It is URL-safe base64 over JSON holding the last
entry's `xp`, `xp_updated_at` and `id`, the three columns that define the
order. Clients should treat it as opaque. It isn't signed: a forged cursor only
starts the public list somewhere else. The query behind it is described in
[database.md](database.md#keyset-pagination).

The handler asks for 21 rows and returns 20. The extra row shows that another
page exists without a separate `COUNT(*)`, and without sending a cursor to an
empty page when the last page is exactly full.

Pages are read at different times, so a character whose XP changes between two
requests can show up twice or be missed.

## Health checks

| Route | Meaning |
|---|---|
| `GET /healthz` | The process is up. Always 200 OK |
| `GET /readyz` | Postgres answered a ping within 2 seconds: 200 OK, otherwise 503 Service Unavailable |

They're separate so that a database outage marks the service as unready without
making a supervisor restart a healthy process.

## Known limitations

- **Login timing.** An unknown username is rejected without running bcrypt, so
  it returns faster than a wrong password. The response bodies match, but the
  timing can still reveal whether a username exists. Signup also reveals this,
  through 409 Conflict.
- **Out of scope for v1:** rate limiting, email verification, password reset,
  and refresh tokens.

## Testing

```sh
go test ./internal/accounts -v   # needs a running Docker daemon
```

The account, token and leaderboard tests send requests through the real router
to a real `postgres:18` container, using the harness described in
[database.md](database.md#testing).

| Area | What's checked |
|---|---|
| Signup | Response fields. Duplicate usernames, exact and in a different case. Bad bodies, password lengths 7 and 73, and username rules (including null, newline and zero-width characters), each matched by status code **and** message, so a case can't pass because a different check rejected it |
| Login | Round trip: the returned token verifies, names the right account, and expires at `expires_at`. Wrong password, unknown user and a null in the username give the same 401 Unauthorized. Bad bodies |
| Leaderboard | Empty list is `[]`. Fields and order across two accounts. Following `next_cursor` through 45 characters returns each exactly once in 3 pages, with a group tied on XP and timestamp across the first page boundary. Exactly 20 characters gives no `next_cursor`. Bad cursors: not base64, not JSON, `{}`, and one with only `xp` |
| Health | `/readyz` with the database up and down, using a stub in place of the connection pool |
