# 本地打包和 GitHub 发布

## 两个仓库怎么提交

| GitHub 仓库 | 提交内容 | 产物 |
| --- | --- | --- |
| `hslr-s/sun-panel` | 后端源码、`build_cross_platform.sh`、后端发行工作流和 `.github/workflows/package-desktop.yml` | 后端压缩包、`SHA256SUMS`，以及主项目调用打包后的 Actions Artifacts |
| `hslr-s/sun-panel-desktop` | 桌面壳源码、打包脚本、安装模板、`build-shell.yml` 和 `package-release.yml` | 可复用的壳二进制，以及可选的用户安装包草稿 Release |

壳源码独立提交到桌面仓库。主项目提交调用工作流，引用桌面仓库的打包流程。安装包里会包含壳、后端和 Web 资源。版本库里无需提交安装包、壳二进制或后端压缩包。

## 1. 在本地打包

`go run .` 用于启动调试。安装包由 `go run ./cmd/package` 生成，默认放在桌面仓库的 `dist/packages/`。当前工作区本地构建的文件包含 macOS 两种架构、Windows 两种架构和 Linux 两种架构。桌面仓库的 `dist/` 由 Git 忽略，新克隆后要重新生成或从 Actions 下载。

以下是在 Apple Silicon Mac 上构建 `v0.1.0` 桌面壳，并组装当前 `dev/2.0.3` 基线 `v2.0.3-beta.1` 后端的完整示例。两个路径对应本机当前检出的工作目录，换机器时改成你的路径。

```bash
DESKTOP_DIR=/Users/sunjingliang/my_code/sun-panel_group/sun-panel-desktop
SERVER_DIR=/Users/sunjingliang/my_code/sun-panel-app/sun-panel
DESKTOP_VERSION=v0.1.0
SERVER_VERSION=v2.0.3-beta.1
TARGET_OS=darwin
TARGET_ARCH=arm64

# 1. 编译和打包后端。第一次需要 Go、Node.js 18、pnpm 9、tar、zip 和 shasum。
cd "$SERVER_DIR"
bash ./build_cross_platform.sh -r
# 使用已经发布的后端时，可跳过上一步，下载对应压缩包和 SHA256SUMS 到 release/。

# 2. 编译壳并生成壳校验文件。需要 Go 1.27.3 或更新版本。
cd "$DESKTOP_DIR"
bash ./scripts/build-shell.sh "$DESKTOP_VERSION" "$TARGET_OS" "$TARGET_ARCH"

# 3. 将两组输入放到临时目录。不要先解压后端压缩包。
ASSETS_DIR=$(mktemp -d)
SHELL_FILE="sun-panel-desktop_${DESKTOP_VERSION}_${TARGET_OS}_${TARGET_ARCH}"
if [ "$TARGET_OS" = windows ]; then SHELL_FILE="$SHELL_FILE.exe"; fi
cp "dist/shell/$SHELL_FILE" "dist/shell/$SHELL_FILE.sha256" "$ASSETS_DIR/"
base="$SERVER_DIR/release/sun-panel_${SERVER_VERSION}_${TARGET_OS}_${TARGET_ARCH}"
ext=tar.gz
if [[ $TARGET_OS == windows ]]; then ext=zip; fi
if [[ ! -f "$base.$ext" ]]; then
  if [[ $ext == zip ]]; then ext=tar.gz; else ext=zip; fi
fi
cp "$base.$ext" \
   "$SERVER_DIR/release/SHA256SUMS" "$ASSETS_DIR/"

# 4. 校验并组装安装包。需要 Go 1.27.3 或更新版本，以及目标格式的打包工具。
go run ./cmd/package --assets "$ASSETS_DIR" \
  --desktop-version "$DESKTOP_VERSION" --server-version "$SERVER_VERSION" \
  --os "$TARGET_OS" --arch "$TARGET_ARCH"

open dist/packages
```

### 每条命令做什么

| 命令 | 输入和输出 |
| --- | --- |
| `cd "$SERVER_DIR"` | 进入包含 `build_cross_platform.sh` 和 `service/` 的 Sun-Panel 主项目。 |
| `bash ./build_cross_platform.sh -r` | 构建后端自带的 Web 页面、编译后端并打包。选项 `-r` 执行完整跨平台构建，产物放入主项目 `release/`。这一步可以提前执行一次，多个安装包共用它的产物。 |
| `cd "$DESKTOP_DIR"` | 进入桌面仓库。后续 Go 组装命令从当前目录读取 `packaging/` 中的平台模板和 `assets/` 中的图标。 |
| `bash ./scripts/build-shell.sh 版本 系统 架构` | 只编译桌面壳。生成一个目标平台二进制和一个同名 `.sha256` 文件，放入 `dist/shell/`。已经有对应壳产物时，直接使用它即可。 |
| `ASSETS_DIR=$(mktemp -d)` | 创建输入文件的临时目录，并将目录路径保存到变量。 |
| 两条 `cp` | 第一条复制壳二进制及其 `.sha256`。第二条复制后端压缩包和后端校验清单 `SHA256SUMS`。组装命令从同一目录读取这四个文件。 |
| `go run ./cmd/package ...` | 编译并运行 Go 组装命令。它验证两个输入的 SHA-256、平台架构和后端协议版本，解压后端压缩包，把壳、后端及静态文件组装成安装包。壳和后端沿用前两步的二进制。 |
| `open dist/packages` | macOS 上用 Finder 打开输出目录。Linux 或 Windows 可直接在文件管理器打开桌面仓库的 `dist/packages/`。 |

### Go 组装参数

| 参数 | 用途 |
| --- | --- |
| `--assets` | 四个输入文件所在的目录。后端保持压缩包原样。 |
| `--desktop-version`、`--server-version` | 分别指定壳版本和后端版本，用于查找输入文件并标记安装包名称。填写如 `v0.1.0` 和 `v2.0.3-beta.1`。壳 Release 的 `shell-` 前缀只用于 Git 标签。 |
| `--os`、`--arch` | 目标系统用 `windows`、`darwin` 或 `linux`；目标 CPU 用 `amd64` 或 `arm64`。两份输入必须匹配同一目标。 |
| `--output` | 可选的输出目录，默认 `dist/packages/`。例如加上 `--output dist/test-packages` 可以把本次测试包写到单独的目录。 |
| `--linux-format` | Linux 上用 `deb`、`appimage` 或 `both`，默认 `both`。 |
| `--appimagetool`、`--appimage-runtime` | 构建 AppImage 使用的工具和目标架构 runtime 路径。前者默认从 PATH 找 `appimagetool`，后者也能通过 `APPIMAGETOOL_RUNTIME_FILE` 提供。 |

运行 `go run ./cmd/package --help` 可以直接查看参数。组装程序使用 Go 标准库，整套桌面打包流程无需 Python。平台工具仍负责生成最终安装包。

Windows 优先选 ZIP，Linux 和 macOS 优先选 tar.gz。缺少首选格式时可用另一种格式，也支持 cloud 模式生成的单文件 ZIP（内含同名 tar.gz）。校验清单必须匹配外层文件。

本地后端版本来自主项目 `service/assets/version`，上例的 `SERVER_VERSION` 应与新生成的压缩包名中的版本一致。使用包含目标架构后端二进制及 `web/index.html` 的官方后端压缩包，并提供匹配的 `SHA256SUMS`。

| 目标 | 组装机器与工具 |
| --- | --- |
| macOS APP ZIP / DMG | macOS 上使用系统提供的 `sips`、`codesign`、`ditto`、`hdiutil`。Intel Mac 目标使用 `darwin/amd64`。 |
| Windows EXE | 安装 NSIS，确认 `makensis` 在 PATH。设置 `TARGET_OS=windows`、`TARGET_ARCH=amd64` 或 `arm64`，执行相同的构建和组装命令。 |
| Linux DEB | Linux 上安装 `dpkg-deb`。设置 `TARGET_OS=linux`，给 `go run ./cmd/package` 增加 `--linux-format deb`。 |
| Linux AppImage | Linux 上安装 `file`、`desktop-file-utils`、`squashfs-tools`。运行 `bash scripts/fetch-appimage-tools.sh "$ASSETS_DIR/appimage-tools" "$TARGET_ARCH"`，给 `go run ./cmd/package` 增加 `--linux-format appimage --appimagetool "$ASSETS_DIR/appimage-tools/appimagetool" --appimage-runtime "$ASSETS_DIR/appimage-tools/runtime"`。同时构建 DEB 和 AppImage 时使用 `--linux-format both`。 |

## 2. 在 GitHub Actions 打包

1. 把桌面源码和工作流推到 Desktop 仓库。打开 **Actions → Build desktop shell → Run workflow**，选择构建分支，填写未使用的版本（如 `v0.1.3`）。也可以推送同版本的壳标签 `shell-v0.1.3` 自动触发。构建成功后，在 Desktop 仓库的 **Releases** 中找到同名草稿，核对六份壳二进制及各自的 SHA-256 文件，再点击 **Publish release**。手动运行使用所选分支在触发时的提交，无需提前推送标签，也无需额外配置 Token。
2. 把主项目工作流同步到实际运行后端发行任务的仓库，并配置 `CROSS_REPO_TOKEN`。它需要有权在 GitHub 发行仓库 `hslr-s/sun-panel` 创建草稿并上传附件。
3. 推送主项目后端标签，例如 `git push origin v2.0.3-beta.2`。**v2-build-binary-release** 构建后端压缩包和校验清单，将产物上传到主项目同版本的 Release 草稿，再调用桌面组装。
4. 组装按版本号选取最高的已公开正式 `shell-vX.Y.Z` 版本，六个目标共用同一壳版本。后端压缩包和 `SHA256SUMS` 来自本次运行的 `v2-release-packages` Artifact。组装成功后用草稿 Release ID 追加桌面安装包及独立的 `SHA256SUMS-desktop`。
5. 等主项目的 **Attach desktop installers** 作业成功，在同一份草稿里检查后端附件和桌面安装包，确认无误后点击 **Publish release**。

建议先发布桌面壳，再推后端发版标签。缺少所选壳的架构文件或对应校验文件时，组装会失败，主项目草稿仍可用于重试。追加附件时会跳过已有且 SHA-256 相同的文件。发现同名不同内容或草稿中已有另一批壳版本的安装包时，工作流会停止并保留已有附件。请在桌面组装成功后再发布主项目草稿。

### 手动重建已发布版本

主项目的 **Rebuild desktop installers from a published backend** 和桌面仓库的 **Assemble Sun-Panel Desktop installers** 都支持手动运行。填写已发布的后端标签，壳版本可以留空以使用最高正式版本，也可以显式指定。安装包从该次运行的 **Artifacts** 下载。


### 本地构建后端，通过 Release 组装桌面包

1. 在 Sun-Panel 主项目运行 `bash ./build_cross_platform.sh -r`。把 `release/` 下同一版本的 Windows、macOS、Linux 的 amd64 和 arm64 共六个压缩包，以及这次构建的 `SHA256SUMS`，上传到 `hslr-s/sun-panel` 对应版本的 Release。每个压缩包包含后端可执行文件和 `web/` 静态资源。
2. 读取草稿时，在 Desktop 仓库的 **Settings → Secrets and variables → Actions** 添加 `CROSS_REPO_TOKEN`。令牌账号需要对 `hslr-s/sun-panel` 有写入权限。公开的正式 Release 可以直接读取。
3. 在 Desktop 仓库打开 **Actions → Assemble Sun-Panel Desktop installers → Run workflow**，填写与附件一致的 `server_version`。`desktop_version` 留空时使用版本号最高的已发布稳定壳版本，也可填写 `0.1.4` 或 `v0.1.4` 指定已发布版本。
4. 勾选 `upload_to_backend_release` 后，工作流使用 `CROSS_REPO_TOKEN` 将安装包和校验清单直接追加到后端 Release，支持草稿和允许修改附件的已发布 Release。GitHub 的不可变 Release 禁止追加附件。未勾选时，从 Actions Artifacts 下载产物。
