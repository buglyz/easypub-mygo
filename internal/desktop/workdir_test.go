package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveWorkDirPortableMode(t *testing.T) {
	exeDir := filepath.Join("portable", "easypub")
	cfgFile := filepath.Join(exeDir, "config.xml")

	got := resolveWorkDirWith(workDirEnv{
		goos:    "windows",
		exePath: filepath.Join(exeDir, "easypub-desktop.exe"),
		cwd:     filepath.Join("other", "dir"),
		userConfigDir: func() (string, error) {
			return filepath.Join("users", "alice", "AppData", "Roaming"), nil
		},
		fileExists: func(p string) bool { return p == cfgFile },
		isWritable: func(dir string) bool { return dir == exeDir },
		mkdirAll:   func(string, os.FileMode) error { return nil },
	})
	if got != exeDir {
		t.Fatalf("便携模式应优先使用可写的 exe 目录: got=%q want=%q", got, exeDir)
	}
}

func TestResolveWorkDirReadOnlyInstallFallsBackToUserConfigDir(t *testing.T) {
	cases := []struct {
		name      string
		goos      string
		exePath   string
		cwd       string
		userCfg   string
		wantDir   string
		hasExeCfg bool
	}{
		{
			name:      "macOS app bundle with root cwd",
			goos:      "darwin",
			exePath:   filepath.Join("Applications", "EasyPub.app", "Contents", "MacOS", "EasyPub"),
			cwd:       string(filepath.Separator),
			userCfg:   filepath.Join("Users", "alice", "Library", "Application Support"),
			wantDir:   filepath.Join("Users", "alice", "Library", "Application Support", "EasyPub"),
			hasExeCfg: true, // 即便 bundle 内有配置也不能写回 .app
		},
		{
			name:      "Linux system install in /usr/local/bin",
			goos:      "linux",
			exePath:   filepath.Join("usr", "local", "bin", "easypub-desktop"),
			cwd:       filepath.Join("home", "alice"),
			userCfg:   filepath.Join("home", "alice", ".config"),
			wantDir:   filepath.Join("home", "alice", ".config", "easypub"),
			hasExeCfg: true,
		},
		{
			name:      "Windows Program Files read-only install",
			goos:      "windows",
			exePath:   filepath.Join("Program Files", "EasyPub", "easypub-desktop.exe"),
			cwd:       filepath.Join("Program Files", "EasyPub"),
			userCfg:   filepath.Join("Users", "alice", "AppData", "Roaming"),
			wantDir:   filepath.Join("Users", "alice", "AppData", "Roaming", "EasyPub"),
			hasExeCfg: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exeDir := filepath.Dir(tc.exePath)
			var mkdirTarget string
			got := resolveWorkDirWith(workDirEnv{
				goos:    tc.goos,
				exePath: tc.exePath,
				cwd:     tc.cwd,
				userConfigDir: func() (string, error) {
					return tc.userCfg, nil
				},
				fileExists: func(p string) bool {
					return tc.hasExeCfg && p == filepath.Join(exeDir, "config.xml")
				},
				isWritable: func(dir string) bool {
					return dir == tc.wantDir
				},
				mkdirAll: func(dir string, _ os.FileMode) error {
					mkdirTarget = dir
					return nil
				},
			})
			if got != tc.wantDir {
				t.Fatalf("got=%q want=%q", got, tc.wantDir)
			}
			if mkdirTarget != tc.wantDir {
				t.Fatalf("应创建用户配置目录: mkdir=%q want=%q", mkdirTarget, tc.wantDir)
			}
		})
	}
}

func TestResolveWorkDirSourceRepoConfigs(t *testing.T) {
	repoRoot := filepath.Join("work", "easypub-mygo")
	configsDir := filepath.Join(repoRoot, "configs")
	cfgFile := filepath.Join(configsDir, "config.xml")

	got := resolveWorkDirWith(workDirEnv{
		goos:    "linux",
		exePath: filepath.Join("tmp", "go-build12345", "b001", "exe", "easypub-desktop"),
		cwd:     repoRoot,
		userConfigDir: func() (string, error) {
			return filepath.Join("home", "dev", ".config"), nil
		},
		fileExists: func(p string) bool { return p == cfgFile },
		isWritable: func(dir string) bool { return dir == configsDir },
		mkdirAll:   func(string, os.FileMode) error { return nil },
	})
	if got != configsDir {
		t.Fatalf("源码开发模式应复用可写的 configs 目录: got=%q want=%q", got, configsDir)
	}
}

func TestResolveWorkDirFallbackWhenUserConfigDirUnavailable(t *testing.T) {
	cwd := filepath.Join("tmp", "workspace")
	got := resolveWorkDirWith(workDirEnv{
		goos:    "linux",
		exePath: filepath.Join("usr", "bin", "easypub-desktop"),
		cwd:     cwd,
		userConfigDir: func() (string, error) {
			return "", errors.New("HOME not set")
		},
		fileExists: func(string) bool { return false },
		isWritable: func(dir string) bool { return dir == cwd },
		mkdirAll:   func(string, os.FileMode) error { return nil },
	})
	if got != cwd {
		t.Fatalf("UserConfigDir 不可用时应回落可写 cwd: got=%q want=%q", got, cwd)
	}
}

func TestResolveBundledResourceMacOSApp(t *testing.T) {
	workDir := filepath.Join("Users", "alice", "Library", "Application Support", "EasyPub")
	exePath := filepath.Join("Applications", "EasyPub.app", "Contents", "MacOS", "EasyPub")
	want := filepath.Join("Applications", "EasyPub.app", "Contents", "Resources", "ereaders.xml")

	got := resolveBundledResourceWith(workDir, "ereaders.xml", exePath, string(filepath.Separator), func(p string) bool {
		return p == want
	})
	if got != want {
		t.Fatalf("macOS bundle 资源定位失败: got=%q want=%q", got, want)
	}
}

func TestIsDirWritableRealFS(t *testing.T) {
	dir := t.TempDir()
	if !isDirWritable(dir) {
		t.Fatalf("临时目录应可写: %s", dir)
	}
	if isDirWritable(filepath.Join(dir, "does-not-exist")) {
		t.Fatalf("不存在的目录不应判定为可写")
	}
}
