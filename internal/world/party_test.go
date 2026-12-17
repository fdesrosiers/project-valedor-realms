package world

import (
	"errors"
	"slices"
	"testing"
)

// newPartyWorld: three mages (p1, p2, p3) in a long corridor, all at spawn.
// Arcane Mend gets a 6-tile range so it can heal allies.
func newPartyWorld(t *testing.T) *World {
	t.Helper()
	w := newTestWorld(t,
		"########################################",
		"#......................................#",
		"########################################")
	mage := testMage
	mend := testArcaneMend
	mend.Range = 6
	mage.Abilities = []Ability{testFireball, mend}
	w.AddClass(mage)
	for _, id := range []EntityID{"p1", "p2", "p3"} {
		w.JoinAs(id, string(id), "mage")
	}
	return w
}

func formParty(t *testing.T, w *World, leader EntityID, others ...EntityID) {
	t.Helper()
	for _, o := range others {
		if err := w.Invite(leader, o); err != nil {
			t.Fatalf("invite %s: %v", o, err)
		}
		if err := w.AcceptInvite(o); err != nil {
			t.Fatalf("accept %s: %v", o, err)
		}
	}
	w.DrainEvents()
}

func TestParty_InviteAndAccept_FormsParty(t *testing.T) {
	// Arrange
	w := newPartyWorld(t)
	w.Invite("p1", "p2")

	// Act
	err := w.AcceptInvite("p2")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	leader, members := w.PartyOf("p2")
	if leader != "p1" || !slices.Equal(members, []EntityID{"p1", "p2"}) {
		t.Errorf("party = %s %v, want p1 [p1 p2]", leader, members)
	}
	updates := 0
	for _, e := range w.DrainEvents() {
		if _, ok := e.(PartyUpdate); ok {
			updates++
		}
	}
	if updates != 2 {
		t.Errorf("got %d PartyUpdate events, want one per member (2)", updates)
	}
}

func TestParty_AcceptWithoutInvite_Fails(t *testing.T) {
	// Arrange
	w := newPartyWorld(t)

	// Act
	err := w.AcceptInvite("p2")

	// Assert
	if !errors.Is(err, ErrNoInvite) {
		t.Errorf("err = %v, want ErrNoInvite", err)
	}
}

func TestParty_InviteExpires(t *testing.T) {
	// Arrange
	w := newPartyWorld(t)
	w.Invite("p1", "p2")
	w.Tick(InviteTTL)

	// Act
	err := w.AcceptInvite("p2")

	// Assert
	if !errors.Is(err, ErrNoInvite) {
		t.Errorf("err = %v, want ErrNoInvite after expiry", err)
	}
}

func TestParty_InvitePlayerAlreadyInParty_Fails(t *testing.T) {
	// Arrange
	w := newPartyWorld(t)
	formParty(t, w, "p1", "p2")

	// Act
	err := w.Invite("p3", "p2")

	// Assert
	if !errors.Is(err, ErrAlreadyInParty) {
		t.Errorf("err = %v, want ErrAlreadyInParty", err)
	}
}

func TestParty_LeaderLeaves_NextMemberLeads(t *testing.T) {
	// Arrange
	w := newPartyWorld(t)
	formParty(t, w, "p1", "p2", "p3")

	// Act
	w.LeaveParty("p1")

	// Assert
	leader, members := w.PartyOf("p2")
	if leader != "p2" || !slices.Equal(members, []EntityID{"p2", "p3"}) {
		t.Errorf("party = %s %v, want p2 [p2 p3]", leader, members)
	}
}

func TestParty_LastButOneLeaves_Disbands(t *testing.T) {
	// Arrange
	w := newPartyWorld(t)
	formParty(t, w, "p1", "p2")

	// Act
	w.Leave("p2") // disconnect

	// Assert
	if _, members := w.PartyOf("p1"); members != nil {
		t.Errorf("p1 party = %v, want none", members)
	}
}

func TestParty_Kill_SharesXPWithNearbyMembersOnly(t *testing.T) {
	// Arrange: p1 and p2 grouped; p3 alone. Only p1 hits the wolf.
	w := newPartyWorld(t)
	formParty(t, w, "p1", "p2")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{2.5, 1.5}, AttackDamage)

	// Act
	w.Attack("p1", wolf)

	// Assert
	for id, want := range map[EntityID]int{"p1": KillXP, "p2": KillXP, "p3": 0} {
		if p, _ := w.Player(id); p.XP != want {
			t.Errorf("%s xp = %d, want %d", id, p.XP, want)
		}
	}
}

func TestParty_Kill_FarMemberGetsNoXP(t *testing.T) {
	// Arrange: p2 is in the party but far from the kill
	w := newTestWorld(t, "#"+repeat('.', 50)+"#")
	w.Join("p1", "Papa")
	w.Join("p2", "Fiston")
	formParty(t, w, "p1", "p2")
	w.players["p2"].Pos = Vec2{1.5 + PartyXPRange + 5, 0.5}
	w.players["p1"].Pos = Vec2{1.5, 0.5}
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{2.5, 0.5}, AttackDamage)

	// Act
	w.Attack("p1", wolf)

	// Assert
	if p, _ := w.Player("p2"); p.XP != 0 {
		t.Errorf("far member xp = %d, want 0", p.XP)
	}
}

func TestCast_HealAlly_InRange(t *testing.T) {
	// Arrange
	w := newPartyWorld(t)
	w.players["p2"].HP = 30

	// Act
	err := w.Cast("p1", "arcane_mend", "p2")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p, _ := w.Player("p2"); p.HP != 70 {
		t.Errorf("ally hp = %d, want 70", p.HP)
	}
}

func TestCast_HealAlly_OutOfRange_Fails(t *testing.T) {
	// Arrange
	w := newPartyWorld(t)
	w.players["p2"].HP = 30
	w.players["p2"].Pos = Vec2{10.5, 1.5}

	// Act
	err := w.Cast("p1", "arcane_mend", "p2")

	// Assert
	if !errors.Is(err, ErrOutOfRange) {
		t.Errorf("err = %v, want ErrOutOfRange", err)
	}
}

func TestCast_SelfOnlyHealOnAlly_Fails(t *testing.T) {
	// Arrange: the default test Arcane Mend has Range 0 (self only)
	w := newAbilityWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	w.JoinAs("p2", "Fiston", "mage")
	w.players["p2"].HP = 30

	// Act
	err := w.Cast("p1", "arcane_mend", "p2")

	// Assert
	if !errors.Is(err, ErrOutOfRange) {
		t.Errorf("err = %v, want ErrOutOfRange for a self-only heal", err)
	}
}

func TestHealThreat_HealingTheTank_AngersItsAttacker(t *testing.T) {
	// Arrange: the wolf fights p2; p1 heals p2
	w := newPartyWorld(t)
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{2.5, 1.5}, 200)
	w.Attack("p2", wolf)
	w.players["p2"].HP = 30

	// Act
	w.Cast("p1", "arcane_mend", "p2")

	// Assert
	assertNear(t, "healer threat", w.Threat(wolf, "p1"), 40*HealThreatFactor)
}

func repeat(c byte, n int) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = c
	}
	return string(b)
}
