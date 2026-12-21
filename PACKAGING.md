# 本地打包和 GitHub 发布

## 两个仓库怎么提交

| GitHub 仓库 | 提交内容 | 产物 |
| --- | --- | --- |
| `hslr-s/sun-panel` | 后端源码、`build_cross_platform.sh`、后端发行工作流和 `.github/workflows/package-desktop.yml` | 后端 ZIP、`SHA256SUMS`，以及主项目调用打包后的 Actions Artifacts |
| `hslr-s/sun-panel-desktop` | 桌面壳源码、打包脚本、安装模板、`build-shell.yml` 和 `package-release.yml` | 可复用的壳二进制，以及可选的用户安装包草稿 Release |

壳源码独立提交到桌面仓库。主项目提交调用工作流，引用桌面仓库的打包流程。安装包里会包含壳、后端和 Web 资源。版本库里无需提交安装包、壳二进制或后端 ZIP。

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

# 1. 编译和打包后端。第一次需要 Go、Node.js 18、pnpm 9、zip 和 shasum。
cd "$SERVER_DIR"
bash ./build_cross_platform.sh -r
# 使用已经发布的后端时，可跳过上一步，下载对应 ZIP 和 SHA256SUMS 到 release/。

# 2. 编译壳并生成壳校验文件。需要 Go 1.27.3 或更新版本。
cd "$DESKTOP_DIR"
bash ./scripts/build-shell.sh "$DESKTOP_VERSION" "$TARGET_OS" "$TARGET_ARCH"

# 3. 将两组输入放到临时目录。不要先解压后端 ZIP。
ASSETS_DIR=$(mktemp -d)
SHELL_FILE="sun-panel-desktop_${DESKTOP_VERSION}_${TARGET_OS}_${TARGET_ARCH}"
if [ "$TARGET_OS" = windows ]; then SHELL_FILE="$SHELL_FILE.exe"; fi
cp "dist/shell/$SHELL_FILE" "dist/shell/$SHELL_FILE.sha256" "$ASSETS_DIR/"
cp "$SERVER_DIR/release/sun-panel_${SERVER_VERSION}_${TARGET_OS}_${TARGET_ARCH}.zip" \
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
| 两条 `cp` | 第一条复制壳二进制及其 `.sha256`。第二条复制后端 ZIP 和后端校验清单 `SHA256SUMS`。组装命令从同一目录读取这四个文件。 |
| `go run ./cmd/package ...` | 编译并运行 Go 组装命令。它验证两个输入的 SHA-256、平台架构和后端协议版本，解压后端 ZIP，把壳、后端及静态文件组装成安装包。壳和后端沿用前两步的二进制。 |
| `open dist/packages` | macOS 上用 Finder 打开输出目录。Linux 或 Windows 可直接在文件管理器打开桌面仓库的 `dist/packages/`。 |

### Go 组装参数

| 参数 | 用途 |
| --- | --- |
| `--assets` | 四个输入文件所在的目录。后端保持 ZIP 原样。 |
| `--desktop-version`、`--server-version` | 分别指定壳版本和后端版本，用于查找输入文件并标记安装包名称。填写如 `v0.1.0` 和 `v2.0.3-beta.1`。壳 Release 的 `shell-` 前缀只用于 Git 标签。 |
| `--os`、`--arch` | 目标系统用 `windows`、`darwin` 或 `linux`；目标 CPU 用 `amd64` 或 `arm64`。两份输入必须匹配同一目标。 |
| `--output` | 可选的输出目录，默认 `dist/packages/`。例如加上 `--output dist/test-packages` 可以把本次测试包写到单独的目录。 |
| `--linux-format` | Linux 上用 `deb`、`appimage` 或 `both`，默认 `both`。 |
| `--appimagetool`、`--appimage-runtime` | 构建 AppImage 使用的工具和目标架构 runtime 路径。前者默认从 PATH 找 `appimagetool`，后者也能通过 `APPIMAGETOOL_RUNTIME_FILE` 提供。 |

运行 `go run ./cmd/package --help` 可以直接查看参数。组装程序使用 Go 标准库，整套桌面打包流程无需 Python。平台工具仍负责生成最终安装包。

本地后端版本来自主项目 `service/assets/version`，上例的 `SERVER_VERSION` 应与新生成的 ZIP 名中的版本一致。旧 ZIP 即使同名，也需要包含 `desktop-protocol`（内容为 `1`）、后端二进制、`web/index.html`，并匹配 `SHA256SUMS`。缺少协议标记的旧包请用更新后的主项目代码重新构建。

| 目标 | 组装机器与工具 |
| --- | --- |
| macOS APP ZIP / DMG | macOS 上使用系统提供的 `sips`、`codesign`、`ditto`、`hdiutil`。Intel Mac 目标使用 `darwin/amd64`。 |
| Windows EXE | 安装 NSIS，确认 `makensis` 在 PATH。设置 `TARGET_OS=windows`、`TARGET_ARCH=amd64` 或 `arm64`，执行相同的构建和组装命令。 |
| Linux DEB | Linux 上安装 `dpkg-deb`。设置 `TARGET_OS=linux`，给 `go run ./cmd/package` 增加 `--linux-format deb`。 |
| Linux AppImage | Linux 上安装 `file`、`desktop-file-utils`、`squashfs-tools`。运行 `bash scripts/fetch-appimage-tools.sh "$ASSETS_DIR/appimage-tools" "$TARGET_ARCH"`，给 `go run ./cmd/package` 增加 `--linux-format appimage --appimagetool "$ASSETS_DIR/appimage-tools/appimagetool" --appimage-runtime "$ASSETS_DIR/appimage-tools/runtime"`。同时构建 DEB 和 AppImage 时使用 `--linux-format both`。 |

## 2. 在 GitHub Actions 打包

### 首次设置

1. 把桌面源码提交并推到 `hslr-s/sun-panel-desktop` 的 `main`。这个工作区里的桌面 Git 仓库当前尚未配置远程。推送桌面标签 `shell-v0.1.0` 后，桌面仓库的 **Build desktop shell** 会生成六个壳二进制及校验文件，上传至桌面仓库的同名 Release。
2. 把后端及发行改动提交到主项目。将 `.github/workflows/package-desktop.yml` 放到公开发行仓库 `hslr-s/sun-panel` 的 GitHub 默认分支。当前开发检出的 `origin` 是 CNB。仅提交到 CNB 不会保证 GitHub 的发行仓库存在此文件，请从现有镜像同步链路或直接在 GitHub 确认该文件已进入默认分支。
3. 在主项目 GitHub 仓库的 **Settings → Secrets and variables → Actions → Variables** 新增 `DESKTOP_SHELL_VERSION=v0.1.0`。它选择主项目自动打包所用的壳版本。
4. 用新版后端发行工作流生成后端 ZIP 和 `SHA256SUMS`。确认这些附件均已上传，再发布 `hslr-s/sun-panel` 上的服务器草稿 Release。当前后端工作流先创建草稿，点击 **Publish release** 后才会触发桌面打包。

### 桌面仓库首次推送命令

在 GitHub 创建空的桌面仓库，并在本地检查和提交桌面源码后，进入桌面仓库执行以下命令。已配置正确 `origin` 时跳过第二条。

```bash
git remote -v
git remote add origin https://github.com/hslr-s/sun-panel-desktop.git
git push -u origin main
git tag shell-v0.1.0
git push origin shell-v0.1.0
```

- `git remote -v` 显示当前仓库推送和拉取的地址。
- `git remote add origin ...` 将本地独立桌面仓库关联到 GitHub 上的桌面仓库。
- `git push -u origin main` 上传桌面源码和两个工作流，并为本地 `main` 设置跟踪分支。组装工作流需要先出现在远程 `main`。
- `git tag shell-v0.1.0` 给当前已提交的壳代码标版本。确认当前提交就是要构建的版本再打标签。
- `git push origin shell-v0.1.0` 推送标签，触发 GitHub 编译和发布六个壳产物。标签推送后要等 **Build desktop shell** 成功，再运行组装。

### 从主项目打包和取包

- 自动打包由主项目公开发布的 `v2.*` Release 触发。**Package Sun-Panel Desktop** 读取此次发布的后端标签和 `DESKTOP_SHELL_VERSION`，调用桌面仓库的组装工作流。组装作业为六个目标下载已发布的两份输入，用 `go run -mod=readonly ./cmd/package` 生成安装包。下次仅更新后端时，沿用现有壳 Release。
- 手动重跑进入主项目 **Actions → Package Sun-Panel Desktop → Run workflow**，输入已公开发布的 `server_version`。可填写 `desktop_version` 覆盖默认值。也可在桌面仓库直接运行 **Assemble Sun-Panel Desktop installers** 并填写两个版本。
- 默认在触发运行的仓库的 **Actions → 对应运行 → Artifacts** 下载 `installers-系统-架构`。从主项目触发就到主项目的运行页找。
- 要把安装包发到桌面仓库的 Releases，在主项目配置能写入 `hslr-s/sun-panel-desktop` Releases 的 `DESKTOP_RELEASE_TOKEN`。主项目手动运行时选 `publish`，或设置主项目变量 `DESKTOP_DRAFT_RELEASE=true` 启用随发布自动生成草稿。审核后再公开桌面 Release。如果是从桌面仓库直接手动运行，则把令牌配置到桌面仓库。
- 如果工作流改为私有仓库，请先按 GitHub 的跨仓库访问规则配置工作流共享及私有仓库读取权限。当前示例使用可公开下载的壳和后端 Release。 [GitHub 可复用工作流](https://docs.github.com/en/actions/how-tos/reuse-automations/reuse-workflows)

### Actions 里的命令和产物

| 位置 | 步骤 | 作用 |
| --- | --- | --- |
| 桌面仓库 `build-shell.yml` | `bash scripts/build-shell.sh <壳版本> <系统> <架构>` | 每个矩阵作业编译一个目标壳。六个作业完成后，`gh release create` 把壳文件和各自的校验文件发到 `shell-v...`。 |
| 主项目 `package-desktop.yml` | `uses: hslr-s/sun-panel-desktop/.github/workflows/package-release.yml@main` | 运行桌面仓库里的组装流程，把主项目刚发布的后端版本和配置的壳版本作为输入。 |
| 桌面仓库 `package-release.yml` | 两条 `gh release download` | 从桌面 Release 下载当前目标的壳及其校验文件，从主项目 Release 下载同一目标的后端 ZIP 及 `SHA256SUMS`。 |
| 桌面仓库 `package-release.yml` | `go run -mod=readonly ./cmd/package ...` | 使用仓库声明的 Go 模块版本运行组装命令。Go 命令验证输入并调用平台工具，安装包先输出到该作业的 `dist/packages/`。 |
| 桌面仓库 `package-release.yml` | `actions/upload-artifact` | 将每个矩阵作业的安装包保存到触发方的 Actions 运行页。开启 `publish` 时，后续作业会汇总六组产物并创建桌面仓库草稿 Release。 |
