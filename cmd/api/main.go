package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"skillsApi/internal/config"
	maintcron "skillsApi/internal/cron"
	"skillsApi/internal/database"
	"skillsApi/internal/handler"
	"skillsApi/internal/middleware"
	"skillsApi/internal/pkg/mailer"
	"skillsApi/internal/pkg/security"
	"skillsApi/internal/pkg/storage"
	apivalidator "skillsApi/internal/pkg/validator"
	"skillsApi/internal/repository"
	"skillsApi/internal/server"
	"skillsApi/internal/service"
	"skillsApi/pkg/logger"

	"github.com/gofiber/fiber/v3"
)

func main() {
	if err := run(); err != nil {
		slog.Error("application stopped", slog.Any("error", err))
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		logger.Init(os.Getenv("APP_ENV"), "skillsApi")
		return fmt.Errorf("load configuration: %w", err)
	}
	logger.Init(cfg.AppEnv, "skillsApi")

	startupCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	store, err := database.ConnectAndMigrate(startupCtx, cfg.Database.URL)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer store.Close()

	objectStorage, err := storage.NewMinIO(*cfg)
	if err != nil {
		return fmt.Errorf("configure object storage: %w", err)
	}
	if err := objectStorage.EnsureBucket(startupCtx); err != nil {
		return fmt.Errorf("ensure object storage bucket: %w", err)
	}

	app := fiber.New(fiber.Config{
		AppName:      "skillsApi",
		ErrorHandler: middleware.ErrorHandler,
	})
	server.Configure(app, cfg)
	if cfg.Debug {
		handler.RegisterSwagger(app)
	}

	emailer, err := mailer.New(*cfg)
	if err != nil {
		return fmt.Errorf("configure mailer: %w", err)
	}
	requestValidator, err := apivalidator.New()
	if err != nil {
		return fmt.Errorf("configure request validation: %w", err)
	}
	authRepository := repository.NewAuthRepository(store)
	authService, err := service.NewAuthService(authRepository, emailer, *cfg)
	if err != nil {
		return fmt.Errorf("configure authentication service: %w", err)
	}
	tokenIssuer, err := security.NewJWTIssuer(cfg.JWTAccessSecret, cfg.JWTIssuer, cfg.JWTAccessTTL)
	if err != nil {
		return fmt.Errorf("configure access token issuer: %w", err)
	}
	profileRepository := repository.NewProfileRepository(store)
	profileService := service.NewProfileService(profileRepository, objectStorage, *cfg)
	skillRepository := repository.NewSkillRepository(store)
	skillService := service.NewSkillService(skillRepository)
	postRepository := repository.NewPostRepository(store)
	postService := service.NewPostService(postRepository, objectStorage, *cfg)
	feedRepository := repository.NewFeedRepository(store)
	feedService := service.NewFeedService(feedRepository)
	requestRepository := repository.NewRequestRepository(store)
	walletRepository := repository.NewWalletRepository(store)
	ratingRepository := repository.NewRatingRepository(store)
	swapService := service.NewSwapService(requestRepository, walletRepository, ratingRepository)
	maintenanceRepository := repository.NewMaintenanceRepository(store)
	adminRepository := repository.NewAdminRepository(store)
	adminService := service.NewAdminService(adminRepository, skillRepository, walletRepository, objectStorage)

	healthHandler := handler.NewHealthHandler(store.Pool, objectStorage)
	healthHandler.Register(app)
	handler.NewMediaHandler(objectStorage).Register(app)
	handler.NewAuthHandler(authService, requestValidator).Register(app, tokenIssuer, authRepository)
	handler.NewProfileHandler(profileService, requestValidator, cfg.MaxImageSizeBytes).Register(app, tokenIssuer, authRepository)
	handler.NewSkillHandler(skillService, requestValidator).Register(app, tokenIssuer, authRepository)
	handler.NewPostHandler(postService, requestValidator, cfg.MaxImageSizeBytes).Register(app, tokenIssuer, authRepository)
	handler.NewFeedHandler(feedService, requestValidator).Register(app, tokenIssuer, authRepository)
	handler.NewSwapHandler(swapService, requestValidator).Register(app, tokenIssuer, authRepository)
	handler.NewAdminHandler(adminService, requestValidator).Register(app, tokenIssuer, authRepository)

	nightlyScheduler, err := maintcron.NewScheduler(maintenanceRepository, emailer, *cfg)
	if err != nil {
		return fmt.Errorf("configure nightly maintenance: %w", err)
	}
	nightlyScheduler.Start()

	serverErr := server.Run(app, cfg)
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	schedulerErr := nightlyScheduler.Stop(shutdownCtx)
	return errors.Join(serverErr, schedulerErr)
}
