package ui

import (
	"errors"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hslr-s/sun-panel-desktop/internal/autostart"
	"github.com/hslr-s/sun-panel-desktop/internal/config"
	"github.com/hslr-s/sun-panel-desktop/internal/server"
)

// revealDataDirClicks is how many times the logo must be clicked before the
// "Open data folder" button appears.
const revealDataDirClicks = 5

func Window(manager *server.Manager, logo []byte, desktopVersion, serverVersion string, hidden bool, cleanup func(bool), languageChanged func(string)) *mygo.Window {
	language := ui.NewSignal(config.Language(manager.DataDir))
	showDataDir := ui.NewSignal(false)
	logoClicks := 0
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
					ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(12)).Children(func() {
						ui.Image(bitmap).Style(style.Width(44), style.Height(44)).OnClick(func() {
							if logoClicks < revealDataDirClicks {
								logoClicks++
								if logoClicks == revealDataDirClicks {
									showDataDir.Set(true)
								}
							}
						})
						ui.Column().Style(style.Gap(3), style.Grow(1)).Children(func() {
							ui.Text("Sun-Panel Desktop").Style(style.FontSize(22), style.FontWeight(style.Bold))
							ui.Text(tr("桌面端版本 ", "Desktop version ") + desktopVersion)
							version := serverVersion
							if version == "" {
								version = tr("未知", "Unknown")
							}
							ui.Text(tr("服务端版本 ", "Server version ") + version)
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
					})
					ui.Row().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
						ui.Column().Style(style.Width(10), style.Height(10), style.Radius(5), style.MarginTop(5),
							style.Background(func() style.Color {
								switch status.Get().State {
								case "running":
									return style.Palette.Success
								case "failed":
									return style.Palette.Danger
								default:
									return style.Hex("#909399")
								}
							}))
						ui.Text(func() string { return statusText(status.Get(), tr) }).Style(style.Grow(1), style.TextColor(func() style.Color {
							if status.Get().State == "failed" {
								return style.Palette.Danger
							}
							return style.Palette.Text
						}))
					})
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
						ui.Dynamic(func() {
							if !showDataDir.Get() {
								return
							}
							ui.Button(tr("打开数据目录", "Open data folder")).OnClick(func() {
								if err := os.MkdirAll(manager.DataDir, 0700); err != nil {
									ShowError(window, err)
									return
								}
								ShowError(window, mygo.Shell.OpenPath(manager.DataDir))
							})
						})
						ui.Button(tr("清除数据", "Clear data")).OnClick(func() {
							message := tr("退出 Sun-Panel 并清理数据？", "Quit Sun-Panel and clean up data?")
							detail := tr(
								"「保留用户数据」只删除日志和更新缓存，配置、数据库和上传文件都会保留。\n「清除全部数据」会删除整个数据目录（含数据库、配置和上传文件），不可恢复。",
								"Keep user data removes only logs and the update cache; configuration, database and uploads stay.\nClear all data deletes the entire data folder (including database, configuration and uploads) and cannot be undone.",
							)
							buttons := []string{tr("保留用户数据", "Keep user data"), tr("清除全部数据", "Clear all data"), tr("取消", "Cancel")}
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
	username := ui.NewSignal("admin")
	password := ui.NewSignal("")
	confirm := ui.NewSignal("")
	message := ui.NewSignal("")
	saving := ui.NewSignal(false)
	completed := false
	done := make(chan struct{})

	var window *mygo.Window
	window = mygo.NewWindow(mygo.WindowOptions{
		Title: tr("首次设置", "First-time setup"), Width: 520, Height: 540,
		Content: ui.View(func() {
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24), style.Gap(12)).Children(func() {
				ui.Text(tr("创建导航面板管理员账号", "Create your dashboard administrator")).Style(style.FontSize(18), style.FontWeight(style.Bold))
				ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
						ui.Text(tr("此账号用于登录本机 Sun-Panel 导航页。请确认账号和密码，然后保存。", "Use this account to sign in to the local Sun-Panel dashboard. Confirm the credentials and save."))
						ui.Text(tr("账号", "Account"))
						ui.TextInput(username).Disabled(func() bool { return saving.Get() })
						ui.Text(tr("密码", "Password"))
						ui.TextInput(password).Password(true).Disabled(func() bool { return saving.Get() })
						ui.Text(tr("确认密码", "Confirm password"))
						ui.TextInput(confirm).Password(true).Disabled(func() bool { return saving.Get() })
						ui.Text(message).Style(style.TextColor(style.Palette.Danger))
					})
				})
				ui.PrimaryButton(func() string {
					if saving.Get() {
						return tr("正在保存并启动…", "Saving and starting…")
					}
					return tr("确认保存并启动", "Confirm, save and start")
				}).Disabled(saving).OnClick(func() {
					user := strings.TrimSpace(username.Get())
					pass := password.Get()
					if err := validateAdmin(user, pass, confirm.Get(), tr); err != nil {
						message.Set(err.Error())
						return
					}
					message.Set("")
					saving.Set(true)
					manager.SetInitialAdmin(user, pass)
					go func() {
						if manager.Status().State == "failed" {
							if err := manager.Stop(); err != nil {
								window.Update(func() {
									saving.Set(false)
									message.Set(tr("停止上次启动失败的服务时出错：", "Could not stop the previous service: ") + err.Error())
								})
								return
							}
						}
						_ = manager.Start()
						ticker := time.NewTicker(150 * time.Millisecond)
						defer ticker.Stop()
						for {
							status := manager.Status()
							if status.State == "failed" || status.State == "running" {
								window.Update(func() {
									saving.Set(false)
									if status.State == "failed" {
										message.Set(tr("启动失败：", "Startup failed: ") + status.Error)
										return
									}
									password.Set("")
									confirm.Set("")
									completed = true
									// MyGo quits when its last window closes. Show the
									// main window before closing the setup window.
									onDone()
									window.Close()
								})
								return
							}
							select {
							case <-done:
								return
							case <-ticker.C:
							}
						}
					}()
				})
			})
		}),
	})
	window.OnClosed(func() {
		close(done)
		if !completed {
			mygo.App.Quit()
		}
	})
	return window
}

func validateAdmin(user, pass, confirm string, tr translate) error {
	length := utf8.RuneCountInString(user)
	if length < 2 || length > 50 || strings.ContainsFunc(user, unicode.IsSpace) {
		return errors.New(tr("账号需为 2–50 个字符且不能包含空白。", "Account must be 2–50 characters with no whitespace."))
	}
	if length := utf8.RuneCountInString(pass); length == 0 || length > 20 {
		return errors.New(tr("密码需为 1–20 个字符。", "Password must be 1–20 characters."))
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
		return tr("运行中 · 监听地址：", "Running · Listening on ") + status.ListenAddress +
			tr("\n本机访问：", "\nLocal URL: ") + status.URL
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
