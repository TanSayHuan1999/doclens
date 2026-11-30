// doclens — "Answers with receipts."
//
// A hosted ask-your-documents service: documents are chunked, embedded
// and stored in PostgreSQL + pgvector; questions are answered from the
// retrieved chunks, with citations. Stage 1: ingest + document management.
package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TanSayHuan1999/doclens/internal/config"
	"github.com/TanSayHuan1999/doclens/internal/embed"
	"github.com/TanSayHuan1999/doclens/internal/httpapi"
	"github.com/TanSayHuan1999/doclens/internal/store"
	"github.com/TanSayHuan1999/doclens/migrations"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	var st store.Store
	switch cfg.StoreBackend {
	case "postgres":
		pool, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
		if err != nil {
			log.Fatalf("connecting to postgres: %v", err)
		}
		defer pool.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		if _, err := pool.Exec(ctx, migrations.InitSQL); err != nil {
			cancel()
			log.Fatalf("applying migrations: %v", err)
		}
		cancel()
		st = &store.PostgresStore{Pool: pool}
	case "memory":
		st = store.NewMemoryStore()
	}

	var emb embed.Embedder
	switch cfg.Embedder {
	case "gemini":
		emb = &embed.GeminiEmbedder{APIKey: cfg.GeminiAPIKey}
	default:
		emb = embed.FakeEmbedder{}
		log.Print("WARNING: using the fake embedder — vectors are deterministic hashes, retrieval quality is meaningless")
	}

	srv := &httpapi.Server{Store: st, Embedder: emb}
	addr := ":" + cfg.Port
	log.Printf("doclens listening on %s (store=%s embedder=%s)", addr, cfg.StoreBackend, cfg.Embedder)
	log.Fatal(http.ListenAndServe(addr, srv.Routes()))
}
