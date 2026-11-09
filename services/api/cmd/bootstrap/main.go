package main

import (
	"context"
	"github.com/jackc/pgx/v5/pgxpool"
	"keel/services/api/internal/iam"
	"log"
	"os"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal("invalid database configuration")
	}
	defer pool.Close()
	s := iam.Service{Pool: pool}
	if err = s.Bootstrap(ctx, os.Getenv("KEEL_BOOTSTRAP_USERNAME"), os.Getenv("KEEL_BOOTSTRAP_PASSWORD")); err != nil {
		log.Fatal("bootstrap failed; already initialized or invalid input")
	}
	log.Print("bootstrap complete; password rotation required")
}
