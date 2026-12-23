package game

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"realm/internal/protocol"
	"realm/internal/world"
)

type fakeSender struct {
	msgs [][]byte
}

func (f *fakeSender) Send(msg []byte) bool {
	f.msgs = append(f.msgs, msg)
	return true
}

func (f *fakeSender) last(t *testing.T, v any) {
	t.Helper()
	if len(f.msgs) == 0 {
		t.Fatal("no message received")
	}
	if err := json.Unmarshal(f.msgs[len(f.msgs)-1], v); err != nil {
		t.Fatalf("decode: %v", err)
	}
}

func newTestGame(t *testing.T) *Game {
	t.Helper()
	g, err := world.ParseGrid([]string{
		"##########",
		"#........#",
		"##########",
	})
	if err != nil {
		t.Fatal(err)
	}
	return New(world.New(g, world.Vec2{X: 1.5, Y: 1.5}), 20)
}

// join drives the command directly, bypassing the Run loop.
func join(g *Game, name string, s Sender) world.EntityID {
	reply := make(chan joinResult, 1)
	g.handle(joinCmd{name: name, sender: s, reply: reply})
	return (<-reply).id
}

func TestJoin_SendsWelcomeWithIDAndMap(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	client := &fakeSender{}

	// Act
	id := join(g, "Papa", client)

	// Assert
	msg := onlyWelcome(t, client)
	if msg.Type != protocol.TypeWelcome || msg.ID != string(id) {
		t.Errorf("welcome = %+v, want type welcome and id %s", msg, id)
	}
	if msg.Map.Width != 10 || msg.Map.Height != 3 {
		t.Errorf("map size = %dx%d, want 10x3", msg.Map.Width, msg.Map.Height)
	}
	if len(msg.Map.Tiles) != 3 || !msg.Map.Legend["#"].Blocked || msg.Map.Legend["."].Blocked {
		t.Errorf("tiles = %q, legend = %+v", msg.Map.Tiles, msg.Map.Legend)
	}
}

func TestJoin_EmptyName_GetsDefaultName(t *testing.T) {
	// Arrange
	g := newTestGame(t)

	// Act
	id := join(g, "", &fakeSender{})

	// Assert
	p, _ := g.world.Player(id)
	if p.Name == "" {
		t.Error("expected a default name")
	}
}

func TestStep_BroadcastsStateToAllClients(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	papa, fiston := &fakeSender{}, &fakeSender{}
	join(g, "Papa", papa)
	join(g, "Fiston", fiston)

	// Act
	g.step()

	// Assert
	for name, c := range map[string]*fakeSender{"papa": papa, "fiston": fiston} {
		var msg protocol.State
		c.last(t, &msg)
		if msg.Type != protocol.TypeState || len(msg.Players) != 2 {
			t.Errorf("%s got %+v, want state with 2 players", name, msg)
		}
	}
}

func TestInput_PlayerMovesOnNextStep(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	client := &fakeSender{}
	id := join(g, "Papa", client)
	g.handle(inputCmd{id: id, seq: 7, dx: 1, dy: 0})

	// Act
	g.step()

	// Assert
	var msg protocol.State
	client.last(t, &msg)
	if msg.Players[0].X <= 1.5 {
		t.Errorf("x = %.3f, expected player to move right", msg.Players[0].X)
	}
	if msg.Players[0].InputSeq != 7 {
		t.Errorf("inputSeq = %d, want 7", msg.Players[0].InputSeq)
	}
}

func TestLeave_ClientNoLongerReceivesState(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	client := &fakeSender{}
	id := join(g, "Papa", client)
	before := len(client.msgs)

	// Act
	g.handle(leaveCmd{id: id})
	g.step()

	// Assert
	if len(client.msgs) != before {
		t.Errorf("client received %d messages after leaving", len(client.msgs)-before)
	}
}

func TestJoin_WhileLoopRunning_ReturnsPlayerID(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go g.Run(ctx)

	// Act
	id, err := g.Join("Papa", "", &fakeSender{})

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id == "" {
		t.Error("expected a player ID")
	}
}

func TestJoin_AfterLoopStopped_ReturnsErrGameStopped(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	ctx, cancel := context.WithCancel(context.Background())
	go g.Run(ctx)
	cancel()
	select {
	case <-g.done:
	case <-time.After(time.Second):
		t.Fatal("game loop did not stop")
	}

	// Act
	id, err := g.Join("Papa", "", &fakeSender{})

	// Assert
	if !errors.Is(err, ErrGameStopped) {
		t.Errorf("err = %v, want ErrGameStopped", err)
	}
	if id != "" {
		t.Errorf("id = %q, want empty", id)
	}
}

// ofType returns every player event of the given type this client received.
func (f *fakeSender) ofType(t *testing.T, typ string) []protocol.PlayerEvent {
	t.Helper()
	var out []protocol.PlayerEvent
	for _, m := range f.msgs {
		var head struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(m, &head); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if head.Type != typ {
			continue
		}
		var ev protocol.PlayerEvent
		if err := json.Unmarshal(m, &ev); err != nil {
			t.Fatalf("decode event: %v", err)
		}
		out = append(out, ev)
	}
	return out
}

func TestJoin_NotifiesOtherPlayers(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	papa := &fakeSender{}
	join(g, "Papa", papa)

	// Act
	fistonID := join(g, "Fiston", &fakeSender{})

	// Assert
	events := papa.ofType(t, protocol.TypePlayerJoined)
	if len(events) != 1 {
		t.Fatalf("papa got %d player_joined events, want 1", len(events))
	}
	if events[0].ID != string(fistonID) || events[0].Name != "Fiston" {
		t.Errorf("event = %+v, want id %s and name Fiston", events[0], fistonID)
	}
}

func TestJoin_NewPlayerDoesNotReceiveOwnJoinEvent(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	join(g, "Papa", &fakeSender{})
	fiston := &fakeSender{}

	// Act
	join(g, "Fiston", fiston)

	// Assert
	if events := fiston.ofType(t, protocol.TypePlayerJoined); len(events) != 0 {
		t.Errorf("fiston got %d player_joined events, want 0", len(events))
	}
}

func TestLeave_NotifiesRemainingPlayers(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	papa := &fakeSender{}
	join(g, "Papa", papa)
	fistonID := join(g, "Fiston", &fakeSender{})

	// Act
	g.handle(leaveCmd{id: fistonID})

	// Assert
	events := papa.ofType(t, protocol.TypePlayerLeft)
	if len(events) != 1 {
		t.Fatalf("papa got %d player_left events, want 1", len(events))
	}
	if events[0].Name != "Fiston" {
		t.Errorf("name = %q, want Fiston", events[0].Name)
	}
}

func TestStep_StateIncludesPlayerHealth(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	client := &fakeSender{}
	join(g, "Papa", client)

	// Act
	g.step()

	// Assert
	var msg protocol.State
	client.last(t, &msg)
	if msg.Players[0].MaxHP != world.PlayerMaxHP || msg.Players[0].HP != world.PlayerMaxHP {
		t.Errorf("player hp = %d/%d, want %d/%d",
			msg.Players[0].HP, msg.Players[0].MaxHP, world.PlayerMaxHP, world.PlayerMaxHP)
	}
}

func TestAttack_MonsterHealthDropsInNextState(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	wolf := g.world.SpawnMonster("wolf", "Wolf", world.Vec2{X: 2.5, Y: 1.5}, 50)
	client := &fakeSender{}
	id := join(g, "Papa", client)
	g.handle(attackCmd{id: id, target: wolf})

	// Act
	g.step()

	// Assert
	var msg protocol.State
	client.last(t, &msg)
	if len(msg.Monsters) != 1 || msg.Monsters[0].HP != 50-world.AttackDamage {
		t.Errorf("monsters = %+v, want wolf with %d hp", msg.Monsters, 50-world.AttackDamage)
	}
}

// messagesOf decodes every message of the given type a client received into T.
// onlyWelcome returns the single welcome message a client received.
func onlyWelcome(t *testing.T, f *fakeSender) protocol.Welcome {
	t.Helper()
	w := messagesOf[protocol.Welcome](t, f, protocol.TypeWelcome)
	if len(w) != 1 {
		t.Fatalf("got %d welcome messages, want 1", len(w))
	}
	return w[0]
}

func messagesOf[T any](t *testing.T, f *fakeSender, typ string) []T {
	t.Helper()
	var out []T
	for _, m := range f.msgs {
		var head struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(m, &head); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if head.Type != typ {
			continue
		}
		var v T
		if err := json.Unmarshal(m, &v); err != nil {
			t.Fatalf("decode %s: %v", typ, err)
		}
		out = append(out, v)
	}
	return out
}

func TestAttack_BroadcastsDamageToAllPlayers(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	wolf := g.world.SpawnMonster("wolf", "Wolf", world.Vec2{X: 2.5, Y: 1.5}, 50)
	papa, fiston := &fakeSender{}, &fakeSender{}
	papaID := join(g, "Papa", papa)
	join(g, "Fiston", fiston)
	g.handle(attackCmd{id: papaID, target: wolf})

	// Act
	g.step()

	// Assert
	var fromPapa []protocol.Damage
	for _, d := range messagesOf[protocol.Damage](t, fiston, protocol.TypeDamage) {
		if d.Source == string(papaID) {
			fromPapa = append(fromPapa, d)
		}
	}
	if len(fromPapa) != 1 {
		t.Fatalf("fiston got %d damage messages from papa, want 1", len(fromPapa))
	}
	if fromPapa[0].Target != string(wolf) || fromPapa[0].Amount != world.AttackDamage {
		t.Errorf("damage = %+v", fromPapa[0])
	}
}

func TestAttack_OutOfRange_SendsActionFailedOnlyToAttacker(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	wolf := g.world.SpawnMonster("wolf", "Wolf", world.Vec2{X: 8.5, Y: 1.5}, 50)
	papa, fiston := &fakeSender{}, &fakeSender{}
	papaID := join(g, "Papa", papa)
	join(g, "Fiston", fiston)

	// Act
	g.handle(attackCmd{id: papaID, target: wolf})

	// Assert
	papaGot := messagesOf[protocol.ActionFailed](t, papa, protocol.TypeActionFailed)
	if len(papaGot) != 1 || papaGot[0].Reason != protocol.ReasonOutOfRange {
		t.Errorf("papa got %+v, want one out_of_range", papaGot)
	}
	if fistonGot := messagesOf[protocol.ActionFailed](t, fiston, protocol.TypeActionFailed); len(fistonGot) != 0 {
		t.Errorf("fiston got %d action_failed messages, want 0", len(fistonGot))
	}
}

func TestKill_BroadcastsLevelUp(t *testing.T) {
	// Arrange: one wolf kill is enough to reach level 2
	g := newTestGame(t)
	wolf := g.world.SpawnMonster("wolf", "Wolf", world.Vec2{X: 2.5, Y: 1.5}, world.AttackDamage)
	papa, fiston := &fakeSender{}, &fakeSender{}
	papaID := join(g, "Papa", papa)
	join(g, "Fiston", fiston)
	for i := 0; i < 3; i++ { // 3 kills x 25 XP = 75: not yet
		g.world.Attack(papaID, wolf)
		g.world.Tick(world.MonsterRespawnDelay)
	}
	g.world.DrainEvents()
	g.handle(attackCmd{id: papaID, target: wolf}) // 4th kill: 100 XP

	// Act
	g.step()

	// Assert
	got := messagesOf[protocol.LevelUp](t, fiston, protocol.TypeLevelUp)
	if len(got) != 1 || got[0].ID != string(papaID) || got[0].Level != 2 {
		t.Errorf("fiston got %+v, want one level_up for papa at level 2", got)
	}
}

func TestJoin_WithClass_StateIncludesClassAndMana(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	g.world.AddClass(world.ClassStats{
		ID: "mage", Name: "Mage", BaseHP: 80, HPPerLevel: 8,
		BaseMana: 150, ManaPerLevel: 15, ManaRegen: 5.0,
	})
	client := &fakeSender{}
	reply := make(chan joinResult, 1)
	g.handle(joinCmd{name: "Papa", class: "mage", sender: client, reply: reply})
	<-reply

	// Act
	g.step()

	// Assert
	var msg protocol.State
	client.last(t, &msg)
	if len(msg.Players) != 1 {
		t.Fatalf("got %d players, want 1", len(msg.Players))
	}
	p := msg.Players[0]
	if p.Class != "mage" || p.MaxHP != 80 || p.MaxMana != 150 {
		t.Errorf("player = %+v, want class mage, maxHp 80, maxMana 150", p)
	}
}

func TestJoin_UnknownClass_ReturnsError(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	reply := make(chan joinResult, 1)

	// Act
	g.handle(joinCmd{name: "Papa", class: "necromancer", sender: &fakeSender{}, reply: reply})
	res := <-reply

	// Assert
	if !errors.Is(res.err, world.ErrUnknownClass) {
		t.Errorf("err = %v, want ErrUnknownClass", res.err)
	}
}

func TestJoin_WithClassAbilities_WelcomeIncludesAbilities(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	g.world.AddClass(world.ClassStats{
		ID: "mage", Name: "Mage", BaseHP: 80, HPPerLevel: 8,
		BaseMana: 150, ManaPerLevel: 15, ManaRegen: 5.0,
		Abilities: []world.Ability{
			{ID: "fireball", Name: "Fireball", Kind: world.AbilityDamage, ManaCost: 25, Cooldown: 2.5, Range: 7.0, Power: 28},
		},
	})
	client := &fakeSender{}
	reply := make(chan joinResult, 1)

	// Act
	g.handle(joinCmd{name: "Papa", class: "mage", sender: client, reply: reply})
	<-reply

	// Assert
	welcome := onlyWelcome(t, client)
	if len(welcome.Abilities) != 1 || welcome.Abilities[0].ID != "fireball" {
		t.Errorf("welcome abilities = %+v, want [fireball]", welcome.Abilities)
	}
}

func TestCast_Fireball_BroadcastsAbilityCastAndDamage(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	g.world.AddClass(world.ClassStats{
		ID: "mage", Name: "Mage", BaseHP: 80, BaseMana: 150, ManaRegen: 5.0,
		Abilities: []world.Ability{
			{ID: "fireball", Name: "Fireball", Kind: world.AbilityDamage, ManaCost: 25, Cooldown: 2.5, Range: 7.0, Power: 28},
		},
	})
	client := &fakeSender{}
	reply := make(chan joinResult, 1)
	g.handle(joinCmd{name: "Papa", class: "mage", sender: client, reply: reply})
	papa := (<-reply).id
	wolf := g.world.SpawnMonster("wolf", "Wolf", world.Vec2{X: 5.5, Y: 1.5}, 50)

	// Act
	g.handle(castCmd{id: papa, ability: "fireball", target: wolf})
	g.step()

	// Assert
	casts := messagesOf[protocol.AbilityCast](t, client, protocol.TypeAbilityCast)
	if len(casts) != 1 || casts[0].Ability != "fireball" {
		t.Fatalf("got ability_cast = %+v, want one fireball", casts)
	}
	damages := messagesOf[protocol.Damage](t, client, protocol.TypeDamage)
	if len(damages) != 1 || damages[0].Amount != 28 {
		t.Fatalf("got damage = %+v, want one 28-dmg hit", damages)
	}
}

func TestCast_NotEnoughMana_SendsActionFailedOnlyToCaster(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	g.world.AddClass(world.ClassStats{
		ID: "mage", Name: "Mage", BaseHP: 80, BaseMana: 10, ManaRegen: 0,
		Abilities: []world.Ability{
			{ID: "fireball", Name: "Fireball", Kind: world.AbilityDamage, ManaCost: 25, Cooldown: 2.5, Range: 7.0, Power: 28},
		},
	})
	papaClient := &fakeSender{}
	reply := make(chan joinResult, 1)
	g.handle(joinCmd{name: "Papa", class: "mage", sender: papaClient, reply: reply})
	papa := (<-reply).id
	wolf := g.world.SpawnMonster("wolf", "Wolf", world.Vec2{X: 3.5, Y: 1.5}, 50)

	// Act
	g.handle(castCmd{id: papa, ability: "fireball", target: wolf})

	// Assert
	var failed protocol.ActionFailed
	papaClient.last(t, &failed)
	if failed.Action != protocol.TypeCast || failed.Reason != protocol.ReasonNotEnoughMana {
		t.Errorf("got %+v, want cast / not_enough_mana", failed)
	}
}

func TestCast_HealAtFullHealth_SendsFullHealthFailure(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	g.world.AddClass(world.ClassStats{
		ID: "mage", Name: "Mage", BaseHP: 80, BaseMana: 100,
		Abilities: []world.Ability{
			{ID: "arcane_mend", Name: "Arcane Mend", Kind: world.AbilityHeal, ManaCost: 30, Cooldown: 10, Power: 40},
		},
	})
	papaClient := &fakeSender{}
	reply := make(chan joinResult, 1)
	g.handle(joinCmd{name: "Papa", class: "mage", sender: papaClient, reply: reply})
	papa := (<-reply).id

	// Act
	g.handle(castCmd{id: papa, ability: "arcane_mend"})

	// Assert
	var failed protocol.ActionFailed
	papaClient.last(t, &failed)
	if failed.Action != protocol.TypeCast || failed.Reason != protocol.ReasonFullHealth {
		t.Errorf("got %+v, want cast / full_health", failed)
	}
}

func TestStep_StateIncludesMonsterTarget(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	client := &fakeSender{}
	papa := join(g, "Papa", client)
	wolf := g.world.SpawnMonster("wolf", "Wolf", world.Vec2{X: 2.5, Y: 1.5}, 50)
	g.handle(attackCmd{id: papa, target: wolf})

	// Act
	g.step()

	// Assert
	var state protocol.State
	client.last(t, &state)
	if len(state.Monsters) != 1 || state.Monsters[0].Target != string(papa) {
		t.Errorf("monsters = %+v, want wolf targeting %s", state.Monsters, papa)
	}
}

func TestPartyInvite_SentOnlyToInvitedPlayer(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	papaClient, fistonClient, otherClient := &fakeSender{}, &fakeSender{}, &fakeSender{}
	papa := join(g, "Papa", papaClient)
	fiston := join(g, "Fiston", fistonClient)
	join(g, "Other", otherClient)

	// Act
	g.handle(actionCmd{id: papa, action: protocol.TypePartyInvite,
		do: func(w *world.World) error { return w.Invite(papa, fiston) }})
	g.step()

	// Assert
	invites := messagesOf[protocol.PartyInviteReceived](t, fistonClient, protocol.TypePartyInvite)
	if len(invites) != 1 || invites[0].From != string(papa) || invites[0].Name != "Papa" {
		t.Errorf("invites = %+v, want one from Papa", invites)
	}
	if n := len(messagesOf[protocol.PartyInviteReceived](t, otherClient, protocol.TypePartyInvite)); n != 0 {
		t.Errorf("uninvolved player got %d invites", n)
	}
}

func TestPartyAccept_EachMemberReceivesParty(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	papaClient, fistonClient := &fakeSender{}, &fakeSender{}
	papa := join(g, "Papa", papaClient)
	fiston := join(g, "Fiston", fistonClient)
	g.world.Invite(papa, fiston)

	// Act
	g.handle(actionCmd{id: fiston, action: protocol.TypePartyAccept,
		do: func(w *world.World) error { return w.AcceptInvite(fiston) }})
	g.step()

	// Assert
	for name, c := range map[string]*fakeSender{"papa": papaClient, "fiston": fistonClient} {
		parties := messagesOf[protocol.Party](t, c, protocol.TypeParty)
		if len(parties) != 1 || len(parties[0].Members) != 2 || parties[0].Leader != string(papa) {
			t.Errorf("%s got party messages %+v, want one with 2 members led by Papa", name, parties)
		}
	}
}

func TestPickup_Failure_SendsReasonToActor(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	client := &fakeSender{}
	papa := join(g, "Papa", client)

	// Act
	g.handle(actionCmd{id: papa, action: protocol.TypePickup,
		do: func(w *world.World) error { return w.PickUp(papa, "l99") }})

	// Assert
	var failed protocol.ActionFailed
	client.last(t, &failed)
	if failed.Action != protocol.TypePickup || failed.Reason != protocol.ReasonInvalidTarget {
		t.Errorf("got %+v, want pickup / invalid_target", failed)
	}
}

func TestJoin_SendsStartingInventory(t *testing.T) {
	// Arrange
	g := newTestGame(t)
	g.world.AddItem(world.Item{ID: "potion", Name: "Potion", Slot: world.SlotConsumable, Heal: 40})
	g.world.AddClass(world.ClassStats{ID: "mage", Name: "Mage", BaseHP: 80, StartingItems: []string{"potion"}})
	client := &fakeSender{}
	reply := make(chan joinResult, 1)

	// Act
	g.handle(joinCmd{name: "Papa", class: "mage", sender: client, reply: reply})
	<-reply

	// Assert
	invs := messagesOf[protocol.Inventory](t, client, protocol.TypeInventory)
	if len(invs) != 1 || len(invs[0].Bag) != 1 || invs[0].Bag[0].Name != "Potion" || invs[0].BagSize != world.BagSize {
		t.Errorf("inventories = %+v, want one with the potion", invs)
	}
}

func TestStep_StateIncludesLootAndEffects(t *testing.T) {
	// Arrange: kill a wolf that always drops a potion, with a slowing attack on another
	g := newTestGame(t)
	g.world.AddItem(world.Item{ID: "potion", Name: "Potion", Slot: world.SlotConsumable, Heal: 40})
	g.world.AddClass(world.ClassStats{ID: "mage", Name: "Mage", BaseHP: 80, BaseMana: 100,
		Abilities: []world.Ability{{ID: "nova", Name: "Nova", Kind: world.AbilityAoE, Range: 3, Power: 1,
			Effect: &world.EffectSpec{Kind: world.EffectSlow, Duration: 5, Magnitude: 0.5}}}})
	client := &fakeSender{}
	reply := make(chan joinResult, 1)
	g.handle(joinCmd{name: "Papa", class: "mage", sender: client, reply: reply})
	papa := (<-reply).id
	g.world.Spawn(world.MonsterStats{Kind: "wolf", Name: "Wolf", MaxHP: 1, Speed: 1, LeashRadius: 8, RespawnDelay: 60,
		Loot: []world.LootEntry{{Item: "potion", Chance: 1}}}, world.Vec2{X: 2.5, Y: 1.5})
	g.world.SpawnMonster("wolf", "Wolf", world.Vec2{X: 3.5, Y: 1.5}, 50)

	// Act
	g.handle(castCmd{id: papa, ability: "nova"})
	g.step()

	// Assert
	var state protocol.State
	client.last(t, &state)
	if len(state.Loot) != 1 || state.Loot[0].Name != "Potion" {
		t.Errorf("loot = %+v, want one potion", state.Loot)
	}
	if len(state.Monsters) != 1 || len(state.Monsters[0].Effects) != 1 || state.Monsters[0].Effects[0].Kind != "slow" {
		t.Errorf("monsters = %+v, want the survivor slowed", state.Monsters)
	}
	if n := len(messagesOf[protocol.EffectApplied](t, client, protocol.TypeEffectApplied)); n != 1 {
		t.Errorf("got %d effect_applied messages, want 1", n)
	}
}

// newQuestGame: the Elder next to spawn, offering a one-wolf quest.
func newQuestGame(t *testing.T) *Game {
	t.Helper()
	g := newTestGame(t)
	g.world.AddItem(world.Item{ID: "potion", Name: "Potion", Slot: world.SlotConsumable, Heal: 40})
	g.world.AddNPC(world.NPC{ID: "elder", Name: "Elder", Pos: world.Vec2{X: 2.5, Y: 1.5}})
	g.world.AddQuest(world.Quest{
		ID: "cull", Name: "Thinning the Pack", Giver: "elder",
		Objectives:  []world.Objective{{Kind: world.ObjectiveKill, Target: "wolf", Name: "Wolf", Count: 1}},
		RewardXP:    world.KillXP,
		RewardItems: []string{"potion"},
	})
	return g
}

func TestJoin_SendsNPCsAndQuestLog(t *testing.T) {
	// Arrange
	g := newQuestGame(t)
	client := &fakeSender{}

	// Act
	join(g, "Papa", client)

	// Assert
	welcome := onlyWelcome(t, client)
	if len(welcome.NPCs) != 1 || welcome.NPCs[0].ID != "elder" || welcome.NPCs[0].X != 2.5 {
		t.Errorf("npcs = %+v, want the Elder at x 2.5", welcome.NPCs)
	}
	logs := messagesOf[protocol.Quests](t, client, protocol.TypeQuests)
	if len(logs) != 1 || len(logs[0].Quests) != 1 || logs[0].Quests[0].Status != "available" {
		t.Fatalf("quest logs = %+v, want one with cull available", logs)
	}
	q := logs[0].Quests[0]
	if q.Giver != "elder" || len(q.Objectives) != 1 || q.Objectives[0].Name != "Wolf" || len(q.RewardItems) != 1 {
		t.Errorf("quest = %+v, want giver, objective and reward filled", q)
	}
}

func TestQuestAccept_SendsQuestLogOnlyToThatPlayer(t *testing.T) {
	// Arrange
	g := newQuestGame(t)
	papaClient, otherClient := &fakeSender{}, &fakeSender{}
	papa := join(g, "Papa", papaClient)
	join(g, "Fiston", otherClient)
	otherBefore := len(messagesOf[protocol.Quests](t, otherClient, protocol.TypeQuests))

	// Act
	g.handle(actionCmd{id: papa, action: protocol.TypeQuestAccept,
		do: func(w *world.World) error { return w.AcceptQuest(papa, "cull") }})
	g.step()

	// Assert
	logs := messagesOf[protocol.Quests](t, papaClient, protocol.TypeQuests)
	if last := logs[len(logs)-1]; last.Quests[0].Status != "active" {
		t.Errorf("papa's last quest log = %+v, want cull active", last)
	}
	if n := len(messagesOf[protocol.Quests](t, otherClient, protocol.TypeQuests)); n != otherBefore {
		t.Errorf("other player got %d new quest logs, want 0", n-otherBefore)
	}
}

func TestQuestComplete_SendsCompletionAndOneQuestLogPerTick(t *testing.T) {
	// Arrange: quest accepted, its wolf killed
	g := newQuestGame(t)
	client := &fakeSender{}
	papa := join(g, "Papa", client)
	g.world.AcceptQuest(papa, "cull")
	wolf := g.world.SpawnMonster("wolf", "Wolf", world.Vec2{X: 2.5, Y: 1.5}, 1)
	g.world.Attack(papa, wolf)
	g.step()
	client.msgs = nil

	// Act: turning in records several QuestsChanged (turn-in, level up...)
	g.handle(actionCmd{id: papa, action: protocol.TypeQuestComplete,
		do: func(w *world.World) error { return w.CompleteQuest(papa, "cull") }})
	g.step()

	// Assert
	done := messagesOf[protocol.QuestCompleted](t, client, protocol.TypeQuestCompleted)
	if len(done) != 1 || done[0].Quest != "cull" || done[0].XP != world.KillXP {
		t.Errorf("quest_completed = %+v, want one for cull", done)
	}
	logs := messagesOf[protocol.Quests](t, client, protocol.TypeQuests)
	if len(logs) != 1 || len(logs[0].Quests) != 0 {
		t.Errorf("quest logs = %+v, want exactly one, empty (quest done)", logs)
	}
	if n := len(messagesOf[protocol.Inventory](t, client, protocol.TypeInventory)); n != 1 {
		t.Errorf("got %d inventory messages, want 1 (reward potion)", n)
	}
}

func TestQuestComplete_NotReady_SendsReasonToActor(t *testing.T) {
	// Arrange
	g := newQuestGame(t)
	client := &fakeSender{}
	papa := join(g, "Papa", client)
	g.world.AcceptQuest(papa, "cull")

	// Act
	g.handle(actionCmd{id: papa, action: protocol.TypeQuestComplete,
		do: func(w *world.World) error { return w.CompleteQuest(papa, "cull") }})

	// Assert
	var failed protocol.ActionFailed
	client.last(t, &failed)
	if failed.Action != protocol.TypeQuestComplete || failed.Reason != protocol.ReasonQuestNotReady {
		t.Errorf("got %+v, want quest_complete / quest_not_ready", failed)
	}
}

func TestQuestAbandon_SendsQuestLogWithQuestAvailableAgain(t *testing.T) {
	// Arrange
	g := newQuestGame(t)
	client := &fakeSender{}
	papa := join(g, "Papa", client)
	g.world.AcceptQuest(papa, "cull")
	g.step()
	client.msgs = nil

	// Act
	g.handle(actionCmd{id: papa, action: protocol.TypeQuestAbandon,
		do: func(w *world.World) error { return w.AbandonQuest(papa, "cull") }})
	g.step()

	// Assert
	logs := messagesOf[protocol.Quests](t, client, protocol.TypeQuests)
	if len(logs) != 1 || len(logs[0].Quests) != 1 || logs[0].Quests[0].Status != "available" {
		t.Errorf("quest logs = %+v, want one with cull available", logs)
	}
}

func TestStep_StateIncludesMonsterWindUp(t *testing.T) {
	// Arrange: a monster that slams, pulled by Papa
	g := newTestGame(t)
	boss := g.world.Spawn(world.MonsterStats{
		Kind: "boss", Name: "Boss", MaxHP: 500, Speed: 4, BiteRange: 1.2, BiteCooldown: 2, LeashRadius: 20,
		Abilities: []world.MonsterAbility{{
			ID: "slam", Name: "Slam", Kind: world.MonsterSlam, Range: 2.5, CastTime: 1.5, Radius: 2, Power: 40,
		}},
	}, world.Vec2{X: 2.5, Y: 1.5})
	papa := &fakeSender{}
	id := join(g, "Papa", papa)
	g.handle(attackCmd{id: id, target: boss})

	// Act
	g.step()

	// Assert
	var s protocol.State
	papa.last(t, &s)
	if len(s.Monsters) != 1 || s.Monsters[0].Cast == nil {
		t.Fatalf("monsters = %+v, want one with a cast", s.Monsters)
	}
	if c := s.Monsters[0].Cast; c.Name != "Slam" || c.Radius != 2 || c.Duration != 1.5 {
		t.Errorf("cast = %+v", *c)
	}
}
