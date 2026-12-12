# AGENTS.md — Realm (`project-valedor-realms`)

This document is the shared reference for humans and coding agents working on **Realm**. Read this before making changes so parallel work stays consistent with the architecture, conventions, and invariants.

---

## 1. Project Overview & Commands

**Realm** is a multiplayer top-down RPG with an **authoritative Go server** (`go 1.27`, single external dependency `github.com/coder/websocket`) and a **Godot 4.7 client** (`client/`).

### Verification Commands

Always run these before finishing any server-side change:

```bash
go test -count=1 ./...          # run all unit tests without cache
go vet ./...                    # static analysis (e.g., keyed struct literals)
go build -o /dev/null ./cmd/server  # verify server binary builds cleanly
```

### Running Locally

```bash
go run ./cmd/server             # listens on :8080, 20 ticks/s, loads content/
# Flags: -addr :8080  -tick 20  -content content
```

Godot client: open `client/` in Godot 4.7 and press **F5** (or run with CLI flags: `godot --path client -- --class=mage --name=Papa`).

---

## 2. Architectural Decisions & Non-Negotiable Invariants

1. **Authoritative Server (Intent-Only Clients)**
   - Clients never send positions, damage, mana, HP, or cooldowns. They only send *intent* (`join`, `input`, `attack`, `cast`).
   - All simulation rules, range/mana/cooldown checks, collision, AI, and progression live exclusively on the server.

2. **Single-Goroutine `World` Ownership (Actor Model, No Locks)**
   - `*world.World` is **not thread-safe** and must **never** be protected with mutexes or accessed from HTTP/WebSocket goroutines.
   - Only `(*game.Game).Run` touches `World`. Connections communicate with the game loop strictly through typed commands sent over `Game.cmds`.

3. **Zero-I/O, Deterministic Simulation (`internal/world`)**
   - `internal/world` must never import `net`, `os`, `encoding/json`, or `time`.
   - Time advances exclusively via `World.Tick(dt float64)` into `w.now`. Never call `time.Now()` inside `internal/world`.
   - Snapshots (`Players`, `Monsters`) and multi-target operations (e.g., AoE hits) are sorted by `EntityID` for deterministic behavior and tests.

4. **Strict Package Boundaries**
   - `internal/world`: pure simulation & domain events (`DamageDealt`, `Healed`, `AbilityCast`, `LeveledUp`). Never let behavior depend on Go map iteration order (sort, or break ties by `EntityID`).
   - `internal/content`: JSON loading & validation via `fs.FS` (enabling `fstest.MapFS` tests); converts templates to `world.*Stats`.
   - `internal/protocol`: wire JSON types and C→S envelope decoder registry. No simulation or networking logic.
   - `internal/game`: owns `World`, translates commands → `World` calls, drains domain events → broadcasts JSON via the `Sender` interface. No WebSocket imports.
   - `internal/transport`: the **only** package that knows about HTTP/WebSockets (`github.com/coder/websocket`).
   - `cmd/server`: thin wiring layer (flags, content loading, HTTP server, graceful shutdown).

5. **Data-Driven Game Content**
   - Monsters, zone spawns, classes, and class abilities live in `content/*.json`, not hardcoded in Go or Godot.
   - The server sends each player's class abilities in `welcome.abilities` so the client builds its action bar dynamically.

6. **Event-Before-State Ordering**
   - On each tick in `(*Game).step()`, domain events (`DrainEvents()`) are broadcast **before** the `state` snapshot. This ensures clients see killing-blow `damage` events while the monster still exists locally before the next `state` removes it.

7. **Client / HUD Separation**
   - `client/main.gd` communicates with `client/hud.gd` only through public methods (`show_join`, `set_abilities`, `update_action_bar`, `set_mana`, `set_xp`, `show_notice`, etc.) and signals (`join_requested`, `ability_triggered`). It never accesses HUD child nodes directly.
   - Prefer building dynamic HUD widgets in `hud.gd` rather than hand-editing Godot 4.7 `.tscn` `unique_id` node trees.
   - Keep `mouse_filter = 2` (`MOUSE_FILTER_IGNORE`) on layout containers in `hud.tscn`/`hud.gd` so HUD wrappers do not block left-clicks on monsters. Keep `focus_mode = Control.FOCUS_NONE` on action-bar buttons so clicking them doesn't steal keyboard focus.

---

## 3. Repository Map

```text
cmd/server/
  main.go                  CLI flags, loads content/, seeds World, runs Game & HTTP (/ws, /health)

content/
  classes.json             Player classes (stats, per-level growth, abilities)
  monsters.json            Monster templates (HP, speed, bite stats, leash, XP, respawn)
  zone1.json               Monster spawn placements (monster key, x, y)

internal/content/
  content.go               fs.FS JSON loader, validation, template -> world stats conversion
  content_test.go          In-memory MapFS tests + real content/ directory validation test

internal/world/
  world.go                 World, Entity, Player, Monster, Join/JoinAs/Leave, Spawn, Tick, Attack,
                           swept AABB wall collision, Snapshot, PlayerState (incl. active Cooldowns)
  class.go                 ClassStats, DefaultClass ("adventurer"), ErrUnknownClass, mana regen
  ability.go               Ability, AbilityKind (damage/aoe/heal), Cast, cooldowns, AbilityCast, Healed
  monster_ai.go            3-state AI (idle/chasing/returning), biting, leashing, player death/respawn
  threat.go                Per-monster threat table (damage + heal threat, 110% switch rule, evade)
  path.go                  Grid.FindPath: deterministic 8-dir A* (octile heuristic, no corner cutting, node cap)
  monster_nav.go           Chase navigation: line-of-sight shortcut, cached path, throttled repath, unreachable -> evade
  progression.go           XP table (levels 1-6), kill rewards for all attackers, level-up scaling
  events.go                DamageDealt, DrainEvents()
  grid.go                  Tile, Grid, ParseGrid (ASCII maps for tests), DefaultZone (64x64 pillars)
  vec.go                   Vec2 math (Add, Sub, Scale, Len, Dist, ClampLen)
  *_test.go                Unit tests per subsystem (world, class, ability, monster_ai, progression, events, spawn)

internal/protocol/
  client.go                C->S Envelope decoder & type registry (join, input, attack, cast)
  server.go                S->C flat JSON structs & stable error reason constants
  client_test.go           Envelope decoding tests

internal/game/
  game.go                  Single-goroutine game loop, command channel, Sender interface, encoding/broadcast
  game_test.go             Loop & broadcast tests using fakeSender and messagesOf[T]

internal/transport/
  ws.go                    WebSocket upgrade, join handshake, non-blocking send buffer (64), 10s ping loop

client/
  project.godot            Godot 4.7 project config (1280x720, main_scene = main.tscn)
  main.tscn / main.gd      WS client, CLI arg support, entity lerp, _draw() world/entities/HP/effects/floaters,
                           left-click targeting, WASD/Arrows movement, QWERTY 1-9 hotkeys
  hud.tscn / hud.gd        Startup class picker overlay, status label, WoW-style action bar (CD & OOM states),
                           blue mana bar, XP bar, auto-fading notices
```

---

## 4. Runtime Flow & Tick Lifecycle

### Connection Lifecycle
1. Client opens WS to `/ws` and sends `{"type":"join","data":{"name":"...","class":"..."}}` as its **first** message (any other first message closes with `StatusPolicyViolation`).
2. `transport` calls `g.Join(name, class, conn)` synchronously via `joinCmd` + reply channel.
3. `Game.handleJoin` assigns ID `p<N>`, defaults empty name to `"Hero <N>"`, calls `World.JoinAs`, broadcasts `player_joined` to other players, and sends `welcome` (ID, tickRate, map walls, class abilities) to the new player.
4. On disconnect, `defer g.Leave(id)` removes the player and broadcasts `player_left`.

### Simulation Tick Order (`World.Tick(dt)`)
Executed at `tickRate` Hz (default `20` Hz, `dt = 0.05s`):
1. Increment `w.tick`, advance `w.now += dt`.
2. `w.respawnMonsters()` — revives dead monsters whose `respawnAt <= w.now` at full HP at spawn.
3. `w.updateMonsters(dt)` — runs chasing (move toward target with wall collision, or bite if within `BiteRange` & off cooldown) and returning (evade straight back to spawn, heal to full & clear attackers on arrival).
4. `w.regenerateMana(dt)` — regenerates each player's mana by `class.ManaRegen * dt`, capped at `MaxMana`.
5. Move each player by `input * speed * dt`, resolving X then Y with `sweep()` (axis-separated swept AABB prevents wall tunneling and allows smooth wall sliding).
6. Back in `Game.step()`: drain & broadcast domain events, then encode & broadcast `Snapshot`.

---

## 5. Features Implemented So Far

- **Multiplayer & Presence:** Multiple concurrent WebSocket clients, unique IDs/colors, join/leave HUD notices, 10s ping keepalive, non-blocking per-client send queue (`64` messages).
- **Movement & Collision:** Clamped directional input (diagonal not faster), `0.8×0.8` tile hitbox, swept collision against a `64×64` walled/pillared `DefaultZone`, smooth client-side interpolation (`lerp`).
- **Basic Combat:** Left-click monster targeting (yellow outline) + `1` / Attack button. Server validates alive target, range (`1.5` tiles), and cooldown (`1.5s`). Refusals send `action_failed` only to the actor; hits broadcast `damage` and trigger monster aggro.
- **Monster AI & Respawn:** Data-driven monster stats (`wolf`, `alpha_wolf`). Idle → Chasing on hit → Returning on leash radius or when its threat table is empty. Dead monsters hide from snapshots and respawn after `respawnDelay`.
- **Monster Pathfinding (`path.go`, `monster_nav.go`):** Chasing monsters walk straight when they have line of sight (hitbox-aware `clearLine`), otherwise follow an A* path of tile centres. Paths are recomputed at most every `RepathInterval` (0.4s) and only when the target changes tile; searches are capped at `PathSearchLimit` expanded tiles. An unreachable target makes the monster evade home. Returning monsters still walk straight home ignoring walls (intentional, WoW-style evade).
- **Threat / Aggro (`threat.go`):** Each monster keeps a threat table. Damage adds threat = damage; heals add `HealThreatFactor` (0.5) × healed amount to monsters already fighting the healer. The monster chases the top of the table, but a new player must exceed `ThreatSwitchRatio` (110%) of the current target's threat to pull aggro (ties broken by ID). Dead/departed players are wiped from every table and the monster switches to the next player; leash, kill, or reaching home clear the table. `state.monsters[].target` exposes the chased player and the client draws a `!` above chasing monsters (red when chasing you, orange otherwise).
- **Player Death & Respawn:** Killed players immediately respawn at `w.spawn` with **full HP and full Mana**; they are removed from every threat table (monsters switch to the next player or go home).
- **XP & Leveling:** Every player who damaged a monster since its last full health receives kill XP. Levels 1–6 via `xpTable` (`100, 250, 450, 700, 1000`). Leveling up scales attack/ability power, updates `MaxHP` and `MaxMana` from class growth, refills HP & Mana to full, and broadcasts `level_up`.
- **Player Classes & Mana:** Data-driven `warrior` and `mage` classes (plus `DefaultClass` `"adventurer"` when `class` is `""`). Passive per-second mana regeneration, HUD status line (`Name · Class · Lv N`), and blue HUD mana bar.
- **Class Abilities & WoW-Style Action Bar:**
  - Three ability kinds: `damage` (single-target monster in range), `aoe` (all monsters within radius around caster), and `heal` (self-heal capped at `MaxHP`; refused with `full_health` at full HP, costing no mana/cooldown).
  - Independent per-ability cooldowns reported authoritatively in `PlayerState.Cooldowns` (including `"attack"`).
  - Warrior skills: `[2] Heroic Strike`, `[3] Whirlwind`, `[4] Battle Mend`.
  - Mage skills: `[2] Fireball` (ranged), `[3] Frost Nova` (AoE), `[4] Arcane Mend` (self-heal).
  - Client action bar above Mana/XP bars: clickable buttons + QWERTY `1`–`9` hotkeys, hover tooltips, live cooldown timers (greyed), WoW-style blue OOM tinting, and spell visual effects (bolts, expanding AoE/heal rings, green `+HP` floaters).
- **Easy Class Selection:** Startup in-game class picker overlay (optional name + 1-click Warrior/Mage, works with Godot Multiple Instances), plus optional CLI args `--class=` / `--name=` and Inspector defaults.

---

## 6. Wire Protocol Reference

Units are **tiles** (`1 tile = 32 px` on the client).

### Client → Server (Envelope: `{"type": "...", "data": {...}}`)

| Type | `data` Fields | Notes |
|---|---|---|
| `join` | `name` (string), `class` (string) | Must be first message. `class`: `"warrior"`, `"mage"`, or `""` for default `adventurer`. |
| `input` | `dx` (float), `dy` (float) | Sent only when movement intent changes. Clamped to length `<= 1` on server. |
| `attack` | `target` (string) | Basic melee attack against monster ID (e.g. `"m1"`). |
| `cast` | `ability` (string), `target` (string, optional) | Casts a class ability. `target` required for `damage`, optional for `aoe`/`heal`. |

### Server → Client (Flat JSON Objects)

| Type | Key Fields | Delivery |
|---|---|---|
| `welcome` | `id`, `tickRate`, `map: {width, height, walls}`, `abilities: [{id, name, kind, manaCost, cooldown, range, power}]` | Joining client only |
| `state` | `tick`, `players: [{id, name, color, class, x, y, hp, maxHp, mana, maxMana, level, xp, xpNext, cooldowns?}]`, `monsters: [{id, kind, name, x, y, hp, maxHp, target?}]` | Broadcast every tick |
| `player_joined` | `id`, `name` | Broadcast to others |
| `player_left` | `id`, `name` | Broadcast to all |
| `damage` | `source`, `target`, `amount`, `killed` | Broadcast to all |
| `heal` | `source`, `target`, `amount` | Broadcast to all |
| `ability_cast` | `source`, `ability`, `kind`, `target?`, `x`, `y`, `range?` | Broadcast to all |
| `level_up` | `id`, `level` | Broadcast to all |
| `action_failed` | `action` (`"attack"` / `"cast"`), `reason` (`out_of_range`, `cooldown`, `invalid_target`, `not_enough_mana`, `unknown_ability`, `full_health`, `unknown`) | Actor only |

---

## 7. Content File Schemas (`content/`)

All files are loaded and validated by `internal/content.Load(fs.FS)` at startup:

- **`classes.json`**: `map[classID]ClassTemplate` (must define ≥1 class)
  - Required: `baseHp > 0`; `hpPerLevel >= 0`, `baseMana >= 0`, `manaPerLevel >= 0`, `manaRegen >= 0`.
  - Optional `abilities[]`: unique non-empty `id` per class, non-empty `name`, `kind` in `{"damage", "aoe", "heal"}`, `manaCost >= 0`, `cooldown >= 0`, `power > 0`, `range > 0` for `damage`/`aoe` (`range >= 0` for `heal`).
- **`monsters.json`**: `map[kind]MonsterTemplate`
  - Required: `maxHp > 0`, `speed > 0`. Fields: `name`, `maxHp`, `speed`, `biteDamage`, `biteRange`, `biteCooldown`, `leashRadius`, `xp`, `respawnDelay`.
- **`zone1.json`**: `{ "spawns": [{ "monster": "<key in monsters.json>", "x": float, "y": float }] }`
  - Every `monster` key must exist in `monsters.json`.

---

## 8. Conventions & Extension Playbooks (Multi-Agent Guide)

### Testing Conventions
- Follow **Arrange / Act / Assert** comments as used throughout `*_test.go`.
- Use keyed struct literals across packages (e.g., `world.Vec2{X: 1.5, Y: 1.5}`) so `go vet ./...` stays clean.
- `internal/world` tests: use `newTestWorld(t, rows...)` with ASCII grids (`#` wall, `.` floor) and drive time via `w.Tick(dt)`.
- `internal/game` tests: drive handlers directly via `g.handle(...)` and `g.step()`, inspect output with `fakeSender.last` and `messagesOf[T](t, client, typ)`.
- `internal/content` tests: use `fstest.MapFS` via `validFiles()`; `TestLoad_RealContentDir_IsValid` validates actual files in `content/`.

### Playbook: Adding a New Client Action / Command
1. **`internal/world`**: implement method + domain error(s) + domain event(s) in a focused file (`internal/world/<feature>.go`) with unit tests.
2. **`internal/protocol`**: add `Type*` constant, C→S struct + entry in `registry` (`client.go`), and any S→C event structs or failure `Reason*` constants (`server.go`).
3. **`internal/game`**: add `<action>Cmd`, public method on `*Game`, switch case in `handle()`, handler method, `reasonFor()` mapping, and `encodeEvent()` case (`game.go`) + tests (`game_test.go`).
4. **`internal/transport`**: add `case *protocol.<Action>:` in `ws.go`.
5. **`client/`**: send the command from `main.gd`, handle any new S→C event(s), and expose UI hooks cleanly in `hud.gd`.

### Parallel-Agent Coordination Notes
- **Low-conflict (easy to parallelize):**
  - New simulation subsystems in `internal/world/<feature>.go` + `<feature>_test.go`
  - New content data files in `content/` and their tests
  - Standalone tools (e.g., headless Go bot client under `cmd/bot/`)
- **Shared integration hotspots (coordinate or sequence edits):**
  - `internal/world/world.go` (`Player`, `World`, `Tick`, `PlayerState`)
  - `internal/protocol/client.go` & `server.go`
  - `internal/game/game.go`
  - `client/main.gd` & `client/hud.gd`

---

## 9. Known Limitations & Planned Roadmap

- **Known minor gaps:**
  - `internal/transport/ws.go`: `g.Join` failures currently close the WebSocket with `StatusTryAgainLater` / `"server unavailable"` even on `world.ErrUnknownClass`.
  - `DefaultZone()` in `internal/world/grid.go` is a hardcoded `64×64` placeholder map.
  - No persistence/database, no PvP, no monster-on-monster collision, and no buffs/debuffs (e.g., Frost Nova currently deals AoE damage without a slow/freeze status effect).
- **Planned next steps:**
  1. Headless Go bot client (`cmd/bot`) playing scripted scenarios over the real WebSocket protocol for end-to-end / load testing.
  2. Replace `DefaultZone()` with a real map pipeline (e.g., LDtk JSON) shared between server and Godot client.
  3. Status effects (slow/root/DoT), loot/inventory, and richer class progression.
