package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type workDirEnv struct {
	goos          string
	exePath       string
	cwd           string
	userConfigDir func() (string, error)
	fileExists    func(string) bool
	isWritable    func(string) bool
	mkdirAll      func(string, os.FileMode) error
}

// ResolveWorkDir 自动定位桌面端可写的配置目录。
//
// 查找顺序兼顾便携模式、源码开发与系统标准安装（macOS .app / Linux /usr/bin / Windows Program Files）：
//  1. 便携模式：可执行文件同级（非 macOS .app 内部与 go run 临时目录）存在 config.xml 或 ereaders.xml 且可写；
//  2. 源码/工作目录模式：当前目录或其 configs/（及 ../configs/）存在 config.xml 且可写；
//  3. 标准用户配置目录：os.UserConfigDir() 下的应用子目录（Windows/macOS 为 EasyPub，Linux 为 easypub）；
//  4. 兜底回落：可写的当前目录，最终回落 "."。
func ResolveWorkDir() string {
	exe, _ := os.Executable()
	if realExe, err := filepath.EvalSymlinks(exe); err == nil && realExe != "" {
		exe = realExe
	}
	cwd, _ := os.Getwd()
	return resolveWorkDirWith(workDirEnv{
		goos:          runtime.GOOS,
		exePath:       exe,
		cwd:           cwd,
		userConfigDir: os.UserConfigDir,
		fileExists:    fileExists,
		isWritable:    isDirWritable,
		mkdirAll:      os.MkdirAll,
	})
}

func resolveWorkDirWith(env workDirEnv) string {
	if env.exePath != "" {
		exeDir := filepath.Dir(env.exePath)
		if !isMacOSAppBundleExeDir(exeDir) && !isGoBuildTempDir(exeDir) {
			hasCfg := env.fileExists(filepath.Join(exeDir, "config.xml")) ||
				env.fileExists(filepath.Join(exeDir, "ereaders.xml"))
			if hasCfg && env.isWritable(exeDir) {
				return exeDir
			}
		}
	}

	if env.cwd != "" && !isRootDir(env.cwd) {
		candidates := []string{
			env.cwd,
			filepath.Clean(filepath.Join(env.cwd, "configs")),
			filepath.Clean(filepath.Join(env.cwd, "..", "configs")),
		}
		for _, dir := range candidates {
			if env.fileExists(filepath.Join(dir, "config.xml")) && env.isWritable(dir) {
				return dir
			}
		}
	}

	if env.userConfigDir != nil {
		if base, err := env.userConfigDir(); err == nil && strings.TrimSpace(base) != "" {
			appDir := filepath.Join(base, appConfigDirName(env.goos))
			if env.mkdirAll(appDir, 0o755) == nil && env.isWritable(appDir) {
				return appDir
			}
		}
	}

	if env.cwd != "" && !isRootDir(env.cwd) && env.isWritable(env.cwd) {
		return env.cwd
	}
	return "."
}

// resolveBundledResource 在用户配置目录尚无目标文件时，从只读随包目录或源码 configs/ 查找默认资源。
// 返回找到的文件路径；找不到时返回空字符串。
func resolveBundledResource(workDir, name string) string {
	exe, _ := os.Executable()
	if realExe, err := filepath.EvalSymlinks(exe); err == nil && realExe != "" {
		exe = realExe
	}
	cwd, _ := os.Getwd()
	return resolveBundledResourceWith(workDir, name, exe, cwd, fileExists)
}

func resolveBundledResourceWith(workDir, name, exePath, cwd string, exists func(string) bool) string {
	if strings.TrimSpace(name) == "" {
		return ""
	}
	var dirs []string
	if exePath != "" {
		exeDir := filepath.Dir(exePath)
		if isMacOSAppBundleExeDir(exeDir) {
			// macOS .app/Contents/MacOS -> .app/Contents/Resources
			dirs = append(dirs, filepath.Join(filepath.Dir(exeDir), "Resources"))
		}
		if !isGoBuildTempDir(exeDir) {
			dirs = append(dirs, exeDir)
		}
	}
	if cwd != "" && !isRootDir(cwd) {
		dirs = append(dirs,
			filepath.Clean(filepath.Join(cwd, "configs")),
			filepath.Clean(filepath.Join(cwd, "..", "configs")),
		)
	}

	cleanWork := filepath.Clean(workDir)
	seen := make(map[string]bool, len(dirs))
	for _, d := range dirs {
		cd := filepath.Clean(d)
		if cd == cleanWork || seen[cd] {
			continue
		}
		seen[cd] = true
		cand := filepath.Join(cd, name)
		if exists(cand) {
			return cand
		}
	}
	return ""
}

func appConfigDirName(goos string) string {
	if goos == "linux" {
		return "easypub"
	}
	return "EasyPub"
}

// isMacOSAppBundleExeDir 判断目录是否位于 macOS .app 包内的 Contents/MacOS。
func isMacOSAppBundleExeDir(dir string) bool {
	clean := filepath.Clean(dir)
	return filepath.Base(clean) == "MacOS" && filepath.Base(filepath.Dir(clean)) == "Contents"
}

// isGoBuildTempDir 判断目录是否属于 `go run` / `go test` 生成的临时构建目录。
func isGoBuildTempDir(dir string) bool {
	d := filepath.Clean(dir)
	for i := 0; i < 3; i++ {
		if strings.HasPrefix(filepath.Base(d), "go-build") {
			return true
		}
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	return false
}

// isRootDir 判断路径是否为文件系统根目录（如 "/" 或 "C:\"）。
// macOS 双击 .app 启动时 cwd 通常是 "/"，不应把根目录当作有效工作目录。
func isRootDir(dir string) bool {
	clean := filepath.Clean(dir)
	return clean == filepath.Dir(clean)
}

// isDirWritable 通过在目标目录创建并立即删除临时文件验证真实写权限。
// 相比检查 mode bits，能准确覆盖 Windows ACL、macOS App Translocation 与只读挂载。
func isDirWritable(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	f, err := os.CreateTemp(dir, ".easypub-writecheck-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}
