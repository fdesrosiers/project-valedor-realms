package world

import "testing"

const testDT = 0.05 // one step is 5 tiles/s * 0.05 s = 0.25 tile

// newMoveWorld puts p1 at (1.5, 1.5) in a long corridor.
func newMoveWorld(t *testing.T) (*World, *Player) {
	t.Helper()
	w := newTestWorld(t,
		"########################################",
		"#......................................#",
		"########################################")
	w.Join("p1", "Papa")
	return w, w.players["p1"]
}

func queueRight(w *World, from, to uint64) {
	for seq := from; seq <= to; seq++ {
		w.QueueInput("p1", seq, Vec2{X: 1})
	}
}

func TestMovement_OneInput_MovesOneStepThenStops(t *testing.T) {
	// Arrange
	w, _ := newMoveWorld(t)
	queueRight(w, 1, 1)

	// Act: more ticks than inputs
	for range 3 {
		w.Tick(testDT)
	}

	// Assert
	s, _ := w.Player("p1")
	assertNear(t, "x", s.Pos.X, 1.75)
	if s.InputSeq != 1 {
		t.Errorf("input seq = %d, want 1", s.InputSeq)
	}
}

func TestMovement_AfterHiccup_CatchesUpAtOnce(t *testing.T) {
	// Arrange: nothing arrives for 4 ticks...
	w, _ := newMoveWorld(t)
	for range 4 {
		w.Tick(testDT)
	}

	// Act: ...then 4 inputs arrive together
	queueRight(w, 1, 4)
	w.Tick(testDT)

	// Assert: no input is left waiting
	s, _ := w.Player("p1")
	assertNear(t, "x", s.Pos.X, 1.5+4*0.25)
	if s.InputSeq != 4 {
		t.Errorf("input seq = %d, want 4", s.InputSeq)
	}
}

func TestMovement_FloodingInputs_DoesNotGoFaster(t *testing.T) {
	// Arrange
	w, _ := newMoveWorld(t)
	const ticks = 100
	seq := uint64(1)

	// Act: a cheater sends 10 inputs per tick
	for range ticks {
		queueRight(w, seq, seq+9)
		seq += 10
		w.Tick(testDT)
	}

	// Assert: exactly one step per tick, as for everyone
	s, _ := w.Player("p1")
	assertNear(t, "x", s.Pos.X, 1.5+ticks*0.25)
}

func TestMovement_SavedCredits_AreCapped(t *testing.T) {
	// Arrange: standing still for a long time
	w, p := newMoveWorld(t)
	for range 1000 {
		w.Tick(testDT)
	}

	// Assert
	if p.moveCredits != MaxInputBurst {
		t.Errorf("credits = %d, want %d", p.moveCredits, MaxInputBurst)
	}
}

func TestMovement_FullQueue_DropsTheOldest(t *testing.T) {
	// Arrange: two inputs too many
	w, p := newMoveWorld(t)

	// Act
	queueRight(w, 1, MaxInputBurst+2)

	// Assert
	if len(p.inputs) != MaxInputBurst || p.inputs[0].seq != 3 {
		t.Errorf("queue = %+v, want %d inputs starting at 3", p.inputs, MaxInputBurst)
	}
}

func TestMovement_OldNumber_IsIgnored(t *testing.T) {
	// Arrange
	w, p := newMoveWorld(t)
	queueRight(w, 5, 5)

	// Act
	queueRight(w, 4, 5)

	// Assert
	if len(p.inputs) != 1 {
		t.Errorf("queue = %+v, want only input 5", p.inputs)
	}
}

func TestMovement_Stunned_UsesUpInputsWithoutMoving(t *testing.T) {
	// Arrange
	w, p := newMoveWorld(t)
	w.applyEffect(&p.Entity, "stun", EffectSpec{Kind: EffectStun, Duration: 1}, "m1")
	queueRight(w, 1, 1)

	// Act
	w.Tick(testDT)

	// Assert: processed (the client must know), but no movement
	s, _ := w.Player("p1")
	assertNear(t, "x", s.Pos.X, 1.5)
	if s.InputSeq != 1 {
		t.Errorf("input seq = %d, want 1", s.InputSeq)
	}
}
