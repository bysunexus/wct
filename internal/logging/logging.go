package logging

import (
	"os"
	"path/filepath"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Init 初始化 Zap 日志。dir 不存在或不可写时退回 stderr；console 为 true 时同时输出到 stdout。
func Init(level, dir string, console bool) (*zap.Logger, func(), error) {
	lvl := zap.InfoLevel
	_ = lvl.UnmarshalText([]byte(level))
	if lvl < zap.DebugLevel || lvl > zap.FatalLevel {
		lvl = zap.InfoLevel
	}
	encCfg := zap.NewProductionEncoderConfig()
	encCfg.EncodeTime = zapcore.ISO8601TimeEncoder
	encCfg.EncodeDuration = zapcore.MillisDurationEncoder
	consoleEnc := zap.NewDevelopmentEncoderConfig()
	consoleEnc.EncodeTime = zapcore.ISO8601TimeEncoder
	consoleEnc.EncodeLevel = zapcore.CapitalColorLevelEncoder

	var syncers []zapcore.WriteSyncer
	closeFn := func() {}
	if console {
		syncers = append(syncers, zapcore.Lock(os.Stdout))
	}
	if dir != "" {
		if err := os.MkdirAll(dir, 0o755); err == nil {
			f, err := os.OpenFile(filepath.Join(dir, "wct.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o640)
			if err == nil {
				syncers = append(syncers, zapcore.AddSync(f))
				closeFn = func() { _ = f.Close() }
			}
		}
	}
	if len(syncers) == 0 {
		syncers = append(syncers, zapcore.Lock(os.Stderr))
	}
	ws := zapcore.NewMultiWriteSyncer(syncers...)
	core := zapcore.NewCore(zapcore.NewJSONEncoder(encCfg), ws, lvl)
	logger := zap.New(core, zap.AddCaller(), zap.AddStacktrace(zapcore.ErrorLevel))
	_ = consoleEnc
	return logger, closeFn, nil
}
