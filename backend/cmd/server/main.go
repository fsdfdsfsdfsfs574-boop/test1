package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"uptime-up/backend/internal/auth"
	"uptime-up/backend/internal/config"
	"uptime-up/backend/internal/httpapi"
	"uptime-up/backend/internal/monitor"
	"uptime-up/backend/internal/persistence"
)

func main() {
	appConfig, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	repository, err := persistence.Open(appConfig.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := repository.Close(); err != nil {
			log.Printf("close database: %v", err)
		}
	}()

	authService, err := auth.NewService(repository, appConfig.JWTSecret)
	if err != nil {
		log.Fatal(err)
	}
	monitorService, err := monitor.NewService(repository)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Addr: appConfig.HTTPAddress, Handler: httpapi.New(authService, monitorService, appConfig).Handler(), ReadHeaderTimeout: 5 * time.Second}

	go func() {
		log.Printf("HTTP server listening on %s", appConfig.HTTPAddress)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	shutdownContext, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownContext); err != nil {
		log.Printf("shutdown server: %v", err)
	}
}
