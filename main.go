package main

import (
	"fmt"
	"nofx/api"
	"nofx/auth"
	"nofx/config"
	"nofx/crypto"
	"nofx/experience"
	"nofx/logger"
	"nofx/manager"
	"nofx/market"
	"nofx/store"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/google/uuid"
	"github.com/joho/godotenv"
)

func main() {
	var (
		standaloneEnvCreated bool
		standaloneEnvPath    string
		standaloneWorkDir    string
		standaloneInitErr    error
	)
	if standaloneMode {
		standaloneEnvCreated, standaloneEnvPath, standaloneWorkDir, standaloneInitErr = prepareStandaloneWorkingDir()
	}

	// Load .env environment variables
	_ = godotenv.Load()
	if standaloneMode && strings.TrimSpace(os.Getenv("API_SERVER_PORT")) == "" {
		_ = os.Setenv("API_SERVER_PORT", "3000")
	}

	if standaloneMode && standaloneInitErr == nil {
		earlyPort := strings.TrimSpace(os.Getenv("API_SERVER_PORT"))
		if earlyPort == "" {
			earlyPort = "3000"
		}
		earlyURL := fmt.Sprintf("http://127.0.0.1:%s", earlyPort)
		releaseLock, alreadyRunning := acquireSingleInstanceLock(earlyURL)
		if alreadyRunning {
			return
		}
		if releaseLock != nil {
			defer releaseLock()
		}
	}

	// Initialize logger
	logger.Init(nil)
	defer logger.Shutdown()

	fatalStartup := func(msg string) {
		logger.Error(msg)
		if standaloneMode && isStandaloneTrayMode() {
			showStandaloneError("nofxold", msg)
		} else {
			pauseBeforeExitOnWindows()
		}
		logger.Shutdown()
		os.Exit(1)
	}

	if standaloneMode {
		logger.Info("╔════════════════════════════════════════════════════════════╗")
		logger.Info("║         🚀 nofxold - Standalone AI Trading Terminal        ║")
		logger.Info("╚════════════════════════════════════════════════════════════╝")
		if standaloneInitErr != nil {
			fatalStartup(fmt.Sprintf("❌ Failed to initialize standalone workspace: %v", standaloneInitErr))
		}
		if standaloneEnvCreated {
			logger.Infof("🆕 Generated initial standalone config: %s", standaloneEnvPath)
		}
		if standaloneWorkDir != "" {
			logger.Infof("📂 Working directory: %s", standaloneWorkDir)
		}
	} else {
		logger.Info("╔════════════════════════════════════════════════════════════╗")
		logger.Info("║           🚀 NOFX - AI-Powered Trading System              ║")
		logger.Info("╚════════════════════════════════════════════════════════════╝")
	}

	// Initialize global configuration (loaded from .env)
	config.Init()
	cfg := config.Get()
	logger.Info("✅ Configuration loaded")

	// Initialize encryption service BEFORE database (so EncryptedString can decrypt on read)
	logger.Info("🔐 Initializing encryption service...")
	cryptoService, err := crypto.NewCryptoService()
	if err != nil {
		fatalStartup(fmt.Sprintf("❌ Failed to initialize encryption service: %v", err))
	}
	crypto.SetGlobalCryptoService(cryptoService)
	logger.Info("✅ Encryption service initialized successfully")

	// Initialize database from configuration
	// For backward compatibility: command line arg overrides config (SQLite only)
	if len(os.Args) > 1 {
		cfg.DBPath = os.Args[1]
	}
	// Ensure data directory exists (for SQLite)
	if cfg.DBType == "sqlite" {
		if dir := filepath.Dir(cfg.DBPath); dir != "." {
			if err := os.MkdirAll(dir, 0755); err != nil {
				logger.Errorf("Failed to create data directory: %v", err)
			}
		}
	}

	logger.Infof("📋 Initializing database (%s)...", cfg.DBType)
	dbType := store.DBTypeSQLite
	if cfg.DBType == "postgres" {
		dbType = store.DBTypePostgres
	}
	st, err := store.NewWithConfig(store.DBConfig{
		Type:     dbType,
		Path:     cfg.DBPath,
		Host:     cfg.DBHost,
		Port:     cfg.DBPort,
		User:     cfg.DBUser,
		Password: cfg.DBPassword,
		DBName:   cfg.DBName,
		SSLMode:  cfg.DBSSLMode,
	})
	if err != nil {
		fatalStartup(fmt.Sprintf("❌ Failed to initialize database: %v", err))
	}
	defer st.Close()

	// Remove leftover records from traders that were deleted before deletion
	// cascaded. Runs once at startup; rows owned by an existing trader are kept.
	st.Trader().CleanupOrphanRecords()

	// Initialize installation ID for experience improvement (anonymous statistics)
	initInstallationID(st)

	// Set JWT secret
	auth.SetJWTSecret(cfg.JWTSecret)
	logger.Info("🔑 JWT secret configured")

	// WebSocket market monitor is NO LONGER USED
	// All K-line data now comes from CoinAnk API instead of Binance WebSocket cache
	// Commented out to reduce unnecessary connections:
	// go market.NewWSMonitor(150).Start(nil)
	// logger.Info("📊 WebSocket market monitor started")
	// time.Sleep(500 * time.Millisecond)
	logger.Info("📊 Using CoinAnk API for all market data (WebSocket cache disabled)")

	// Start hourly Binance Short Pool radar scheduler and live multi-exchange liquidation flow collector.
	market.StartShortPoolScheduler()
	market.StartLiqFlowCollector()

	// Create TraderManager
	traderManager := manager.NewTraderManager()

	// Load all traders from database to memory (may auto-start traders with IsRunning=true)
	if err := traderManager.LoadTradersFromStore(st); err != nil {
		fatalStartup(fmt.Sprintf("❌ Failed to load traders: %v", err))
	}

	// Display loaded trader information
	traders, err := st.Trader().List("default")
	if err != nil {
		fatalStartup(fmt.Sprintf("❌ Failed to get trader list: %v", err))
	}

	logger.Info("🤖 AI Trader Configurations in Database:")
	if len(traders) == 0 {
		logger.Info("  (No trader configurations, please create via Web interface)")
	} else {
		for _, t := range traders {
			status := "❌ Stopped"
			if t.IsRunning {
				status = "✅ Running"
			}
			logger.Infof("  • %s [%s] %s - AI Model: %s, Exchange: %s",
				t.Name, t.ID[:8], status, t.AIModelID, t.ExchangeID)
		}
	}

	// Start API server (and mount embedded WebUI when built in standalone mode)
	server := api.NewServer(traderManager, st, cryptoService, cfg.APIServerPort)
	if webFS := getEmbeddedWebFS(); webFS != nil {
		server.MountStaticFS(webFS)
	}

	standaloneURL := fmt.Sprintf("http://127.0.0.1:%d", cfg.APIServerPort)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	if standaloneMode && isStandaloneTrayMode() {
		workDir := standaloneWorkDir
		if workDir == "" {
			workDir, _ = os.Getwd()
		}

		externalQuit := make(chan struct{})
		var closeQuitOnce sync.Once
		signalExternalQuit := func() {
			closeQuitOnce.Do(func() { close(externalQuit) })
		}

		var startupErrMu sync.Mutex
		var startupErr error

		go func() {
			err := server.StartWithReady(func() {
				logger.Infof("🌐 WebUI ready at %s", standaloneURL)
				logger.Infof("📁 Config: %s | Database: %s", filepath.Join(workDir, ".env"), filepath.Join(workDir, cfg.DBPath))
				go openBrowser(standaloneURL)
			})
			if err != nil {
				startupErrMu.Lock()
				startupErr = err
				startupErrMu.Unlock()
				msg := fmt.Sprintf("Failed to start API server (%s): %v", standaloneURL, err)
				logger.Errorf("❌ %s", msg)
				showStandaloneError("nofxold", msg)
				signalExternalQuit()
			}
		}()

		go func() {
			<-quit
			signalExternalQuit()
		}()

		logger.Info("✅ System started in tray mode")
		if trayErr := runStandaloneTray(standaloneTrayOptions{
			URL:               standaloneURL,
			WorkDir:           workDir,
			GetRunningTraders: traderManager.GetRunningTraderNames,
			ExternalQuitCh:    externalQuit,
		}); trayErr != nil {
			logger.Errorf("⚠️ Tray loop exited with error: %v", trayErr)
		}

		startupErrMu.Lock()
		failed := startupErr != nil
		startupErrMu.Unlock()
		if failed {
			logger.Shutdown()
			os.Exit(1)
		}

		logger.Info("📴 Shutdown signal received, closing system...")
		_ = server.Shutdown()
		traderManager.StopAll()
		logger.Info("✅ System shut down safely")
		return
	}

	errCh := make(chan error, 1)
	go func() {
		errCh <- server.StartWithReady(func() {
			if standaloneMode {
				logger.Infof("🌐 WebUI ready at %s", standaloneURL)
				if wd, wdErr := os.Getwd(); wdErr == nil {
					logger.Infof("📁 Config: %s | Database: %s", filepath.Join(wd, ".env"), filepath.Join(wd, cfg.DBPath))
				}
				go openBrowser(standaloneURL)
			}
		})
	}()

	logger.Info("✅ System started successfully, waiting for trading commands...")
	logger.Info("📌 Tip: Use Ctrl+C to stop the system")

	select {
	case err := <-errCh:
		if err != nil {
			fatalStartup(fmt.Sprintf("❌ Failed to start API server: %v", err))
		}
	case <-quit:
		logger.Info("📴 Shutdown signal received, closing system...")
		_ = server.Shutdown()
		traderManager.StopAll()
		logger.Info("✅ System shut down safely")
	}
}

// initInstallationID initializes the anonymous installation ID for experience improvement
// This ID is persisted in database and used for anonymous usage statistics
func initInstallationID(st *store.Store) {
	const key = "installation_id"

	// Try to load from database
	installationID, err := st.GetSystemConfig(key)
	if err != nil {
		logger.Warnf("⚠️ Failed to load installation ID: %v", err)
	}

	// Generate new ID if not exists
	if installationID == "" {
		installationID = uuid.New().String()
		if err := st.SetSystemConfig(key, installationID); err != nil {
			logger.Warnf("⚠️ Failed to save installation ID: %v", err)
		}
		logger.Infof("📊 Generated new installation ID: %s", installationID[:8]+"...")
	}

	// Set installation ID in experience module
	experience.SetInstallationID(installationID)
}
