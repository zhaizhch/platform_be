package server

import (
	"fmt"
	"os"
	"path/filepath"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"gopkg.in/natefinch/lumberjack.v2"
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

// InitLoggerHandler 初始化日志处理器
func InitLoggerHandler(encoder zapcore.Encoder, svcName string, logArea LogType,
	levelEnabler zapcore.LevelEnabler, syncStd bool,
) zapcore.Core {
	// create log info file write syncer
	infoFileWriteSyncer := zapcore.AddSync(&lumberjack.Logger{
		Filename: filepath.Join(logDir,
			fmt.Sprintf("%s.%s.log", svcName, logArea)), // 日志文件存放目录，如果文件夹不存在会自动创建
		MaxSize:    logConfigs[logArea].MaxSize,    // 文件大小限制,单位MB
		MaxBackups: logConfigs[logArea].MaxBackups, // 最大保留日志文件数量
		MaxAge:     logConfigs[logArea].MaxAge,     // 日志文件保留天数
		Compress:   false,                          // 是否压缩处理
	})
	// only record to file
	if !syncStd {
		// access log only write to file, but not write to stdout
		return zapcore.NewCore(encoder, zapcore.NewMultiWriteSyncer(infoFileWriteSyncer), levelEnabler)
	}
	// write to stdout and file
	return zapcore.NewCore(
		encoder,
		zapcore.NewMultiWriteSyncer(zapcore.AddSync(os.Stdout)),
		levelEnabler,
	) // 第三个及之后的参数为写入文件的日志级别,ErrorLevel模式只记录error级别的日志
}

// InitLogger initialize log related info.
func InitLogger(svcName string, logLevel zapcore.Level) *zap.Logger {
	var coreArr []zapcore.Core
	// Initialize access logger
	encoderConfig := zap.NewProductionEncoderConfig()            // NewJSONEncoder()输出json格式，NewConsoleEncoder()输出普通文本格式
	encoderConfig.EncodeTime = zapcore.ISO8601TimeEncoder        // 指定时间格式
	encoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder // 按级别显示不同颜色，不需要的话取值zapcore.CapitalLevelEncoder就可以了
	encoderConfig.EncodeCaller = zapcore.FullCallerEncoder       // 显示完整文件路径
	encoder := zapcore.NewConsoleEncoder(encoderConfig)
	higherLevelEnablerFunc := zap.LevelEnablerFunc(func(lev zapcore.Level) bool { // error级别
		return lev >= zap.ErrorLevel
	})
	wholeLevelEnablerFunc := zap.LevelEnablerFunc(func(lev zapcore.Level) bool { // info和debug级别,debug级别是最低的
		_ = lev
		return true
	})
	stdLevelEnablerFunc := zap.LevelEnablerFunc(func(lev zapcore.Level) bool { // info级别
		return lev >= logLevel
	})
	wholeLevelEnableFunc := InitLoggerHandler(encoder, svcName, InfoLog, wholeLevelEnablerFunc, false)
	errorFileCore := InitLoggerHandler(encoder, svcName, ErrorLog, higherLevelEnablerFunc, false)
	stdInfo := InitLoggerHandler(encoder, svcName, InfoLog, stdLevelEnablerFunc, true)
	coreArr = append(coreArr, wholeLevelEnableFunc)
	coreArr = append(coreArr, errorFileCore)
	coreArr = append(coreArr, stdInfo)
	logger := zap.New(zapcore.NewTee(coreArr...), zap.AddCaller())
	zap.ReplaceGlobals(logger)

	accessFileCore := InitLoggerHandler(
		encoder,
		svcName,
		AccessLog,
		zap.LevelEnablerFunc(func(lev zapcore.Level) bool { // info和debug级别,debug级别是最低的
			return lev <= zap.FatalLevel && lev >= zap.DebugLevel
		}),
		false,
	)
	accessLog := zap.New(zapcore.NewTee(accessFileCore), zap.AddCaller())
	return accessLog
}
