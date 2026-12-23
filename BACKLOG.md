# Realm — Feature Backlog

The list of feature ideas for future sessions. Add new ideas as they come, move
items to **Done** when they ship, and keep the "Why" so we remember the intent.

Status legend: 🟢 in progress · ⚪ todo · ✅ done

---

## Big features

### ✅ 1. Quests & NPC quest-giver (shipped 2026-12-14, see "Quest follow-ups" below)
- `content/quests.json`: kill objectives ("Slay 5 wolves") and collect objectives
  ("Bring 4 wolf pelts"), with XP + item rewards, an optional prerequisite quest
  (quest chains) and a minimum level. Shipped chain: Thinning the Pack →
  Pelts for the Winter → Leader of the Pack (Alpha Wolf, level 3).
- An NPC entity near spawn with a `!` (quest available) / `?` (ready to turn in)
  marker. Click it to accept or turn in.
- HUD quest tracker with live progress ("Wolves 3/6").
- **Why:** the game has a kill → loot → level loop but no *goals*. Quests reuse
  existing domain events (`DamageDealt{killed}`, `ItemLooted`, `LeveledUp`), so
  it teaches event-driven design without touching combat code.

### ✅ 2. Boss with telegraphed attacks (shipped 2026-12-22: Fenrir)
- A boss with phases (e.g. enrage below 30% HP) and ground "danger zones" that
  fill up for ~1.5s before a heavy hit lands on everyone standing inside.
- Pairs well with a **Taunt** ability (warrior) to make the tank/healer/dps roles real.
- Could be the finale of the quest chain: "Slay the Alpha Wolf".
- **Why:** today combat is stand-and-press-buttons; dodging makes movement a skill
  and forces party coordination. Teaches timed state machines in a deterministic sim.

### ✅ 3. Client-side prediction & reconciliation (shipped 2026-12-22)
- The client moves its own player instantly, tags inputs with sequence numbers,
  and replays unconfirmed inputs when an authoritative snapshot arrives.
- **Why:** removes the round-trip latency feel on movement. The classic netcode lesson.

### 🟢 4. World & UI (story and regions in WORLD.md)
- ✅ Real map from a text file, named regions, Maren's Rest and Greywood (2026-12-22)
- ⚪ UI pass: minimap, target frame, action bar icons, one visual style
- ⚪ Drowned Fen: mud, new monsters and quests, repair the bridge
- ⚪ Sprites instead of coloured squares
- **Why:** biggest visual upgrade; makes the world feel like a place.

---

## Quick wins (one session each)

### ⚪ Character sheet
- Server sends computed stats (attack, max HP/mana with a class/level/gear
  breakdown) in the `inventory` message; shown in the HUD inventory panel.
- Also fixes the client's hardcoded `BASIC_ATTACK` power (doesn't reflect level/gear).

### ⚪ Chat
- `/say` (nearby or global) and `/party` messages, speech bubbles above heads.
- **Why:** makes multiplayer feel alive.

### ⚪ Headless bot client (`cmd/bot`)
- Scripted scenarios over the real WebSocket protocol, for end-to-end and load
  testing. First item on the AGENTS.md roadmap.

---

## Quest follow-ups (small, pick any)
- ✅ Abandon a quest (button in the tracker / dialog, with confirmation)
- ⚪ Quest-only drops: wolf pelts drop only for players on the pelt quest
- ⚪ More objective kinds: `reach` a place, `talk` to another NPC, `level`
- ⚪ A second NPC and a longer chain (turn in to a different NPC than the giver)
- ⚪ Repeatable / daily quests
- ⚪ Full quest log window (L key) instead of only the tracker

## Other ideas (from AGENTS.md roadmap / known gaps)
- ⚪ Loot ownership / round-robin in parties
- ⚪ Gold, vendors, dropping/destroying items
- ⚪ Accounts / passwords (today, typing a character's name is enough to play it)

---

## Done
- ✅ Movement & swept collision, multiplayer presence
- ✅ Combat, monster AI, threat/aggro, A* pathfinding
- ✅ XP & leveling, classes, mana, abilities, action bar
- ✅ Status effects, parties & ally heals
- ✅ Loot, inventory & equipment, elite monsters
- ✅ Boss: Fenrir (phases as data, random-target slam, final quest, boss health bar), Taunt
- ✅ Client-side prediction & reconciliation (own movement), with debug tools F2/F3/F4
- ✅ Persistence: characters saved as JSON files (2026-12-22), join refusals with a reason
- ✅ Quests & NPC quest-giver (kill/collect objectives, chains, level gates, tracker + dialog)
