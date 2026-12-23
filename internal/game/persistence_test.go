package game

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"realm/internal/world"
)

// memoryStore is a fake store. When gate is set, Save waits for it: a very
// slow disk.
type memoryStore struct {
	mu      sync.Mutex
	data    map[CharacterKey]world.Character
	loadErr error
	gate    chan struct{}
}

func newMemoryStore() *memoryStore {
	return &memoryStore{data: make(map[CharacterKey]world.Character)}
}

func (s *memoryStore) Load(key CharacterKey) (world.Character, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.data[key]
	return c, ok, s.loadErr
}

func (s *memoryStore) Save(key CharacterKey, c world.Character) error {
	if s.gate != nil {
		<-s.gate
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data[key] = c
	return nil
}

func (s *memoryStore) saved(key CharacterKey) (world.Character, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.data[key]
	return c, ok
}

var papaKey = CharacterKey{Name: "papa"}

// runGame starts a real loop with a store. stop waits for a clean shutdown.
func runGame(t *testing.T, store CharacterStore) (g *Game, stop func()) {
	t.Helper()
	g = newTestGame(t)
	g.UseStore(store)
	ctx, cancel := context.WithCancel(context.Background())
	go g.Run(ctx)
	stop = func() {
		cancel()
		select {
		case <-g.Done():
		case <-time.After(5 * time.Second):
			t.Fatal("game did not stop")
		}
	}
	return g, stop
}

func mustJoin(t *testing.T, g *Game, name string) world.EntityID {
	t.Helper()
	id, err := g.Join(name, "", discard{})
	if err != nil {
		t.Fatalf("join %q: %v", name, err)
	}
	return id
}

// discard is a Sender safe to use while the loop runs in the background.
type discard struct{}

func (discard) Send([]byte) bool { return true }

func TestPersistence_ServerRestart_KeepsProgress(t *testing.T) {
	// Arrange: Papa already has 120 XP
	store := newMemoryStore()
	store.data[papaKey] = world.Character{Name: "Papa", XP: 120, HP: 50, Pos: world.Vec2{X: 5.5, Y: 1.5}}

	// Act: play, stop the server, look at what it saved
	g, stop := runGame(t, store)
	id := mustJoin(t, g, " PAPA ") // spaces and case don't matter
	stop()

	// Assert (the loop is stopped: reading the world here is safe)
	p, _ := g.world.Player(id)
	if p.XP != 120 || p.Level != 2 || p.HP != 50 {
		t.Errorf("player = %+v, want 120 XP, level 2, 50 HP", p)
	}
	if c, _ := store.saved(papaKey); c.XP != 120 || c.Name != "PAPA" {
		t.Errorf("saved = %+v", c)
	}
}

func TestPersistence_RejoinBeforeSaveIsWritten_GetsLatestProgress(t *testing.T) {
	// Arrange: a disk so slow that the save is still waiting on rejoin
	store := newMemoryStore()
	store.gate = make(chan struct{})
	g, stop := runGame(t, store)
	id := mustJoin(t, g, "Papa")
	for seq := range uint64(3) {
		g.Input(id, seq+1, 1, 0)
	}
	time.Sleep(300 * time.Millisecond) // time to walk these 3 steps
	g.Leave(id)

	// Act
	id = mustJoin(t, g, "Papa")

	// Assert
	pos := make(chan world.Vec2, 1)
	g.act(id, "test", func(w *world.World) error {
		p, _ := w.Player(id)
		pos <- p.Pos
		return nil
	})
	if got := <-pos; got.X <= 1.6 {
		t.Errorf("x = %v: rejoined at the spawn point, the pending save was ignored", got.X)
	}
	close(store.gate)
	stop()
}

func TestPersistence_SameCharacterTwice_IsRefusedUntilTheFirstLeaves(t *testing.T) {
	// Arrange
	g, stop := runGame(t, newMemoryStore())
	defer stop()
	first := mustJoin(t, g, "Papa")

	// Act
	_, err := g.Join("papa", "", discard{})

	// Assert
	if !errors.Is(err, ErrAlreadyOnline) {
		t.Fatalf("err = %v, want ErrAlreadyOnline", err)
	}
	g.Leave(first)
	mustJoin(t, g, "papa")
}

func TestPersistence_LoadFails_RefusesAndDoesNotOverwrite(t *testing.T) {
	// Arrange
	store := newMemoryStore()
	store.loadErr = errors.New("damaged file")
	g, stop := runGame(t, store)

	// Act: twice, to check the first failure released the name
	_, err1 := g.Join("Papa", "", discard{})
	_, err2 := g.Join("Papa", "", discard{})
	stop()

	// Assert
	if !errors.Is(err1, ErrLoadFailed) || !errors.Is(err2, ErrLoadFailed) {
		t.Errorf("errors = %v, %v, want ErrLoadFailed twice", err1, err2)
	}
	if _, ok := store.saved(papaKey); ok {
		t.Error("the damaged save was overwritten")
	}
}

func TestPersistence_UnnamedPlayers_AreNotSaved(t *testing.T) {
	// Arrange
	store := newMemoryStore()
	g, stop := runGame(t, store)

	// Act
	mustJoin(t, g, "")
	mustJoin(t, g, "   ")
	stop()

	// Assert
	if len(store.data) != 0 {
		t.Errorf("saved %v, want nothing", store.data)
	}
}

func TestPersistence_Autosave(t *testing.T) {
	// Arrange: drive the loop by hand, no goroutine
	store := newMemoryStore()
	g := newTestGame(t)
	g.UseStore(store)
	key := papaKey
	reply := make(chan joinResult, 1)
	g.handle(joinCmd{name: "Papa", key: &key, sender: &fakeSender{}, reply: reply})

	// Act + Assert: nothing one step before the interval, one save at it
	for range AutosaveInterval*g.tickRate - 1 {
		g.step()
	}
	if len(g.saver.pending) != 0 {
		t.Error("saved too early")
	}
	g.step()
	if len(g.saver.pending) != 1 {
		t.Errorf("pending saves = %d, want 1", len(g.saver.pending))
	}
}

func TestSaver_FailedSave_IsRetried(t *testing.T) {
	// Arrange
	store := &failingStore{memoryStore: newMemoryStore(), failures: 1}
	s := newSaver(store)
	s.save(papaKey, world.Character{XP: 10})

	// Act + Assert
	s.flush()
	if _, ok := store.saved(papaKey); ok || len(s.pending) != 1 {
		t.Fatal("the failed save should still be pending")
	}
	s.flush()
	if c, _ := store.saved(papaKey); c.XP != 10 || len(s.pending) != 0 {
		t.Errorf("saved = %+v, pending = %d", c, len(s.pending))
	}
}

type failingStore struct {
	*memoryStore
	failures int
}

func (s *failingStore) Save(key CharacterKey, c world.Character) error {
	if s.failures > 0 {
		s.failures--
		return errors.New("disk full")
	}
	return s.memoryStore.Save(key, c)
}

func TestCleanName(t *testing.T) {
	cases := map[string]string{
		"  Papa ": "Papa",
		"   ":     "",
		"éééééééééééééééééééé": "éééééééééééééééé", // 16 characters, not bytes
	}
	for in, want := range cases {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}
