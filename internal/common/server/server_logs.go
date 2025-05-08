package server

import (
	"fmt"
	"path/filepath"

	"compass/internal/common/compassloggerhook"

	log "github.com/sirupsen/logrus"
)

// LogType the type of log file.
type LogType string

const (
	// InfoLog prints the detail information
	InfoLog = "info"
	// ErrorLog prints the important error status
	ErrorLog = "error"
	// AccessLog one line for each request
	AccessLog = "access"
	// AuditLog prints the information for audit
	AuditLog = "audit"
	// BuildLog print the information continuously
	BuildLog = "build"
)

const (
	logDir = "./logs/"
)

type logConfig struct {
	MaxSize    int
	MaxAge     int
	MaxBackups int
}

var logConfigs = map[LogType]logConfig{
	InfoLog:   {MaxSize: 100, MaxAge: 30, MaxBackups: 20},
	ErrorLog:  {MaxSize: 100, MaxAge: 30, MaxBackups: 20},
	AccessLog: {MaxSize: 100, MaxAge: 30, MaxBackups: 20},
	AuditLog:  {MaxSize: 512, MaxAge: 365, MaxBackups: 365},
	BuildLog:  {MaxSize: 100, MaxAge: 30, MaxBackups: 20},
}

// InitLoggerHandler init logger
func InitLoggerHandler(logger *log.Logger, svcName string, logArea LogType,
	level []log.Level, formatter log.Formatter) {
	logger.AddHook(compassloggerhook.NewCOMPASSLoggerHook(
		compassloggerhook.COMPASSLoggerFileConfig{
			Filename: filepath.Join(logDir,
				fmt.Sprintf("%s.%s.log", svcName, logArea)),
			MaxSize:    logConfigs[logArea].MaxSize,
			MaxBackups: logConfigs[logArea].MaxBackups,
			MaxAge:     logConfigs[logArea].MaxAge,
			Compress:   false,
			LogLevels:  level,
			Formatter:  formatter,
		}))
	if logArea == InfoLog || logArea == ErrorLog {
		logger.SetReportCaller(true)
	}
}

// InitLogger initialize log related info.
func InitLogger(svcName string) *log.Logger {
	// Initialize access logger
	accessLogger := log.New()
	InitLoggerHandler(accessLogger,
		svcName,
		AccessLog,
		[]log.Level{
			log.DebugLevel,
			log.InfoLevel,
			log.WarnLevel,
			log.ErrorLevel,
			log.FatalLevel,
			log.PanicLevel,
		},
		&log.JSONFormatter{
			TimestampFormat: "2006-01-02 15:04:05.999999999Z07:00",
		})

	// Initialize std info logger
	InitLoggerHandler(log.StandardLogger(),
		svcName,
		InfoLog,
		[]log.Level{
			log.DebugLevel,
			log.InfoLevel,
			log.WarnLevel,
			log.ErrorLevel,
			log.FatalLevel,
			log.PanicLevel,
		},
		&log.TextFormatter{
			TimestampFormat: "2006-01-02 15:04:05.999999999Z07:00",
		})

	// Initialize std error logger
	InitLoggerHandler(log.StandardLogger(),
		svcName,
		ErrorLog,
		[]log.Level{
			log.WarnLevel,
			log.ErrorLevel,
			log.FatalLevel,
			log.PanicLevel,
		},
		&log.TextFormatter{
			TimestampFormat: "2006-01-02 15:04:05.999999999Z07:00",
		})

	return accessLogger
}
