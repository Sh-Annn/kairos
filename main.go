package main

import (
	"context"
	"database/sql"
	"os"
	"os/signal"
	"syscall"
	"time"

	"log"

	"github.com/Sh-Annn/kairos/db/sqlc"
	"github.com/Sh-Annn/kairos/internal/executor"
	"github.com/Sh-Annn/kairos/internal/scheduler"

	_ "github.com/lib/pq"
)

func main() {
	sigChan := make(chan os.Signal, 2)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// connect database
	DRIVER_NAME := "postgres"
	DRIVER_SOURCE_NAME := "host=localhost dbname=kairos connect_timeout=5 sslmode=disable user=root password=secret"
	conn := getSql(ctx, DRIVER_NAME, DRIVER_SOURCE_NAME)
	defer conn.Close()

	// scheduler and executor
	e := executor.NewHTTPExecutor()
	s := scheduler.NewScheduler(db.New(conn), e, 2*time.Second)

	go func() {
		// grateful shutdown
		sig := <-sigChan
		log.Printf("\nReceived %v, grateful shutdown...\n", sig)
		cancel()

		// force shutdown
		sig = <-sigChan
		log.Printf("\nReceived %v, force shutdown...\n", sig)
		os.Exit(1)
	}()

	// main loop -- s.Run
	if err := s.Run(ctx, sigChan); err != nil {
		log.Println(err)
	}

	log.Println("exited program")
}

func getSql(ctx context.Context, driverName, driverSourceName string) *sql.DB {
	conn, err := sql.Open(driverName, driverSourceName)
	if err != nil {
		log.Fatal(err)
	}

	// test conn
	err = conn.PingContext(ctx)
	if err != nil {
		log.Fatal(err)
	}
	log.Println("connect kairos database")

	return conn
}
