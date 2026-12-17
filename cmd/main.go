package main

import (
	"embed"
	"io/fs"
	"net/http"
	"os"

	"github.com/zhukovsd/roadmap-projects-api-test-runner/internal/database"
	"github.com/zhukovsd/roadmap-projects-api-test-runner/internal/logger"
	"github.com/zhukovsd/roadmap-projects-api-test-runner/internal/middleware"
	testrun "github.com/zhukovsd/roadmap-projects-api-test-runner/internal/test_run"
)

const Addr = ":8080"

//go:embed web
var webFS embed.FS

//go:generate go run ../total_counter.go
func main() {
	connPool, err := database.ConnectionPool()
	if err != nil {
		panic(logger.Fatal("Failed to acquire connection pool for database", "error", err))
	}
	if err := database.RunMigrations(); err != nil {
		panic(logger.Fatal("Failed to run migrations", "error", err))
	}

	handler := testrun.NewHandler(testrun.NewService(testrun.NewStore(connPool), testrun.NewSuiteStore()))

	api := http.NewServeMux()
	api.HandleFunc("POST /api/api-tests-runner/tests", handler.Create)
	api.HandleFunc("GET /api/api-tests-runner/tests/{id}", handler.FindByID)
	api.HandleFunc("GET /api/api-tests-runner/tests", handler.List)

	static, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(logger.Fatal("Failed to load embedded frontend", "error", err))
	}

	root := http.NewServeMux()
	root.Handle("/api/", middleware.Auth(api))         // API под авторизацией
	root.Handle("/", http.FileServer(http.FS(static))) // фронтенд без неё

	logger.Info("Starting HTTP server", "address", Addr)

	if err := http.ListenAndServe(Addr, root); err != nil {
		logger.Error("Failed to start HTTP server", "error", err)
		os.Exit(1)
	}
}
