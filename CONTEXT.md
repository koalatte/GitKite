# GitKite 开发上下文

[任务看板与接手规则](docs/planning/tasks.md) · [产品需求](docs/product/PRD.md) · [版本路线](docs/planning/roadmap.md) · [文档索引](docs/README.md)

## 当前可用

- Windows 原生入口由 Go、Viva v0.7.1、系统 Git 组成。无参数启动进入[主页](docs/product/workbench.md)，可选择文件夹、按 Ctrl+O、拖入目录或打开最近 5 个仓库。显式传入路径时直接打开仓库。`-summary` 默认查询当前目录。
- 仓库页顶栏显示当前分支或分离 HEAD 的短 ID。左栏可搜索、折叠本地分支、远端分支与标签。单击只定位已加载的提交，超出范围时保留当前选择并提示。窗口宽度低于 1080 逻辑像素时可从顶栏展开左栏。[导航规格](docs/specs/branch-navigation.md)
- 后台用 `git log --all --topo-order` 查询最多 500 条记录，超时 15 秒。切换仓库时取消过期请求。空仓库可刷新，读取失败可重试。中栏虚拟列表显示彩色提交图、摘要、引用、作者和本地时间。普通节点显示作者首字，合并节点为实心点。最多同时展示 10 条轨道，支持左右平移并跟随选择。
- 默认选中首条提交，右侧显示作者、完整 ID、父提交、引用和说明。`git show --numstat -z` 异步读取变更路径与增删统计，合并提交与第一父提交比较。变更文件按项目目录分层，默认展开，支持折叠和查看目录内变更文件数。历史和详情共用宽度低于 840 逻辑像素时详情移至下方。单击文件查看只读差异，Esc 恢复列表位置。二进制文件单独提示，文本预览上限 1 MiB。
- 交互示例在 [工作台](docs/workbench.html)。多选、从右键拣选、按块取回、贮藏、撤销和重做均使用页内模拟数据。协作服务入口是待接入状态，终端仅展示示例查询。
- [检查与构建](docs/engineering/development.md) 由 Go 标准库工具 `tools/build` 执行，GNU Make 提供快捷命令。Windows CI 运行 `go run ./tools/build verify -ci`。内存、响应时间与大型仓库容量是 [待测预算](docs/quality/performance.md)。
- 新标题栏将仓库切换、复制路径与返回主页收在仓库菜单中。工具栏支持 Ctrl+F 查找提交、定位 HEAD、F5 刷新和折叠两侧面板。拖动分隔线调整宽度。大型远端列表按目录折叠，文件树合并连续单目录。

## 验证与交接

GK-017、GK-008 在 Windows 开发版、106 DPI 下核对了主页 1120 × 740、AutoGPT 1600 × 900 工作台与双栏差异、600 × 740 上下布局。AutoGPT 抽样的 500 条提交有 114 轨，首屏 5 轨。无窗口测试覆盖搜索、刷新按完整 ID 恢复、切换仓库、连续切文件和 Esc 还原滚动偏移。下一项为 GK-009 历史续读。

Windows 开发版和发布版均校验图形子系统。已从 `bin` 目录无参数启动发布版并核对主页。Viva 无窗口测试覆盖目录选择、取消、重试、返回、最近记录、保存失败和拖放切换。已核对 100% 缩放下 1120 × 740、600 × 560、1440 × 840 的主页。系统目录选择器、资源管理器拖放和跨屏缩放待实机复测。

AutoGPT 仓库首批 500 条提交在复测时占用 134 条轨道。已核对 100% 缩放下 540 × 740、1120 × 740 和 1600 × 740 的三栏截图，以及 225% 缩放下 2548 × 1332 的 Windows 实机窗口。`TestGraphKeepsAuthorAvatars` 覆盖窄窗作者圆标，`TestNavigationFollowsRepository` 覆盖切换仓库后旧查询的成功与失败结果。选中 `46f35518fc` 后显示 11 个文件、+800、−189。`TestWideGraphKeepsCommitColumnsVisible` 覆盖 90 轨历史的列边界、平移、滚动选中和窗口缩放，`TestDetailFollowsSelection` 覆盖双栏和上下布局以及旧请求延迟返回。

本地 Windows 已通过 Go 检查、开发构建、GNU Make 发布验证和模拟 CI 分支构建。已核对空仓库摘要、版本注入与 SHA-256。临时仓库测试覆盖发布标签的主干校验。构建工具已交叉编译到 Linux amd64 和 macOS arm64，桌面应用的原生运行仍待各平台验证。首次推送后待验证 GitHub Actions 的检出、标签触发和产物下载。[复现步骤](docs/engineering/development.md)

后续交接在此更新影响下一次开发的验证结果与缺口。单次任务的命令输出和复现步骤放在对应 PR 中。[协作约定](AGENTS.md)
