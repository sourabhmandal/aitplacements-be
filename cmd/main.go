package main

import (
	"aitplacements/internal/auth"
	"aitplacements/internal/general"
	"aitplacements/internal/repository"
	"aitplacements/internal/user"
	"aitplacements/pkg/database"
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/caarlos0/env"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
	_ "github.com/joho/godotenv/autoload"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	_ "github.com/lib/pq"
)
type LocalConfig struct {
	ServerPort          int    `env:"SERVER_PORT"`
	DBHost              string `env:"DB_HOST"`
	DBPort              int    `env:"DB_PORT"`
	DBUser              string `env:"DB_USER"`
	DBPassword          string `env:"DB_PASSWORD"`
	DBName              string `env:"DB_NAME"`
	DBSchema            string `env:"DB_SCHEMA"`
	CognitoClientID     string `env:"CONGITO_CLIENT_ID"`
	CognitoClientSecret string `env:"CONGITO_CLIENT_SECRET"`
	CognitoRedirectUri  string `env:"CONGITO_REDIRECT_URI"`
	CognitoIssuer       string `env:"CONGITO_ISSUER"`
	FrontendCallbackUrl string `env:"FRONTEND_CALLBACK_URL"`
}

func main() {
	// Load the environment variables
	err := godotenv.Load("local.env")
	if err != nil {
		log.Fatal("Error loading .env file", err)
	}
	// Parse the environment variables
	var localconfig LocalConfig
	if err := env.Parse(&localconfig); err != nil {
		log.Fatalf("Error reading the environment variables: %v", err)
		return
	}
	// Declare a flag to run migrations only
	migrateFlag := flag.Bool("migrate", false, "run migrations only")
	// Parse the flags
	flag.Parse()

	if *migrateFlag {
		migrateDatabase(localconfig.DBUser, localconfig.DBPassword, localconfig.DBHost, localconfig.DBName, localconfig.DBSchema, localconfig.DBPort)
		return
	}
	// Create a done channel to signal when the shutdown is complete
	done := make(chan bool, 1)

	dbInst, db := database.NewDatabasePg(localconfig.DBUser, localconfig.DBPassword, localconfig.DBHost, localconfig.DBName, localconfig.DBSchema, localconfig.DBPort)

	newServer := &http.Server{
		Addr:    fmt.Sprintf(":%d", localconfig.ServerPort),
		Handler: registerRoutes(dbInst, db, localconfig),
	}
	// Run graceful shutdown in a separate goroutine
	go gracefulShutdown(done, newServer, dbInst)

	// start the server
	if err := newServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		panic(fmt.Sprintf("http server error: %s", err))
	}

	// Wait for the graceful shutdown to complete
	<-done
	log.Println("Graceful shutdown complete.")
}

func registerRoutes(dbInst database.Database, db *pgx.Conn, env LocalConfig) *gin.Engine {
	// Declare Router
	queries := repository.New(db)

	// declare generic handlers
	generalHandlers := general.NewGeneralHandler(dbInst)
	// declare user handlers
	userService := user.NewUserService(queries)
	userHandlers := user.NewUserHandler(userService)
	// declare auth handlers
	authHandlers := auth.NewAuthHandler(env.CognitoClientID, env.CognitoClientSecret, env.CognitoRedirectUri, env.CognitoIssuer, env.FrontendCallbackUrl)


	router := gin.Default()
	// generic routes
	router.GET("/health", generalHandlers.HealthCheck)
	// auth routes
	authRouter := router.Group("/auth")
	authRouter.GET("/login", authHandlers.Login)
	authRouter.GET("/logout", authHandlers.Logout)
	authRouter.GET("/callback", authHandlers.Callback)

	// user routes
	userRouter := router.Group("/user")
	userRouter.POST("/", userHandlers.RegisterUser)
	userRouter.GET("/", userHandlers.GetAllUsers)

	return router
}

func gracefulShutdown(done chan bool, server *http.Server, db database.Database) {
	// Create context that listens for the interrupt signal from the OS.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Listen for the interrupt signal.
	<-ctx.Done()

	log.Println("shutting down gracefully, press Ctrl+C again to force")

	// shut down any database connections
	if err := db.Close(); err != nil {
		log.Printf("Database unable to stop with error: %v", err)
	}

	// The context is used to inform the server it has 5 seconds to finish
	// the request it is currently handling
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Printf("Server forced to shutdown with error: %v", err)
	}

	log.Println("Server exiting")

	// Notify the main goroutine that the shutdown is complete
	done <- true
}

func migrateDatabase(username, password, host, databaseName, schema string, dbport int) {
	// Construct the connection string
	connStr := fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable&search_path=%s",
		username, password, host, dbport, databaseName, schema)

	// Create a new migrate instance
	m, err := migrate.New("file://pkg/schema", connStr)
	if err != nil {
		log.Fatalf("failed to create migrate instance: %v", err)
	}

	// Apply migrations
	if err := m.Up(); err != nil && err != migrate.ErrNoChange {
		log.Fatalf("failed to apply migrations: %v", err)
	}

	log.Println("Migrations applied successfully.")
}