// Package logger provides structured logging for the billing-reader application.
// Logs are written to both console (stdout) and a log file in the executable's directory.
package logger

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

var (
	log         *slog.Logger
	logFilePath string
)

// Init initializes the logging system. It creates a log file in the same
// directory as the executable with a timestamp in the filename.
// Returns the path to the log file.
func Init() (string, error) {
	// Get executable directory
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("getting executable path: %w", err)
	}
	exeDir := filepath.Dir(exePath)

	// Create logs subdirectory if it doesn't exist
	logsDir := filepath.Join(exeDir, "logs")
	if err := os.MkdirAll(logsDir, 0755); err != nil {
		return "", fmt.Errorf("creating logs directory: %w", err)
	}

	// Create log file with timestamp
	timestamp := time.Now().Format("2006-01-02-15-04-05")
	logFilePath = filepath.Join(logsDir, fmt.Sprintf("billing-reader-%s.log", timestamp))

	logFile, err := os.Create(logFilePath)
	if err != nil {
		return "", fmt.Errorf("creating log file: %w", err)
	}

	// Write to both console and file
	multiWriter := io.MultiWriter(os.Stdout, logFile)

	// Create structured logger
	handler := slog.NewTextHandler(multiWriter, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})
	log = slog.New(handler)

	log.Info("TransferMatcher started", "log_file", logFilePath)

	return logFilePath, nil
}

// Info logs an informational message with optional key-value pairs.
func Info(msg string, args ...any) {
	if log != nil {
		log.Info(msg, args...)
	}
}

// Warn logs a warning message with optional key-value pairs.
func Warn(msg string, args ...any) {
	if log != nil {
		log.Warn(msg, args...)
	}
}

// Error logs an error message with optional key-value pairs.
func Error(msg string, args ...any) {
	if log != nil {
		log.Error(msg, args...)
	}
}

// LogPath returns the path to the current log file.
func LogPath() string {
	return logFilePath
}
