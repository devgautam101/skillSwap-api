package server

import (
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	"skillsApi/internal/config"
	"skillsApi/internal/middleware"

	"github.com/gofiber/fiber/v3"
	fiberlogger "github.com/gofiber/fiber/v3/middleware/logger"
	recoverer "github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/gofiber/fiber/v3/middleware/requestid"
)

func Configure(app *fiber.App, cfg *config.Config) {
	app.Use(requestid.New())
	app.Use(middleware.CORS(cfg.AllowedOrigins))
	app.Use(recoverer.New(recoverer.Config{
		EnableStackTrace: true,
		StackTraceHandler: func(c fiber.Ctx, r any) {
			slog.ErrorContext(c, "panic recovered",
				slog.Any("panic", r),
				slog.String("request_id", requestid.FromContext(c)),
				slog.String("stack", string(debug.Stack())),
			)
		},
	}))

	if cfg.AppEnv == "development" || cfg.AppEnv == "dev" {
		app.Use(fiberlogger.New(fiberlogger.Config{
			Format:      "[${time}] ${status} - ${latency} ${method} ${path} (${requestid})\n",
			TimeFormat:  "15:04:05",
			ForceColors: true,
		}))
	} else {
		app.Use(fiberlogger.New(fiberlogger.Config{
			Format:        fiberlogger.JSONFormat,
			TimeFormat:    time.RFC3339Nano,
			TimeZone:      "UTC",
			DisableColors: true,
		}))
	}
}

// Run starts the configured app and waits for either a server error or a shutdown signal.
func Run(app *fiber.App, cfg *config.Config) error {
	port := strconv.Itoa(cfg.Port)
	addr := ":" + port
	errChan := make(chan error, 1)

	go func() {
		slog.Info("server is starting",
			slog.String("port", port),
			slog.String("env", cfg.AppEnv),
		)
		if err := app.Listen(addr, fiber.ListenConfig{
			DisableStartupMessage: true,
		}); err != nil {
			errChan <- err
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(quit)

	select {
	case err := <-errChan:
		return fmt.Errorf("server failed to start: %w", err)
	case sig := <-quit:
		slog.Info("shutting down server", slog.String("signal", sig.String()))
		if err := app.ShutdownWithTimeout(10 * time.Second); err != nil {
			return fmt.Errorf("server forced to shutdown: %w", err)
		}
		slog.Info("server stopped gracefully")
	}

	return nil
}
