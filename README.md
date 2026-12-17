# Redoubt

[![CI](https://github.com/mike-moseley/Redoubt/actions/workflows/ci.yml/badge.svg)](https://github.com/mike-moseley/Redoubt/actions/workflows/ci.yml)

A multiplayer terminal roguelike/city-builder with MUD-like combat, written in Go.

## Backend Highlights

- **[Accounts API](docs/api.md)**: an HTTP service for signup and login with bcrypt and JWTs. Username rules are database constraints that the handlers map to HTTP errors, so there's no race between checking a name and inserting it.
- **[Leaderboard query: 241 ms to 0.08 ms](docs/database.md#leaderboard-performance-00005--00007)**: profiled with `EXPLAIN ANALYZE` on 500k seeded characters, then fixed with a view change and an index in leaderboard order.
- **[Tests against real Postgres](docs/database.md#testing)**: queries and account handlers run against a `postgres:18` container, locally and in CI, instead of mocks.

## Overview

A headless game server, a terminal client, and an HTTP [accounts service](#accounts-service) (in progress). The server owns all game state authoritatively. Clients send intents, receive field-of-view snapshots, and render them via [Bubble Tea](https://github.com/charmbracelet/bubbletea).

## Architecture

### Server

Runs a tick-based simulation at ~6.7 ticks per second (150ms intervals). Each tick:

1. Applies each player's pending move (one per player per tick; a newer move replaces an older one)
2. Computes each player's field of view and sends a snapshot to their client

Chat is broadcast as it arrives instead of waiting for a tick. Combat, construction and NPC movement are planned and will run as steps of the same tick.

Concurrency is handled via channels — a single game loop goroutine owns all world state. Connected clients each run in their own goroutine and communicate with the game loop through a shared inbound channel. The game loop writes responses to per-session outbound channels. No mutexes needed — only the game loop goroutine ever touches the ECS store.

Four event types flow through the inbound channel: tick events, connect/disconnect events, and `protocol.ClientEnvelope` (wrapping all player commands). All implement a marker interface so the channel is typed and the game loop dispatches via type switch. Inside a `ClientEnvelope` case, an inner switch on `Type` handles `TypeMove` and `TypeChatMessage`.

### Client

Runs a Bubble Tea TUI. Holds a local snapshot of the last FOV update received from the server. Key presses are translated to intents and sent to the server — the client never mutates game state directly. Bubble Tea handles terminal diffing internally so the client re-renders the full snapshot each frame.

Two panes rendered with Lip Gloss borders: a game viewport (map tiles + entities) and a chat area (`bubbles/viewport` for scroll history + `bubbles/textinput` for input). Active pane is highlighted green, inactive gray. Modal input: Space enters chat mode, Esc exits.

On connect, the client immediately sends a `ConnectMessage` with the player name before the normal message loop begins. Flags: `--name`, `--address`.

### ECS (Entity Component System)

World state is managed via ECS. Entities are `uint64` IDs. Components are plain data structs. The `Store` in `internal/core` holds one `map[EntityID]ComponentType` per component type — fixed named fields, not dynamic. Systems iterate component maps directly; querying entities with multiple components uses a generic iterator function `Query[A, B](mapA, mapB)` that iterates the smaller map and checks the larger.

Components so far: `Position` (int8 x/y, stored separately as local and world position), `Renderable` (rune, color string, ID), `Name` (string).

### Data (planned)

Entity types (mobs, buildings, items) will be data-driven and loaded from TOML files at server startup. Each entity type will have a **definition** (static, loaded once, shared) and **instances** (dynamic ECS components, mutate during play). Definitions will live in `data/`, with a shared TOML loader in `core` and the definition types owned by each domain package.

### FOV Snapshots

Each tick the server computes what each player can see and sends a `protocol.FOVSnapshot` containing:
- Tiles — `[]TileType` in row-major order (`index = y * width + x`), plus viewport width/height
- Entities — `[]RenderableEntity` pairing `Position` and `Renderable` for each visible entity
- Player position — viewport anchor

The client maintains a `StaleMap` — previously seen tiles rendered in a dim color when they fall outside the current FOV. Full snapshot every tick; no dirty-cell tracking needed since Bubble Tea diffs terminal output internally.

## Package Structure

```
cmd/
  server/        # server entry point, game loop, command dispatch
  client/        # client entry point
  accounts/      # accounts service entry point (HTTP)

internal/
  core/          # shared types: Event interface, Session, EntityID, TileType, ECS Store, components
  netcode/       # TCP listener, per-connection goroutines, ConnectMessage handshake
  bubble/        # Bubble Tea model (bubble.go), key handlers (input.go), renderer (render.go), helpers (helpers.go), constants (consts.go)
  world/         # grid, tiles, FOV calculation
  protocol/      # wire types: clientMessage.go, serverMessage.go, chat.go, consts.go
  accounts/      # HTTP handlers; queries/ = sqlc-generated code
  authtoken/     # JWT issue/verify, shared between services
  testdb/        # test-only: Postgres container + migrations

sql/
  migrations/    # goose migrations
  queries/       # sqlc query sources
  scripts/       # dev scripts (leaderboard seed)
```

Planned: `internal/entity`, `internal/combat`, `internal/city`, and TOML definitions in `data/`.

### Import Graph

`core` imports nothing internal. The game packages build on it:

- `protocol` → `core` (needs Session, Position, TileType, RenderableEntity)
- `netcode` → `core`, `protocol`
- `bubble` → `protocol`, `core`
- `cmd/server` → `core`, `netcode`, `protocol`, `world`
- `cmd/client` → `bubble`, `protocol`, `core`

Domain packages (`world`, and later `entity`, `combat`, `city`) import `core` only — no cross-dependencies between them. All cross-domain interaction happens through the game loop in `cmd/server`.

## Accounts Service

`cmd/accounts` is a separate HTTP service, backed by Postgres, that handles signup and login and issues JWTs. Splitting it out keeps HTTP and password handling away from the game loop. To join the game, a client will exchange its login token for a short-lived join ticket naming one of its characters. The game server will verify that ticket locally with a shared package, so it won't need the accounts database or a call to the accounts service when a player connects. That hookup, characters, and the leaderboard endpoint are still to come.

The handlers are tested through the real router against a real Postgres container. See [docs/api.md](docs/api.md) for the endpoints and how to run it.

## Database

The accounts service stores accounts, characters, and leaderboard stats in Postgres, with schema managed as goose migrations in `sql/migrations/`. Integrity rules (case-insensitive unique names, length and non-negative checks, one character per account) are enforced by constraints in the database, and a trigger maintains the timestamp used to break XP ties.

The leaderboard query was profiled with `EXPLAIN ANALYZE` against 500k seeded characters. Moving the rank calculation out of the view and adding an index in leaderboard order took a top-20 query from **241 ms to 0.08 ms** (warm): 20 index entries read instead of a full join and a sort that spilled to disk. See [docs/database.md](docs/database.md) for the plans and reasoning.

## Key Design Decisions

- **Server-authoritative**: clients are views, not participants in simulation
- **Channels over mutexes**: single game loop goroutine owns all ECS state; no locking needed
- **ECS for performance**: supports dense NPC populations in cities and wilderness without pointer chasing
- **Tile type enums**: server sends type IDs; client resolves glyphs and colors locally
- **Entity renderables**: server sends glyph/color/typeID directly — client doesn't maintain entity lookup tables
- **FOV-only snapshots**: server sends only what each player can see, row-major tile array + entity list
- **Definition/instance split** (planned): static game data in TOML, dynamic world state in ECS
- **Headless server**: Bubble Tea runs only on the client
- **JSON wire format**: used for client-server communication to support non-Go clients in the future. A planned learning exercise is to replace this with a custom binary encoding protocol.
