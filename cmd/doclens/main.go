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
	"github.com/TanSayHuan1999/doclens/internal/gen"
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
		for _, sql := range []string{migrations.InitSQL, migrations.AskLogSQL} {
			if _, err := pool.Exec(ctx, sql); err != nil {
				cancel()
				log.Fatalf("applying migrations: %v", err)
			}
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

	var genny gen.Generator
	switch cfg.Generator {
	case "gemini":
		genny = &gen.GeminiGenerator{APIKey: cfg.GeminiAPIKey, Model: cfg.GeneratorModel}
	default:
		genny = gen.FakeGenerator{}
		log.Print("WARNING: using the fake generator — answers are canned")
	}

	srv := &httpapi.Server{Store: st, Embedder: emb, Generator: genny, TopK: cfg.AskTopK, MinScore: cfg.AskMinScore}
	addr := ":" + cfg.Port
	log.Printf("doclens listening on %s (store=%s embedder=%s generator=%s)", addr, cfg.StoreBackend, cfg.Embedder, cfg.Generator)
	log.Fatal(http.ListenAndServe(addr, srv.Routes()))
}
