package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"cpa-codex-candy-eval/internal/eval"
	"cpa-codex-candy-eval/internal/locale"
	"golang.org/x/sys/windows"
)

type savedAPI struct {
	Base, Key, Model string
	Lite             bool
}

type apiSettingsView struct {
	Base, Model            string
	Lite, Remember, HasKey bool
}

type apiSettings struct {
	path     string
	value    savedAPI
	remember bool
}

var settingsDirectoryError = locale.Text{"The Windows local settings folder is unavailable.", "無法取得 Windows 本機設定資料夾。", "无法获取 Windows 本地设置文件夹。"}

func openAPISettings(path string) (apiSettings, error) {
	settings := apiSettings{path: path, remember: true}
	if path == "" {
		return settings, settingsDirectoryError
	}
	ciphertext, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return settings, nil
	}
	if err != nil {
		return settings, locale.Text{"Could not read the saved API settings.", "無法讀取已儲存的 API 設定。", "无法读取已保存的 API 设置。"}
	}
	if len(ciphertext) == 0 {
		settings.remember = false
		return settings, nil
	}
	data, err := protectSettings(ciphertext, false)
	if err != nil {
		return settings, locale.Text{"Could not decrypt the saved API settings. Enter them again.", "無法解密已儲存的 API 設定，請重新輸入。", "无法解密已保存的 API 设置，请重新输入。"}
	}
	defer clear(data)
	var saved savedAPI
	if err := json.Unmarshal(data, &saved); err != nil {
		return settings, locale.Text{"Could not read the saved API settings. Enter them again.", "無法讀取已儲存的 API 設定，請重新輸入。", "无法读取已保存的 API 设置，请重新输入。"}
	}
	settings.value = saved
	return settings, nil
}

func (settings *apiSettings) view() apiSettingsView {
	saved := settings.value
	return apiSettingsView{Base: saved.Base, Model: saved.Model, Lite: saved.Lite, Remember: settings.remember, HasKey: saved.Key != ""}
}

func (settings *apiSettings) withKey(config eval.Config) eval.Config {
	if strings.TrimSpace(config.Key) == "" && strings.TrimSpace(config.Base) == settings.value.Base {
		config.Key = settings.value.Key
	}
	return config
}

func (settings *apiSettings) save(config eval.Config, remember bool) (apiSettingsView, error) {
	if settings.path == "" {
		return settings.view(), settingsDirectoryError
	}
	var next savedAPI
	var ciphertext []byte
	if remember {
		config = settings.withKey(config)
		next = savedAPI{Base: strings.TrimSpace(config.Base), Key: strings.TrimSpace(config.Key), Model: strings.TrimSpace(config.Model), Lite: config.Lite}
		if next.Key != "" && next == settings.value && settings.remember {
			return settings.view(), nil
		}
		data, err := json.Marshal(next)
		if err != nil {
			return settings.view(), err
		}
		defer clear(data)
		ciphertext, err = protectSettings(data, true)
		if err != nil {
			return settings.view(), locale.Text{"Could not encrypt the API settings.", "無法加密 API 設定。", "无法加密 API 设置。"}
		}
	}
	if err := replaceSettingsFile(settings.path, ciphertext); err != nil {
		return settings.view(), locale.Text{"Could not update the local API settings.", "無法更新本機的 API 設定。", "无法更新本地 API 设置。"}
	}
	settings.value, settings.remember = next, remember
	return settings.view(), nil
}

func protectSettings(data []byte, encrypt bool) ([]byte, error) {
	input := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var output windows.DataBlob
	var err error
	if encrypt {
		err = windows.CryptProtectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	} else {
		err = windows.CryptUnprotectData(&input, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &output)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(output.Data))))
	buffer := unsafe.Slice(output.Data, output.Size)
	defer clear(buffer)
	return slices.Clone(buffer), nil
}

func replaceSettingsFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, "api-settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(data)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	from, err := windows.UTF16PtrFromString(file.Name())
	if err != nil {
		return err
	}
	to, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
