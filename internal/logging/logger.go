package logging

import (
	"io"
	"log"
	"os"
	"strings"

	"github.com/rs/zerolog"
)

// ParseLevel преобразует строковое имя уровня в zerolog.Level.
func ParseLevel(levelStr string) zerolog.Level {
	switch strings.ToLower(strings.TrimSpace(levelStr)) {
	case "trace":
		return zerolog.TraceLevel
	case "debug":
		return zerolog.DebugLevel
	case "warn", "warning":
		return zerolog.WarnLevel
	case "error":
		return zerolog.ErrorLevel
	default:
		return zerolog.InfoLevel
	}
}

type stdLogBridge struct {
	logger zerolog.Logger
}

func (w stdLogBridge) Write(p []byte) (int, error) {
	msg := strings.TrimSpace(string(p))
	if msg == "" {
		return len(p), nil
	}
	upper := strings.ToUpper(msg)
	switch {
	case strings.Contains(upper, "[DEBUG]") || strings.Contains(upper, "[DIAGNOSTIC]") || strings.Contains(upper, "PACKET DUMP"):
		w.logger.Debug().Msg(msg)
	case strings.Contains(upper, "FATAL") || strings.Contains(upper, "PANIC") || strings.Contains(upper, "ERROR]"):
		w.logger.Error().Msg(msg)
	case strings.Contains(upper, "WARN"):
		w.logger.Warn().Msg(msg)
	default:
		w.logger.Info().Msg(msg)
	}
	return len(p), nil
}

// Setup настраивает единый zerolog-логгер и перенаправляет стандартный пакет log через него.
func Setup(levelStr, format string) zerolog.Logger {
	if envLvl := strings.TrimSpace(os.Getenv("LOG_LEVEL")); envLvl != "" {
		levelStr = envLvl
	} else if strings.EqualFold(strings.TrimSpace(os.Getenv("DEBUG")), "true") {
		levelStr = "debug"
	}

	lvl := ParseLevel(levelStr)
	zerolog.SetGlobalLevel(lvl)

	var out io.Writer = os.Stderr
	if !strings.EqualFold(strings.TrimSpace(format), "json") {
		out = zerolog.ConsoleWriter{
			Out:        os.Stderr,
			TimeFormat: "2006/01/02 15:04:05",
		}
	}

	logger := zerolog.New(out).Level(lvl).With().Timestamp().Logger()

	// Направляем вызовы стандартного log.Printf в единый zerolog с фильтрацией уровней.
	log.SetFlags(0)
	log.SetOutput(stdLogBridge{logger: logger})

	return logger
}
