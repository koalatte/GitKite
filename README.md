# GitKite

[产品需求](docs/product/PRD.md) · [任务进度](docs/planning/tasks.md) · [版本路线](docs/planning/roadmap.md) · [文档索引](docs/README.md)

Go + Viva + 系统 Git 的轻量桌面客户端，优先支持 Windows。当前有两个入口。

- **原生程序**读取本地仓库所有引用的提交历史，默认时间优先，右键表头可切换拓扑优先，每批 500 条，滚动、定位和搜索时自动续读。点击标题栏标签切换项目，单击左栏引用定位提交。Ctrl+F 查找提交，Ctrl+Shift+F 搜索变更文件和增删内容，F5 刷新。拖动表头分隔线调整列宽。快捷栏支持预览后执行拉取、推送、新建分支、贮藏与弹出。
- **[交互原型](docs/workbench.html)** 用浏览器直接打开。用示例数据试用侧栏、提交图、差异、模拟暂存和 Cherry-pick。刷新页面还原。

从 [Releases](https://github.com/koalatte/GitKite/releases/latest) 下载对应系统和处理器的安装包。Windows 运行 `-setup.exe`，macOS 打开 `.dmg` 并将 GitKite 拖入「应用程序」，Linux 使用包管理器安装 `.deb` 或 `.rpm`。三端均提供 x64 和 ARM64 版本，运行需要系统 Git。Windows 安装程序未签名，macOS 应用使用临时签名，尚未公证。

## 在 Windows 上运行

准备 Go 1.26.x 和 Git，在项目根目录执行下列命令。项目的 go.mod 声明了工具链版本。首次编译会读取 Go 模块缓存并下载缺少的依赖。

~~~sh
go run ./tools/build check
go run ./tools/build build
./bin/gitkite.exe
~~~

双击 `bin/gitkite.exe` 恢复上次使用的仓库；首次运行或无有效历史记录时进入主页。主页可打开本地仓库、按 Ctrl+O 选择目录、拖入仓库或点击最近记录。打开普通文件夹可确认初始化，克隆时可指定新目录或空目录。标题栏右侧的「设置」可切换简体中文与 English，并控制联网加载作者头像。每条路径旁的 × 可单独移除记录。右键历史表头可设置可见列，点击右侧放大镜可搜索提交。单栏和双栏对比都能查看全文或改动附近的上下文，通过缩略图和上下箭头定位。

点击工具栏「提交」或历史顶部「待提交」查看工作区，暂存文件，填写摘要并预览确认。空仓库点击「创建首次提交」。[原生工作区与提交](docs/product/workbench.md#原生工作区与提交)

传入路径可直接打开指定仓库，例如 `./bin/gitkite.exe "D:/path/to/repo"`。在 PowerShell 中使用 `./bin/gitkite.exe -summary . | Out-String` 和 `./bin/gitkite.exe -version | Out-String` 查看摘要与版本。运行 `go run ./tools/build release -version 0.1.0-dev` 会检查代码，在同一位置生成发布版，验证后写入 SHA-256 校验文件。

如果已安装 GNU Make，可以执行 `make check`、`make build` 和 `make run REPO="D:/path/to/repo"`。`make release VERSION=0.1.0-dev` 会先检查再生成发布版。详见 [Makefile](Makefile)。

## 目录

| 路径 | 用途 |
| --- | --- |
| `cmd/gitkite` | 入口、命令行参数和构建版本 |
| `internal/history` | 调用本机 Git 并解析 NUL 分隔记录 |
| `internal/graph` | 按有序父节点分配轨道，生成每行绘制数据 |
| `internal/workbench` | Viva 原生窗口、提交列表与路径绘制 |
| `tools/build` | 本地与 CI 共用的 Go 检查、构建和验证工具 |
| `.github/workflows/ci.yml` | Windows、macOS、Linux 三端验证与打包，下载入口见 [Actions](https://github.com/koalatte/GitKite/actions) |
| `docs` | 设计、原型、技术决策和验收 |

[开发上下文](CONTEXT.md) · [协作约定](AGENTS.md) · [Git 流程](docs/engineering/development.md)
