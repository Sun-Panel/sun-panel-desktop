package ui

import (
	"errors"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hslr-s/sun-panel-desktop/internal/autostart"
	"github.com/hslr-s/sun-panel-desktop/internal/config"
	"github.com/hslr-s/sun-panel-desktop/internal/server"
)

func Window(manager *server.Manager, logo []byte, desktopVersion, serverVersion string, hidden bool, cleanup func(bool), languageChanged func(string)) *mygo.Window {
	language := ui.NewSignal(config.Language(manager.DataDir))
	tr := func(zh, en string) string {
		if language.Get() == "en" {
			return en
		}
		return zh
	}
	var settings *mygo.Window
	status := ui.NewSignal(manager.Status())
	login := ui.NewSignal(autostart.Enabled())
	bitmap, _ := ui.DecodeBitmap(logo)
	var window *mygo.Window
	window = mygo.NewWindow(mygo.WindowOptions{
		Title: "Sun-Panel Desktop", Width: 680, Height: 380, Hidden: hidden,
		Content: ui.View(func() {
			ui.Dynamic(func() {
				ui.Column().Style(
					style.Width(style.Fill), style.Height(style.Fill), style.Padding(26),
					style.Gap(16),
				).Children(func() {
					ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
						ui.Image(bitmap).Style(style.Width(44), style.Height(44))
						ui.Column().Style(style.Gap(3)).Children(func() {
							ui.Text("Sun-Panel Desktop").Style(style.FontSize(22), style.FontWeight(style.Bold))
							ui.Text(tr("桌面端版本 ", "Desktop version ") + desktopVersion)
							version := serverVersion
							if version == "" {
								version = tr("未知", "Unknown")
							}
							ui.Text(tr("服务端版本 ", "Server version ") + version)
						})
					})
					ui.Text(func() string { return statusText(status.Get(), tr) })
					ui.Row().Style(style.Gap(10)).Children(func() {
						ui.PrimaryButton(tr("打开导航页", "Open dashboard")).Disabled(func() bool {
							return status.Get().URL == ""
						}).OnClick(func() {
							if url := manager.Status().URL; url != "" {
								ShowError(window, mygo.Shell.OpenExternal(url))
							}
						})
						ui.Button(func() string {
							switch status.Get().State {
							case "starting", "running":
								return tr("停止服务", "Stop service")
							case "stopping":
								return tr("正在停止…", "Stopping…")
							default:
								return tr("启动服务", "Start service")
							}
						}).Disabled(func() bool {
							return status.Get().State == "stopping"
						}).OnClick(func() {
							switch manager.Status().State {
							case "starting", "running":
								go func() { ShowError(window, manager.Stop()) }()
							case "stopping":
								return
							default:
								go func() { _ = manager.Start() }()
							}
						})
					})
					ui.Switch(login, tr("登录时自动启动", "Start at login")).OnChange(func() {
						if err := autostart.Set(login.Get()); err != nil {
							login.Set(autostart.Enabled())
							ShowError(window, err)
						}
					})
					ui.Row().Style(style.Gap(10)).Children(func() {
						ui.Button(tr("设置", "Settings")).OnClick(func() {
							if settings != nil {
								settings.Show()
								settings.Focus()
								return
							}
							settings = settingsWindow(window, manager, tr)
							if settings != nil {
								settings.OnClosed(func() { settings = nil })
							}
						})
						ui.Button(tr("English", "中文")).OnClick(func() {
							next := tr("en", "zh")
							if err := config.SaveLanguage(manager.DataDir, next); err != nil {
								ShowError(window, err)
								return
							}
							language.Set(next)
							languageChanged(next)
						})
						ui.Button(tr("打开数据目录", "Open data folder")).OnClick(func() {
							if err := os.MkdirAll(manager.DataDir, 0700); err != nil {
								ShowError(window, err)
								return
							}
							ShowError(window, mygo.Shell.OpenPath(manager.DataDir))
						})
						ui.Button(tr("清理桌面版", "Clean up desktop app")).OnClick(func() {
							message := tr("退出 Sun-Panel 并清理桌面版？", "Quit Sun-Panel and clean up the desktop app?")
							detail := tr("完整清理会删除数据库、配置和上传文件。", "Full cleanup deletes the database, configuration and uploads.")
							buttons := []string{tr("保留用户数据", "Keep user data"), tr("完整清理", "Full cleanup"), tr("取消", "Cancel")}
							go func() {
								result, err := mygo.Dialog.Message(mygo.MessageOptions{
									Parent: window, Type: mygo.MessageQuestion,
									Message: message, Detail: detail, Buttons: buttons, CancelButton: 2, DefaultButton: 2,
									DestructiveButtons: []int{1},
								})
								if err == nil && (result.Button == 0 || result.Button == 1) {
									window.Update(func() { cleanup(result.Button == 1) })
								}
							}()
						})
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

// SetupWindow prompts for the initial Sun-Panel administrator account on a
// fresh install. Credentials are held in memory only and handed to the backend
// via environment variables on first start; they are never written to disk.
func SetupWindow(manager *server.Manager, onDone func()) *mygo.Window {
	language := config.Language(manager.DataDir)
	tr := func(zh, en string) string {
		if language == "en" {
			return en
		}
		return zh
	}
	username := ui.NewSignal("admin@sun.cc")
	password := ui.NewSignal("")
	confirm := ui.NewSignal("")
	message := ui.NewSignal("")
	completed := false

	var window *mygo.Window
	window = mygo.NewWindow(mygo.WindowOptions{
		Title: tr("创建管理员账号", "Create admin account"), Width: 460, Height: 380,
		Content: ui.View(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24), style.Gap(12)).Children(func() {
				ui.Text(tr("首次运行 · 创建导航面板账号", "First run · Create your dashboard account")).Style(style.FontSize(18), style.FontWeight(style.Bold))
				ui.Text(tr("请设置管理员账号和密码，用于登录 Sun-Panel 导航面板。账号仅用于首次初始化，不会保存在桌面端。", "Choose an administrator account and password to sign in to Sun-Panel. They are used only for initial setup and are not saved by the desktop app."))
				ui.Text(tr("账号", "Account"))
				ui.TextInput(username).Placeholder("admin@sun.cc")
				ui.Text(tr("密码（6–20 个字符）", "Password (6–20 characters)"))
				ui.TextInput(password).Password(true)
				ui.Text(tr("确认密码", "Confirm password"))
				ui.TextInput(confirm).Password(true)
				ui.Text(message)
				ui.PrimaryButton(tr("创建并启动", "Create and start")).OnClick(func() {
					user := strings.TrimSpace(username.Get())
					pass := password.Get()
					if err := validateAdmin(user, pass, confirm.Get(), tr); err != nil {
						message.Set(err.Error())
						return
					}
					manager.SetInitialAdmin(user, pass)
					completed = true
					window.Close()
					onDone()
				})
			})
		}),
	})
	window.OnClosed(func() {
		if !completed {
			mygo.App.Quit()
		}
	})
	return window
}

func validateAdmin(user, pass, confirm string, tr translate) error {
	if utf8.RuneCountInString(user) <= 2 || strings.ContainsFunc(user, func(r rune) bool {
		return r <= ' ' || r == 0x7f
	}) {
		return errors.New(tr("账号需大于 2 个字符且不能包含空格。", "Account must be longer than 2 characters with no spaces."))
	}
	length := utf8.RuneCountInString(pass)
	if length < 6 || length > 20 {
		return errors.New(tr("密码需为 6–20 个字符。", "Password must be 6–20 characters."))
	}
	if pass != confirm {
		return errors.New(tr("两次输入的密码不一致。", "Passwords do not match."))
	}
	return nil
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

func statusText(status server.Status, tr translate) string {
	switch status.State {
	case "running":
		return tr("运行中 · ", "Running · ") + status.URL
	case "starting":
		return tr("正在启动 Sun-Panel…", "Starting Sun-Panel…")
	case "stopping":
		return tr("正在停止 Sun-Panel…", "Stopping Sun-Panel…")
	case "failed":
		return tr("启动或运行失败 · ", "Service failed · ") + status.Error
	default:
		return tr("服务已停止", "Service stopped")
	}
}
