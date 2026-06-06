package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/vmyu/drive-api/config"
	"github.com/vmyu/drive-api/handlers"
	"github.com/vmyu/drive-api/middleware"
)

func main() {
	// Parse CLI flags
	configFlag := flag.String("config", "", "Path to the YAML configuration file")
	flag.Parse()

	args := flag.Args()
	cmd := "start" // default subcommand
	if len(args) > 0 {
		cmd = args[0]
	}

	switch cmd {
	case "init":
		initTemplate()
	case "start":
		runServer(*configFlag)
	default:
		fmt.Printf("Unknown command: %s\n", cmd)
		fmt.Println("Usage: drive-api [init|start] [--config <path>]")
		os.Exit(1)
	}
}

// initTemplate initializes a default config.yaml under user's ~/.config/drive-api/config.yaml
func initTemplate() {
	userConfigDir, err := os.UserConfigDir()
	if err != nil {
		log.Fatalf("Failed to locate user config directory: %v", err)
	}

	targetDir := filepath.Join(userConfigDir, "drive-api")
	targetFile := filepath.Join(targetDir, "config.yaml")

	if err := os.MkdirAll(targetDir, 0755); err != nil {
		log.Fatalf("Failed to create config directory %s: %v", targetDir, err)
	}

	if _, err := os.Stat(targetFile); err == nil {
		fmt.Printf("Configuration file already exists at %s\n", targetFile)
		return
	}

	defaultConfig := `server:
  port: 8080
  host: "0.0.0.0"

auth:
  token: "my-secure-token-12345"

storage:
  root_dir: "./storage"
`

	if err := os.WriteFile(targetFile, []byte(defaultConfig), 0644); err != nil {
		log.Fatalf("Failed to write config template: %v", err)
	}

	fmt.Printf("Successfully initialized configuration file at: %s\n", targetFile)
}

// runServer starts the Gin server with the loaded configuration
func runServer(configPath string) {
	// If config path is not explicitly set, determine default ~/.config/drive-api/config.yaml
	if configPath == "" {
		userConfigDir, err := os.UserConfigDir()
		if err == nil {
			configPath = filepath.Join(userConfigDir, "drive-api", "config.yaml")
		}
	}

	// Fallback to local config.yaml if standard location does not exist
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		if _, localErr := os.Stat("config.yaml"); localErr == nil {
			configPath = "config.yaml"
		} else {
			log.Printf("Warning: Config file not found at %s. Creating default configurations...", configPath)
			initTemplate()
		}
	}

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		log.Fatalf("Error loading config file %s: %v", configPath, err)
	}

	// Resolve storage path relative to config file directory if it's relative
	storageRootDir := cfg.Storage.RootDir
	if !filepath.IsAbs(storageRootDir) {
		configDir := filepath.Dir(configPath)
		storageRootDir = filepath.Join(configDir, storageRootDir)
	}

	// Create Gin router
	r := gin.Default()

	// Initialize File Handler
	fileHandler := handlers.NewFileHandler(storageRootDir)

	// Set up Authorized API group
	api := r.Group("/api")
	api.Use(middleware.AuthMiddleware(cfg.Auth.Token))
	{
		api.GET("/files", fileHandler.ListFiles)
		api.GET("/files/download", fileHandler.DownloadFile)
		api.POST("/files/upload", fileHandler.UploadFile)
		api.DELETE("/files", fileHandler.RemoveFile)
		api.POST("/files/rename", fileHandler.RenameFile)
	}

	// Address to listen on
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	log.Printf("Starting File REST API Server on %s", addr)
	log.Printf("Configuration Path: %s", configPath)
	log.Printf("Storage Root Directory: %s", fileHandler.RootDir)

	if err := r.Run(addr); err != nil {
		log.Fatalf("Failed to run server: %v", err)
	}
}
