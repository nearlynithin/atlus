// Command bootstrap prepares the database for Directus. It runs migrations and
// creates the Directus database role with the minimum grants the CMS needs.
package main

import (
	"context"
	"errors"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/sceptix-club/atlus/Backend/migrate"
)

const grants = `
GRANT USAGE, CREATE ON SCHEMA public TO directus;
GRANT SELECT, INSERT, UPDATE ON levels TO directus;
GRANT SELECT, INSERT, UPDATE, DELETE ON puzzle_versions TO directus;
GRANT USAGE, SELECT ON SEQUENCE puzzle_versions_id_seq TO directus;
GRANT SELECT, DELETE ON users TO directus;
GRANT SELECT ON assignments TO directus;
`

func main() {
	_ = godotenv.Load()

	password := os.Getenv("DIRECTUS_DB_PASSWORD")
	if password == "" {
		log.Fatal("DIRECTUS_DB_PASSWORD is not set")
	}

	ctx := context.Background()
	pool, err := connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	if err := migrate.Run(ctx, pool); err != nil {
		log.Fatal("migrate: ", err)
	}

	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'directus')`).Scan(&exists); err != nil {
		log.Fatal("check directus role: ", err)
	}

	var statement string
	if exists {
		err = pool.QueryRow(ctx,
			`SELECT format('ALTER ROLE directus WITH LOGIN PASSWORD %L', $1::text)`, password,
		).Scan(&statement)
	} else {
		err = pool.QueryRow(ctx,
			`SELECT format('CREATE ROLE directus LOGIN PASSWORD %L', $1::text)`, password,
		).Scan(&statement)
	}
	if err != nil {
		log.Fatal("build role statement: ", err)
	}
	if _, err := pool.Exec(ctx, statement); err != nil {
		log.Fatal("apply directus role: ", err)
	}

	if _, err := pool.Exec(ctx, grants); err != nil {
		log.Fatal("grant directus access: ", err)
	}

	log.Println("bootstrap complete")
}

func connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	if url == "" {
		return nil, errors.New("DATABASE_URL is not set")
	}

	var last error
	for attempt := 0; attempt < 60; attempt++ {
		pool, err := pgxpool.New(ctx, url)
		if err == nil {
			err = pool.Ping(ctx)
			if err == nil {
				return pool, nil
			}
			pool.Close()
		}
		last = err
		log.Printf("waiting for postgres: %v", err)

		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil, last
}
