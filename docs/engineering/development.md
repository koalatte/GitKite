# 开发、构建与 Git 流程

[项目入口](../../README.md) · [协作规则](../../AGENTS.md) · [上下文](../../CONTEXT.md)

## 本地流水

使用 `main` 作为默认分支。首次提交前先查看 `git status --short`，按实际开发内容选择文件。后续从最新主干创建短期分支，例如 `feat/graph-lanes`、`fix/pick-order` 和 `docs/workbench`。一次提交聚焦一个可回退的行为，修改说明包含界面影响与测试结果。

在仓库根目录使用 Go 和 Git。构建工具只使用 Go 标准库，GNU Make 提供可选快捷命令。当前桌面应用的验收平台为 Windows。[构建工具](../../tools/build) · [Makefile](../../Makefile)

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

`verify` 和 `release` 在 Git 工作树中执行同一流程，默认版本为 `dev`。完整检查通过后，工具构建发布版，核对 `-version` 和 `-summary .` 的输出。提交数量以当前检出的仓库中 Git 可读的提交数为准，最多 500 条。CI 普通检出只有一层历史，分支和合并场景由 Go 测试在临时仓库中构造。验证成功后生成同名的 `.sha256` 文件，下一次构建会清理旧校验文件。

如果 `go mod tidy -diff` 报告差异，先核对相关导入和工具链版本。确认依赖变动符合任务后运行 `go mod tidy`，检查 `go.mod` 和 `go.sum` 的改动，再重新验证。

## 构建与运行

`make run` 先构建再打开主页。`make run REPO=.` 打开当前仓库。指定其他目录可用 `make run REPO="D:/path with spaces/repo"` 或 `go run ./cmd/gitkite "D:/path with spaces/repo"`。命令行 `-summary` 省略路径时使用当前目录。

构建工具按宿主平台生成 `bin/gitkite.exe`（Windows）或 `bin/gitkite`（其他平台）。Windows 开发版和发布版都使用图形子系统，构建后自动校验 EXE 头。发布版去除调试信息。只编译发布版时用 `go run ./tools/build build -release -version 0.1.0-dev`。开发版和发布版共用输出路径。

## 托管流水

推送、Pull Request 和手动触发都在 Windows runner 上运行 `go run ./tools/build verify -ci`。`-ci` 从 GitHub Actions 环境变量读取版本信息。工具链由 `go.mod` 指定。同一 PR 有新提交时取消旧的 PR 检查。工作流使用内容读取权限，上传包含 EXE 和校验文件的 `gitkite-windows-amd64` 构建产物。[GitHub Actions 配置](../../.github/workflows/ci.yml)

首次推送到启用 Actions 的 GitHub 仓库后，在 Actions 中查看 `GitKite Windows` 的 `verify` 结果。需要强制合并检查时，可在 GitHub 的 main 分支规则中选用该检查。

合并前确认检查通过，UI 改动附截图和缩放比例，Git 写操作附临时仓库复现步骤。[任务模板](../../.github/ISSUE_TEMPLATE/task.md) · [PR 模板](../../.github/pull_request_template.md)

## 发布核对

1. 在已通过验证的 main 提交上创建并推送 `v主.次.补丁` 标签。CI 检查该提交是否在 `origin/main` 历史中，并将例如 `v0.1.0` 的版本写成 `0.1.0`。其他构建使用 `git-<10 位提交号>`。
2. 从对应标签的 Actions 运行中下载产物，解压后在该目录运行下方命令，核对版本和哈希。
3. 由维护者在 GitHub Releases 选择同一标签，附上验证过的 EXE、校验文件和变更说明后发布。

~~~powershell
./gitkite.exe -version | Out-String
$expected = (Get-Content -LiteralPath ./gitkite.exe.sha256 -Raw).Split(' ')[0]
if ((Get-FileHash -LiteralPath ./gitkite.exe -Algorithm SHA256).Hash -ne $expected) {
    throw 'SHA-256 mismatch'
}
~~~
