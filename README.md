# Realm

Multiplayer top-down RPG built with an authoritative Go server and a Godot 4 client. The server owns all simulation state: clients send *intent* (movement, attacks, class choice on join), and the server decides positions, combat, mana, and progression.

## Run

```bash
go mod tidy                 # fetches github.com/coder/websocket, writes go.sum
go test ./...               # engine tests (Arrange / Act / Assert)
go run ./cmd/server         # listens on :8080, 20 ticks/s, loads content/
```

Server flags:
- `-addr` (default `:8080`) — listen address
- `-tick` (default `20`) — simulation ticks per second
- `-content` (default `content`) — directory with `monsters.json`, `classes.json`, `items.json`, and `zone1.json`

- `-data` (default `data`) — directory where characters are saved, one JSON file each (empty = do not save). A character is its name + class; unnamed heroes are not saved.

### Client (Godot 4.7)

Open `client/` in Godot and press F5.

- **Controls:**
  - WASD / arrow keys: move
  - Left-click: select a monster, pick up a loot bag (stand next to it), or select a player (to heal or invite them); `Esc` clears the selection
  - `1`–`5` (or click the action bar): attack and cast class abilities; heals target the selected player, or yourself
  - `I` (or the Bag button): inventory — click a bag item to drink/equip it, click an equipped item to remove it
  - `F2` / `F3` / `F4`: prediction on/off, network debug view, fake lag (0 to 300 ms)
  - `P`: invite the selected player to your party; `Y` / `N`: accept / decline an invite
- **Two players on one machine:** **Debug → Customize Run Instances → Enable Multiple Instances → 2**.
- **Play over LAN:** change `server_url` on the `Main` node to `ws://<server-ip>:8080/ws`.

### Choosing your class

1. **In-game (recommended):**
   Launch the client (F5) — a class picker appears on startup. Optionally enter a hero name and click **Warrior** or **Mage** (or press **Enter** to join with the default class). Works with Multiple Instances so each window can pick a different class.
   - `warrior`: 120 HP, 50 mana (2 mana/s regen) — `[2] Heroic Strike`, `[3] Whirlwind` (AoE), `[4] Battle Mend` (self-heal), `[5] Shield Wall` (halves damage for 6s)
   - `mage`: 80 HP, 150 mana (5 mana/s regen) — `[2] Fireball` (ranged + burn), `[3] Frost Nova` (AoE + slow), `[4] Arcane Mend` (heal yourself or an ally within 6 tiles)
2. **Command-line arguments (skips the picker):**
   ```bash
   godot --path client -- --class=mage --name=Papa
   ```
3. **In Godot Inspector (sets the default):**
   Select the `Main` node in `client/main.tscn` and change `player_class` / `player_name`.
4. **Over WebSocket directly:**
   Send a `join` message with `"class"` set to `"warrior"`, `"mage"`, or `""` (default `adventurer` class):
   ```json
   {"type":"join","data":{"name":"Papa","class":"mage"}}
   ```

Class stats and growth per level are configured in `content/classes.json`, items in `content/items.json`, monsters (loot tables, elite abilities) in `content/monsters.json`.

### Gameplay at a glance

- **Threat:** monsters chase whoever has the most threat (damage, and healing their target). A `!` above a monster shows it's chasing someone (red = you).
- **Status effects:** slow (blue tint), burn (ember), shield (bubble), stun (spinning stars).
- **Parties:** up to 5 players; nearby members share kill XP; party frame on the left.
- **Loot:** monsters drop bags; gear adds attack / max HP / max mana; potions restore HP / mana.
- **Elites:** the Alpha Wolf (gold border) howls to call nearby wolves and charges distant players, stunning them.
- **Boss:** Fenrir sleeps in the far south-west. Bring 2 or 3 level 4 heroes, leave the red circles before they fill, and expect him to enrage below 30% HP.

## Structure

```
cmd/server/            entry point (flags, content loading, HTTP, graceful shutdown)
content/               JSON game data: classes.json, monsters.json, zone1.json
internal/content/      loads and validates JSON content
internal/world/        pure simulation: grid, players, classes, mana, combat, AI, progression (no I/O)
internal/game/         game loop: owns the World on one goroutine, commands in, snapshots out
internal/transport/    WebSocket <-> game (the only package that knows about the network)
internal/protocol/     JSON message types and client envelope decoder
client/                Godot 4 client (main.gd draws with _draw; hud.gd manages notices, mana & XP bars)
```

**Rule:** only the game loop goroutine touches `World`. Connections talk to it through commands on a channel, so no locks are needed. Keep it that way as systems are added.

## Protocol

Client → Server messages use an envelope `{"type": "...", "data": {...}}`; Server → Client messages are flat JSON objects.

| Direction | Message |
|---|---|
| C→S | `{"type":"join","data":{"name":"Papa","class":"warrior"}}` (first message, once; `class` is `"warrior"`, `"mage"`, or `""` for default) |
| C→S | `{"type":"input","data":{"seq":7,"dx":1,"dy":0}}` (one per simulation step while moving) |
| C→S | `{"type":"attack","data":{"target":"m1"}}` |
| C→S | `{"type":"cast","data":{"ability":"fireball","target":"m1"}}` (`target`: monster for damage, player or empty for heal) |
| C→S | `{"type":"party_invite","data":{"target":"p2"}}`, `{"type":"party_accept"}`, `{"type":"party_decline"}`, `{"type":"party_leave"}` |
| C→S | `{"type":"pickup","data":{"loot":"l3"}}`, `{"type":"use_item","data":{"index":0}}`, `{"type":"unequip","data":{"slot":"weapon"}}` |
| S→C | `{"type":"welcome","id":"p1","tickRate":20,"map":{"width":64,"height":64,"walls":[[0,0],...]},"abilities":[...]}` |
| S→C | `{"type":"state","tick":42,"players":[{"id":"p1","name":"Papa","color":"#e6194b","class":"warrior","x":32.5,"y":32.5,"hp":120,"maxHp":120,"mana":50,"maxMana":50,"level":1,"xp":0,"xpNext":100,"cooldowns":{"fireball":2.1}}],"monsters":[...]}` (every tick) |
| S→C | `{"type":"player_joined","id":"p2","name":"Fiston"}` / `{"type":"player_left","id":"p2","name":"Fiston"}` |
| S→C | `{"type":"damage","source":"p1","target":"m1","amount":10,"killed":false}` |
| S→C | `{"type":"heal","source":"p1","target":"p1","amount":35}` |
| S→C | `{"type":"ability_cast","source":"p1","ability":"fireball","kind":"damage","target":"m1","x":36.5,"y":32.5,"range":7}` |
| S→C | `{"type":"action_failed","action":"cast","reason":"not_enough_mana"}` (`out_of_range`, `cooldown`, `invalid_target`, `not_enough_mana`, `unknown_ability`, `full_health`, `stunned`, `already_in_party`, `party_full`, `no_invite`, `not_in_party`, `bag_full`, `invalid_item`) |
| S→C | `{"type":"level_up","id":"p1","level":2}` |
| S→C | `{"type":"effect_applied","target":"m1","source":"p1","id":"frost_nova","kind":"slow","duration":4}` |
| S→C | `{"type":"monster_ability","source":"m7","ability":"charge","name":"Charge","kind":"charge","target":"p1","fromX":50.5,"fromY":50.5,"x":44.4,"y":48.1}` |
| S→C | `{"type":"inventory","bag":[...],"equipment":{"weapon":{...}},"bagSize":16}` / `{"type":"item_looted","item":"alpha_fang","name":"Alpha Fang"}` (owner only) |
| S→C | `{"type":"party_invite","from":"p1","name":"Papa"}` / `{"type":"party","leader":"p1","members":["p1","p2"]}` / `{"type":"party_declined","id":"p2","name":"Fiston"}` (concerned player only) |

`state` also carries `effects` on players and monsters, `elite` on monsters, and a `loot` list of ground bags. See `AGENTS.md` for the full reference.

Units are tiles; the client multiplies by 32 px.

## Next steps

1. Headless Go bot client that plays scripted scenarios over the real protocol.
2. Replace `DefaultZone()` with an LDtk map shared by the server and the client.
