# Sun-Panel Desktop

Sun-Panel 的独立桌面壳。使用 Go 和 MyGo Native UI，在默认浏览器打开面板。目标平台为 Windows、macOS、Linux 的 amd64 和 arm64。

## 本地开发

需要 Go 1.27.3 或更新版本。Linux 桌面运行需要 GTK 4.14 或更新版本，托盘依赖支持 StatusNotifierItem 的桌面面板。GNOME 需启用 AppIndicator 扩展。 [MyGo 平台要求](https://mygo.run/docs)

```sh
go mod download
go run . --server-dir /absolute/path/to/server
```

将官方后端压缩包（ZIP 或 tar.gz）解压后，把包含 `sun-panel`（Windows 为 `sun-panel.exe`）和 `web/index.html` 的目录传给 `--server-dir`。桌面壳直接以用户数据目录为工作目录启动后端。窗口关闭后可从托盘恢复。macOS 上关闭主窗口会同时隐藏 Dock 图标，再次显示主窗口时恢复图标。退出桌面壳时，壳终止自己启动的后端。添加 `--background` 可验证登录自启动时的隐藏行为。

首次全新运行会弹出「创建管理员账号」窗口，设置 Sun-Panel 导航面板的管理员账号和密码（账号 2–50 个字符且不含空白，密码 1–20 个字符）。凭据仅通过 `SUN_PANEL_ADMIN_USERNAME` 和 `SUN_PANEL_ADMIN_PASSWORD` 环境变量传给后端，用于初始化数据库，不会保存在桌面端。已有数据库或外部 MySQL 的安装会跳过此步骤，不改动已有账号。

主窗口显示服务状态，右上角可切换桌面壳语言（「English」或「中文」），语言偏好保存在本机；服务就绪后可点击「打开导航页」。点击左上角 Logo 5 次会显示「打开数据目录」按钮。

查询版本（不启动界面和服务，通过官方文档的 `./sun-panel -v` 读取内置后端真实版本，无法读取时回退 `versions.json`）：

```sh
sun-panel-desktop -v      # 或 --version
# Sun-Panel Desktop v0.1.3
# Sun-Panel Server 2.0.3-beta.2
```

「设置」从用户数据目录的 `conf/conf.ini` 读取 HTTP 端口和监听地址。首次启动默认使用 `127.0.0.1:3002`。配置端口已被占用时，桌面壳会自动挑选可用端口并写回配置。Linux 上监听低于 1024 的端口需要 root 权限或 `CAP_NET_BIND_SERVICE` 能力，设置窗口会对此给出提示，普通用户建议使用 1024 及以上端口。高级设置包括 SQLite / MySQL 驱动、MySQL 连接信息、缓存和队列驱动、Redis 连接信息。修改后使用「保存并重启」应用配置。切换数据库驱动不会迁移现有数据。服务日志在 `runtime/desktop-server.log`。

后端原有的 HTTPS 证书、SQLite 路径、上传目录和自定义样式等选项仍可在 `conf.ini` 中维护。静态 Web 路径由壳指向安装包中当前版本的 `web/`。

## 打包

```sh
bash scripts/build-shell.sh v0.1.0 darwin arm64
go run ./cmd/package --desktop-version v0.1.0 --server-version v2.0.3-beta.1 \
  --os darwin --arch arm64 --assets /absolute/path/to/release-assets
```

`--assets` 指向合并输入目录，包含壳文件及其 `.sha256`、后端 ZIP 及后端的 `SHA256SUMS`。组装脚本校验两份输入的哈希和架构，输出到 `dist/packages/`。Linux 可用 `--linux-format deb` 或 `--linux-format appimage` 构建单一格式。构建 AppImage 前运行 `bash scripts/fetch-appimage-tools.sh <目录> <架构>`，并通过 `--appimagetool` 和 `--appimage-runtime` 传入工具和 runtime 的路径。macOS 在 macOS 上组装，Windows 和 Linux 建议使用 GitHub Actions 中相同的工具版本。详见 [打包操作指南](PACKAGING.md)。

## 卸载和清理

界面中的「清除数据」和卸载流程都只有两档，含义一致：**保留用户数据**（`--cleanup`）只删除日志、下载的版本缓存和登录启动项，保留 `conf/conf.ini`、数据库和上传文件；**清除全部数据**（`--cleanup --purge-data`）删除整个用户数据目录，不可恢复。区别仅在于：主窗口的「清除数据」只退出并清理数据，不卸载程序；Windows 卸载器在清理后还会删除程序文件。

- **Windows**　安装时可选择安装目录，升级默认沿用上次目录（若更换目录，旧目录需手动删除）。从系统「已安装的应用」卸载，按提示选择保留或删除用户数据。静默卸载保留用户数据。
- **macOS APP 和 Linux AppImage**　先选择窗口中的「清除数据」，选择数据保留方式，程序退出后删除 APP 或 AppImage。覆盖安装前从托盘退出。AppImage 覆盖升级请保留原文件路径，使登录启动项继续有效。
- **Linux DEB**　先以自己的用户身份运行界面内的「清除数据」，也可以运行 `sun-panel-desktop --cleanup`。需要完整删除用户数据时添加 `--purge-data`。再通过包管理器卸载 `sun-panel-desktop`。每个使用该软件的账号独立决定是否清理用户数据。

