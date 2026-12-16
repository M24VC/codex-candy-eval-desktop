package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"cpa-codex-candy-eval/internal/eval"
	webview "github.com/jchv/go-webview2"
)

//go:embed dashboard.html
var dashboard string

type jobState struct {
	Busy, Canceled  bool
	Progress, Error string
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
		return fmt.Errorf("已有請求進行中")
	}
	ctx, cancel := context.WithCancel(context.Background())
	work.cancel = cancel
	work.state = jobState{Busy: true, Progress: "正在連線…"}
	go func() {
		defer cancel()
		var state jobState
		var err error
		if list {
			request, stop := context.WithTimeout(ctx, 25*time.Second)
			defer stop()
			state.Models, err = eval.Models(request, config.Base, config.Key)
		} else {
			state.Result, err = eval.Run(ctx, config, func(progress string) {
				work.mu.Lock()
				defer work.mu.Unlock()
				if !work.state.Canceled {
					work.state.Progress = progress
				}
			})
		}
		state.Canceled = errors.Is(ctx.Err(), context.Canceled)
		if err != nil && !state.Canceled {
			state.Error = err.Error()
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
		work.state.Canceled, work.state.Progress = true, "正在取消…"
		work.cancel()
	}
}

func main() {
	runtime.LockOSThread()
	profile, err := os.MkdirTemp("", "codex-eval-webview-")
	if err != nil {
		alert(err.Error())
		return
	}
	defer os.RemoveAll(profile)
	view := webview.NewWithOptions(webview.WebViewOptions{
		DataPath: profile, AutoFocus: true,
		WindowOptions: webview.WindowOptions{Title: "Codex 測試儀表板", Width: 1210, Height: 820, Center: true},
	})
	if view == nil {
		alert("無法啟動介面。請確認 Windows 已安裝 Microsoft Edge WebView2 Runtime。")
		return
	}
	defer view.Destroy()
	var settingsPath string
	if local, err := os.UserCacheDir(); err == nil {
		settingsPath = filepath.Join(local, "CodexCandyEval", "api-settings.dat")
	}
	settings, settingsErr := openAPISettings(settingsPath)
	var work jobs
	defer work.stop()
	for _, binding := range []struct {
		name    string
		handler any
	}{
		{"runJob", func(config eval.Config, list bool) error { return work.start(settings.withKey(config), list) }},
		{"readJob", work.snapshot},
		{"stopJob", work.stop},
		{"loadAPISettings", func() (apiSettingsView, error) { return settings.view(), settingsErr }},
		{"saveAPISettings", func(config eval.Config, remember bool) (apiSettingsView, error) {
			saved, err := settings.save(config, remember)
			if err == nil {
				settingsErr = nil
			}
			return saved, err
		}},
	} {
		if err := view.Bind(binding.name, binding.handler); err != nil {
			alert(err.Error())
			return
		}
	}
	view.SetHtml(dashboard)
	view.Run()
}

func alert(message string) {
	text, _ := syscall.UTF16PtrFromString(message)
	title, _ := syscall.UTF16PtrFromString("Codex 測試儀表板")
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x30)
}
