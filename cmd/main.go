package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/brian-nunez/bbaas-api/internal/httpserver"
)

func main() {
	port := getenvOrDefault("PORT", "8080")
	cdpManagerBaseURL := getenvOrDefault("CDP_MANAGER_BASE_URL", "http://127.0.0.1:8081")
	cdpPublicBaseURL := getenvOrDefault("CDP_PUBLIC_BASE_URL", "")
	databaseURL := getenvOrPanic("DATABASE_URL")

	server, err := httpserver.Bootstrap(httpserver.BootstrapConfig{
		StaticDirectories: map[string]string{
			"/assets": "./assets",
		},
		CDPManagerBaseURL: cdpManagerBaseURL,
		CDPPublicBaseURL:  cdpPublicBaseURL,
		DatabaseURL:       databaseURL,
	})
	if err != nil {
		log.Fatalf("could not bootstrap server: %v", err)
	}

	go func() {
		err := server.Start(fmt.Sprintf(":%s", port))
		if err != nil && err.Error() != "http: Server closed" {
			log.Fatalf("could not start server: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	log.Println("Shutting down server...")
	err = server.Shutdown(ctx)
	if err != nil {
		log.Fatalf("Server shutdown failed: %v", err)
	}
	log.Println("Server exited cleanly")
}

func getenvOrDefault(key string, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	return value
}

func getenvOrPanic(key string) string {
	value := os.Getenv(key)
	if strings.TrimSpace(value) == "" {
		panic(fmt.Errorf("The environement varaible '%v' is empty", key))
	}

	return value
}
