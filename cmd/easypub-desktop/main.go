package main

import (
	"log"
	"os"
	"strings"
	"sync"

	"github.com/buglyz/easypub-mygo/internal/desktop"
	"github.com/egoist/mygo"
	"github.com/oneo-me/onevra/source/components"
	"github.com/oneo-me/onevra/source/shells/sidebar"
	"github.com/oneo-me/onevra/source/theme"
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

	// 默认使用 Onevra 温暖浅色主题，可在左下角一键切换深色。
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
		shell := sidebar.NewShell(sidebar.ShellOptions{
			Title:              "EasyPub",
			Width:              1160,
			Height:             780,
			MinWidth:           920,
			MinHeight:          640,
			StateKey:           "easypub-sidebar-window",
			LeftWidth:          208,
			LeftMinWidth:       176,
			LeftMaxWidth:       260,
			LeftToggleTrailing: true,
			Theme:              theme.Onevra,
			LeftHeader:         appUI.BuildLeftHeader,
			Left:               appUI.BuildSidebar,
			LeftToolbar:        appUI.BuildLeftToolbar,
			ContentTitle:       appUI.BuildContentTitle,
			Content:            appUI.BuildContent,
			Toasts:             components.ToastOptions{},
		})
		appUI.AttachWindow(shell.Window())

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
