package ui

import (
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hslr-s/sun-panel-desktop/internal/autostart"
	"github.com/hslr-s/sun-panel-desktop/internal/server"
)

func Window(manager *server.Manager, logo []byte, version string, hidden bool, cleanup func(bool)) *mygo.Window {
	status := ui.NewSignal(manager.Status())
	login := ui.NewSignal(autostart.Enabled())
	bitmap, _ := ui.DecodeBitmap(logo)
	var window *mygo.Window
	window = mygo.NewWindow(mygo.WindowOptions{
		Title: "Sun-Panel Desktop", Width: 500, Height: 380, Hidden: hidden,
		Content: ui.View(func() {
			ui.Column().Style(
				style.Width(style.Fill), style.Height(style.Fill), style.Padding(26),
				style.Gap(16),
			).Children(func() {
				ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
					ui.Image(bitmap).Style(style.Width(44), style.Height(44))
					ui.Column().Style(style.Gap(3)).Children(func() {
						ui.Text("Sun-Panel Desktop").Style(style.FontSize(22), style.FontWeight(style.Bold))
						ui.Text(version)
					})
				})
				ui.Text(func() string { return statusText(status.Get()) })
				ui.Row().Style(style.Gap(10)).Children(func() {
					ui.PrimaryButton("打开 Sun-Panel").Disabled(func() bool {
						return status.Get().URL == ""
					}).OnClick(func() {
						if url := manager.Status().URL; url != "" {
							ShowError(window, mygo.Shell.OpenExternal(url))
						}
					})
					ui.Button("启动服务").Disabled(func() bool {
						state := status.Get().State
						return state == "running" || state == "starting" || state == "stopping"
					}).OnClick(func() { go func() { _ = manager.Start() }() })
					ui.Button("停止服务").Disabled(func() bool {
						state := status.Get().State
						return state != "running" && state != "starting"
					}).OnClick(func() { go manager.Stop() })
				})
				ui.Switch(login, "登录时自动启动").OnChange(func() {
					if err := autostart.Set(login.Get()); err != nil {
						login.Set(autostart.Enabled())
						ShowError(window, err)
					}
				})
				ui.Row().Style(style.Gap(10)).Children(func() {
					ui.Button("打开数据目录").OnClick(func() {
						if err := os.MkdirAll(manager.DataDir, 0700); err != nil {
							ShowError(window, err)
							return
						}
						ShowError(window, mygo.Shell.OpenPath(manager.DataDir))
					})
					ui.Button("清理桌面版").OnClick(func() {
						go func() {
							result, err := mygo.Dialog.Message(mygo.MessageOptions{
								Parent: window, Type: mygo.MessageQuestion,
								Message: "退出 Sun-Panel 并清理桌面版？",
								Detail:  "将移除登录自启动、缓存和运行日志。选择完整清理也会删除数据库、配置和上传文件。",
								Buttons: []string{"保留用户数据", "完整清理", "取消"}, CancelButton: 2, DefaultButton: 2,
								DestructiveButtons: []int{1},
							})
							if err == nil && (result.Button == 0 || result.Button == 1) {
								window.Update(func() { cleanup(result.Button == 1) })
							}
						}()
					})
				})
			})
		}),
	})
	done := make(chan struct{})
	window.OnClosed(func() { close(done) })
	go func() {
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		var last server.Status
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				current := manager.Status()
				if current != last {
					last = current
					window.Update(func() { status.Set(current) })
				}
			}
		}
	}()
	return window
}

func ShowError(window *mygo.Window, err error) {
	if err != nil {
		go func() {
			_, _ = mygo.Dialog.Message(mygo.MessageOptions{
				Parent: window, Type: mygo.MessageError, Message: err.Error(),
			})
		}()
	}
}

func statusText(status server.Status) string {
	switch status.State {
	case "running":
		return "运行中 · " + status.URL
	case "starting":
		return "正在启动 Sun-Panel…"
	case "stopping":
		return "正在停止 Sun-Panel…"
	case "failed":
		return "启动或运行失败 · " + status.Error
	default:
		return "服务已停止"
	}
}
