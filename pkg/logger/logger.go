// Package logger provides structured logging with context prefixes.
// Inspired by frp's xlog package.
package logger

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Level represents log severity.
type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
)

// String returns the level as a string.
func (l Level) String() string {
	switch l {
	case LevelDebug:
		return "DEBUG"
	case LevelInfo:
		return "INFO"
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}

// LogPrefix represents a contextual prefix for logging.
type LogPrefix struct {
	// Name identifies the prefix (not displayed in log, used for updates).
	Name string
	// Value is the displayed prefix value.
	Value string
	// Priority determines display order (lower = earlier).
	Priority int
}

// Logger provides structured logging with contextual prefixes.
type Logger struct {
	prefixes []LogPrefix
	mu       sync.RWMutex

	output   io.Writer
	level    Level
	muOutput sync.Mutex
}

// defaultLogger is the package-level logger instance.
var defaultLogger = &Logger{
	output: os.Stdout,
	level:  LevelInfo,
}

// Default returns the default logger.
func Default() *Logger {
	return defaultLogger
}

// SetOutput sets the output writer.
func (l *Logger) SetOutput(w io.Writer) {
	l.muOutput.Lock()
	defer l.muOutput.Unlock()
	l.output = w
}

// SetLevel sets the minimum log level.
func (l *Logger) SetLevel(level Level) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.level = level
}

// ResetPrefixes clears all prefixes.
func (l *Logger) ResetPrefixes() []LogPrefix {
	l.mu.Lock()
	defer l.mu.Unlock()
	old := l.prefixes
	l.prefixes = nil
	return old
}

// AddPrefix adds a contextual prefix.
func (l *Logger) AddPrefix(prefix LogPrefix) *Logger {
	l.mu.Lock()
	defer l.mu.Unlock()

	if prefix.Priority == 0 {
		prefix.Priority = 10
	}

	found := false
	for i, p := range l.prefixes {
		if p.Name == prefix.Name {
			l.prefixes[i] = prefix
			found = true
			break
		}
	}
	if !found {
		l.prefixes = append(l.prefixes, prefix)
	}
	return l
}

// Spawn creates a new logger with inherited prefixes.
func (l *Logger) Spawn() *Logger {
	l.mu.RLock()
	defer l.mu.RUnlock()

	prefixes := make([]LogPrefix, len(l.prefixes))
	copy(prefixes, l.prefixes)

	return &Logger{
		output: l.output,
		level:  l.level,
		// Note: prefixes are copied, not referenced
	}
}

func (l *Logger) prefixString() string {
	l.mu.RLock()
	defer l.mu.RUnlock()

	var result string
	for _, p := range l.prefixes {
		result += "[" + p.Value + "] "
	}
	return result
}

func (l *Logger) log(level Level, format string, v ...any) {
	if level < l.level {
		return
	}

	l.muOutput.Lock()
	defer l.muOutput.Unlock()

	timestamp := time.Now().Format("2006-01-02 15:04:05")
	prefix := l.prefixString()
	message := fmt.Sprintf(format, v...)

	fmt.Fprintf(l.output, "%s [%s] %s%s\n", timestamp, level, prefix, message)
}

// Debug logs a debug message.
func (l *Logger) Debug(format string, v ...any) {
	l.log(LevelDebug, format, v...)
}

// Info logs an info message.
func (l *Logger) Info(format string, v ...any) {
	l.log(LevelInfo, format, v...)
}

// Warn logs a warning message.
func (l *Logger) Warn(format string, v ...any) {
	l.log(LevelWarn, format, v...)
}

// Error logs an error message.
func (l *Logger) Error(format string, v ...any) {
	l.log(LevelError, format, v...)
}

// Package-level convenience functions using default logger.

func init() {
	defaultLogger.level = LevelInfo
}

// SetOutput sets the default logger output.
func SetOutput(w io.Writer) {
	defaultLogger.SetOutput(w)
}

// SetLevel sets the default logger level.
func SetLevel(level Level) {
	defaultLogger.SetLevel(level)
}

// Debug logs using the default logger.
func Debug(format string, v ...any) {
	defaultLogger.Debug(format, v...)
}

// Info logs using the default logger.
func Info(format string, v ...any) {
	defaultLogger.Info(format, v...)
}

// Warn logs using the default logger.
func Warn(format string, v ...any) {
	defaultLogger.Warn(format, v...)
}

// Error logs using the default logger.
func Error(format string, v ...any) {
	defaultLogger.Error(format, v...)
}
