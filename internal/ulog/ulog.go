package ulog

import (
	"log/slog"
	"os"
	"sync"
)

var (
	once sync.Once
	base *slog.Logger
)

func logger() *slog.Logger {
	once.Do(func() {
		base = slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{}))
	})
	return base
}

func Info(msg string, attrs ...any) {
	logger().Info(msg, attrs...)
}

func Warn(msg string, attrs ...any) {
	logger().Warn(msg, attrs...)
}

func Error(msg string, attrs ...any) {
	logger().Error(msg, attrs...)
}

func With(attrs ...any) *slog.Logger {
	return logger().With(attrs...)
}
