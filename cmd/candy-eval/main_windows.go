package main

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"cpa-codex-candy-eval/internal/eval"
	"cpa-codex-candy-eval/internal/fingerprint"
	"cpa-codex-candy-eval/internal/locale"
	webview "github.com/jchv/go-webview2"
)

//go:embed dashboard.html
var dashboard string

//go:embed translations.js
var translations string

var windowTitle = locale.Text{"Codex Evaluation Dashboard", "Codex 測試儀表板", "Codex 测试仪表板"}

type jobState struct {
	Busy, Canceled  bool
	Progress, Error locale.Text
	Models          []string
	Result          eval.Result
}

type jobs struct {
	mu     sync.Mutex
	state  jobState
	cancel context.CancelFunc
}

func (work *jobs) start(config eval.Config, list bool) error {
	work.mu.Lock()
	defer work.mu.Unlock()
	if work.state.Busy {
		return locale.Text{"A request is already running.", "已有請求進行中", "已有请求正在进行"}
	}
	ctx, cancel := context.WithCancel(context.Background())
	work.cancel = cancel
	work.state = jobState{Busy: true, Progress: locale.Text{"Connecting…", "正在連線…", "正在连接…"}}
	go func() {
		defer cancel()
		var state jobState
		var err error
		if list {
			request, stop := context.WithTimeout(ctx, 25*time.Second)
			defer stop()
			state.Models, err = eval.Models(request, config.Base, config.Key)
		} else {
			state.Result, err = eval.Run(ctx, config, func(progress locale.Text) {
				work.mu.Lock()
				defer work.mu.Unlock()
				if !work.state.Canceled {
					work.state.Progress = progress
				}
			})
		}
		state.Canceled = errors.Is(ctx.Err(), context.Canceled)
		if err != nil && !state.Canceled {
			state.Error = locale.ErrorText(err)
		}
		work.mu.Lock()
		work.state, work.cancel = state, nil
		work.mu.Unlock()
	}()
	return nil
}

func (work *jobs) snapshot() jobState {
	work.mu.Lock()
	defer work.mu.Unlock()
	return work.state
}

func (work *jobs) stop() {
	work.mu.Lock()
	defer work.mu.Unlock()
	if work.cancel != nil {
		work.state.Canceled, work.state.Progress = true, locale.Text{"Canceling…", "正在取消…", "正在取消…"}
		work.cancel()
	}
}

func main() {
	runtime.LockOSThread()
	var settingsPath, languagePath, fingerprintPath string
	if local, err := os.UserCacheDir(); err == nil {
		dir := filepath.Join(local, "CodexCandyEval")
		settingsPath, languagePath = filepath.Join(dir, "api-settings.dat"), filepath.Join(dir, "language.txt")
		fingerprintPath = filepath.Join(dir, "fingerprint-data.bin")
	}
	fingerprint.Init(fingerprintPath)
	language := loadLanguage(languagePath)
	profile, err := os.MkdirTemp("", "codex-eval-webview-")
	if err != nil {
		alert(windowTitle.In(language), err.Error())
		return
	}
	defer os.RemoveAll(profile)
	view := webview.NewWithOptions(webview.WebViewOptions{
		DataPath: profile, AutoFocus: true,
		WindowOptions: webview.WindowOptions{Title: windowTitle.In(language), Width: 1210, Height: 820, Center: true},
	})
	if view == nil {
		message := locale.Text{"Could not open the dashboard. Make sure Microsoft Edge WebView2 Runtime is installed.", "無法啟動介面。請確認 Windows 已安裝 Microsoft Edge WebView2 Runtime。", "无法启动界面。请确认 Windows 已安装 Microsoft Edge WebView2 Runtime。"}
		alert(windowTitle.In(language), message.In(language))
		return
	}
	defer view.Destroy()
	settings, settingsErr := openAPISettings(settingsPath)
	var work jobs
	defer work.stop()
	for _, binding := range []struct {
		name    string
		handler any
	}{
		{"runJob", func(config eval.Config, list bool) error {
			return uiError(work.start(settings.withKey(config), list), language)
		}},
		{"readJob", work.snapshot},
		{"stopJob", work.stop},
		{"getFingerprintInfo", func() fingerprint.DataInfo { return fingerprint.Info() }},
		{"updateFingerprint", func() (fingerprint.UpdateResult, error) {
			request, stop := context.WithTimeout(context.Background(), 2*time.Minute)
			defer stop()
			result, err := fingerprint.Refresh(request)
			return result, uiError(err, language)
		}},
		{"loadLanguage", func() locale.Language { return language }},
		{"saveLanguage", func(selected locale.Language) bool {
			if !validLanguage(selected) {
				return false
			}
			language = selected
			view.SetTitle(windowTitle.In(language))
			return languagePath != "" && replaceSettingsFile(languagePath, []byte(language)) == nil
		}},
		{"loadAPISettings", func() any {
			return struct {
				apiSettingsView
				Error locale.Text
			}{settings.view(), locale.ErrorText(settingsErr)}
		}},
		{"saveAPISettings", func(config eval.Config, remember bool) (apiSettingsView, error) {
			saved, err := settings.save(config, remember)
			if err == nil {
				settingsErr = nil
			}
			return saved, uiError(err, language)
		}},
	} {
		if err := view.Bind(binding.name, binding.handler); err != nil {
			alert(windowTitle.In(language), err.Error())
			return
		}
	}
	view.SetHtml(strings.Replace(dashboard, "/* UI translations */", translations, 1))
	view.Run()
}

func validLanguage(language locale.Language) bool {
	return language == locale.English || language == locale.Traditional || language == locale.Simplified
}

func loadLanguage(path string) locale.Language {
	if data, err := os.ReadFile(path); err == nil && validLanguage(locale.Language(data)) {
		return locale.Language(data)
	}
	var name [85]uint16
	syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName").Call(uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
	return locale.FromSystem(syscall.UTF16ToString(name[:]))
}

func uiError(err error, language locale.Language) error {
	if err == nil {
		return nil
	}
	return errors.New(locale.ErrorText(err).In(language))
}

func alert(caption, message string) {
	text, _ := syscall.UTF16PtrFromString(message)
	title, _ := syscall.UTF16PtrFromString(caption)
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x30)
}
