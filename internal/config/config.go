package config

import (
	"context"
	"database/sql"
	_ "github.com/lib/pq"
	"log"
	"os"
	"time"
)

func Required(key string) string {
	v := os.Getenv(key)
	if v == "" {
		log.Fatal("missing ", key)
	}
	return v
}
func Secret() []byte {
	v := Required("JWT_SECRET")
	if len(v) < 32 {
		log.Fatal("JWT_SECRET too short")
	}
	return []byte(v)
}
func Database() *sql.DB {
	db, err := sql.Open("postgres", Required("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = db.PingContext(ctx); err != nil {
		log.Fatal(err)
	}
	return db
}
