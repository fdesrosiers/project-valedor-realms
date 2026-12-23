# The world of Valedor

The story and geography behind the game, so quests, regions and monsters stay
consistent. A living document: change it as the world grows.

## History

Long ago, the wolf-god **Fenrir** tried to swallow the moon. Five guardians, the
**Valedors** ("protectors"), chained him and split his power between five **Moon
Seals**, one in each region. Their order died out, and the seals were forgotten.

Now the seals are cracking. Winters last longer, beasts grow bolder, and the land
around each seal is changing. The players are the new Valedors.

The Fenrir of Greywood is only his **shadow**, leaking through the first cracked
seal. The real one is the end of the game.

## Regions

Each region has one rule of its own, not just another colour.

| Region | Level | Look | Its own rule | Status |
|---|---|---|---|---|
| **Maren's Rest** | – | Meadow, houses, campfire | Safe: no monsters | ✅ |
| **Greywood** | 1–4 | Dark forest, ruins of the Valedors | – (where you learn) | ✅ |
| **Drowned Fen** | 4–6 | Swamp, fog; east, over the broken bridge | Mud slows you | ⚪ |
| **Frostmarch** | 6–8 | Snow, frozen lake | Ice makes you slide | ⚪ |
| **Ember Hollow** | 8–10 | Black rock, lava | The ground burns | ⚪ |

Places in Greywood: the **Fallen Watchtower** (west), the Alpha's clearing
(south-east), the **First Seal** (Fenrir's den, south-west) and the **Broken
Bridge** (east).

## Editing the map

- `content/maps/valedor.txt`: the terrain, one character per tile. Line 1 is y = 0.
- `content/tiles.json`: what each character means, and whether it blocks.
- `content/zone1.json`: start point, regions, monsters and NPCs.

Restart the server to see a change. It refuses to start, and says where, if a line
has the wrong length, a character is unknown, or a monster or NPC cannot be reached.
Houses are rectangles of `H`, drawn as one building. Keep an empty tile between two.

The map can grow to the right and downwards without moving anything. Adding lines on
the left or the top shifts every coordinate in `zone1.json`.
