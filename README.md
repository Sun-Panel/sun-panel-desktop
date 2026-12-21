# Sun-Panel Desktop

Sun-Panel 的独立桌面壳。使用 Go 和 MyGo Native UI，在默认浏览器打开面板。目标平台为 Windows、macOS、Linux 的 amd64 和 arm64。

## 本地开发

需要 Go 1.27.3 或更新版本。Linux 桌面运行需要 GTK 4.14 或更新版本，托盘依赖支持 StatusNotifierItem 的桌面面板。GNOME 需启用 AppIndicator 扩展。 [MyGo 平台要求](https://mygo.run/docs)

```sh
go mod download
go run . --server-dir /absolute/path/to/server
```

`server/` 包含 `sun-panel`（Windows 为 `sun-panel.exe`）、`web/index.html` 和 `desktop-protocol`。后端须使用带桌面运行协议的 `dev/2.0.3` 构建。后端跨平台构建脚本会随包写入协议版本标记。窗口启动时启动本地服务，关闭窗口后仍可从托盘或应用入口恢复，托盘中选择「退出」会同时停止服务。添加 `--background` 可验证登录自启动时的隐藏行为。

服务使用用户数据目录作为工作目录。默认地址为 `http://127.0.0.1:3002`。端口冲突时先停止占用者，或修改数据目录下 `conf/conf.ini` 中的 `[base] http_port` 后重新启动。服务日志在数据目录中的 `runtime/desktop-server.log`。

## 打包

```sh
bash scripts/build-shell.sh v0.1.0 darwin arm64
go run ./cmd/package --desktop-version v0.1.0 --server-version v2.0.3-beta.1 \
  --os darwin --arch arm64 --assets /absolute/path/to/release-assets
```

`--assets` 指向合并输入目录，包含壳文件及其 `.sha256`、后端 ZIP 及后端的 `SHA256SUMS`。组装脚本校验两份输入的哈希和架构，输出到 `dist/packages/`。Linux 可用 `--linux-format deb` 或 `--linux-format appimage` 构建单一格式。构建 AppImage 前运行 `bash scripts/fetch-appimage-tools.sh <目录> <架构>`，并通过 `--appimagetool` 和 `--appimage-runtime` 传入工具和 runtime 的路径。macOS 在 macOS 上组装，Windows 和 Linux 建议使用 GitHub Actions 中相同的工具版本。详见 [打包操作指南](PACKAGING.md)。

## 卸载和清理

- **Windows**　从系统「已安装的应用」卸载，按提示选择保留或删除用户数据。静默卸载保留用户数据。
- **macOS APP 和 Linux AppImage**　先选择窗口中的「清理桌面版」，选择数据保留方式，程序退出后删除 APP 或 AppImage。覆盖安装前从托盘退出。AppImage 覆盖升级请保留原文件路径，使登录启动项继续有效。
- **Linux DEB**　先以自己的用户身份运行界面内的「清理桌面版」，也可以运行 `sun-panel-desktop --cleanup`。需要完整删除用户数据时添加 `--purge-data`。再通过包管理器卸载 `sun-panel-desktop`。每个使用该软件的账号独立决定是否清理用户数据。

