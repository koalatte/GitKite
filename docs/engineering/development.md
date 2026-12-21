# 开发、构建与 Git 流程

[项目入口](../../README.md) · [协作规则](../../AGENTS.md) · [上下文](../../CONTEXT.md)

## Git 提交规范

使用 `main` 作为默认分支。从最新主干创建短期分支，例如 `feat/graph-lanes`、`fix/pick-order` 和 `docs/workbench`。提交前用 `git status --short` 查看工作区，按改动选择文件，再用 `git diff --cached` 核对暂存内容。

### 提交信息格式

- 标题写成 `类型: 中文摘要`。类型使用小写英文，半角冒号后空一格。摘要以动词开头，写清改动对象和结果，末尾省略句号。
- 标题与正文之间空一行。正文每条以 `- ` 开头，以中文句号结尾。每条补充一个具体变化、触发条件或用户能看到的结果。
- 涉及界面时说明操作和显示效果。验证结果可写在正文末条或关联 PR 中，注明实际执行的测试和结果。

### 类型选择

一次提交聚焦一个可独立回退的改动，按主要目的选择一个类型。功能或修复附带的测试、文档可一起提交。独立的改动分开提交。

| 类型 | 适用场景 | 标题示例 |
| --- | --- | --- |
| `feat` | 新增功能或交互 | `feat: 在状态栏显示提交总数和已展示数量` |
| `fix` | 修复已有功能的错误 | `fix: 修复跨页定位 HEAD 失败的问题` |
| `perf` | 提升性能或降低资源占用 | `perf: 复用已测量的提交标题宽度` |
| `refactor` | 保持外部行为的代码重构 | `refactor: 提取提交图的轨道布局逻辑` |
| `docs` | 更新文档 | `docs: 补充 Git 提交规范和示例` |
| `test` | 新增或调整测试 | `test: 覆盖切换仓库时取消历史续读的场景` |
| `style` | 调整代码格式、缩进或空白 | `style: 统一构建脚本的缩进` |
| `build` | 调整构建工具、依赖或打包流程 | `build: 更新 Go 工具链版本` |
| `ci` | 调整持续集成或发布流水线 | `ci: 增加 Windows 发布产物校验` |
| `chore` | 日常仓库维护 | `chore: 更新本地构建产物的忽略规则` |
| `revert` | 回退已有提交，正文注明原提交 ID 和原因 | `revert: 回退快捷栏布局调整` |

### 完整示例

```text
feat: 支持多项目标签、双向滚动和变更文件视图切换

- 扩展右键菜单，支持与 HEAD 比较、跳转父子提交和复制文件路径。
- 切换项目时保留选择、滚动位置和差异预览。
```

```text
fix: 修复跨页定位 HEAD 失败的问题

- 当 HEAD 位于首批 500 条提交之外时，自动续读到目标所在页。
- 按完整提交 ID 选中目标行，并同步更新右侧详情。
```

## 本地流水

在仓库根目录使用 Go 和 Git。构建工具使用 Go 标准库及 Viva 的应用打包工具，GNU Make 提供可选快捷命令。Windows 可执行文件和 macOS 应用包图标均由珊瑚风筝 PNG 生成。当前桌面应用的交互验收平台为 Windows。[构建工具](../../tools/build) · [Makefile](../../Makefile)

| 步骤 | Go 命令 | GNU Make |
| --- | --- | --- |
| 整理代码 | `go fmt ./...` | `make fmt` |
| 静态检查 | `go vet -mod=readonly ./...` | `make vet` |
| 运行测试 | `go test -mod=readonly -count=1 ./...` | `make test` |
| 完整检查 | `go run ./tools/build check` | `make check` |
| 开发构建 | `go run ./tools/build build` | `make build` 或 `make` |
| 复现 CI 验证 | `go run ./tools/build verify` | `make verify` |
| 指定发布版本并验证 | `go run ./tools/build release -version 0.1.0-dev` | `make release VERSION=0.1.0-dev` |

`check` 依次执行格式检查、模块校验、依赖文件差异检查、vet 和禁用结果缓存的测试，任一失败即终止。

开发构建默认使用 `dev`。本地 `build -release`、`verify` 和 `release` 优先使用 `-version` 或 Make 的 `VERSION`，省略时通过 `git describe` 读取最近的版本标签。构建工具从正式版和 Beta 标签提取版本号，主页按标签格式补上前缀 `v`。标签之后的提交在 `-version` 输出中附加提交数和短哈希，例如 `0.0.4-beta.1+3.g39805a12f5`，主页显示 `v0.0.4-beta.1`。没有匹配版本时使用 `0.0.0+g<短哈希>`。

`verify` 和 `release` 在 Git 工作树中执行同一流程。完整检查通过后，工具构建发布版，核对 `-version` 和 `-summary .` 的输出。提交数量以当前检出的仓库中 Git 可读的提交数为准，最多 500 条。CI 普通检出只有一层历史，分支和合并场景由 Go 测试在临时仓库中构造。验证成功后生成同名的 `.sha256` 文件，下一次构建会清理旧校验文件。

如果 `go mod tidy -diff` 报告差异，先核对相关导入和工具链版本。确认依赖变动符合任务后运行 `go mod tidy`，检查 `go.mod` 和 `go.sum` 的改动，再重新验证。

## 构建与运行

`make run` 先构建再打开主页。`make run REPO=.` 打开当前仓库。指定其他目录可用 `make run REPO="D:/path with spaces/repo"` 或 `go run ./cmd/gitkite "D:/path with spaces/repo"`。命令行 `-summary` 省略路径时使用当前目录。

构建工具按宿主平台生成 `bin/gitkite.exe`（Windows）或 `bin/gitkite`（其他平台）。Windows 开发版和发布版都使用图形子系统，构建后自动校验 EXE 头。发布版去除调试信息。只编译发布版时用 `go run ./tools/build build -release -version 0.1.0-dev`。开发版和发布版共用输出路径。

## 托管流水

推送、Pull Request 和手动触发都在以下 6 个原生 runner 上分别运行 `go run ./tools/build verify -ci`，随后读取 [viva.toml](../../viva.toml)。DMG、NSIS 和 DEB 由 `viva package --program` 生成。RPM 使用 `go run ./tools/build rpm -version V` 调用 Viva 的 `rpmpkg`，为 GitKite 单独声明 Git 依赖。`-ci` 从 GitHub Actions 环境变量读取版本信息，发布标签使用 `vX.Y.Z` 或 `vX.Y.Z-beta.N`，其他构建的安装包版本字段使用占位数字 `0.0.0`。工具链由 `go.mod` 指定。同一 PR 有新提交时取消旧的 PR 检查。构建任务使用内容读取权限，各平台独立上传安装包和同名 `.sha256` 文件，并在当前 runner 上执行冒烟验证（macOS 挂载校验签名、架构与 `-version`，Windows 静默安装校验 `-version`，Linux 用 `rpm` 检查依赖并比对包内程序并实际安装 `.deb` 校验 `-version`）。[GitHub Actions 配置](../../.github/workflows/ci.yml)

| 产物名 | 运行环境 | 生成的安装包（以版本 `V` 为例） |
| --- | --- | --- |
| `gitkite-darwin-arm64` | macOS 15（Apple Silicon） | `gitkite-V-darwin-arm64.dmg`（临时签名，未公证） |
| `gitkite-darwin-amd64` | macOS 15（Intel） | `gitkite-V-darwin-amd64.dmg`（临时签名，未公证） |
| `gitkite-windows-amd64` | Windows x64 | `gitkite-V-windows-amd64-setup.exe`（NSIS，未签名） |
| `gitkite-windows-arm64` | Windows 11 ARM64 | `gitkite-V-windows-arm64-setup.exe`（NSIS，未签名） |
| `gitkite-linux-amd64` | Ubuntu 24.04 x64 | `gitkite_V_amd64.deb`、`gitkite-V-1.x86_64.rpm` |
| `gitkite-linux-arm64` | Ubuntu 24.04 ARM64 | `gitkite_V_arm64.deb`、`gitkite-V-1.aarch64.rpm` |

在 [GitKite Desktop](https://github.com/koalatte/GitKite/actions/workflows/ci.yml) 选择对应提交，在 Artifacts 中下载。运行客户端需要系统 Git。Linux 桌面依赖见工作流的 `Install Linux desktop libraries` 步骤（打包产物本身也已声明依赖）。

合并前确认检查通过，UI 改动附截图和缩放比例，Git 写操作附临时仓库复现步骤。[任务模板](../../.github/ISSUE_TEMPLATE/task.md) · [PR 模板](../../.github/pull_request_template.md)

## 发布核对

1. 在已通过验证的 main 提交上创建并推送正式版标签 `v主.次.补丁` 或预发布标签 `v主.次.补丁-beta.N`（N 从 1 开始）。CI 检查提交是否在 `origin/main` 历史中。程序版本去掉前缀 v，例如 `0.0.4-beta.1`。DEB 和 RPM 包内使用 `0.0.4~beta.1`，便于升级到正式版。其他构建的二进制版本使用 `git-<10 位提交号>`。
2. 六个架构的验证与打包任务全部通过后，发布任务使用 `contents: write`，逐一校验 8 个安装包的 `.sha256` 并汇总生成 `SHA256SUMS`，核对标签指向后创建草稿、上传 8 个安装包和 `SHA256SUMS` 并发布。Beta 版标记为预发布，Latest 指向稳定版。重跑时可继续上传未完成的草稿，已发布的版本会跳过。
3. 从 [Releases](https://github.com/koalatte/GitKite/releases) 下载对应平台的安装包和 `SHA256SUMS`，用 `grep 'darwin-arm64.dmg`（macOS Apple Silicon，Intel 改用 `darwin-amd64.dmg`）、`sha256sum -c --ignore-missing SHA256SUMS`（Linux）或 `Get-FileHash`（Windows）核对校验值。 SHA256SUMS | shasum -a 256 -c`（macOS）、`sha256sum -c --ignore-missing SHA256SUMS`（Linux）或 `Get-FileHash`（Windows）核对校验值。
4. 在仓库首页核对 Releases 入口、版本号以及 9 个上传文件（8 个安装包 + `SHA256SUMS`）。

~~~powershell
$expected = (Select-String -Path ./SHA256SUMS -Pattern 'gitkite-.*-windows-amd64-setup\.exe$').Line.Split(' ')[0]
if ((Get-FileHash ./gitkite-0.0.2-windows-amd64-setup.exe -Algorithm SHA256).Hash -ne $expected) {
    throw 'SHA-256 mismatch'
}
~~~
