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
	var msg protocol.Welcome
	client.last(t, &msg)
	if msg.Type != protocol.TypeWelcome || msg.ID != string(id) {
		t.Errorf("welcome = %+v, want type welcome and id %s", msg, id)
	}
	if msg.Map.Width != 10 || msg.Map.Height != 3 {
		t.Errorf("map size = %dx%d, want 10x3", msg.Map.Width, msg.Map.Height)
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
	g.handle(inputCmd{id: id, dx: 1, dy: 0})

	// Act
	g.step()

	// Assert
	var msg protocol.State
	client.last(t, &msg)
	if msg.Players[0].X <= 1.5 {
		t.Errorf("x = %.3f, expected player to move right", msg.Players[0].X)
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
	var welcome protocol.Welcome
	client.last(t, &welcome)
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
