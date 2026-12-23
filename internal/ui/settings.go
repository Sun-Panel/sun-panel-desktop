package ui

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/hslr-s/sun-panel-desktop/internal/config"
	"github.com/hslr-s/sun-panel-desktop/internal/server"
)

type translate func(string, string) string

type field struct {
	section, key, zh, en string
	choices              []string
}

var basicFields = []field{
	{"base", "http_port", "端口", "HTTP port", nil},
	{"base", "http_address", "监听地址", "Listen address", nil},
}

var advancedFields = []field{
	{"base", "database_drive", "数据库驱动", "Database driver", []string{"sqlite", "mysql"}},
	{"mysql", "host", "MySQL 主机", "MySQL host", nil},
	{"mysql", "port", "MySQL 端口", "MySQL port", nil},
	{"mysql", "username", "MySQL 用户名", "MySQL username", nil},
	{"mysql", "password", "MySQL 密码", "MySQL password", nil},
	{"mysql", "db_name", "MySQL 数据库名", "MySQL database name", nil},
	{"mysql", "wait_timeout", "MySQL 等待超时", "MySQL wait timeout", nil},
	{"base", "cache_drive", "缓存驱动", "Cache driver", []string{"memory", "redis"}},
	{"base", "queue_drive", "队列驱动", "Queue driver", []string{"memory", "redis"}},
	{"redis", "address", "Redis 地址（主机:端口）", "Redis address (host:port)", nil},
	{"redis", "password", "Redis 密码", "Redis password", nil},
	{"redis", "prefix", "Redis 键前缀", "Redis key prefix", nil},
	{"redis", "db", "Redis 数据库编号", "Redis database index", nil},
}

func settingsWindow(parent *mygo.Window, manager *server.Manager, tr translate) *mygo.Window {
	file, err := config.LoadServer(manager.DataDir)
	if err != nil {
		ShowError(parent, err)
		return nil
	}
	defaults, err := config.DefaultServer()
	if err != nil {
		ShowError(parent, err)
		return nil
	}
	advanced := ui.NewSignal(false)
	saving := ui.NewSignal(false)
	message := ui.NewSignal("")
	original := make(map[config.Key]string)
	values := make(map[config.Key]*ui.Signal[string])
	for _, item := range append(append([]field(nil), basicFields...), advancedFields...) {
		value := defaults.Section(item.section).Key(item.key).String()
		if section := file.Section(item.section); section.HasKey(item.key) {
			value = section.Key(item.key).String()
		}
		if value == "" && len(item.choices) != 0 {
			value = item.choices[0]
		}
		key := config.Key{Section: item.section, Name: item.key}
		original[key] = value
		values[key] = ui.NewSignal(value)
	}

	var window *mygo.Window
	window = mygo.NewWindow(mygo.WindowOptions{
		Title: tr("设置", "Settings"), Width: 540, Height: 570,
		Content: ui.View(func() {
			render := func(fields []field) {
				for _, item := range fields {
					value := values[config.Key{Section: item.section, Name: item.key}]
					ui.Text(tr(item.zh, item.en))
					if len(item.choices) != 0 {
						ui.Select(value, item.choices)
						continue
					}
					ui.TextInput(value).Password(item.key == "password").Label(tr(item.zh, item.en))
				}
			}
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(12)).Children(func() {
				ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
						render(basicFields)
						ui.Text(tr("使用 127.0.0.1 时只有本机可以访问。", "Use 127.0.0.1 for access from this computer only."))
						ui.Switch(advanced, tr("高级设置", "Advanced settings"))
						ui.Dynamic(func() {
							if advanced.Get() {
								ui.Text(tr("切换数据库驱动不会迁移现有数据。", "Switching database drivers does not migrate existing data."))
								render(advancedFields)
							}
						})
					})
				})
				ui.Text(message)
				ui.PrimaryButton(tr("保存并重启", "Save and restart")).Disabled(saving).OnClick(func() {
					changes := make(map[config.Key]string, len(values))
					for key, value := range values {
						changes[key] = value.Get()
					}
					if err := validateSettings(changes, tr); err != nil {
						message.Set(err.Error())
						return
					}
					for key, value := range changes {
						if value == original[key] {
							delete(changes, key)
						}
					}
					if len(changes) == 0 {
						window.Close()
						return
					}
					saving.Set(true)
					message.Set(tr("正在保存并重启服务…", "Saving and restarting the service…"))
					go func() {
						err := manager.SaveSettings(changes)
						window.Update(func() {
							saving.Set(false)
							if err != nil {
								message.Set(err.Error())
								return
							}
							window.Close()
						})
					}()
				})
			})
		}),
	})
	window.OnClose(func(event *mygo.CloseEvent) {
		if saving.Get() && !event.Quitting {
			event.PreventDefault()
		}
	})
	return window
}

func validateSettings(values map[config.Key]string, tr translate) error {
	get := func(section, key string) string { return values[config.Key{Section: section, Name: key}] }
	portKey := config.Key{Section: "base", Name: "http_port"}
	port, err := config.Port(strings.TrimSpace(values[portKey]))
	if err != nil {
		return fmt.Errorf("%s", tr("HTTP 端口应为 1–65535。", "HTTP port must be between 1 and 65535."))
	}
	values[portKey] = port
	if get("base", "database_drive") == "mysql" {
		if _, err := config.Port(get("mysql", "port")); err != nil || get("mysql", "host") == "" || get("mysql", "username") == "" || get("mysql", "db_name") == "" {
			return fmt.Errorf("%s", tr("请填写有效的 MySQL 主机、端口、用户名和数据库名。", "Enter a valid MySQL host, port, username and database name."))
		}
		if timeout, err := strconv.Atoi(get("mysql", "wait_timeout")); err != nil || timeout < 0 {
			return fmt.Errorf("%s", tr("MySQL 等待超时应为非负整数。", "MySQL wait timeout must be a non-negative integer."))
		}
	}
	if get("base", "cache_drive") == "redis" || get("base", "queue_drive") == "redis" {
		host, port, err := net.SplitHostPort(get("redis", "address"))
		_, portErr := config.Port(port)
		db, dbErr := strconv.Atoi(get("redis", "db"))
		if err != nil || host == "" || portErr != nil || dbErr != nil || db < 0 {
			return fmt.Errorf("%s", tr("请填写有效的 Redis 主机、端口和数据库编号。", "Enter a valid Redis host, port and database index."))
		}
	}
	return nil
}
