package game

// Persistence: loading and saving characters without slowing the game down.
//
// The game loop has 50 ms per tick and a disk write can take that long, so the
// loop NEVER touches the store. Work is split between goroutines:
//
//	connection goroutine        game loop                  saver goroutine
//	--------------------        ---------                  ---------------
//	Join: claim name ---------> free? mark it online
//	      load character
//	      join --------------> add player to the world
//	                           autosave / leave / stop --> write to the store
//
// Two classic bugs are avoided here:
//
//  1. The same character online twice. Two copies would overwrite each other's
//     progress. So a name is CLAIMED on the game loop before loading; the loop
//     is a single goroutine, so two claims can never both succeed.
//
//  2. Loading a stale save. Someone leaves and rejoins at once, before their
//     save reached the disk: reading the file would lose their last minutes.
//     So the saver keeps every character in memory until it is written, and
//     load looks there first ("read your own writes").
//
// If the server crashes, at most AutosaveInterval of progress is lost.

import (
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"

	"realm/internal/world"
)

const (
	// AutosaveInterval is the time between two saves of everyone, in seconds.
	AutosaveInterval = 30
	// MaxNameLength is in characters. It also keeps file names short.
	MaxNameLength = 16
)

var (
	// ErrAlreadyOnline is returned when joining with a character in use.
	ErrAlreadyOnline = errors.New("game: character already online")
	// ErrLoadFailed is returned when a saved character cannot be read.
	ErrLoadFailed = errors.New("game: could not load character")
)

// CharacterKey identifies a saved character. The class is part of it, so
// "Papa" can have both a warrior and a mage.
type CharacterKey struct {
	Name  string // lower case: "papa" and "Papa" are the same character
	Class string
}

// CharacterStore keeps characters between sessions. It is declared here, by
// the package that USES it: a file store, a database or a test fake all fit,
// and this package doesn't know which one it got.
//
// Load returns false (and no error) for a character that was never saved.
// Methods are called from several goroutines, but never at the same time for
// the same key.
type CharacterStore interface {
	Load(key CharacterKey) (world.Character, bool, error)
	Save(key CharacterKey, c world.Character) error
}

// UseStore turns persistence on. Call it before Run.
func (g *Game) UseStore(store CharacterStore) {
	g.saver = newSaver(store)
}

// claimCmd reserves a character before loading it; releaseCmd gives it back
// when the join could not be completed.
type (
	claimCmd struct {
		key   CharacterKey
		reply chan error
	}
	releaseCmd struct{ key CharacterKey }
)

// cleanName normalizes a name typed by a player.
func cleanName(name string) string {
	name = strings.TrimSpace(name)
	if r := []rune(name); len(r) > MaxNameLength {
		name = strings.TrimSpace(string(r[:MaxNameLength]))
	}
	return name
}

// openCharacter claims a character and loads it. It runs on the connection's
// goroutine: the slow part (disk) only makes the joining player wait.
// A nil character means a new one.
func (g *Game) openCharacter(key CharacterKey) (*world.Character, error) {
	reply := make(chan error, 1)
	if !g.submit(claimCmd{key: key, reply: reply}) {
		return nil, ErrGameStopped
	}
	select {
	case err := <-reply:
		if err != nil {
			return nil, err
		}
	case <-g.done:
		return nil, ErrGameStopped
	}

	c, found, err := g.saver.load(key)
	if err != nil {
		// Do NOT fall back to a new character: the next autosave would
		// overwrite the damaged file, and with it any chance of repair.
		g.submit(releaseCmd{key: key})
		return nil, fmt.Errorf("%w: %w", ErrLoadFailed, err)
	}
	if !found {
		return nil, nil
	}
	return &c, nil
}

func (g *Game) handleClaim(c claimCmd) {
	switch {
	case !g.world.HasClass(c.key.Class):
		c.reply <- fmt.Errorf("%w: %q", world.ErrUnknownClass, c.key.Class)
	case g.online[c.key]:
		c.reply <- ErrAlreadyOnline
	default:
		g.online[c.key] = true
		c.reply <- nil
	}
}

// savePlayer hands a copy of a player's progress to the saver. It never blocks.
func (g *Game) savePlayer(id world.EntityID) {
	key, ok := g.characters[id]
	if !ok {
		return // unnamed player, or persistence is off
	}
	if c, ok := g.world.ExportCharacter(id); ok {
		g.saver.save(key, c)
	}
}

func (g *Game) saveAll() {
	for id := range g.characters {
		g.savePlayer(id)
	}
}

// saver writes characters to the store on its own goroutine.
//
// pending is shared between goroutines, so it needs a mutex. This is not the
// World: the "no locks" rule is about game state. The lock is only held for map
// operations, never during a disk access, so the game loop cannot get stuck.
type saver struct {
	store   CharacterStore
	mu      sync.Mutex
	pending map[CharacterKey]pendingSave
	nextRev uint64
	wake    chan struct{}
}

type pendingSave struct {
	character world.Character
	rev       uint64 // tells a newer save from the one being written
}

func newSaver(store CharacterStore) *saver {
	return &saver{
		store:   store,
		pending: make(map[CharacterKey]pendingSave),
		wake:    make(chan struct{}, 1),
	}
}

// save queues a character. Only the latest version per key is kept: if the
// disk is slow, old versions are skipped instead of piling up.
func (s *saver) save(key CharacterKey, c world.Character) {
	s.mu.Lock()
	s.nextRev++
	s.pending[key] = pendingSave{character: c, rev: s.nextRev}
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default: // already awake
	}
}

func (s *saver) load(key CharacterKey) (world.Character, bool, error) {
	s.mu.Lock()
	p, ok := s.pending[key]
	s.mu.Unlock()
	if ok {
		return p.character, true, nil
	}
	return s.store.Load(key)
}

// run writes until stop is closed, then writes what is left and returns.
func (s *saver) run(stop <-chan struct{}) {
	for {
		select {
		case <-s.wake:
			s.flush()
		case <-stop:
			s.flush()
			return
		}
	}
}

// flush tries to write every pending character once. A failed one stays
// pending and is tried again at the next save.
func (s *saver) flush() {
	s.mu.Lock()
	batch := make(map[CharacterKey]pendingSave, len(s.pending))
	for key, p := range s.pending {
		batch[key] = p
	}
	s.mu.Unlock()

	for key, p := range batch {
		if err := s.store.Save(key, p.character); err != nil {
			log.Printf("save %s (%s): %v", key.Name, key.Class, err)
			continue
		}
		s.mu.Lock()
		if s.pending[key].rev == p.rev { // no newer save arrived meanwhile
			delete(s.pending, key)
		}
		s.mu.Unlock()
	}
}
