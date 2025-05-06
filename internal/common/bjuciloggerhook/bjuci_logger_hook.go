package bjuciloggerhook

import (
	"io"

	"github.com/sirupsen/logrus"
	"gopkg.in/natefinch/lumberjack.v2"
)

// BJUCILoggerFileConfig is a configuration file for logger hook.
type BJUCILoggerFileConfig struct {
	// Filename is the file to write logs to.
	Filename string
	// MaxSize is the maximum size in megabytes of the log file before it gets
	// rotated.
	MaxSize int
	// MaxBackups is the maximum number of old log files to retain.
	MaxBackups int
	// MaxAge is the maximum number of days to retain old log files based on the
	// timestamp encoded in their filename.
	MaxAge int
	// Compress determines if the rotated log files should be compressed using gzip.
	Compress bool
	// LogLevels are log levels
	LogLevels []logrus.Level
	// Formatter is logger format
	Formatter logrus.Formatter
}

// BJUCIFileHook is a hook that writes logs of specified LogLevels to specified Writer.
type BJUCIFileHook struct {
	Config    BJUCILoggerFileConfig
	logWriter io.Writer
}

// NewBJUCILoggerHook creates BJUCIFileHook hook.
func NewBJUCILoggerHook(config BJUCILoggerFileConfig) logrus.Hook {
	if config.Formatter == nil {
		config.Formatter = new(logrus.TextFormatter)
	}
	hook := BJUCIFileHook{
		Config: config,
	}
	hook.logWriter = &lumberjack.Logger{
		Filename:   config.Filename,
		MaxSize:    config.MaxSize,
		MaxBackups: config.MaxBackups,
		MaxAge:     config.MaxAge,
		Compress:   config.Compress,
	}

	return &hook
}

// Levels define on which log levels this hook would trigger.
func (hook *BJUCIFileHook) Levels() []logrus.Level {
	return hook.Config.LogLevels
}

// Fire will be called when some logging function is called with current hook
// It will format log entry to string and write it to appropriate writer.
func (hook *BJUCIFileHook) Fire(entry *logrus.Entry) (err error) {
	b, err := hook.Config.Formatter.Format(entry)
	if err != nil {
		return err
	}
	_, err = hook.logWriter.Write(b)
	return err
}
