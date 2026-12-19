package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"google.golang.org/api/option"
	"google.golang.org/api/people/v1"
	_ "modernc.org/sqlite"

	"github.com/fremenkiel/negociant/internal/contact"
	"github.com/fremenkiel/negociant/internal/job"
	"github.com/fremenkiel/negociant/internal/library"
	"github.com/fremenkiel/negociant/internal/llm"
	"github.com/fremenkiel/negociant/internal/overview"
	"github.com/fremenkiel/negociant/internal/platform/credentials"
	"github.com/fremenkiel/negociant/internal/platform/logger"
	"github.com/fremenkiel/negociant/internal/platform/middleware"
	"github.com/fremenkiel/negociant/internal/product"
	"github.com/fremenkiel/negociant/internal/settings"
	"github.com/fremenkiel/negociant/internal/tasting"
	"github.com/fremenkiel/negociant/internal/ui"
	"github.com/fremenkiel/negociant/internal/usage"
	"github.com/fremenkiel/negociant/pkg/dotenv"
	uifs "github.com/fremenkiel/negociant/ui"
)

func main() {
	logger.NewLogger()

	if err := dotenv.Load(); err != nil {
		logger.LogFatal(
			"main",
			"unable to boot",
			slog.Any("error", err),
			)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	database, err := openDatabase(ctx, os.Getenv("DATABASE_PATH"))
	if err != nil {
		logger.LogFatal(
			"main",
			"unable to open database",
			slog.Any("error", err),
			)
	}
	defer database.Close()

	creds := credentials.NewCredentials(
		os.Getenv("GOOGLE_CREDENTIALS_PATH"),
		os.Getenv("GOOGLE_TOKEN_PATH"),
		)

	googleClient, err := creds.GoogleClient(ctx, people.ContactsScope)
	if err != nil {
		logger.LogFatal(
			"main",
			"unable to create google client",
			slog.Any("error", err),
			)
	}

	peopleService, err := people.NewService(ctx, option.WithHTTPClient(googleClient))
	if err != nil {
		logger.LogFatal(
			"main",
			"unable to create people service",
			slog.Any("error", err),
			)
	}

	contactRepo			:= contact.NewRepository(peopleService)

	if err := contactRepo.Warmup(ctx); err != nil {
		logger.LogFatal(
			"main",
			"unable to warm up contact search",
			slog.Any("error", err),
			)
	}

	prices, err := usage.ParsePrices(os.Getenv("LLM_PRICES"))
	if err != nil {
		logger.LogFatal(
			"main",
			"unable to read LLM_PRICES",
			slog.Any("error", err),
			)
	}

	ocrPrice, err := usage.ParseOcrPrice(os.Getenv("OCR_PRICE"))
	if err != nil {
		logger.LogFatal(
			"main",
			"unable to read OCR_PRICE",
			slog.Any("error", err),
			)
	}

	llmClient				:= llm.NewClient(llm.MistralUrl, os.Getenv("MISTRAL_API_KEY"))

	jobRepo					:= job.NewRepository(database)
	productRepo			:= product.NewRepository(database)
	tastingRepo			:= tasting.NewRepository(database)
	usageRepo				:= usage.New(database)
	settingsRepo		:= settings.New(database)

	llmService			:= llm.NewService(llmClient, strings.Split(os.Getenv("LLM_MODELS"), ","))
	usageService		:= usage.NewService(usageRepo, llmService, prices, ocrPrice)
	contactService	:= contact.NewService(contactRepo)
	productService	:= product.NewService(productRepo)
	tastingService	:= tasting.NewService(tastingRepo)
	jobService			:= job.NewService(jobRepo, contactService, productService, tastingService, llmService, usageService)
	libraryService	:= library.NewService(contactService, productService)
	settingsService	:= settings.NewService(settingsRepo, llmService)

	if err := settingsService.Load(ctx); err != nil {
		logger.LogFatal(
			"main",
			"unable to load settings",
			slog.Any("error", err),
			)
	}

	jobService.StartWorker(ctx)

	renderer := ui.NewRenderer()

	contactHandler := contact.NewHandler(renderer, contactService, libraryService)
	productHandler := product.NewHandler(renderer, productService, tastingService, libraryService)
	jobHandler := job.NewHandler(renderer, jobService, usageService, libraryService)
	overviewHandler := overview.NewHandler(renderer, jobService, usageService, libraryService)
	libraryHandler := library.NewHandler(renderer, libraryService, jobService)
	settingsHandler := settings.NewHandler(renderer, settingsService, usageService, jobService, libraryService)

	mux := http.NewServeMux()

	staticFiles, err := fs.Sub(uifs.Files, "static")
	if err != nil {
		logger.LogFatal("main", "unable to load static files", slog.Any("error", err))
	}
	mime.AddExtensionType(".webmanifest", "application/manifest+json")
	staticHandler := middleware.CacheStatic(http.FileServer(http.FS(staticFiles)))
	mux.Handle("/scripts/", staticHandler)
	mux.Handle("/styles/", staticHandler)
	mux.Handle("/images/", staticHandler)
	mux.Handle("/robots.txt", staticHandler)
	mux.Handle("/manifest.webmanifest", staticHandler)
	mux.Handle("/offline.html", staticHandler)
	// The service worker must never be cached, or an update is not picked up.
	mux.Handle("/sw.js", middleware.NoStore(http.FileServer(http.FS(staticFiles))))

	requireHtml := middleware.EnforceAccept("text/html")

	overview.NewRouter(
		mux,
		overviewHandler,
		logger.LogRequestHandler,
		requireHtml,
		)

	library.NewRouter(
		mux,
		libraryHandler,
		logger.LogRequestHandler,
		requireHtml,
		)

	contact.NewRouter(
		mux,
		contactHandler,
		logger.LogRequestHandler,
		requireHtml,
		)

	product.NewRouter(
		mux,
		productHandler,
		logger.LogRequestHandler,
		requireHtml,
		)

	job.NewRouter(
		mux,
		jobHandler,
		logger.LogRequestHandler,
		requireHtml,
		)

	settings.NewRouter(
		mux,
		settingsHandler,
		logger.LogRequestHandler,
		requireHtml,
		)

	port := os.Getenv("PORT")
	address := fmt.Sprintf(":%s", port)

	logger.LogInfo(
		"main",
		"server started",
		slog.String("address", "127.0.0.1"),
		slog.String("port", port),
		)

	// The forms have no CSRF token, so a POST from another site is refused
	// by its Origin and Sec-Fetch-Site headers.
	// A slow upload is fine, but a client must send its headers in time.
	server := http.Server{
		Addr: address,
		Handler: http.NewCrossOriginProtection().Handler(mux),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout: 2 * time.Minute,
	}

	go func() {
		if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			logger.LogInfo(
				"main",
				"http listen and serve error",
				slog.Any("error", err),
				)
		}
	}()

	<-ctx.Done()
	startShutdown := time.Now()
	logger.LogInfo(
		"main",
		"shutdown signal received",
		slog.Int64("received_at", startShutdown.Unix()),
		)

	shutdownCtx, shutdownRelease := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownRelease()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.LogInfo(
			"main",
			"unable to gracefully shutdown http server",
			slog.Any("error", err),
			)
	}

	logger.LogInfo(
		"main",
		"shutdown complete",
		slog.Int64("duration_ms", time.Since(startShutdown).Milliseconds()),
		)
}

// Opens the one database for the whole app.
// The tables come from goose (make db-up), not from the app.
// WAL lets reads run while a write is in progress.
// The busy timeout makes a second writer wait instead of failing.
func openDatabase(ctx context.Context, path string) (*sql.DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)", path)

	database, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}

	if err := database.PingContext(ctx); err != nil {
		database.Close()
		return nil, err
	}

	return database, nil
}
