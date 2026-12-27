package ui

import (
	"fmt"
	"net"
	"runtime"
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

	portHint := privilegedPortHint(runtime.GOOS, tr)
	local := tr("仅本机访问（127.0.0.1）", "This computer only (127.0.0.1)")
	lan := tr("允许局域网访问（0.0.0.0）", "Allow LAN access (0.0.0.0)")
	custom := tr("自定义监听地址", "Custom listen address")
	presets := map[string]string{local: "127.0.0.1", lan: "0.0.0.0"}
	mode := ui.NewSignal(custom)
	customAddress := ui.NewSignal(original[addressKey])
	for label, address := range presets {
		if original[addressKey] == address {
			mode.Set(label)
			customAddress.Set("")
			break
		}
	}
	driver := func(name string) string {
		return values[config.Key{Section: "base", Name: name}].Get()
	}
	var window *mygo.Window
	window = mygo.NewWindow(mygo.WindowOptions{
		Title: tr("设置", "Settings"), Width: 540, Height: 570,
		Content: ui.View(func() {
			render := func(fields []field) {
				for _, item := range fields {
					switch item.section {
					case "mysql":
						if driver("database_drive") != "mysql" {
							continue
						}
					case "redis":
						if driver("cache_drive") != "redis" && driver("queue_drive") != "redis" {
							continue
						}
					}
					value := values[config.Key{Section: item.section, Name: item.key}]
					ui.Text(tr(item.zh, item.en))
					if item.key == "http_address" {
						ui.Select(mode, []string{local, lan, custom})
						ui.Dynamic(func() {
							switch mode.Get() {
							case lan:
								ui.Text(tr("监听所有 IPv4 网卡，本机仍可用 127.0.0.1 访问。", "Listens on all IPv4 interfaces. Local access still uses 127.0.0.1."))
								ui.Text(tr("其他设备请使用这台电脑的局域网 IP 和端口访问。", "On other devices, use this computer’s LAN IP and port."))
							case custom:
								ui.TextInput(customAddress).Label(custom).Placeholder(tr("输入本机 IP，不含端口", "Enter a local IP without a port"))
							}
						})
						continue
					}
					if len(item.choices) != 0 {
						ui.Select(value, item.choices)
						continue
					}
					ui.TextInput(value).Password(item.key == "password").Label(tr(item.zh, item.en))
					if item.key == "http_port" && portHint != "" {
						ui.Text(portHint).Style(style.TextColor(func() style.Color {
							if isPrivilegedPort(values[portKey].Get()) {
								return style.Palette.Danger
							}
							return style.Palette.TextMuted
						}))
					}
				}
			}
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(20), style.Gap(12)).Children(func() {
				ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
					ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
						render(basicFields)
						ui.Switch(advanced, tr("高级设置", "Advanced settings"))
						ui.Dynamic(func() {
							if advanced.Get() {
								ui.Text(tr("切换数据库驱动不会迁移现有数据。", "Switching database drivers does not migrate existing data."))
								render(advancedFields)
							}
						})
					})
				})
				ui.Text(message).Style(style.TextColor(func() style.Color {
					if saving.Get() {
						return style.Palette.Text
					}
					return style.Palette.Danger
				}))
				ui.PrimaryButton(tr("保存并重启", "Save and restart")).Disabled(saving).OnClick(func() {
					changes := make(map[config.Key]string, len(values))
					for key, value := range values {
						changes[key] = value.Get()
					}
					if address, ok := presets[mode.Get()]; ok {
						changes[addressKey] = address
					} else {
						address := strings.TrimSpace(customAddress.Get())
						if address == "" {
							message.Set(tr("请输入自定义监听地址。", "Enter a custom listen address."))
							return
						}
						changes[addressKey] = address
					}
					if err := validateSettings(changes, tr); err != nil {
						message.Set(err.Error())
						return
					}
					changes = settingsChanges(original, changes)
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

func settingsChanges(original, values map[config.Key]string) map[config.Key]string {
	changes := make(map[config.Key]string)
	for key, value := range values {
		if value != original[key] {
			changes[key] = value
		}
	}
	// Save the endpoint as a pair even when only one field was edited.
	if values[addressKey] != original[addressKey] || values[portKey] != original[portKey] {
		changes[addressKey], changes[portKey] = values[addressKey], values[portKey]
	}
	return changes
}

var (
	addressKey = config.Key{Section: "base", Name: "http_address"}
	portKey    = config.Key{Section: "base", Name: "http_port"}
)

// privilegedPortLimit is the lowest unprivileged TCP/UDP port on Linux.
const privilegedPortLimit = 1024

// privilegedPortHint returns a Linux-only notice about ports that require root
// or CAP_NET_BIND_SERVICE to bind.
func privilegedPortHint(goos string, tr translate) string {
	if goos != "linux" {
		return ""
	}
	return tr(
		"Linux 上低于 1024 的端口需要 root 权限（或 CAP_NET_BIND_SERVICE），普通用户请使用 1024 及以上端口。",
		"On Linux, ports below 1024 require root (or CAP_NET_BIND_SERVICE); use port 1024 or higher as a normal user.",
	)
}

func isPrivilegedPort(value string) bool {
	port, err := strconv.Atoi(strings.TrimSpace(value))
	return err == nil && port > 0 && port < privilegedPortLimit
}

func validateSettings(values map[config.Key]string, tr translate) error {
	get := func(section, key string) string { return values[config.Key{Section: section, Name: key}] }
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
