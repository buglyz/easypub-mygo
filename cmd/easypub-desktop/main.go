package main

import (
	"log"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/buglyz/easypub-mygo/internal/desktop"
	"github.com/egoist/mygo"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/shells/plain"
)

// version 通过 -ldflags "-X main.version=..." 注入。
var version = "0.3.0-mygo"

func main() {
	svc := desktop.NewService(version, "")

	var appUI *desktop.AppUI
	ws := desktop.NewWorkspace(svc, func() {
		if appUI != nil {
			appUI.Invalidate()
		}
	})
	appUI = desktop.NewAppUI(ws)

	// 默认采用方向 C（澄明单轨流）浅色石墨主题，可在顶栏一键切换深色。
	mygo.Theme.SetSource(mygo.ThemeLight)

	// 接收 macOS Finder「打开方式」与拖放文件到 Dock 图标事件；
	// 必须在 Run 之前注册，以捕获伴随启动传入的文件。
	var openMu sync.Mutex
	var pendingOpen string
	ready := false
	mygo.App.OnOpenFile(func(path string) {
		if strings.TrimSpace(path) == "" {
			return
		}
		openMu.Lock()
		isReady := ready
		if !isReady {
			pendingOpen = path
		}
		openMu.Unlock()
		if isReady {
			ws.ImportPath(path)
		}
	})

	mygo.App.WhenReady(func() {
		shell := plain.NewShell(plain.ShellOptions{
			Title:               "EasyPub",
			Width:               1160,
			Height:              780,
			MinWidth:            640,
			MinHeight:           520,
			StateKey:            "easypub-folio-window",
			Theme:               desktop.ClearFolioTheme,
			ContentBehindHeader: true,
			HeaderLeading:       appUI.BuildHeaderLeading,
			HeaderActions:       appUI.BuildHeaderActions,
			Content:             appUI.BuildContent,
			Toasts:              components.ToastOptions{},
		})
		appUI.AttachWindow(shell.Window())
		applyAppIcon(shell.Window())

		openMu.Lock()
		ready = true
		initialPath := pendingOpen
		pendingOpen = ""
		openMu.Unlock()

		// 优先打开系统关联传入的文件；否则回落命令行参数（过滤 macOS Finder 注入的 -psn_* 等标志）。
		if initialPath == "" {
			initialPath = firstLaunchPathArg(os.Args[1:])
		}
		if initialPath != "" {
			ws.ImportPath(initialPath)
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatalf("启动 EasyPub 桌面端失败: %v", err)
	}
}

// applyAppIcon 设置窗口标题栏/任务栏图标及 macOS Dock 图标。
func applyAppIcon(win *mygo.Window) {
	icon := desktop.AppIconPNG()
	if len(icon) == 0 {
		return
	}
	if err := win.SetIcon(icon); err != nil {
		log.Printf("设置窗口图标失败: %v", err)
	}
	if runtime.GOOS == "darwin" {
		if err := mygo.App.Dock.SetIcon(icon); err != nil {
			log.Printf("设置 Dock 图标失败: %v", err)
		}
	}
}

// firstLaunchPathArg 返回首个非选项命令行路径参数（忽略 macOS LaunchServices 注入的 -psn_*）。
func firstLaunchPathArg(args []string) string {
	for _, arg := range args {
		arg = strings.TrimSpace(arg)
		if arg == "" || strings.HasPrefix(arg, "-") {
			continue
		}
		return arg
	}
	return ""
}
