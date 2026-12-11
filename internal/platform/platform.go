// Package platform holds the setup every cmd/* binary shares: loading
// config from the environment, the logger and OpenTelemetry. It only
// creates things; cmd/<app>/main.go still wires everything by hand.
package platform

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/AndreeJait/go-corekit/app"
	"github.com/AndreeJait/go-corekit/config"
	"github.com/AndreeJait/go-corekit/logger"
	otelkit "github.com/AndreeJait/go-corekit/otel"
)

// Config is embedded in each binary's config struct.
type Config struct {
	Log  Log            `envPrefix:"LOG_"`
	OTel otelkit.Config `envPrefix:"OTEL_"`
}

// Log configures the logger.
type Log struct {
	// Format is json or text.
	Format string `env:"FORMAT" default:"json"`
	// Level is debug, info, warn or error.
	Level string `env:"LEVEL" default:"info"`
}

// Load fills dst from the environment. defaults are used for variables
// that are not set, for example each binary's OTEL_SERVICE_NAME.
func Load(dst any, defaults map[string]string) error {
	return config.LoadWith(func(name string) (string, bool) {
		if v, ok := os.LookupEnv(name); ok && v != "" {
			return v, true
		}
		v, ok := defaults[name]
		return v, ok
	}, dst)
}

// Start returns the logger and the app that runs the binary's components.
// OpenTelemetry is flushed when the app stops, after everything else.
func Start(ctx context.Context, cfg Config) (*slog.Logger, *app.App, error) {
	log, err := logger.New(logger.Options{Format: cfg.Log.Format, Level: cfg.Log.Level})
	if err != nil {
		return nil, nil, fmt.Errorf("logger: %w", err)
	}
	log = slog.New(otelkit.LogHandler(log.Handler())).With("service", cfg.OTel.ServiceName)
	slog.SetDefault(log)

	tel, err := otelkit.Setup(ctx, cfg.OTel)
	if err != nil {
		return nil, nil, fmt.Errorf("opentelemetry: %w", err)
	}
	a := app.New(app.WithLogger(log))
	a.OnStop("otel", tel.Shutdown) // first registered, so it runs last
	return log, a, nil
}
