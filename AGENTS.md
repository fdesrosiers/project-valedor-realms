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

After changing `client/movement.gd`, `client/prediction.gd` or the server's movement rule, also run:

```bash
godot --headless --path client --script res://tests/run_tests.gd
```

### Running Locally

```bash
go run ./cmd/server             # listens on :8080, 20 ticks/s, loads content/
# Flags: -addr :8080  -tick 20  -content content  -data data (saved characters, empty = off)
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
   - `internal/storage`: writes characters to disk (`game.CharacterStore` as JSON files). The only package that writes files.
   - `internal/transport`: the **only** package that knows about HTTP/WebSockets (`github.com/coder/websocket`).
   - `cmd/server`: thin wiring layer (flags, content loading, HTTP server, graceful shutdown).

5. **Data-Driven Game Content**
   - Monsters (incl. loot tables and elite abilities), zone spawns and NPCs, classes, class abilities (incl. status effects), items and quests live in `content/*.json`, not hardcoded in Go or Godot.
   - Randomness (loot rolls) uses the World's own seeded PCG (`World.Seed`); never a global RNG. Default seed is fixed for tests; `cmd/server` seeds from the clock.
   - The server sends each player's class abilities in `welcome.abilities` so the client builds its action bar dynamically.

6. **Event-Before-State Ordering**
   - On each tick in `(*Game).step()`, domain events (`DrainEvents()`) are broadcast **before** the `state` snapshot. This ensures clients see killing-blow `damage` events while the monster still exists locally before the next `state` removes it.
   - `(*Game).deliver` routes events: most are broadcast, but player-private ones (`PartyInvited`, `PartyDeclined`, `PartyUpdate`, `ItemLooted`, `InventoryChanged`, `QuestsChanged`, `QuestCompleted`) go only to the concerned player. Several `InventoryChanged` (or `QuestsChanged`) for one player in one tick send a single `inventory` (or `quests`) message (`onceSet`).

7. **Client / HUD Separation**
   - `client/main.gd` communicates with `client/hud.gd` only through public methods (`show_join`, `set_abilities`, `update_action_bar`, `set_mana`, `set_xp`, `set_effects`, `set_party`, `set_boss`, `show_region`, `show_invite`, `set_inventory`, `toggle_inventory`, `set_quests`, `show_quest_dialog`, `hide_quest_dialog`, `show_notice`, etc.) and signals (`join_requested`, `ability_triggered`, `invite_answered`, `item_used`, `item_unequipped`, `party_leave_requested`, `quest_accept_requested`, `quest_complete_requested`, `quest_abandon_requested`, `quest_dialog_closed`). It never accesses HUD child nodes directly.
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
  items.json               Items (slot weapon/armor/trinket/consumable/quest, stat bonuses, potion effects)
  quests.json              Quests (giver NPC, prerequisite, minLevel, kill/collect objectives, XP + item rewards)
  tiles.json               Map legend: character -> {name, blocked}
  maps/valedor.txt         The terrain, one character per tile (see WORLD.md)
  zone1.json               Map file, start point, named regions, monster spawn placements (monster key, x, y) and NPCs (id, name, x, y)

internal/content/
  content.go               fs.FS JSON loader, validation, template -> world stats conversion
  content_test.go          In-memory MapFS tests + real content/ directory validation test

internal/world/
  world.go                 World, Entity, Player, Monster, Join/JoinAs/Leave, Spawn, Tick, Attack,
                           swept AABB wall collision, Snapshot, PlayerState (incl. active Cooldowns)
  class.go                 ClassStats, DefaultClass ("adventurer"), ErrUnknownClass, mana regen
  ability.go               Ability, AbilityKind (damage/aoe/heal/buff/taunt), Cast (ally heals), cooldowns, AbilityCast, Healed
  movement.go              Numbered player inputs: QueueInput, token bucket (MaxInputBurst), InputSeq acknowledgement
  character.go             Character (what is saved), ExportCharacter (deep copy), Restore (checked against current content)
  effects.go               Status effects (slow/dot/shield/stun/taunt) on Entity: apply/refresh, tick, speedFactor, mitigate
  party.go                 Parties: invite/accept/decline/leave, leader handoff, per-player PartyUpdate events
  items.go                 Items, loot tables & ground bags, bag/equipment, UseItem/Unequip, recalcStats, seeded RNG
  monster_abilities.go     Elite monster abilities: howl (pull idle pack), charge (dash + hit + effect), slam (see telegraph.go)
  phases.go                Monster phases (data): stats and abilities replaced below a share of max HP; reset on evade/respawn
  telegraph.go             Telegraphed attacks: slam wind-up on a locked ground zone, impact, cancellation, CastState
  quests.go                NPCs, quests: derived status (locked/available/active/ready/done), AcceptQuest,
                           CompleteQuest, AbandonQuest, kill credit (creditKill), collect progress from the bag, QuestLog
  monster_ai.go            3-state AI (idle/chasing/returning), biting, leashing, player death/respawn
  threat.go                Per-monster threat table (damage + heal threat, 110% switch rule, evade)
  path.go                  Grid.FindPath: deterministic 8-dir A* (octile heuristic, no corner cutting, node cap)
  monster_nav.go           Chase navigation: line-of-sight shortcut, cached path, throttled repath, unreachable -> evade
  progression.go           XP table (levels 1-6), kill XP for attackers + nearby party members (ID order), level-ups
  events.go                DamageDealt, DrainEvents()
  grid.go                  Tile, Grid, ParseGrid (ASCII maps for tests), NewGrid (map rows + legend), Region, DefaultZone (64x64, tests only)
  vec.go                   Vec2 math (Add, Sub, Scale, Len, Dist, ClampLen)
  *_test.go                Unit tests per subsystem (world, class, ability, monster_ai, progression, events, spawn)

internal/protocol/
  client.go                C->S Envelope decoder & type registry (join, input, attack, cast, party_*, pickup, use_item,
                           unequip, quest_accept, quest_complete, quest_abandon)
  server.go                S->C flat JSON structs & stable error reason constants
  client_test.go           Envelope decoding tests

internal/game/
  game.go                  Single-goroutine game loop, command channel (typed cmds + generic actionCmd closures),
                           Sender interface, event routing (broadcast vs. per-player), encoding
  persistence.go           CharacterStore interface, character claims, autosave, saver goroutine (never blocks the loop)
  game_test.go             Loop & broadcast tests using fakeSender and messagesOf[T]

internal/storage/
  files.go                 CharacterStore as one JSON file per character: versioned format, atomic write, safe file names

internal/transport/
  ws.go                    WebSocket upgrade, join handshake, non-blocking send buffer (64), 10s ping loop

client/
  project.godot            Godot 4.7 project config (1280x720, main_scene = main.tscn)
  main.tscn / main.gd      WS client, CLI arg support, entity lerp, _draw() world/entities/HP/effects/floaters,
                           status visuals (slow tint, shield bubble, burn ember, stun stars), elites, loot bags,
                           NPCs with !/? quest markers, quest notices (diff of the quest log),
                           click: monster > NPC (talk) > loot bag (pickup) > player; keys: 1-9, I (bag), P (invite), Y/N, Esc
  movement.gd              Copy of the server's movement rule (must match internal/world)
  map_view.gd              Draws the terrain once, in chunks, from tile names (shapes only, no images)
  prediction.gd            Prediction & reconciliation of our own player
  tests/                   run_tests.gd (headless), movement_cases.json (golden file written by the Go tests)
  hud.tscn / hud.gd        Startup class picker overlay, status label, active-effects line, WoW-style action bar
                           (CD & OOM states, Bag button), mana/XP bars, notices, party frame, invite prompt,
                           inventory panel (equipped slots + 16-slot bag with tooltips), quest tracker (top right),
                           NPC quest dialog (accept / complete)
```

---

## 4. Runtime Flow & Tick Lifecycle

### Connection Lifecycle
1. Client opens WS to `/ws` and sends `{"type":"join","data":{"name":"...","class":"..."}}` as its **first** message (any other first message closes with `StatusPolicyViolation`).
2. `transport` calls `g.Join(name, class, conn)` synchronously via `joinCmd` + reply channel.
3. `Game.handleJoin` assigns ID `p<N>`, defaults empty name to `"Hero <N>"`, calls `World.JoinAs`, broadcasts `player_joined` to other players, and sends `welcome` (ID, tickRate, map tiles and regions, class abilities) to the new player.
4. On disconnect, `defer g.Leave(id)` removes the player and broadcasts `player_left`.

### Simulation Tick Order (`World.Tick(dt)`)
Executed at `tickRate` Hz (default `20` Hz, `dt = 0.05s`):
1. Increment `w.tick`, advance `w.now += dt`.
2. `w.respawnMonsters()` — revives dead monsters whose `respawnAt <= w.now` at full HP at spawn.
3. `w.despawnLoot()` / `w.expireInvites()` — remove old ground bags and party invites.
4. `w.updateEffects()` — expires effects and applies due DoT ticks (monsters then players, in ID order).
5. `w.updateMonsters(dt)` — chasing (stunned: skip and cancel any wind-up; winding up: rooted until impact; elite ability if ready; else navigate/bite) and returning (evade straight back to spawn, heal to full & clear attackers on arrival).
6. `w.regenerateMana(dt)` — regenerates each player's mana by `class.ManaRegen * dt`, capped at `MaxMana`.
7. `w.movePlayer` — apply each player's queued inputs (one move credit per tick, up to `MaxInputBurst` saved), each by `dir * speed * speedFactor * dt`, resolving X then Y with `sweep()` (axis-separated swept AABB prevents wall tunneling and allows smooth wall sliding).
8. Back in `Game.step()`: drain & route domain events, then encode & broadcast `Snapshot`.

---

## 5. Features Implemented So Far

- **Multiplayer & Presence:** Multiple concurrent WebSocket clients, unique IDs/colors, join/leave HUD notices, 10s ping keepalive, non-blocking per-client send queue (`64` messages).
- **Numbered Inputs (`movement.go`):** the client sends one numbered input per step; `state.players[].inputSeq` tells which one the position includes and `speed` gives the current speed (slows and stuns included).
- **Client-Side Prediction (`client/prediction.gd`, `client/movement.gd`):** our own player moves at once, then on each `state` restarts from the server position and replays unconfirmed inputs. Small errors slide, errors > 2 tiles snap. Only our own movement is predicted: other entities are interpolated, damage/loot/mana wait for the server. `movement.gd` is a copy of the server's movement rule using 64-bit floats (never `Vector2`); **change both together**, then `go test ./internal/game -run Movement -update` and run the client tests. Debug keys: `F2` prediction on/off, `F3` ghost and real error, `F4` fake lag.
- **Movement & Collision:** Clamped directional input (diagonal not faster), `0.8×0.8` tile hitbox, swept collision against a map file, smooth client-side interpolation (`lerp`).
- **Basic Combat:** Left-click monster targeting (yellow outline) + `1` / Attack button. Server validates alive target, range (`1.5` tiles), and cooldown (`1.5s`). Refusals send `action_failed` only to the actor; hits broadcast `damage` and trigger monster aggro.
- **Monster AI & Respawn:** Data-driven monster stats (`wolf`, `alpha_wolf`). Idle → Chasing on hit → Returning on leash radius or when its threat table is empty. Dead monsters hide from snapshots and respawn after `respawnDelay`.
- **Monster Pathfinding (`path.go`, `monster_nav.go`):** Chasing monsters walk straight when they have line of sight (hitbox-aware `clearLine`), otherwise follow an A* path of tile centres. Paths are recomputed at most every `RepathInterval` (0.4s) and only when the target changes tile; searches are capped at `PathSearchLimit` expanded tiles. An unreachable target makes the monster evade home. Returning monsters still walk straight home ignoring walls (intentional, WoW-style evade).
- **Threat / Aggro (`threat.go`):** Each monster keeps a threat table. Damage adds threat = damage; heals add `HealThreatFactor` (0.5) × healed amount to monsters already fighting the healer. The monster chases the top of the table, but a new player must exceed `ThreatSwitchRatio` (110%) of the current target's threat to pull aggro (ties broken by ID). Dead/departed players are wiped from every table and the monster switches to the next player; leash, kill, or reaching home clear the table. `state.monsters[].target` exposes the chased player and the client draws a `!` above chasing monsters (red when chasing you, orange otherwise).
- **Player Death & Respawn:** Killed players immediately respawn at `w.spawn` with **full HP and full Mana**; they are removed from every threat table (monsters switch to the next player or go home).
- **XP & Leveling:** Every player who damaged a monster since its last full health receives kill XP. Levels 1–6 via `xpTable` (`100, 250, 450, 700, 1000`). Leveling up scales attack/ability power, updates `MaxHP` and `MaxMana` from class growth, refills HP & Mana to full, and broadcasts `level_up`.
- **Player Classes & Mana:** Data-driven `warrior` and `mage` classes (plus `DefaultClass` `"adventurer"` when `class` is `""`). Passive per-second mana regeneration, HUD status line (`Name · Class · Lv N`), and blue HUD mana bar.
- **Class Abilities & WoW-Style Action Bar:**
  - Ability kinds (plus `buff` and `taunt`, below): `damage` (single-target monster in range), `aoe` (all monsters within radius around caster), and `heal` (self-heal capped at `MaxHP`; refused with `full_health` at full HP, costing no mana/cooldown).
  - Independent per-ability cooldowns reported authoritatively in `PlayerState.Cooldowns` (including `"attack"`).
  - Warrior skills: `[2] Heroic Strike`, `[3] Whirlwind`, `[4] Battle Mend` (self-heal), `[5] Shield Wall` (buff), `[6] Taunt`.
  - Mage skills: `[2] Fireball` (ranged + burn), `[3] Frost Nova` (AoE + slow), `[4] Arcane Mend` (heal self or selected ally).
  - Client action bar above Mana/XP bars: clickable buttons + QWERTY `1`–`9` hotkeys, hover tooltips, live cooldown timers (greyed), WoW-style blue OOM tinting, and spell visual effects (bolts, expanding AoE/heal rings, green `+HP` floaters).
- **Status Effects (`effects.go`):** `slow` (speed × (1−magnitude)), `dot` (magnitude damage every 1s, threat/XP to the caster), `shield` (damage × (1−magnitude), min 1), `stun` (no move/attack/cast; monsters don't move/bite), `taunt` (monster must attack the effect's source until it expires). Same effect ID refreshes instead of stacking; same kind takes the strongest. Cleared on death and on monster evade. Fireball burns, Frost Nova slows, Warrior **Shield Wall** (`buff` kind, key 5) halves damage.
- **Parties & Ally Heals (`party.go`):** Up to 5 players. Invite (`P` on a selected player), accept/decline (`Y`/`N` or prompt), leave (button). Leader handoff on leave, disband at 1 member, invites expire after 60s. Kill XP goes to attackers plus party members within 30 tiles. Heals with `range > 0` can target any player in range (Arcane Mend: 6 tiles); `range 0` heals are self-only. Healing a player adds healer threat on monsters fighting that player.
- **Loot & Inventory (`items.go`):** Monsters roll `loot` tables on death; bags lie on the ground 60s; click a bag within 1.5 tiles to pick it up. 16-slot bag + weapon/armor/trinket slots; equipping swaps with the current item; gear adds attack (basic attacks + damaging abilities), max HP and max mana (`recalcStats` is the single source of truth, also used by level-ups). Potions restore HP/mana (healing potion refused at full HP). Classes have `startingItems`.
- **Elite Monsters (`monster_abilities.go`):** `elite` monsters are drawn bigger with a gold border. Abilities run in content order before moving/biting: `howl` pulls idle monsters within range onto the target, `charge` dashes to a target between `minRange` and `range` in line of sight, hits and applies an effect (Alpha Wolf: 1s stun). Cooldowns reset on evade/respawn.
- **Bosses & Phases (`phases.go`):** `boss` monsters get a big health bar (client, within 14 tiles). `phases` in `monsters.json` replace speed, bite or the whole ability list below a share of max HP; code reads `m.stats` (current) and never `m.base` (as written). A slam with `target: "random"` aims at a player on the threat table other than the chased one, using the World's RNG. Fenrir (south-west den) is tuned for 2-3 level 4 players who dodge.
- **Map & Regions (`content/maps.go`, `client/map_view.gd`):** the map is a text file explained by `tiles.json`; the server sends rows, legend and regions in `welcome.map`, and the client draws tiles by name. At startup, every monster and NPC must be reachable from the start. Regions are named rectangles (first match wins), shown as a banner on entry; the simulation doesn't use them. New tile = one line in `tiles.json` + a case in `map_view.gd`.
- **Taunt (`threat.go`):** `taunt` abilities raise the caster's threat to the monster's current maximum and switch its target immediately; with a `taunt` effect (3s for the warrior) nobody can pull until it expires, though threat keeps accumulating; afterwards others need > 110%. Pulls idle monsters; refused (`invalid_target`) on evading ones.
- **Telegraphed Attacks (`telegraph.go`):** `slam` locks a circle on the target's position, roots the monster for `castTime`, then hits every player whose centre is inside at impact (walls don't block it). Cancelled by stun, death or evade; never started on a stunned target. The wind-up is part of `state` (`monsters[].cast`), not an event, so it needs no "cancelled" message; `monster_ability` (kind `slam`) is sent at impact. Alpha Wolf uses Crushing Slam.
- **Quests & NPCs (`quests.go`):** NPCs (from `zone1.json`) offer quests from `quests.json`. A player stores only active quests (kill counters per objective) and done quests; the status (`locked`/`available`/`active`/`ready`/`done`) is **derived** each time. `kill` objectives count kills credited like XP (attackers + party members within 30 tiles, via `rewardKill` → `creditKill`); `collect` objectives are derived from the bag (equipped items don't count) and their items are taken on turn-in. Accept/turn-in require standing within `QuestRange` (3 tiles) of the giver. `CompleteQuest` validates everything (incl. bag space for rewards) before changing anything. Quest chains via `requires`, gating via `minLevel` (a level-up refreshes the log). `AbandonQuest` works anywhere: kill progress is lost, collected items stay, the quest becomes available again. `quest` slot items can't be used. Client: `!`/`?` markers over NPCs, dialog with Accept/Complete/Abandon, tracker with live progress and Abandon (confirmation popup), notices from diffing the quest log.
- **Persistence (`world/character.go`, `game/persistence.go`, `storage/files.go`):** a character is identified by name (case-insensitive, max 16 characters) + class and saved in `data/<class>_<name>.json` on leave, every 30s, and on shutdown (`main` waits for `g.Done()`). Unnamed players are not saved. Saved: XP, position, HP, mana, bag, equipment, quests; level and max stats are derived. The loop never does I/O: joins load on the connection goroutine after claiming the character on the loop, and a saver goroutine writes. When adding a lasting field to `Player`, add it to `Character`, `ExportCharacter`, `Restore` and `storage.record`.
- **Easy Class Selection:** Startup in-game class picker overlay (optional name + 1-click Warrior/Mage, works with Godot Multiple Instances), plus optional CLI args `--class=` / `--name=` and Inspector defaults.

---

## 6. Wire Protocol Reference

Units are **tiles** (`1 tile = 32 px` on the client).

### Client → Server (Envelope: `{"type": "...", "data": {...}}`)

| Type | `data` Fields | Notes |
|---|---|---|
| `join` | `name` (string), `class` (string) | Must be first message. `class`: `"warrior"`, `"mage"`, or `""` for default `adventurer`. |
| `input` | `seq` (int, +1 each time), `dx` (float), `dy` (float) | One per simulation step (`1/tickRate` s) while moving, none when standing still. Each moves the player one tick. Clamped to length `<= 1` on server. |
| `attack` | `target` (string) | Basic melee attack against monster ID (e.g. `"m1"`). |
| `cast` | `ability` (string), `target` (string, optional) | Casts a class ability. `target`: monster ID for `damage`/`taunt`; player ID (or empty = self) for `heal`; ignored for `aoe`/`buff`. |
| `party_invite` | `target` (player ID) | Invite a player to your party. |
| `party_accept` / `party_decline` / `party_leave` | — | Answer your pending invite / leave your party. |
| `pickup` | `loot` (ground bag ID, e.g. `"l3"`) | Must be within 1.5 tiles. |
| `use_item` | `index` (bag index) | Drink a consumable or equip gear. |
| `unequip` | `slot` (`weapon`/`armor`/`trinket`) | Move equipped item to the bag. |
| `quest_accept` | `quest` (quest ID) | Must be within 3 tiles of the giver NPC. |
| `quest_complete` | `quest` (quest ID) | Turn in a `ready` quest near its giver. |
| `quest_abandon` | `quest` (quest ID) | Drop an active/ready quest, anywhere. Kill progress lost, items kept. |

A refused `join` closes the WebSocket with a reason: `already_online`, `unknown_class`, `load_failed` or `server_unavailable`.

### Server → Client (Flat JSON Objects)

| Type | Key Fields | Delivery |
|---|---|---|
| `welcome` | `id`, `tickRate`, `map: {width, height, tiles: [row], legend: {char: {name, blocked?}}, regions?}`, `abilities: [{id, name, kind, manaCost, cooldown, range, power, effect?: {kind, duration, magnitude}}]`, `npcs?: [{id, name, x, y}]` | Joining client only |
| `quests` | `quests: [{id, name, description, giver, status (available/active/ready), objectives: [{kind, target, name, count, progress}], rewardXp, rewardItems?: [item]}]` | Owner only (on join and on change) |
| `quest_completed` | `quest`, `name`, `xp` | Owner only |
| `inventory` | `bag: [item]`, `equipment: {slot: item}`, `bagSize`; item = `{id, name, slot, attack?, bonusHp?, bonusMana?, heal?, restoreMana?}` | Owner only (on join and on change) |
| `state` | `tick`, `players: [{id, name, color, class, x, y, hp, maxHp, mana, maxMana, level, xp, xpNext, cooldowns?, effects?, inputSeq?, speed}]`, `monsters: [{id, kind, name, x, y, hp, maxHp, target?, effects?, elite?, cast?: {ability, name, x, y, radius, remaining, duration}, boss?, phase?}]`, `loot: [{id, item, name, x, y}]`; effect = `{id, kind, remaining}` | Broadcast every tick |
| `player_joined` | `id`, `name` | Broadcast to others |
| `player_left` | `id`, `name` | Broadcast to all |
| `damage` | `source`, `target`, `amount`, `killed` | Broadcast to all |
| `heal` | `source`, `target`, `amount` | Broadcast to all |
| `ability_cast` | `source`, `ability`, `kind`, `target?`, `x`, `y`, `range?` | Broadcast to all |
| `level_up` | `id`, `level` | Broadcast to all |
| `effect_applied` | `target`, `source`, `id`, `kind`, `duration` | Broadcast to all |
| `monster_ability` | `source`, `ability`, `name`, `kind` (`howl`/`charge`/`slam`), `target?`, `fromX`, `fromY`, `x`, `y`, `range?` | Broadcast to all |
| `party_invite` | `from`, `name` | Invited player only |
| `party_declined` | `id`, `name` | Inviter only |
| `party` | `leader?`, `members: [ids]` (empty = no party) | Each affected player |
| `item_looted` | `item`, `name` | Looter only |
| `action_failed` | `action` (the C→S type), `reason` (`out_of_range`, `cooldown`, `invalid_target`, `not_enough_mana`, `unknown_ability`, `full_health`, `stunned`, `already_in_party`, `party_full`, `no_invite`, `not_in_party`, `bag_full`, `invalid_item`, `quest_unavailable`, `quest_not_ready`, `unknown`) | Actor only |

---

## 7. Content File Schemas (`content/`)

All files are loaded and validated by `internal/content.Load(fs.FS)` at startup:

- **`classes.json`**: `map[classID]ClassTemplate` (must define ≥1 class)
  - Required: `baseHp > 0`; `hpPerLevel >= 0`, `baseMana >= 0`, `manaPerLevel >= 0`, `manaRegen >= 0`.
  - Optional `abilities[]`: unique non-empty `id` per class, non-empty `name`, `kind` in `{"damage", "aoe", "heal", "buff", "taunt"}`, `manaCost >= 0`, `cooldown >= 0`, `power > 0` (except `buff`/`taunt`), `range > 0` for `damage`/`aoe`/`taunt` (`range >= 0` for `heal`, 0 = self only). Optional `effect: {kind, duration > 0, magnitude}` (`slow`/`shield`: magnitude in (0,1]; `dot`: damage per tick >= 1; `stun`; `taunt`); `buff` requires one.
  - Optional `startingItems[]`: item IDs that must exist in `items.json`.
- **`items.json`**: `map[itemID]ItemTemplate` — `name`, `slot` in `{weapon, armor, trinket, consumable, quest}`, optional `attack`, `bonusHp`, `bonusMana` (gear) or `heal`, `restoreMana` (consumables only; a consumable needs at least one). `quest` items have no stats.
- **`quests.json`**: `map[questID]QuestTemplate` — `name`, `giver` (NPC id in `zone1.json`), `description`, optional `requires` (quest id; chains must not loop), `minLevel >= 0`, `objectives: [{kind: "kill"|"collect", target: monster kind | item id, count >= 1}]` (at least one), `rewards: {xp >= 0, items?: [item ids]}`.
- **`monsters.json`**: `map[kind]MonsterTemplate`
  - Required: `maxHp > 0`, `speed > 0`. Fields: `name`, `maxHp`, `speed`, `biteDamage`, `biteRange`, `biteCooldown`, `leashRadius`, `xp`, `respawnDelay`.
  - Optional: `elite` (bool), `loot: [{item, chance in (0,1]}]`, `abilities: [{id, name, kind: "howl"|"charge"|"slam", cooldown >= 0, range > 0, minRange (charge, < range), power (charge, slam), castTime > 0 and radius > 0 (slam), target? (slam: "random"), effect?}]`, `boss` (bool), `phases: [{name, belowHp in (0,1) strictly decreasing, speed?, biteDamage?, biteCooldown?, abilities?}]`.
- **`tiles.json`**: `map[character]{name, blocked?}`, single ASCII characters.
- **`zone1.json`**: `{ "map": "maps/...", "start": {x, y}, "regions"?: [{id, name, subtitle?, x, y, width, height}], "spawns": [{ "monster": "<key in monsters.json>", "x": float, "y": float }], "npcs": [{ "id", "name", "x", "y" }] }`
  - Every `monster` key must exist in `monsters.json`; NPC ids must be unique and non-empty.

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
3. **`internal/game`**: add a public method on `*Game` that submits an `actionCmd` closure via `g.act(...)` (no new cmd struct needed), a `reasonFor()` mapping for new errors, and an `encodeEvent()` case (broadcast) or a `deliver()` case (per-player) for new events (`game.go`) + tests (`game_test.go`).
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
  - No accounts or passwords: anyone can play a character by typing its name. Fine on a LAN, not on the internet.
  - After a network cut, a character stays "already online" until the ping fails (up to ~15s). Parties are lost on disconnect.
  - No PvP, no monster-on-monster collision.
  - Loot is free-for-all (no ownership/round-robin); bags cannot be dropped or destroyed; no gold/vendors.
  - The client's `BASIC_ATTACK` slot hardcodes attack range/cooldown/power (power does not reflect level or gear).
- **Planned next steps:**
  1. Headless Go bot client (`cmd/bot`) playing scripted scenarios over the real WebSocket protocol for end-to-end / load testing.
  2. More regions, see `WORLD.md` (story, geography, how to edit the map).
  3. See `BACKLOG.md` for the living list of next features.
