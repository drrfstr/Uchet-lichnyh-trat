package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"project/config"
	"project/handlers"
	"project/repository"
	"project/static"
)

const sessionCleanupInterval = time.Hour

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal("не удалось получить настройки: ", err)
	}

	err = run(cfg)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

func run(cfg config.Config) error {
	repo := repository.NewExpenseRepository(cfg.DatabasePath)
	defer repo.Close()

	h := handlers.NewHandler(repo, cfg.SessionSecret, cfg.SessionLifetime)

	// общие
	http.HandleFunc("GET /ping", handlers.PingHandler)
	http.HandleFunc("GET /about", h.About)

	// авторизация
	http.HandleFunc("GET /register", h.RegisterHandler)
	http.HandleFunc("POST /register", h.RegisterHandler)
	http.HandleFunc("GET /login", h.LoginHandler)
	http.HandleFunc("POST /login", h.LoginHandler)
	http.HandleFunc("GET /logout", h.LogoutHandler)

	// с учеткой
	http.HandleFunc("GET /{$}", h.RequireAuth(h.Index))
	http.HandleFunc("POST /add", h.RequireAuth(h.AddExpense))
	http.HandleFunc("GET /expenses/{id}/edit", h.RequireAuth(h.EditForm))
	http.HandleFunc("POST /expenses/{id}/edit", h.RequireAuth(h.UpdateExpense))
	http.HandleFunc("POST /expenses/{id}/delete", h.RequireAuth(h.DeleteExpense))

	http.HandleFunc("GET /api/stats/by-category", h.RequireAuth(h.APIStatsByCategory))
	http.HandleFunc("GET /api/stats/by-month", h.RequireAuth(h.APIStatsByMonth))

	http.HandleFunc("GET /stats", h.RequireAuth(h.StatsPage))
	http.HandleFunc("GET /export", h.RequireAuth(h.ExportCSV))

	staticFS := http.FS(static.FS)
	http.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(staticFS)))

	server := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: handlers.LogRequests(h.ErrorPages(h.RecoverPanic(http.DefaultServeMux))),
	}

	serveErr := make(chan error, 1)
	go func() {
		err := server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go h.CleanExpiredSessions(ctx, sessionCleanupInterval)

	fmt.Println("server is listening on http://localhost:" + cfg.Port + " ...")
	fmt.Println("для остановки: ctrl+c")

	select {
	case err := <-serveErr:
		return fmt.Errorf("server error: %s", err)
	case <-ctx.Done():
	}

	stop()
	fmt.Println("получил сигнал остановки, довожу текущие запросы")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	shutdownErr := server.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		fmt.Printf("не удалось остановить сервер ровно: %s\n", shutdownErr)
		closeErr := server.Close()
		if closeErr != nil {
			fmt.Printf("принудительное закрытие: %s\n", closeErr)
		}
	}

	fmt.Println("сервер остановлен")
	return nil
}
