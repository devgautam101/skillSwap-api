package logger

import (
	"log/slog"
	"os"
)

// Init sets up the global slog logger based on the environment.
// "development" -> readable text logs
// "production"  -> plain JSON logs without colors
func Init(env string, serviceName string) *slog.Logger {
	if env == "" {
		env = "production"
	}

	var handler slog.Handler

	if env == "development" || env == "dev" {
		handler = slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
			Level:     slog.LevelDebug,
			AddSource: true,
		})
	} else {
		// Plain, structured JSON logs without colors for production
		handler = slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
			Level:     slog.LevelInfo,
			AddSource: true,
		})
	}

	l := slog.New(handler).With(
		slog.String("service", serviceName),
		slog.String("env", env),
	)

	// Make it the global default for the entire app
	slog.SetDefault(l)
	return l
}
