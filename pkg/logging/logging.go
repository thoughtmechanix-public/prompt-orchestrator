package logging

import (
	"log"
	"os"
)

// Logger is a minimal interface for logging within the framework.
type Logger interface {
	Debug(msg string, kv ...any)
	Info(msg string, kv ...any)
	Error(msg string, kv ...any)
}

type stdLogger struct {
	debug *log.Logger
	info  *log.Logger
	err   *log.Logger
}

var defaultLogger = &stdLogger{
	debug: log.New(os.Stdout, "DEBUG ", log.LstdFlags|log.Lmsgprefix),
	info:  log.New(os.Stdout, "INFO ", log.LstdFlags|log.Lmsgprefix),
	err:   log.New(os.Stderr, "ERROR ", log.LstdFlags|log.Lmsgprefix),
}

// Default returns the shared default logger.
func Default() Logger {
	return defaultLogger
}

func (l *stdLogger) Debug(msg string, kv ...any) {
	l.debug.Println(append([]any{msg}, kv...)...)
}

func (l *stdLogger) Info(msg string, kv ...any) {
	l.info.Println(append([]any{msg}, kv...)...)
}

func (l *stdLogger) Error(msg string, kv ...any) {
	l.err.Println(append([]any{msg}, kv...)...)
}
