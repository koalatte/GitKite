# GitKite 技术设计

[文档目录](../README.md) · [操作与恢复](../product/operations.md)


## 界面与 Git 分工

| 模块 | 实现方案 | 选择依据 |
| --- | --- | --- |
| 桌面界面 | Go 1.26+，以 Viva v0.7.1 为原型基线 | 提供虚拟列表、双栏代码差异组件和自绘画布。Windows 优先使用 Direct3D 11，并验证 CPU 回退路径 |
| Git 操作 | 通过 Go 的 `os/exec` 调用系统 Git，逐项传递参数 | 复用本机的 Git 配置、SSH、凭据助手与提交钩子。用户选择仓库后才调用 Git，调用失败时在窗口内提示 |
| 异步任务 | Goroutine、Context 与按仓库串行的写入队列 | 读取历史与 Diff 可取消。每次写入结束后重新读取实际状态，避免重复提交或刷新错仓库 |
| 状态刷新 | 文件变更通知、窗口恢复焦点、手动刷新 | 合并短时间内的密集事件。空闲时由事件触发查询，减少重复扫描 |
| 持久化 | JSON 保存最近仓库与界面偏好，内存缓存按字节限制容量 | 先测量重复打开仓库的耗时，再决定是否引入 SQLite 历史索引 |

Viva 能复用的部分集中在列表、画布和代码对比。GitKite 自行负责分支布局、Git 状态解释和操作流程。原型阶段若发现持续超出预算，先定位图形设备、Go 堆、Git 子进程及缓存各自的开销。若瓶颈集中在绘制层，再用相同仓库和窗口条件评估 Rust 的 GPUI 或 CPUI。

原生工作台使用 Viva 的 WindowCustomTitlebar、TitlebarInsets 和 Splitter。标题栏、工具栏和历史页分别由 titlebar.go、toolbar.go 和 history_view.go 组织。主题和图标集中在 theme.go、icons.go。settings.go 声明分类设置，preferences.go 负责校验偏好、原子保存并更新当前工作台与新标签页默认值。每个工作台持有独立的 Viva 主题，图形绘制和文字测量使用当前页的配色和文字缩放。历史文件预览由 internal/history.ReadPatch 以字面路径读取，按仓库、完整提交 ID、文件和请求序号隔离。工作台解析补丁行号和双栏配对，复用虚拟列表绘制。

原生界面在 `internal/workbench/language.go` 中按当前工作台的语言查找译文。快捷栏持久化操作名继续作为稳定标识。Git 操作预览保留用于写前核对的数据，在显示时翻译格式串后填入原始引用名、路径和 Git 输出。

## 提交图如何保持连贯

1. 首批与续读使用相同的排序。默认使用 `git log --all --date-order`，拓扑优先使用 `--topo-order`。每批 500 条，时间取 `%cd`。
2. 每个待连接的父提交只占一条轨道。已分配轨道的父提交直接接入，新的第一父提交沿用当前列，其他父提交使用空闲列。
3. 分页边界保存尚未连接的父提交、所在列和颜色。下一批数据从该状态继续布局。仓库引用变化时更新历史，以选中提交 ID 恢复位置。
4. 让图形与文字共用列表行高和滚动偏移，只绘制可见行及少量缓冲行。用普通合并、多父合并和跨页分支检查连线。

## Diff 与仓库状态如何保持一致

- 原生工作区由 `internal/workbench/commit_panel.go` 管理项目草稿与异步读写。`internal/history/worktree.go` 读取状态，打开面板后核对索引、已跟踪补丁与未跟踪文件内容。写入复用快捷操作的串行锁与操作状态检查。整文件路径通过 Git 字面路径模式和 NUL 分隔的标准输入传递。提交后核对新提交的树和父提交，再刷新历史。
- 用 `git status --porcelain=v2 -z --branch` 读取分支和文件状态，按 NUL 分隔路径。覆盖含空格、中文和重命名的文件。
- 用 `git diff` 检查工作区相对暂存区的变化，用 `git diff --cached` 检查待提交内容。历史比较保留父提交选择，首次提交按新增文件展示。
- Viva 负责双栏展示。未来按块暂存时，以 Git 生成的补丁确定实际写入范围。Viva 的行比较达到计算上限时可能合并变化区域，界面需标出简化预览。
- 二进制文件先显示类型和大小。大文本先展示有限的差异片段，用户可继续加载。缓存按仓库、比较基准、路径和内容版本区分。
- 切换仓库或文件时取消旧查询，结果返回时核对当前仓库和选择。写入失败或中断后重新读取状态，保留用户输入的提交说明。

## 提交图的内存边界

首批读取 500 条。续读使用 `--skip` 回看上一批末条，核对完整提交 ID 后按 500 条一批追加。定位与搜索共用流式读取逻辑，UI 消费一批后通知后台继续。切换标签时取消对应进程。接缝错位或提交重复时提示刷新。浅克隆边界与筛选隐藏的父提交用断点区分。选中键使用完整对象 ID。

图布局输入为每行的提交 ID 和有序父 ID，输出为轨道、节点类型、颜色及延伸到相邻行的线段。每隔约 200 行存一次轨道检查点，以最近检查点重算当前视口。视口上下各预绘一屏。布局和 Diff 各用按字节限制的最近最少使用缓存。缩放只重新计算像素坐标，引用重排才使相关布局失效。

## 提交图绘制与命中

列表提供统一的首行、像素偏移、缩放及行高。每行以逻辑行顶加 14 为圆心纵坐标，轨道横坐标按图列左边缘加 26 再加可见轨道相对序号乘 22 计算。先绘制引用细线与节点右侧色带，再绘制轨道和节点。合并点直径 12，普通节点直径 22。首字圆标与详情使用调亮的轨道色，照片就绪后替换首字。

多条支线在同一祖先汇合时，使用 2 像素直线和半径 8 的二次曲线，圆角后沿行中心水平接入。交叉点仅在存在提交时绘制圆标。分支颜色绑定活动轨道，空闲轨道可复用。隐藏左右栏或调整列宽时保留首个可见提交 ID 及相对偏移。左侧标签、节点、正文按各自的命中区域触发引用菜单、提交菜单和详情。

## 一次操作的数据流

原生快捷操作由 `internal/history/action.go` 读取预览并执行。进程内的写操作共用一把锁，覆盖共享 common-dir 的工作树。预览记录 HEAD、分支、目标对象、索引条目和已跟踪文件差异的摘要。远端地址只以摘要参与复核。取消或超时后使用单独的限时上下文核实结果。

当前页通过 `internal/history/checkout_watch.go` 每 650 毫秒读取工作树独立 Git 目录中的 HEAD 和 CHERRY_PICK_HEAD，变化后重新读取检出点、历史与引用。切换仓库或执行写入时 Viva 取消监视。双击切换与快捷栏拉取在后台核对源分支和 HEAD，完成后一起更新历史和引用。贮藏并切换会复核未跟踪文件摘要和贮藏引用。

`internal/history/pick.go` 使用 Git 自身的拣选序列，恢复时比对当前提交、序列起点、待办项和中止保护记录。工作区允许暂存解决结果，继续由 Git 完成提交。Amend 使用原提交的父列表和完整索引树校验结果。

1. 窗口保存工作树路径、HEAD、引用快照、索引指纹、选择和请求序号。点击文件将比较双方、路径和序号一起送往后台。通过 Git 查询实际 git-dir 和 common-dir，支持链接工作树。
2. 读取任务允许取消并合并重复请求。结果送回 UI 线程时，核对工作树、对象和序号。窗口失焦后降低刷新频率，恢复焦点时补查一次。监视器溢出后执行完整状态刷新。
3. 同一 common-dir 的写操作串行。开始前检查 Git 进行中的操作、预览 ID 和索引状态。预览过期则重新呈现。应用内队列之外的写入仍依赖 Git 自身锁和执行结果。
4. 写操作结束后重查实际状态、索引和受影响的引用。中断时先核实状态再允许重试。多步骤任务记录最后成功步骤，重启后用 Git 的操作文件和未合并项校准。变基、合并与拣选按各自的继续和中止语义处理。
5. 仓库配置与草稿写入用户数据目录，按工作树隔离。命令日志保留耗时、退出码和经过脱敏的错误，过滤远端 URL 中的凭据。认证交给系统 Git 的凭据助手与 SSH。

## 补丁与路径

- 路径按原始字节保存，显示名另行转换。使用 Git 字面路径模式及参数分隔符处理前导短横、通配符和含换行的路径。重命名记录保留新旧路径。解析提交日志时用固定字段数和 NUL 分隔，支持不同对象哈希长度。
- 采用 Git 输出的原始补丁建立块与行的映射，重新生成局部补丁时校正上下文和头部行数。执行前核验内容指纹，按同一方向用 `git apply --cached --check` 检查后再应用。取消暂存用已暂存差异的反向补丁。检查与写入之间仍可能发生变化，失败时刷新并保留可匹配的选择。
- 只读预览可忽略空白。涉及 CRLF、文件末尾缺少换行、权限变化、重命名或新文件时，按 Git 的原始结果验证。预览截断或映射不完整时切回整文件操作。二进制和超长行在进入排版前限制读取量。
- 分支比较明确区分两个端点的快照差异与从合并基点到目标的累积差异。冲突内容由索引阶段 1/2/3 取出。首次提交、分离 HEAD 和上游缺失分别建模，隐藏依赖明确分支的操作并给出创建分支入口。

## Gitnuro 的实现参考

核对版本 [483c205f9a](https://github.com/JetpackDuba/Gitnuro/blob/483c205f9af26f8288743ae2cc724a31f206bd72/LICENSE)，许可证为 GPLv3。项目用 Go 与 Viva 独立实现绘制和 Git 读取。

- [GraphLogGenerator.kt](https://github.com/JetpackDuba/Gitnuro/blob/483c205f9af26f8288743ae2cc724a31f206bd72/domain/src/main/kotlin/com/jetpackduba/gitnuro/domain/GraphLogGenerator.kt) 按等待的父对象保留轨道，并记录穿越、分叉与合并。GitKite 的 internal/graph 用一个跨行 Layout 保存父 ID，把行数据留给渲染层。分页时复用同一布局实例。
- [Log.kt](https://github.com/JetpackDuba/Gitnuro/blob/483c205f9af26f8288743ae2cc724a31f206bd72/app/src/main/kotlin/com/jetpackduba/gitnuro/ui/log/Log.kt) 分离图列宽度和轨道间距。GitKite 原生视图用固定中心距，按图列宽度确定可见轨道数。原型根据窗口宽度调整间距。
- [CherryPickCommitGitAction.kt](https://github.com/JetpackDuba/Gitnuro/blob/483c205f9af26f8288743ae2cc724a31f206bd72/data/src/main/kotlin/com/jetpackduba/gitnuro/data/git/log/CherryPickCommitGitAction.kt) 先解析源提交再交给 JGit。GitKite 对应的系统 Git 队列设计见 [拣选规格](../specs/pick.md)。

## 源码阅读路径

| 项目 | 参考点 | 许可 |
| --- | --- | --- |
| [SourceGit 模型](https://github.com/sourcegit-org/sourcegit/blob/master/src/Models/CommitGraph.cs) · [视图](https://github.com/sourcegit-org/sourcegit/blob/master/src/Views/CommitGraph.cs) | 分离轨道计算和绘制 | MIT |
| [LazyGit 布局](https://github.com/jesseduffield/lazygit/blob/master/pkg/gui/presentation/graph/layout.go) · [测试](https://github.com/jesseduffield/lazygit/blob/master/pkg/gui/presentation/graph/layout_test.go) | 检查点、跳滚和增量加载 | MIT |
| [Motty](https://github.com/t8y2/motty/tree/main/internal/workbench) | Viva 窗口与工作台组织 | Apache-2.0，核对所用 Viva 版本 |
| [GitHub Desktop](https://github.com/desktop/desktop/blob/development/app/src/lib/git/update-index.ts) | 整文件和部分暂存 | MIT |
| [Zed](https://github.com/zed-industries/zed/blob/main/crates/git_ui/src/git_graph.rs) | 列表与图形共享行高 | Git UI 为 GPL-3.0-or-later，参考交互原理，独立实现 |

## 开发参考

- [Viva 中文说明](https://github.com/vivaui/viva/blob/v0.7.1/README.zh-CN.md) · [虚拟列表](https://github.com/vivaui/viva/blob/v0.7.1/website/content/zh/list.md) · [画布](https://github.com/vivaui/viva/blob/v0.7.1/gfx/canvas.go)
- [双栏 Diff](https://github.com/vivaui/viva/blob/v0.7.1/website/content/zh/code-diff.md) · [行比较与计算上限](https://github.com/vivaui/viva/blob/v0.7.1/components/code_diff_model.go)
- [Git 状态格式](https://git-scm.com/docs/git-status) · [提交历史](https://git-scm.com/docs/git-log) · [差异比较](https://git-scm.com/docs/git-diff)
- [Viva 在 Windows 上的内存测量方法](https://github.com/vivaui/viva/blob/main/docs/benchmarks/windows-shared-device-amd64.md) · [Zed 提交图实现](https://github.com/zed-industries/zed/blob/main/crates/git_ui/src/git_graph.rs)
