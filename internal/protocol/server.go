// Package protocol defines the JSON messages exchanged over the WebSocket.
//
// Client -> server messages (client.go) use an envelope:
//
//	{"type":"join","data":{"name":"Papa"}}
//	{"type":"input","data":{"seq":7,"dx":1,"dy":0}}
//
// Server -> client messages (this file) are flat:
//
//	{"type":"welcome","id":"p1","tickRate":20,"map":{...}}
//	{"type":"state","tick":42,"players":[...],"monsters":[...]}
//	{"type":"player_joined","id":"p2","name":"Fiston"}
//	{"type":"player_left","id":"p2","name":"Fiston"}
package protocol

const (
	TypeJoin         = "join"
	TypeInput        = "input"
	TypeWelcome      = "welcome"
	TypeState        = "state"
	TypePlayerJoined = "player_joined"
	TypePlayerLeft   = "player_left"
	TypeAttack       = "attack"
	TypeCast         = "cast"
	TypeDamage       = "damage"
	TypeHeal         = "heal"
	TypeAbilityCast  = "ability_cast"
	TypeActionFailed = "action_failed"
	TypeLevelUp      = "level_up"

	// Status effects, parties, loot, elites.
	TypeEffectApplied  = "effect_applied"
	TypePartyInvite    = "party_invite" // C->S (data.target) and S->C (from, name)
	TypePartyAccept    = "party_accept"
	TypePartyDecline   = "party_decline"
	TypePartyLeave     = "party_leave"
	TypeParty          = "party"
	TypePartyDeclined  = "party_declined"
	TypePickup         = "pickup"
	TypeUseItem        = "use_item"
	TypeUnequip        = "unequip"
	TypeInventory      = "inventory"
	TypeItemLooted     = "item_looted"
	TypeMonsterAbility = "monster_ability"

	// Quests.
	TypeQuestAccept    = "quest_accept"   // C->S
	TypeQuestComplete  = "quest_complete" // C->S
	TypeQuestAbandon   = "quest_abandon"  // C->S
	TypeQuests         = "quests"         // S->C: the player's quest log
	TypeQuestCompleted = "quest_completed"
)

type AbilityInfo struct {
	ID       string      `json:"id"`
	Name     string      `json:"name"`
	Kind     string      `json:"kind"`
	ManaCost int         `json:"manaCost"`
	Cooldown float64     `json:"cooldown"`
	Range    float64     `json:"range"`
	Power    int         `json:"power"`
	Effect   *EffectInfo `json:"effect,omitempty"`
}

// EffectInfo describes an ability's status effect (for tooltips).
type EffectInfo struct {
	Kind      string  `json:"kind"`
	Duration  float64 `json:"duration"`
	Magnitude float64 `json:"magnitude,omitempty"`
}

// ActiveEffect is a buff or debuff currently on an entity.
type ActiveEffect struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	Remaining float64 `json:"remaining"`
}

type Welcome struct {
	Type      string        `json:"type"`
	ID        string        `json:"id"`
	TickRate  int           `json:"tickRate"`
	Map       MapInfo       `json:"map"`
	Abilities []AbilityInfo `json:"abilities,omitempty"`
	NPCs      []NPCInfo     `json:"npcs,omitempty"`
}

// NPCInfo is a static, friendly character (quest giver). NPCs never move, so
// they are sent once in welcome instead of in every state snapshot.
type NPCInfo struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

type PlayerEvent struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// MapInfo is the terrain. Tiles has one string per row and one character per
// tile; Legend says what each character is. Clients use it to draw the map and
// to predict collisions.
type MapInfo struct {
	Width   int                 `json:"width"`
	Height  int                 `json:"height"`
	Tiles   []string            `json:"tiles"`
	Legend  map[string]TileInfo `json:"legend"`
	Regions []RegionInfo        `json:"regions,omitempty"`
}

type TileInfo struct {
	Name    string `json:"name"`
	Blocked bool   `json:"blocked,omitempty"`
}

// RegionInfo is a named rectangle. When several match, the first one wins.
type RegionInfo struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Subtitle string  `json:"subtitle,omitempty"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
}

type State struct {
	Type     string         `json:"type"`
	Tick     uint64         `json:"tick"`
	Players  []PlayerState  `json:"players"`
	Monsters []MonsterState `json:"monsters"`
	Loot     []LootState    `json:"loot"`
}

// LootState is an item bag lying on the ground.
type LootState struct {
	ID   string  `json:"id"`
	Item string  `json:"item"`
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

type PlayerState struct {
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Color     string             `json:"color"`
	Class     string             `json:"class"`
	X         float64            `json:"x"`
	Y         float64            `json:"y"`
	HP        int                `json:"hp"`
	MaxHP     int                `json:"maxHp"`
	Mana      int                `json:"mana"`
	MaxMana   int                `json:"maxMana"`
	Level     int                `json:"level"`
	XP        int                `json:"xp"`
	XPNext    int                `json:"xpNext"`
	Cooldowns map[string]float64 `json:"cooldowns,omitempty"`
	Effects   []ActiveEffect     `json:"effects,omitempty"`
	InputSeq  uint64             `json:"inputSeq,omitempty"` // last input included in x, y
	Speed     float64            `json:"speed"`              // tiles/s right now, slows and stuns included
}

type MonsterState struct {
	ID      string         `json:"id"`
	Kind    string         `json:"kind"`
	Name    string         `json:"name"`
	X       float64        `json:"x"`
	Y       float64        `json:"y"`
	HP      int            `json:"hp"`
	MaxHP   int            `json:"maxHp"`
	Target  string         `json:"target,omitempty"` // player the monster is chasing
	Effects []ActiveEffect `json:"effects,omitempty"`
	Elite   bool           `json:"elite,omitempty"`
	Cast    *CastInfo      `json:"cast,omitempty"`
	Boss    bool           `json:"boss,omitempty"`
	Phase   string         `json:"phase,omitempty"` // "Enraged"; empty in the normal phase
}

// CastInfo is a telegraphed attack being wound up: a circle on the ground that
// will hit everyone inside when remaining reaches 0.
type CastInfo struct {
	Ability   string  `json:"ability"`
	Name      string  `json:"name"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Radius    float64 `json:"radius"`
	Remaining float64 `json:"remaining"`
	Duration  float64 `json:"duration"`
}

// Damage is broadcast to everyone when an entity takes damage.
type Damage struct {
	Type   string `json:"type"`
	Source string `json:"source"`
	Target string `json:"target"`
	Amount int    `json:"amount"`
	Killed bool   `json:"killed"`
}

// Heal is broadcast when an entity restores health.
type Heal struct {
	Type   string `json:"type"`
	Source string `json:"source"`
	Target string `json:"target"`
	Amount int    `json:"amount"`
}

// AbilityCast is broadcast when a player uses a class ability (for visual effects).
type AbilityCast struct {
	Type    string  `json:"type"`
	Source  string  `json:"source"`
	Ability string  `json:"ability"`
	Kind    string  `json:"kind"`
	Target  string  `json:"target,omitempty"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Range   float64 `json:"range,omitempty"`
}

// ActionFailed is sent only to the player whose action was refused.
type ActionFailed struct {
	Type   string `json:"type"`
	Action string `json:"action"` // "attack"
	Reason string `json:"reason"` // "out_of_range", "cooldown", "invalid_target"
}

type LevelUp struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Level int    `json:"level"`
}

const (
	ReasonOutOfRange       = "out_of_range"
	ReasonCooldown         = "cooldown"
	ReasonInvalidTarget    = "invalid_target"
	ReasonNotEnoughMana    = "not_enough_mana"
	ReasonUnknownAbility   = "unknown_ability"
	ReasonFullHealth       = "full_health"
	ReasonStunned          = "stunned"
	ReasonAlreadyInParty   = "already_in_party"
	ReasonPartyFull        = "party_full"
	ReasonNoInvite         = "no_invite"
	ReasonNotInParty       = "not_in_party"
	ReasonBagFull          = "bag_full"
	ReasonInvalidItem      = "invalid_item"
	ReasonQuestUnavailable = "quest_unavailable"
	ReasonQuestNotReady    = "quest_not_ready"
	ReasonUnknown          = "unknown"
)

// Join refusals. They are sent as the WebSocket close reason, since the
// connection ends there.
const (
	JoinUnknownClass  = "unknown_class"
	JoinAlreadyOnline = "already_online"
	JoinLoadFailed    = "load_failed"
	JoinUnavailable   = "server_unavailable"
)

// EffectApplied is broadcast when a buff or debuff lands on someone.
type EffectApplied struct {
	Type     string  `json:"type"`
	Target   string  `json:"target"`
	Source   string  `json:"source"`
	ID       string  `json:"id"`
	Kind     string  `json:"kind"`
	Duration float64 `json:"duration"`
}

// PartyInviteReceived is sent to a player who was invited to a party.
type PartyInviteReceived struct {
	Type string `json:"type"`
	From string `json:"from"`
	Name string `json:"name"`
}

// Party is sent to a player whenever their party changes. Members is empty
// when they are no longer in a party.
type Party struct {
	Type    string   `json:"type"`
	Leader  string   `json:"leader,omitempty"`
	Members []string `json:"members"`
}

// PartyDeclined tells an inviter that their invite was refused.
type PartyDeclined struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ItemInfo describes one item in an inventory.
type ItemInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Slot        string `json:"slot"`
	Attack      int    `json:"attack,omitempty"`
	BonusHP     int    `json:"bonusHp,omitempty"`
	BonusMana   int    `json:"bonusMana,omitempty"`
	Heal        int    `json:"heal,omitempty"`
	RestoreMana int    `json:"restoreMana,omitempty"`
}

// Inventory is sent to a player when their bag or equipment changes.
type Inventory struct {
	Type      string              `json:"type"`
	Bag       []ItemInfo          `json:"bag"`
	Equipment map[string]ItemInfo `json:"equipment"`
	BagSize   int                 `json:"bagSize"`
}

// ItemLooted is sent to the player who picked up an item.
type ItemLooted struct {
	Type string `json:"type"`
	Item string `json:"item"`
	Name string `json:"name"`
}

// MonsterAbility is broadcast when a monster uses a special ability.
type MonsterAbility struct {
	Type    string  `json:"type"`
	Source  string  `json:"source"`
	Ability string  `json:"ability"`
	Name    string  `json:"name"`
	Kind    string  `json:"kind"`
	Target  string  `json:"target,omitempty"`
	FromX   float64 `json:"fromX"`
	FromY   float64 `json:"fromY"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Range   float64 `json:"range,omitempty"`
}

// ObjectiveInfo is one quest objective and the player's progress on it.
type ObjectiveInfo struct {
	Kind     string `json:"kind"`   // "kill" or "collect"
	Target   string `json:"target"` // monster kind or item ID
	Name     string `json:"name"`   // display name: "Wolf", "Wolf Pelt"
	Count    int    `json:"count"`
	Progress int    `json:"progress"`
}

// QuestInfo is one entry of a player's quest log.
type QuestInfo struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Giver       string          `json:"giver"`  // NPC ID
	Status      string          `json:"status"` // "available", "active" or "ready"
	Objectives  []ObjectiveInfo `json:"objectives"`
	RewardXP    int             `json:"rewardXp"`
	RewardItems []ItemInfo      `json:"rewardItems,omitempty"`
}

// Quests is sent to a player with their whole quest log (on join and on
// change), like Inventory: the client replaces what it shows.
type Quests struct {
	Type   string      `json:"type"`
	Quests []QuestInfo `json:"quests"`
}

// QuestCompleted is sent to the player who turned in a quest.
type QuestCompleted struct {
	Type  string `json:"type"`
	Quest string `json:"quest"`
	Name  string `json:"name"`
	XP    int    `json:"xp"`
}
