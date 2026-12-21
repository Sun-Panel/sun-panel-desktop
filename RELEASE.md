# Sun-Panel Desktop 构建、发布与升级

## 仓库怎么分

建议保留两个仓库。本地并排放在 `sun-panel_group` 也方便联调。

| 仓库 | 职责 |
| --- | --- |
| Sun-Panel 主仓库 | 维护后端和 Web 前端。基于 `dev/2.0.3` 生成包含服务器二进制和 `web/` 的发行包。保留现有 Docker 和服务器发行流程。 |
| `sun-panel-desktop` | 维护 MyGo 壳、进程管理、用户级自启动、安装卸载及打包脚本。分别发布可复用的壳二进制和用户下载安装包。 |

桌面壳通过后端发行包和明确的运行约定接入。两个仓库分别打版本，后端发新版时可以复用已经发布的壳。壳代码、后端代码和安装包各自能追溯到对应版本。

## 首次发布前要准备

- **开发环境**　Go 1.27.3 已可用。构建依据 `go.mod` 和 `go.sum` 获取 MyGo 依赖。首次构建需要可访问 Go 模块代理或已准备依赖缓存。桌面壳和安装包组装只消费后端已构建的 `web/`。
- **后端发行约定**　补齐原生 `windows/arm64` 包，为六个目标发布 SHA-256 清单。后端发行包带 `desktop-protocol`，当前为 `1`。壳通过同一协议传递 Web 目录、读取监听地址并用 stdin 管道通知退出。桌面首次启动写入 `127.0.0.1`。停止时先请求优雅退出，超时再终止子进程。Windows ARM64 要实测启动、SQLite 和停止。
- **打包环境**　Windows EXE 用 NSIS，macOS APP/DMG 用 macOS runner 和 `hdiutil`，Linux DEB 用 `dpkg-deb`，AppImage 用对应架构的 AppImage 构建工具。Linux 原生界面需要 GTK 4.14 或更新版本，托盘需要支持 StatusNotifierItem 的面板。DEB 声明 GTK 依赖，AppImage 实测目标发行版的依赖和启动方式。首版暂缓签名和公证。 [MyGo 平台要求](https://mygo.run/docs) · [MyGo 打包文档](https://mygo.run/docs/distribution)
- **GitHub 发布权限**　创建桌面 GitHub 仓库，配置 Actions 和跨仓库发布凭据。主项目跨仓库调用组装工作流时，调用方的默认 `GITHUB_TOKEN` 不负责写入桌面仓库。使用仅授权目标仓库的 GitHub App 安装令牌，或范围等效的细粒度令牌。后端现有工作流先创建草稿 Release，建议在后端产物正式发布后启动组装，这样下载公开后端产物无需草稿读取权限。 [GitHub 可复用工作流](https://docs.github.com/en/actions/how-tos/reuse-automations/reuse-workflows) · [现有后端工作流](../../sun-panel-app/sun-panel/.github/workflows/build-binary-release-v2.yml)

## 从壳写完到用户下载安装

1. **发布壳二进制。** 在桌面仓库打壳版本标签，例如 `shell-v0.1.0`。壳构建工作流编译 Windows、macOS、Linux 各自的 amd64 和 arm64，上传六份二进制和 SHA-256 清单到桌面仓库的壳 Release。
2. **发布后端。** 主仓库发布指定后端版本，提供同样六个目标的服务器二进制、随包 Web 资源和校验清单。基线是 `dev/2.0.3`，组装以实际发布的后端标签为准。
3. **组装安装包。** 桌面仓库的 `package-release.yml` 同时支持 `workflow_dispatch` 和 `workflow_call`，输入 `desktop_version` 与 `server_version`。工作流下载两组固定版本的产物，校验 SHA-256 和实际二进制架构，再把壳、服务器、`web/`、图标和安装卸载入口装入各平台包。服务器和 Web 资源作为同一版本配对打包，保留独立文件。
4. **验证并发布。** 先上传 Actions Artifacts，验证各架构安装和启动，覆盖回环监听、浏览器打开、托盘、静默自启动、退出后无残留进程、保留数据覆盖安装、卸载及完全清理。然后把安装包和校验清单发布到桌面仓库面向用户的独立 Release。发布标签和包内清单记录两个版本，例如 `desktop-v0.1.0-server-v2.0.3`。
5. **安装和卸载。** 用户只下载一个安装包。程序文件和用户数据分离。覆盖安装前停止旧进程，并保留数据库、配置、上传及自定义资源。卸载移除程序、自启动和桌面入口，清理本程序的日志、缓存和旧更新版本，并提供用户数据保留选项。macOS APP 和 AppImage 提供卸载或清理入口。

## 下次怎么发

| 变化 | 发布流程 |
| --- | --- |
| 只有后端更新 | 主仓库发新版后端，调用组装工作流，传入现有壳版本和新后端版本，验证后发布新安装包。壳二进制直接复用。 |
| 只有桌面壳更新 | 桌面仓库先打新壳标签发布六份二进制，再用新壳和兼容的后端版本重新组装。 |
| 壳和后端同时更新 | 分别发布两组二进制，再用两个新版本组装。运行参数、数据格式或停止协议变化时，随组合验证兼容性。 |

**首版用户升级**通过下载新版安装包覆盖安装。覆盖安装只替换程序文件和随包后端资源，用户数据仍从原目录读取。涉及不可逆数据库迁移的版本，发布前验证从上一个版本直接升级，并确认数据备份与恢复流程。

**后续在线更新**由桌面壳独立更新后端。下载并校验发行来源及完整性，将新服务器与 `web/` 完整解压到用户数据目录下的版本子目录。停止旧进程，备份需要迁移的数据，切换到新版本并启动。健康检查通过后记录当前版本；失败则恢复上一组后端文件，并按迁移情况恢复数据。壳本身的版本保持独立，安装目录内保留随包后端供恢复。

## 从主仓库调用组装

后端正式发布后，主仓库可以增加以下作业。将 `@main` 和 `packaging_ref` 都固定到已审查的桌面仓库提交，可以复现所用的打包配置。首次用桌面仓库的手动触发进行联调，默认只生成 Actions Artifacts。配置 `DESKTOP_RELEASE_TOKEN` 并打开 `publish` 后生成待审核的安装包草稿 Release。

```yaml
jobs:
  assemble-desktop:
    uses: hslr-s/sun-panel-desktop/.github/workflows/package-release.yml@main
    with:
      desktop_version: v0.1.0
      server_version: v2.0.3
      packaging_ref: main
      publish: true
    secrets:
      DESKTOP_RELEASE_TOKEN: ${{ secrets.DESKTOP_RELEASE_TOKEN }}
```

主项目调用入口和完整命令见 [打包操作指南](PACKAGING.md)。
