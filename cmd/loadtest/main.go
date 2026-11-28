// Command loadtest creates synthetic users and assignments through the same
// transaction shape used by signup.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/sceptix-club/atlus/Backend/store"
)

func main() {
	_ = godotenv.Load()

	users := flag.Int("users", 100, "number of synthetic users to create")
	base := flag.Int64("base", -1000000, "first synthetic github_id")
	level := flag.Int("level", 1, "current level, used for outbox priority")
	cleanup := flag.Bool("cleanup", false, "delete the synthetic users and their rows afterwards")
	flag.Parse()

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	start := time.Now()
	assignments := 0
	for i := 0; i < *users; i++ {
		id := *base + int64(i)
		if _, err := pool.Exec(ctx,
			`INSERT INTO users (github_id, username) VALUES ($1, $2) ON CONFLICT (github_id) DO NOTHING`,
			id, fmt.Sprintf("load-%d", id),
		); err != nil {
			log.Fatal(err)
		}

		tx, err := pool.Begin(ctx)
		if err != nil {
			log.Fatal(err)
		}
		created, err := store.CreateAssignmentsForUser(ctx, tx, id, *level)
		if err != nil {
			_ = tx.Rollback(ctx)
			log.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			log.Fatal(err)
		}
		assignments += len(created)
	}

	fmt.Printf("users=%d assignments=%d outbox=%d elapsed=%s\n",
		*users, assignments, assignments, time.Since(start).Round(time.Millisecond))

	if *cleanup {
		if _, err := pool.Exec(ctx,
			`DELETE FROM users WHERE github_id >= $1 AND github_id < $2`,
			*base, *base+int64(*users),
		); err != nil {
			log.Fatal(err)
		}
		fmt.Println("cleaned up synthetic users")
	}
}
