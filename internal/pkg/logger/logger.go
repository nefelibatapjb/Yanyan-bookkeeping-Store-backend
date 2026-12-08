package logger

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/fatih/color"
	"github.com/mattn/go-colorable"
	"gopkg.in/natefinch/lumberjack.v2"
)

var currentFile string
var fileLogger *lumberjack.Logger
var isProduction bool

// InitLogger 根据传入的环境初始化日志
func InitLogger(env string) {
	// 初始化 Windows 控制台的 ANSI 颜色支持（保留之前的 syscall 兜底）
	initWindowsConsole()

	isProduction = (env == "production")

	if isProduction {
		// 线上环境：只输出 JSON 到 stdout，由 Render 接管
		handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
			AddSource: true,
			Level:     slog.LevelInfo,
		})
		slog.SetDefault(slog.New(handler))
		return
	}

	// 本地环境：彩色控制台 + 按日期分文件
	// 1. 初始化今天的日志文件
	rotateFile()

	// 关键：使用 colorable.NewColorableStdout() 包装输出流
	// 这样即使在原生 PowerShell 下，颜色库也能正确翻译 ANSI 码
	consoleOutput := colorable.NewColorableStdout()

	// 2. 定义一个自定义的 Handler，实现同时写控制台（彩色）和文件（纯文本/JSON）
	handler := &dualHandler{
		console: slog.NewTextHandler(consoleOutput, &slog.HandlerOptions{
			AddSource: true,
			Level:     slog.LevelDebug,
			ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
				// 让控制台的 source 只显示文件名和行号，不显示完整路径，看起来更干净
				if a.Key == slog.SourceKey {
					source := a.Value.Any().(*slog.Source)
					a.Value = slog.StringValue(fmt.Sprintf("%s:%d", filepath.Base(source.File), source.Line))
				}
				return a
			},
		}),
		file: slog.NewJSONHandler(fileLogger, &slog.HandlerOptions{
			AddSource: true,
			Level:     slog.LevelDebug,
		}),
	}
	slog.SetDefault(slog.New(handler))
}

// dualHandler 实现同时向两个 slog.Handler 写入日志
type dualHandler struct {
	console slog.Handler
	file    slog.Handler
}

func (h *dualHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.console.Enabled(ctx, level) || h.file.Enabled(ctx, level)
}

func (h *dualHandler) Handle(ctx context.Context, r slog.Record) error {
	_ = h.console.Handle(ctx, r)
	_ = h.file.Handle(ctx, r)
	return nil
}

func (h *dualHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &dualHandler{console: h.console.WithAttrs(attrs), file: h.file.WithAttrs(attrs)}
}

func (h *dualHandler) WithGroup(name string) slog.Handler {
	return &dualHandler{console: h.console.WithGroup(name), file: h.file.WithGroup(name)}
}

// rotateFile 每天检查并切换文件
func rotateFile() {
	now := time.Now()
	dateDir := filepath.Join("logs", now.Format("2006"), now.Format("01"))
	fileName := now.Format("20060102") + "_log.log"
	newFile := filepath.Join(dateDir, fileName)

	if currentFile == newFile {
		return
	}

	if err := os.MkdirAll(dateDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "failed to create log directory %s: %v\n", dateDir, err)
		fileLogger = nil
		currentFile = newFile
		return
	}

	fileLogger = &lumberjack.Logger{
		Filename:   newFile,
		MaxSize:    100, // 单个文件最大 100MB
		MaxBackups: 0,   // 不限制备份数量（我们自己按天生成）
		MaxAge:     30,  // 保留 30 天
		Compress:   false,
	}
	currentFile = newFile
}

// CheckAndRotate 供中间件调用，检测跨天
func CheckAndRotate() {
	if isProduction {
		return
	}
	rotateFile()
}

// --- 以下是给终端输出加颜色的辅助函数 ---

type methodColor string

const (
	httpMethodGET    methodColor = "GET"
	httpMethodPOST   methodColor = "POST"
	httpMethodPUT    methodColor = "PUT"
	httpMethodDELETE methodColor = "DELETE"
)

func ColorMethod(method string) string {
	switch methodColor(method) {
	case httpMethodGET:
		return color.BlueString(method)
	case httpMethodPOST:
		return color.GreenString(method)
	case httpMethodPUT:
		return color.YellowString(method)
	case httpMethodDELETE:
		return color.RedString(method)
	default:
		return method
	}
}

func ColorStatus(status int) string {
	switch {
	case status >= 200 && status < 300:
		return color.GreenString("%d", status)
	case status >= 300 && status < 400:
		return color.CyanString("%d", status)
	case status >= 400 && status < 500:
		return color.YellowString("%d", status)
	default:
		return color.RedString("%d", status)
	}
}
