package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"realm/internal/content"
	"realm/internal/game"
	"realm/internal/storage"
	"realm/internal/transport"
	"realm/internal/world"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	tickRate := flag.Int("tick", 20, "simulation ticks per second")
	contentDir := flag.String("content", "content", "directory with monsters.json, classes.json, items.json, quests.json, tiles.json, zone1.json and maps/")
	dataDir := flag.String("data", "data", "directory where characters are saved (empty = do not save)")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	c, err := content.Load(os.DirFS(*contentDir))
	if err != nil {
		log.Fatal(err)
	}
	w := world.New(c.Grid, world.Vec2{X: c.Zone.Start.X, Y: c.Zone.Start.Y})
	for _, r := range c.Zone.Regions {
		w.AddRegion(r.Region())
	}
	w.Seed(uint64(time.Now().UnixNano())) // different loot rolls every run
	for id, it := range c.Items {
		w.AddItem(it.Item(id))
	}
	for id, cl := range c.Classes {
		w.AddClass(cl.Stats(id))
	}
	for _, s := range c.Zone.Spawns {
		w.Spawn(c.Monsters[s.Monster].Stats(s.Monster), world.Vec2{X: s.X, Y: s.Y})
	}
	for _, n := range c.Zone.NPCs {
		w.AddNPC(world.NPC{ID: world.EntityID(n.ID), Name: n.Name, Pos: world.Vec2{X: n.X, Y: n.Y}})
	}
	for id := range c.Quests {
		w.AddQuest(c.Quest(id))
	}
	log.Printf("loaded %d classes, %d items, %d monster kinds, %d spawns, %d npcs, %d quests",
		len(c.Classes), len(c.Items), len(c.Monsters), len(c.Zone.Spawns), len(c.Zone.NPCs), len(c.Quests))
	g := game.New(w, *tickRate)
	if *dataDir != "" {
		store, err := storage.NewFiles(*dataDir)
		if err != nil {
			log.Fatal(err)
		}
		g.UseStore(store)
		log.Printf("saving characters in %s", *dataDir)
	}
	go g.Run(ctx)

	mux := http.NewServeMux()
	mux.Handle("/ws", transport.Handler(g))
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })

	srv := &http.Server{Addr: *addr, Handler: mux}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()

	log.Printf("realm server listening on %s (tick %d Hz)", *addr, *tickRate)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-g.Done() // exiting earlier would lose the last saves
	log.Print("server stopped")
}
