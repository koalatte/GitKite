# GitKite 开发上下文

[任务看板与接手规则](docs/planning/tasks.md) · [产品需求](docs/product/PRD.md) · [版本路线](docs/planning/roadmap.md) · [文档索引](docs/README.md)

## 当前可用

- Windows 原生入口由 Go、Viva v0.7.1、系统 Git 组成。无参数启动默认优先恢复上次打开的仓库标签页会话（非激活标签延迟加载），无会话文件或文件损坏时回退上次打开的仓库。主页可指定目标目录克隆仓库，打开普通文件夹可确认初始化或拒绝。可打开本地仓库、按 Ctrl+O、拖入目录、逐条移除记录或打开最近 5 个仓库。显式传入路径时直接打开仓库。窗口和程序图标使用珊瑚风筝标志。发布版主页显示以 `v` 开头的版本号和可选的 Beta 序号，命令行 `-version` 可查看完整构建信息。`-summary` 默认查询当前目录。
- 工具栏仓库菜单可直接切换已打开的标签，分支菜单可浏览分支和预览切换，显示实际检出的分支或分离 HEAD 的短 ID。左栏默认只展开本地分支，远端分支、标签和贮藏默认折叠。搜索框旁的单个按钮可展开或折叠全部分组及远端目录。搜索自动展开匹配组，清空后恢复。单击分支或标签自动续读至目标提交。贮藏按完整 ID 预览相对第一父提交的已跟踪变更。窗口宽度低于 1080 逻辑像素时可从工具栏展开左栏。[导航规格](docs/specs/branch-navigation.md)
- 后台用 `git log --all --date-order`，右键历史表头可切换拓扑优先。首批读取 500 条，首批超时 15 秒。滚动、定位和 Ctrl+F 搜索按需续读，每次续读超时 2 分钟，可取消和重试。切换仓库时取消过期请求。空仓库可刷新，读取失败可重试。中栏默认显示分支 / 标签、提交图、提交信息、作者和时间。时间列按日期格式自动调宽，搜索按钮只占表头空间。引用用细线连接对应节点。普通节点和详情默认自动从 GitHub 或 Gravatar 加载头像，无图时以调亮的轨道色显示首字圆标。GitHub 仓库普通邮箱缺图时通过已推送的提交匹配作者。合并节点显示实心小圆点。分支标签与图等列可拖动调宽、双击重置。自动图列宽度上限 320 逻辑像素，最多展示 13 轨，拉宽图列可展示更多轨道，支持左右平移并跟随选择。
- 默认选中首条提交，右侧显示作者、完整 ID、父提交、引用和说明。`git show --raw --numstat -z` 异步读取变更状态、路径与增删统计，合并提交与第一父提交比较。树形和列表在文件左侧显示变更状态图标。变更树默认展开，勾选「查看全部文件」后快照树默认折叠，目录名旁汇总各类变更，支持全部展开或折叠。搜索直接展开匹配路径。窗口宽度低于 840 逻辑像素时详情移至下方。单击文件查看只读差异，Esc 释放预览内容并恢复列表位置。关闭标签时清理仓库数据，关闭大预览或仓库后合并执行后台内存回收。二进制文件单独提示，文本预览上限 1 MiB。
- 交互示例在 [工作台](docs/workbench.html)。多选、从右键拣选、按块取回、贮藏、撤销和重做均使用页内模拟数据。协作服务入口是待接入状态，终端仅展示示例查询。
- [检查与构建](docs/engineering/development.md) 由 Go 工具 `tools/build` 执行，GNU Make 提供快捷命令。打包配置在 [viva.toml](viva.toml)，GitHub Actions 在 macOS、Windows、Linux 的 amd64 与 arm64 共 6 个原生 runner 上运行 `go run ./tools/build verify -ci`，再由 `viva package` 生成 `.dmg`、NSIS `-setup.exe`、`.deb`，`tools/build rpm` 调用 Viva 的 `rpmpkg` 生成包含 Git 依赖的 `.rpm`，发布时汇总 `SHA256SUMS`。内存、响应时间与大型仓库容量见 [性能预算与 Windows 实测](docs/quality/performance.md)。
- 标题栏支持多项目标签，Ctrl+T 打开主页，Ctrl+Tab 切换，Ctrl+W 关闭。各页在会话内独立保留搜索、选择、分栏、滚动位置和文件差异。Ctrl+F 默认查提交信息，可切换用户或 ID。上下箭头循环定位，输入框内的 × 清空关键词，空白时关闭，Esc 直接关闭。F5 刷新当前项目。提交图按需在列底横滚，状态栏显示提交进度和仓库路径。长引用和长摘要省略并可悬停查看。左右栏可调宽、拖窄收起并从工具栏恢复，分支分组、详情与文件、窄窗历史与详情可上下拖动分隔线。
- 鼠标侧键与快捷栏的「后退」「前进」共用当前标签页的提交访问记录。右键引用或提交可与已加载的 HEAD 做只读比较。提交可跳转到父提交和已加载的子提交。右侧变更文件可切换树形和列表，右键查看差异或复制路径。
- 右键历史表头可设置六列显隐，包括短 SHA。右端的放大镜用于搜索提交。时间列标题和内容左对齐。文件差异隐藏 Git 补丁头，对比栏使用纯图标按钮，单栏和双栏均可选择改动附近或全文。F7 / Shift+F7 在变更间跳转，可切换空白标记、点击和拖动缩略图，标题右端箭头返回历史。
- 右键提交差异任一侧行号可同时开关两侧的「逐行追溯」。按各侧版本和路径显示每行最后修改的日期和作者，悬停查看短提交 ID。单栏将删除行归到旧版本，其他行归到新版本。
- 快捷栏中间的「提交」、历史顶部「待提交」及空仓库「创建首次提交」进入[原生工作区](docs/product/workbench.md#原生工作区与提交)。可查看未暂存和已暂存差异，按整文件或整组暂存、取消暂存，在单个多行框输入说明后预览并提交完整索引。勾选 Amend 可修改上次提交，普通与修改草稿分别保留。
- 快捷栏拉取直接在后台检查并快进，图标原位转圈。左栏双击分支显示「正在切换…」，覆盖本地编辑前可选「贮藏并切换」。当前页自动跟随其他程序的分支切换和分离 HEAD。[操作与恢复](docs/product/operations.md)
- 原生历史列表右键可对一条或多条提交执行 [Cherry-pick](docs/specs/pick.md)。合并提交单独选择主线。冲突暂停后可在工作区暂存解决结果，通过状态栏继续、跳过或中止，重启后从 Git 读取进度。
- 标题栏齿轮和 GitKite 菜单打开[分类设置](docs/product/workbench.md#原生设置)。支持四套内置主题（深色：液态空间、白金雕塑；浅色：雪瓷朱砂、暖纸工坊）、文字缩放、列表间距、简体中文和 English、布局、日期、启动行为、分支分组、头像来源与联网开关、差异查看器和快捷栏。

## 验证与交接

2026-12-23 修复跨平台 CI 流水：① `TestSidebarRelatedOpen` 用 `filepath.EvalSymlinks` 还原 Git 工作树报告的 macOS `/private/var` 与 Windows 长路径；② `TestReloadReleasesOldHistoryPage` 在测试直接改模型后调用 `headless` `Driver.Paint()` 触发下一帧；③ `TestCloseFullHistoryHeapRelease` 与 `TestDetailFollowsSelection` 避免长摘要折行和展开视口随字体宽度而误判（描述样本改为 17 词，等待可见前缀）；④ `commitSearch` 的匹配去重由 `map[int]bool` 改为 `[]bool`，搜索性能测试保留开发机 4 ms 目标并在慢速 runner 按同机整段同步扫描耗时的一半放宽。`go fmt ./...`、`go run ./tools/build check`、`go run ./tools/build build` 与 WSL linux/amd64 workbench 全量测试通过；推送后触发六路流水复测。

2026-12-22 冲突解决工作台（GK-070）与左栏工作树/子模块（GK-068）完成：① **GK-070**：新增 [conflict.go](internal/history/conflict.go) 与 [conflict_view.go](internal/workbench/conflict_view.go)，工作区点击未合并冲突文件打开三栏解决视图（标明左侧阶段 2 / 右侧阶段 3 分支或短 ID、支持展开共同祖先阶段 1），提供逐块采用左侧、采用右侧、依次保留双方、手工编辑、撤销及 F7/Shift+F7 跳转；特殊冲突（删除/修改、二进制、子模块、符号链接等）提供保留左侧/右侧或接受删除；保存并暂存前加 `writer.Lock()` 并复核 HEAD、分支、操作标记、索引阶段与工作区文件哈希，状态变化返回 `ErrChanged` 拒绝覆盖，写入后校验索引无未合并项。补齐英文翻译与 7 项测试（`conflict_test.go`、`conflict_view_test.go`）。② **GK-068**：补充英文翻译并修复 `TestLocateBeyondFirstPage`（默认折叠的非空工作树分组需先展开再折叠），连同已提交的 **GK-069**（`b77cf02`）与 **GK-071**（`4dd718e`）一并在 [任务看板](docs/planning/tasks.md) 移入「已完成」。待实机核对不同 DPI 与主题下冲突解决工作台视觉细节。

2026-12-22 现代化分块重构与四套商业主题适配落地（液态空间、白金雕塑、雪瓷朱砂、暖纸工坊）：在总体三栏布局不变前提下，① [theme.go](internal/workbench/theme.go) 重构四套专属色板、主按钮色、10 色轨道、差异微底色与 6 色语法高亮；[preferences.go](internal/workbench/preferences.go) 新增 `Theme` 字段并平滑兼容旧 `Light` 布尔配置；[icon_cache.go](internal/workbench/icon_cache.go) 与 [history_view.go](internal/workbench/history_view.go) 的 `MemoOn` 切为按 `themeID` 失效。② 宽屏（`≥840`）三栏升级为壳底上的 `12px` 圆角分块大卡片（[history_view.go](internal/workbench/history_view.go)、[splitters.go](internal/workbench/splitters.go) 常态隐藏硬分隔线仅保留 `6px` 呼吸缝隙、窄窗自动收敛边距）；[home.go](internal/workbench/home.go)、[titlebar.go](internal/workbench/titlebar.go)、[toolbar.go](internal/workbench/toolbar.go)、[quickbar.go](internal/workbench/quickbar.go) 实现一体化无框顶栏、带珊瑚圆点的胶囊标签页、圆点分支胶囊与水平单行悬浮命令药丸条（带未提交数动态宽徽标，并移除快捷栏「打开仓库」）；[columns.go](internal/workbench/columns.go) 去掉表头厚重灰底与常态竖线。③ [navigation.go](internal/workbench/navigation.go) 左栏改无溢出圆角选中胶囊与圆角 `HEAD` 徽章；[commit_panel.go](internal/workbench/commit_panel.go) 待提交顶行改圆角虚线卡片行与虚线圆环节点；[diff_text.go](internal/workbench/diff_text.go) 与 [diff_minimap.go](internal/workbench/diff_minimap.go) 新增增删行号语义底色与文字、聚焦行上下珊瑚边框，缩略图视口滑块改为仿 VS Code 固定中性半透明灰滑块（悬停/拖动提亮）与固定游标蓝，不再跟随主题强调色；[detail.go](internal/workbench/detail.go) 与 [file_browser.go](internal/workbench/file_browser.go) 去掉详情与文件区厚栏头，改为短 ID 胶囊、圆点引用胶囊、微底色工具按钮及 `16×16` 圆角字母文件状态徽标。新增 `TestFourBuiltInThemes` 并更新主题/缓存/缩略图测试预期。`go fmt ./...`、标准 Windows 权限全量 `go run ./tools/build check`（`graph`、`history`、`workbench`、`tools/build`）及 `go run ./tools/build build`（`bin\gitkite.exe dev`）全部通过。待实机核对四套主题与不同 DPI 视觉细节，macOS / Linux 待复测。

2026-12-22 [GK-064 至 GK-067 二次复测](docs/quality/performance.md#gk-064-至-gk-067-二次改造2026-12-22)。GK-064 至 GK-066 已完成。Ctrl+F 分范围搜索支持十万条静置定位、正文晚到保持选中提交和切库释放结果。提交图可读取 65,536 条连接，空文件快照可正常预览。`go fmt ./...`、`go run ./tools/build check`、专项 `-race`、开发构建及 `0.1.0-perf` 发布构建通过。诊断进程空主页 60.00 MiB，第十轮全量 118.30 MiB，关页 30 秒后 78.82 MiB。GK-063、GK-067 待验收，下一步补齐发布对照与不同 DPI 实测。

上轮记录。2026-12-22 [改造后独立复测](docs/quality/performance.md#改造后独立复测2026-12-22)。GK-064、GK-065、GK-066 按原编号重开，优先处理大历史搜索停滞和空文件快照。发布版空主页 30 秒私有工作集 27.65 MiB，原生诊断构建第十次关闭 AutoGPT 后静置 30 秒为 79.59 MiB。GK-063、GK-067 仍待验收。

原生工作台内存优化本轮（GK-052、GK-062 至 GK-067）首次验证记录：① GK-052 / GK-062：`projectTab` 显式持有 `hist *historyPage`，新增 `historyPage.release()`、`detailPanel.release()`、`diffView.release()`、`commitSearch.release()` 与 `released` 防护，关闭标签、`reload` 和 `setHistory` 均彻底释放旧页与 `commit.empty`（同时修复 `emptyView`/`view` 在 `commit.update` 触发 `reload` 后继续调用 `content` 的空指针问题）；通过 `TestCloseTabReleasesHistoryPage`、`TestReloadReleasesOldHistoryPage`、`TestCloseFullHistoryHeapRelease`（4 轮关闭 27,154 条全量历史且保留旧闭包后活跃堆回收至 `13.96 MiB`，含测试 `rows` 切片）。② GK-063：新增有容量上限的预栅格化位图图标缓存 [icon_cache.go](internal/workbench/icon_cache.go)（256 条 / 1 MiB，切主题或缩放清空）并接入高频 `ui.Icon` 入口，`art.go` 复用 `folderPath`；`TestIconOverheadMeasure` 验证三角形 `17,565 → 0`、堆增量 `+4.29 → +0.29 MiB`（缓存 `193.4 KiB`），待实机深浅主题与 100%/125%/200% DPI 核对清晰度及 GPU/滚动 P95。③ GK-064：零分配 ASCII 大小写不敏感匹配与 `scanBatch`（单批 4,096 条 / 2 ms 预算），清空/Esc/关闭彻底释放匹配集合；`TestSearchBatchPerformanceAndRelease` 验证 27,154 条提交单批 P95 `a` = `1.721 ms`、`zzqq_unmatched_zz` = `0.642 ms`。④ GK-065：[layout.go](internal/graph/layout.go) 将 `Row` 去指针化（64B → 32B），0–63 轨内联 `throughMask uint64`、≥64 轨无损溢出至 `uint16`/`wide` 池、`Link` 压缩为 `packedLink uint32` 并新增零分配 `ForEachThrough`/`ForEachLink`；`TestCompactThroughOverflowAndWideLanes` 原合成样本测得 `0.97 MiB`。⑤ GK-066：新增 [diff_store.go](internal/workbench/diff_store.go) 共享原文 `raw`、16B 无指针 `patchLine` 与 `pairRun`/`lineRun` 区间压缩，超过 `math.MaxInt32` 的行号无损存入 `diffOverflow`；`TestDiffStoreCompressionAndEdgeCases` 验证 12 万行 `+sample\n` 解析+对齐 `1.59 ms`、结构堆 `1.76 MiB`（含原文约 `2.68 MiB` ≤ 4 MiB），524,260 行 `+\n` 结构堆 `7.99 MiB`。⑥ GK-067：标准 Windows 权限下全量 `go run ./tools/build check`（`graph`、`history`、`workbench`、`tools/build` 全部通过）、开发构建与发布构建 `0.1.0-perf`（`13.91 MB`，SHA-256 `F38722701D321A824BD57C2686889DABB78DD4455CECFD83FAB32D4B79071B0D`）通过；后续结果见独立复测。[任务看板](docs/planning/tasks.md) · [测量记录](docs/quality/performance.md#本轮优化后无窗口与发布版复测2026-12-22)

内存排查在 `c42d20f` 复现了全量搜索后关闭仓库仍持有历史页的问题。已按原编号重新打开 GK-052。临时 Go Overlay 对照中，原生窗口关闭仓库约 3.7 秒后，主动释放旧页数据的版本比当前实现少占约 22 MiB Go 堆。下一步先补关页回归测试，再实现释放逻辑，复测十轮开关及其他标签的状态。[任务看板](docs/planning/tasks.md) · [测量条件与样本](docs/quality/performance.md#关闭全量历史)

差异视图滚动流畅度与大屏步长优化：查明 [history_view.go](internal/workbench/history_view.go) 在处于差异视图时每帧执行 `w.wheel = historyWheel{}`（提交 `54259d8` 遗留），导致差异视图的平滑滚动和 `wheelStepScale = 2.0` 被清零、退回默认 48 像素硬跳（仅 2 行）。现已：① 移除每帧重置，仅在进入/退出或切换文件时调用 `w.wheel.stop()` 保留已注册区域；② 在 [scroll.go](internal/workbench/scroll.go) 为差异与快照视图启用视口自适应步长（`max(96, viewport * 0.225)`，大屏约 8–10 行代码，小窗保底 96 像素）与轻度同向连拨加速（`180ms` 内每格 `+20%`，上限 `1.8x`，精细触控板保持 1:1）；③ 在 [diff_minimap.go](internal/workbench/diff_minimap.go) 将缩略图静态条带缓存为预乘 BGRA `gfx.Bitmap`（仅在数据/尺寸/缩放/主题变化时重建，滚动帧仅贴图并叠加视口框与当前行）；④ 在 [diff_text.go](internal/workbench/diff_text.go) 复用斜线占位 `gfx.Path`（`hatchCache`）并按 `*patchLine` 缓存语法高亮 `spans`（上限 4,096 条，切空白显示/主题失效）；⑤ 在 [diff_view.go](internal/workbench/diff_view.go) 为行号与斜线渲染上下各增加 2 行缓冲。新增 `TestDiffSmoothScrollAdaptiveAndBurst` 与 `TestDiffHatchAndSpanCache`。已通过 `go fmt ./...`、`go run ./tools/build check`（标准 Windows 权限，全部包通过）与 `go run ./tools/build build`（`bin\gitkite.exe dev`）。待实机大屏核对滚轮距离、连拨手感与高刷新率流畅度。

大仓库历史内存优化：基于 `AutoGPT`（27,134 条提交、1,665 个引用、84 轨、HEAD 14,926 个文件）剖析确认 `Commit.Body` 常驻占 32.67 MB（总历史堆 70%+）。现已：① `internal/history/log.go` 新增 `ReadSummaries` / `ContinueSummaries`（不读取 `%b`，保留 `Read` / `Continue` 兼容）与 `MatchCommitMessages`（`-i -F --grep`）；② `internal/workbench/workspace.go`、`paging.go`、`action_dialog.go` 切换至摘要读取，`toolbar.go` 搜索改为逐字段匹配避免整行拼接并异步补全正文命中（关闭搜索时释放 `bodyLoad` / `bodyIDs`）；③ `internal/workbench/history_view.go` 将 `formattedDates`（上限 2,048 条）和 `badges` 改为稀疏 `map[int]...`，并在 `appendCommits` 中对 `Author` / `Email` 去重；④ `internal/graph/layout.go` 对 `Row.Through` 与 `Row.Links` 引入三索引切片 slab 池化。实测全量 `historyPage`（含 HEAD 快照）活跃堆从 `65.06 MiB` 降至 `24.80 MiB`（`-61.9%`），`commits` 从 `44.60 MiB` 降至 `10.54 MiB`（`-76.4%`），`graph.Row` 从 `9.06 MiB` / `+32,973` 对象降至 `6.79 MiB` / `+176` 对象，日期与徽章缓存从 `3.35 MiB` 降至 `0.04 MiB`；关闭在线头像首屏私有工作集从 `56.30 MiB` 降至 `53.90 MiB`（工作集 `104.02` → `96.96 MiB`）。新增 `TestReadSummariesAndMatchCommitMessages`、`TestSlabIsolationAcrossManyRows`、`TestSearchMatchesCommitBodyWithoutCachingBody`。已通过 `go fmt ./...`、`go run ./tools/build check`（标准 Windows 权限，全部包通过）与 `go run ./tools/build build`（`bin\gitkite.exe dev`）。待实机滚动加载 AutoGPT 全量历史复测最终私有工作集与搜索正文体验。

VS Code 风格 Diff 精修与滚动阻尼：新增 `diff_highlight.go` 提供深浅双主题轻量语法高亮（关键字、字符串、注释、数字与类型名，纯文本保留原增删文字色，补丁前缀 `+`/`-` 柔和着色）；双栏空占位行改用 `drawPlaceholderHatches` 按连续区间合并路径绘制 45° 斜线纹理；`gutterColumn` 重构为单个 `ui.Control`（直接绘制可见行号、blame、边条与右分隔线，用 part 注册保留右键「逐行追溯」命中），大幅降低代码滚动时的节点重建开销；`scroll.go` 改为 VS Code 风格的 `easeOutCubic` 叠加平滑滚动（边界反向滚轮立刻清零动画），后续查明 Viva Windows 默认单格仅 `3 × 16 = 48 px`，将非精细滚轮增设 `wheelStepScale = 2.0`（约 96 px/格）、`wheelDuration = 160 ms`、首帧起步 `now - 8 ms`（精细触控板保持 1:1），并同步更新 `scroll_test.go` 验证 5 × 96 = 480 px 精准叠加无反弹。新增 `TestDiffSyntaxHighlight`。主体改造通过 `go fmt ./...`、`go run ./tools/build build` 与 `go run ./tools/build check`（标准 Windows 权限，全部包通过）；调大单格滚轮步长后重跑 `TestHistoryWheel`、`TestHistoryWheelAcceleration`、`TestSmoothScrollAcrossPanels` 通过，未重跑全量 `check`，重编时因 `bin\gitkite.exe` 正在运行触发文件占用（`Access is denied`）。待用户关闭程序后重编并实机核对体验。

对比界面精修与交互联动：双栏中间新增可拖动分隔条 `diffSplitHandle`（默认 50/50，双击重置，`ui.Control` 直连指针合并至 VSync）；行号区增加 `panelBG` 底色、右侧 1px `rule` 分隔线、增/删 2px 语义边条并加大代码左内边距，双栏空占位行填充柔和底色；缩略图增加左侧 1px 分隔线并将 `MaxHeight` 放宽至 `rows*10`；新增 `d.activeLine`（点击代码行/行号或按 `F7`/`Shift+F7` 更新，点击或拖动缩略图只移动视口拉动器、不拖拽蓝条）；双栏底部新增「同步横滚」勾选框（默认开启同步，取消后左右两栏各自独立横滚）。新增 `TestDiffSplitDragActiveLineAndSyncScroll`。主体改造通过 `go fmt ./...`、`go run ./tools/build build` 和 `go run ./tools/build check`（标准 Windows 权限，全部包通过）；去掉缩略图联动 `activeLine` 后重跑 `TestDiffSplitDragActiveLineAndSyncScroll` 等 5 项测试通过，`bin\gitkite.exe` 正在运行触发重编文件占用（`Access is denied`），待关闭程序后重新构建验收。

拖拽性能根治与滚轮加速调优：查明 Viva 在页面含滚动条/右键菜单时会对未处理的 `PointerMove` 同步触发 `deliverPointer`（全页声明+布局+绘制），导致原先使用 `Canvas.PointerOn` 的分隔条与列宽手柄在高回报率鼠标下绕过 `coalesceInput`、每移动事件双重重绘。现已将 `sideSplit`（`leftSplit` / `rightSplit`）、5 个表头列宽 `columnSettings.divider`、`columnScrollbar`、`diffHScrollbar` 和 `diffMinimap` 全部迁至 `ui.Control` + `Handlers.Pointer`，拖动期间直接返回 `Handled: true` 跳过 `deliverPointer` 合并至 VSync，并暂停 hover 动画以免触发 `MemoOn` 全局失效（用户已实机确认左右拖拽流畅）。滚轮随后按实机反馈将 `wheelSlow` 放宽至 `165 ms`、最大倍率升至 `6x`（`wheelMaxBoost = 5`）、首帧起步改为约 `25%` 步长（4–16 px）、阻尼升为 `40 × (1 + 0.12 × boost)` 并记录分段 `omega`。拖拽改造通过 `go fmt ./...`、`go run ./tools/build build` 与 `go run ./tools/build check`；滚轮调优后重跑 `go fmt ./...`、`TestHistoryWheel`、`TestHistoryWheelAcceleration`、`TestSmoothScrollAcrossPanels` 及开发构建通过，未重跑全量 `check`。上下分隔条 `heightSplit` 暂沿用 `ui.Splitter`。待用户实机复测滚轮加速手感。

流畅度与动画优化（阶段 1–3）：提交图竖直线（`Through` / `Incoming` / `Outgoing` 与弯折后直段）改用 `Canvas.Fill` 直接绘制，仅弯折曲线保留 `DrawPath`；`historyPage` 缓存 `today`（10 秒）、`dateWidth`、格式化日期和 `badge`；在线头像仅在下载成功且有图像时触发重排。滚轮阻尼 `wheelDamping` 从 `60` 调柔为 `30`（`TestHistoryWheel` / `TestHistoryWheelAcceleration` 对应停稳等待由 150ms / 200ms 更新为 280ms / 320ms），并改为按 `w.scrollbars` 注册多区域 ID、复用 `before` 切片实现全区域平滑滚动（新增 `TestSmoothScrollAcrossPanels`）。用 `ui.MemoOn` 隔离左栏 `sidebar` 与底栏 `statusbar`，`columns.go` 拖列宽时仅宽度实际变化才触发重排。接入 `Canvas.Animate`（`gfx.DefaultMotion()`）实现列宽分割条 hover/拖拽粗细与颜色过渡、提交图/差异水平滚动条 hover 颜色过渡、以及提交历史左侧 3px 蓝色选中指示条平滑滑动（`slotSelectedBar = 42`）。`go fmt ./...`、`go run ./tools/build check`（标准 Windows 权限，全部包通过）与 `go run ./tools/build build`（`bin\gitkite.exe dev`，含前序代码选择复制修复）通过。待用户实机（阶段 4）复测 240Hz 屏手感与 `VIVA_TRACE` 帧间隔。

差异与快照代码选择复制：新增 `diff_text.go`，双栏（左右独立选择互斥）、单栏和文件快照视图接入 Viva `ui/textview`，支持拖选、双击选词、三击选行、`Ctrl+A` 全选、`Ctrl+C` 复制、`Esc` 先清选区及右键菜单（复制、复制当前行、全选、复制全部代码）。复制时按显示字节映射回原始代码，剥离补丁行首 `+`/`-`/` ` 前缀、跳过双栏空占位行并还原空白可视符（`·`/`→`）与快照真实 Tab。垂直滚动改由外层 `ui.Scroll()` 驱动，固定可见范围 `gutter`（保留逐行追溯右键菜单与当前变更高亮竖条），底部新增同步水平滚动条 `diffHScrollbar`。新增 `TestSliceOriginalAndExtractSelection`、`TestDiffSelectionAndCopy`、`TestSnapshotSelectionAndCopy`，修复 `renderRows` 在视口未就绪或缩放帧提前居中滚动的问题。`go fmt ./...` 和 `go run ./tools/build check`（标准 Windows 权限，全部包通过）通过；`go run ./tools/build build` 首次通过，修复缩放居中后因 `bin\gitkite.exe` 正在运行触发文件占用（`Access is denied`），待关闭程序后重新构建并实机核对拖选复制与横滚体验。

浅色模式配色修复：将 `folderFill`、`folderStroke`、`bandShadow`、`windowBorder` 与深浅双套提交图轨道色（`darkPalette`、`lightPalette`）收拢进 `theme.go`。浅色下轨道带右缘渐变改为 `#172236` 6% 透明度，选中节点外环改为轨道色与 `lightColors.ink` 按 42% 压深，文件夹图标改为 `#dcebfb` 填充 / `#2f7bc9` 描边，Tooltip 改为白底深字带 `#ced7e3` 边框，`lightColors.amber` 从 `#935200` 提亮为 `#c96a00`；`workspace.go` 让 `ClearColor` 与动态 `WindowBorderColor` 跟随主题，并将 `PageConfig.Appearance` 同步为当前深浅设置。新增 `TestLightModeColors`，同步将 `window_test.go` 在页面渲染外读取轨道色处改为直接引用 `darkPalette`。主体改动通过 `go fmt ./...`、`go vet ./...`、`go run ./tools/build check`（标准 Windows 权限，全部测试通过）和 `go run ./tools/build build`（`bin\gitkite.exe dev`）；随后提亮 `amber` 后重跑 `go fmt ./...`、`TestLightModeColors`、`TestSettingsPages` 及开发构建通过，未重跑全量 `check`。Windows 浅色实机窗口及 macOS、Linux 原生窗口待完整复测。

GK-057 至 GK-061 通过 `go fmt ./...`、`go run ./tools/build check` 和 `go run ./tools/build build`。珊瑚风筝 PNG 和 SVG 归入 `internal/workbench/icons/`。Windows 106 DPI、1236 × 817 像素核对单框、Amend 回填、拉取与切换进度。临时仓库覆盖贮藏后恢复、外部检出、快进与分叉、拣选中断恢复、空提交与合并提交的 Amend。macOS、Linux 原生窗口待复测。[测试记录](docs/planning/tasks.md#已完成)

GK-056 暂时移除手动设置和移除作者头像，旧图片保留在磁盘上，头像由在线服务或首字圆标提供。Windows 106 DPI、1860 × 910 像素复现取消头像选择后 Viva 报页面布局结束后声明元素。更新后按 Esc 关闭提交菜单并切换下一条提交通过。TestCommitMenuWithoutAvatarPicker、TestLocalAvatar、TestOnlineAvatars、go fmt ./...、go run ./tools/build check 和 go run ./tools/build build 通过。

GK-055 通过 TestReadBlame、TestDiffBlame、TestDiffBlameRejectsStaleResults、go fmt ./...、go run ./tools/build check 和 go run ./tools/build build。Windows 106 DPI、1860 × 910 像素核对 home.go 的右键菜单、双侧同时显示和新增行对齐。

GK-054 在本地发布构建中自动读取版本标签，支持显式指定版本。TestLocalReleaseVersion、TestCIVersion、TestHomeVersion、go fmt ./...、go run ./tools/build check 和 go run ./tools/build build 通过。Windows 106 DPI、1236 × 817 像素实测发布版主页显示 `v0.0.4-beta.1`，与 Git 标签一致。GNU Make 快捷命令及 macOS、Linux 窗口待复测。

GK-053 在 Windows 106 DPI、1236 × 817 像素用 13 个分支复核状态栏和图列滚动条。TestWideGraphKeepsCommitColumnsVisible、TestColumnDrag 改为直接检查轨道范围，并检查状态栏已隐藏轨道计数。

GK-052 通过 go fmt ./...、go run ./tools/build check、go run ./tools/build build 和标签、预览相关竞态检测。Windows 打开 12 万行预览后直接关闭标签，私有工作集从 81.53 MiB 降至 62.08 MiB。[采样条件与对比](docs/quality/performance.md#gk-052-关闭预览与仓库标签)。macOS、Linux 原生窗口及长时间重复开关待复测。

GK-051 通过 go fmt ./...、go run ./tools/build check、go run ./tools/build build 和界面相关竞态检测。Windows 106 DPI、1236 × 817 像素核对仓库切换、引用开合、英文 Today 和完整日期。

GK-050 通过 TestMouseHistoryNavigation、TestQuickBarSettings、go fmt ./...、go run ./tools/build check 和 go run ./tools/build build。Windows 106 DPI、1236 × 817 像素向原生窗口发送 XBUTTON1、XBUTTON2 消息，核对选中行、详情和快捷栏状态。实体鼠标及 macOS、Linux 窗口待复测。

GK-049 通过 go fmt ./...、go run ./tools/build check 和 go run ./tools/build build。Windows 106 DPI 实测 1236 × 817 像素切换外观，重启恢复英文、浅色和宽松间距。597 × 564 像素、文字 120% 核对英文导航、滚动、历史和主页。macOS 和 Linux 原生窗口待复测。

GK-046 至 GK-048 通过 go fmt ./...、go run ./tools/build check、go run ./tools/build build 和仓库创建、头像、设置相关竞态测试。Windows 106 DPI 实测 1236 × 817 和 597 × 564 像素。GitKite 的公开提交 21011c7 对应作者的 Gravatar 返回 404，GitHub 头像返回 200，已核对提交图和详情。克隆写入使用本地临时仓库，私有远端认证和 macOS、Linux 原生窗口待复测。[交互和验证记录](docs/planning/tasks.md#已完成)

GK-045 在 GK-044 平滑滚动基础上加入速度自适应步长和临界阻尼。提交图慢拨跟随系统，快速同向连拨每格最高 3 倍，反向、点击和键盘立即接管。精细滚动和减少动态效果直接响应。TestHistoryWheel、TestHistoryWheelAcceleration、go fmt ./...、go run ./tools/build check 和 go run ./tools/build build 通过。Windows 96 DPI、1120 × 740 核对跨页和保留选择。高速跨页仍偶有较长帧间隔，物理滚轮与跨平台手感待复测。[滚动距离与测试结果](docs/quality/performance.md#gk-045-滚轮加速与阻尼)

GK-010 已用 Windows 发布版 21011c7 核对十万条历史、200 个合并与十轮大文件预览。热启动首屏中位数 318.18 ms，末轮静置私有工作集 153.24 MB，空闲 CPU 0.025%。发布参数定速补测 99.75 FPS。go fmt ./...、go run ./tools/build check 和 go run ./tools/build build 均通过。[测量方法、超预算项及原始样本](docs/quality/performance.md#gk-010-windows-21011c7)

GK-011 在 Windows 106 DPI 核对系统选择、取消和 Ctrl+O 重开，固定 125% 与 200% 核对跨页父线和第 501 行选择。待具备两块不同 DPI 的扩展屏时复测同一窗口跨屏，另需手动从资源管理器拖入目录。[实机截图与复测条件](docs/quality/performance.md#gk-011-windows-交互)

GK-042 各桌面平台共用异步目录选择流程。选择期间重复触发只保留一个请求，切换标签或仓库后丢弃过期路径和错误。Windows 上目录选择相关无窗口测试与竞态检测、`go fmt ./...`、`go run ./tools/build check` 和 `go run ./tools/build build` 通过。待 macOS 实机复测主页和 ⌘O 打开仓库、取消重选及确认后闪退。[任务看板](docs/planning/tasks.md)

GK-041 已在 [v0.0.2](https://github.com/koalatte/GitKite/releases/tag/v0.0.2) 发布。提交 `256485c` 通过[主干验证](https://github.com/koalatte/GitKite/actions/runs/50500234959)和[标签验证](https://github.com/koalatte/GitKite/actions/runs/50500767883)。六个原生任务验证了 DMG 挂载与临时签名、NSIS 静默安装、DEB 安装和 RPM 依赖及程序内容。八个安装包的 GitHub 摘要与下载的 `SHA256SUMS` 一致。Windows 与 Linux 构建关闭 cgo，macOS 启用 cgo 并指定最低系统 12.0。Windows 重复构建使用独立临时文件，避免重复写入图标。

GK-040：新增 `session.json` 持久化当前已打开的仓库标签页与激活索引。无参数启动默认优先恢复全部仓库标签页，仅立即加载激活标签，其余标签在首次切换时延迟读取；会话缺失或损坏时回退 `recent.json`，主动关闭全部标签后停在主页；部分或全部恢复失败时跳过失效标签、保留提示并自动回退；同步修复 Windows 路径在 `recent` 重排与菜单勾选中的大小写匹配。`TestRestoreSessionTabsAndLazyLoad`、`TestRestoreSessionFallback`、`TestRestoreSessionDeduplicatesAndHandlesCase`、`TestRestoreSessionCorruptFallsBackToRecent`、`TestRestoreSessionSaveFailureKeepsTabsOpen`、`TestRestoreRecentRepository`、`go fmt ./...`、`go run ./tools/build check` 和 `go run ./tools/build build` 均通过（受沙盒临时目录权限限制，测试在标准 Windows 权限下执行）。Windows 实机窗口重启核对多标签恢复待验。

GK-039：窗口、Windows 可执行文件和 macOS 应用包使用用户提供的珊瑚风筝图标。无参数启动恢复上次成功使用的仓库，恢复无效时回退主页并保留历史。主页可单独移除记录。验收与测试结果见 [任务看板](docs/planning/tasks.md)。

GK-037 通过 go fmt ./...、go run ./tools/build check 和 go run ./tools/build build。Windows 96 DPI、1640 × 940 及 540 × 740 实测 AutoGPT 首批 500 条共 53 轨，核对时间优先、共享父提交连线和菜单。

GK-036 通过 go fmt ./...、go run ./tools/build check 和 go run ./tools/build build。TestConsecutiveMergeNodes 核对连续合并与选中外圈。Windows 开发版 96 DPI、1440 × 820 和 540 × 740 在临时仓库核对三列布局、合并圆点、引用细线、长名称省略和表头菜单。下一项为 GK-010 大仓库性能复测。

GK-035 通过 go fmt ./...、go run ./tools/build check 和 go run ./tools/build build。Windows 开发版 96 DPI，1440 × 820 核对默认分组、单行选择器和中文快捷栏，1120 × 740 核对分支菜单，540 × 510 核对图标紧凑布局。无窗口测试覆盖旧快捷栏配置、长名称、分支定位与取消切换、搜索后恢复折叠。下一项为 GK-010 大仓库性能复测。

GK-034 通过 go fmt ./...、go run ./tools/build check 和 go run ./tools/build build。Windows 开发版 96 DPI，1440 × 820 核对工作区，540 × 510 复测两组文件首行。临时仓库验证首次提交、部分暂存、特殊路径、重命名、过期预览、钩子拒绝及保留草稿后重试。真实签名交互和超大工作区耗时待测。

GK-033 通过 go fmt ./...、go run ./tools/build check 和 go run ./tools/build build。Windows 开发版 96 DPI，1440 × 820 核对表头右键菜单、纯图标对比栏、改动附近与全文，540 × 510 复测右键启用短 SHA、时间左对齐、单栏、缩略图及空白标记。下一项为 GK-010 大仓库性能复测。

GK-032 左栏右键「切换分支」支持检出本地分支、创建或复用跟踪所选远端的本地分支。写入完成后自动刷新当前分支和提交详情。TestSwitchBranch、TestSwitchProtectsWorktree、TestSwitchBranchMenu、go fmt、build check 和 Windows 开发构建通过。96 DPI、1440 × 820 实测从 main 右键 origin/dev，确认后检查 dev、上游和历史选择。测试使用临时仓库和本地远端。下一项为 GK-010 大仓库性能复测。

GK-031 原生左栏显示真实贮藏，分组操作覆盖远端目录，定位会展开本地分支并清除遮挡目标的筛选。提交图用列底滚动条平移，状态栏显示轨道范围。go fmt、build check 和 Windows 开发构建通过。96 DPI 下 1440 × 820 实测两条贮藏、旧记录预览、全部折叠和定位，540 × 510 核对展开后四组可见。无窗口测试核对同提交多分支、分离 HEAD、读取失败、文件差异和仓库状态。下一项为 GK-010 大仓库性能复测。

GK-030 TestTabsAndScrollbars、TestPanelDrag、TestWideGraphKeepsCommitColumnsVisible、go fmt、build check 和 Windows 开发构建通过。96 DPI 实测 AutoGPT 临时仓库，1440 × 820 核对长分支名末尾和文件区向上扩展 148 像素，1840 × 820 核对左栏拉宽至 856 像素和拖窄收起，540 × 820 核对分列滚动条及上下分栏。无窗口测试覆盖双侧恢复和 540 × 510 双搜索框下的文件可见性。

GK-029 原生提交图用轨道色贯穿引用、节点外圈和右缘分段，缺图时图与详情显示同色实心首字。GitHub noreply 头像匹配支持带 `[bot]` 后缀的账号。TestGitHubAvatarURL、TestOnlineAvatars、TestGraphKeepsAuthorAvatars、go fmt、build check 和 Windows 开发构建通过。96 DPI 下用 AutoGPT 的 8 条 Dependabot 分支和共同父提交 63766ead7c 在临时仓库复测，1440 × 820 核对联网头像与离线首字，540 × 820 核对离线首字和范围外箭头。

GK-028 普通变更树和搜索结果默认展开，全部文件树默认折叠，两个范围独立保留手动折叠状态。TestFolderChangeCounts、TestFileBrowser、完整检查和 Windows 开发构建通过。1440 × 1240、96 DPI 实测 AutoGPT 833a39c0，全部文件树中 autogpt_platform 有 8 个修改，local_executor 有 5 个修改和 1 个新增，其中 tests 有 1 个修改和 1 个新增。

GK-027 文件栏按类型统计变更，支持纯图标排序与视图切换。「查看全部文件」按需加载目标提交的文件树，支持搜索和只读预览。TestSnapshot、TestFileBrowser、TestSnapshotSelection、完整检查与 Windows 开发构建通过。Windows 96 DPI 下在 1440、1120、540 × 740 窗口核对图标和复选框，无窗口测试在 540 × 510 下核对搜索结果可见。

GK-026 提交说明使用独立深色背景，按实际宽度预览四行，超出时显示带箭头的展开操作。TestDescriptionPreview、TestDetailFollowsSelection、完整检查和 Windows 开发构建通过。1440 × 880、96 DPI 实机核对了长说明预览，无窗口测试覆盖短说明、空说明、窗口缩放和重新选择。

GK-024 树形和列表改用无底色的状态图标，文件名直接跟在图标或目录后。TestChangedFileTree 已将重命名文件的预期从带箭头的文本改为原文件名，箭头由独立图标绘制。Windows 96 DPI、1440 × 740 核对了修改、删除、新增和重命名的图标、间距及增删统计。

GK-024、GK-025 通过 go fmt、build check 和 Windows 开发构建。Windows 96 DPI、1440 × 740，使用全新配置和临时仓库核对 GitHub 公开账号 Octocat 在图与详情的头像，以及新增、修改、删除和重命名图标。Gravatar 查询与缺图回退使用模拟 HTTP 验证。

GK-023 提交历史支持「回到顶部」。TestHistoryBackToTop 在 1440 和 540 逻辑像素宽度下验证按钮显隐、返回首行和保留选择。Windows 96 DPI、1440 × 740 实机核对了 AutoGPT 的悬浮按钮位置。

GK-009 状态栏显示提交总数和累计展示数，向下滚动自动续读。Windows 96 DPI 下已核对 1440 × 740 和 540 × 740，AutoGPT 显示共 26,764 条、已展示 500 条。TestScrollBeyondFirstPage 验证连续滚动，TestCommitCountFallback 验证统计超时后仍可续读。

GK-009 已通过 go fmt、build check 和 Windows 开发构建。1440 × 740、96 DPI 实机打开 AutoGPT，定位 HEAD 后共加载 11,500 条，选中第 11,425 条 ba178a73。无窗口 Ctrl+F 查询末条 f5b7d8d2，核对全部 26,764 条。十万条容量和内存待 GK-010 测量。

GK-021 快捷操作组按窗口水平居中。Windows 96 DPI 下已核对 1440 × 740 的图文布局和 860 × 740 的图标布局。`TestQuickBarCentered` 覆盖可见按钮数量变化和最小窗口宽度。

GK-020–022 在 Windows 106 DPI 实测 1440 × 860 表头拖动和 860 × 740 快捷栏设置。Ctrl+F 查提交说明及作者，Ctrl+Shift+F 查变更文件路径和增删行。快捷栏支持配置顺序、显隐、浏览后退前进，以及需确认的分支、贮藏和上游同步操作。同步测试使用本地临时远端，真实托管服务的认证与网络中断恢复待验。

GK-017、GK-008 在 Windows 开发版、106 DPI 下核对了主页 1120 × 740、AutoGPT 1600 × 900 工作台与双栏差异、600 × 740 上下布局。AutoGPT 抽样的 500 条提交有 114 轨，首屏 5 轨。无窗口测试覆盖搜索、刷新按完整 ID 恢复、切换仓库、连续切文件和 Esc 还原滚动偏移。

Windows 开发版和发布版均校验图形子系统。GK-039 无参数启动会恢复最近仓库，尚无历史时显示主页。Viva 无窗口测试覆盖目录选择、取消、重试、返回、逐条移除、重启恢复、保存失败和拖放切换。已核对 96 DPI、1120 × 740 和 540 × 510 的主页，以及 1120 × 740 工作台。系统目录选择器、资源管理器拖放和跨屏缩放待实机复测。

AutoGPT 仓库首批 500 条提交在复测时占用 134 条轨道。已核对 100% 缩放下 540 × 740、1120 × 740 和 1600 × 740 的三栏截图，以及 225% 缩放下 2548 × 1332 的 Windows 实机窗口。`TestGraphKeepsAuthorAvatars` 覆盖窄窗作者圆标，`TestNavigationFollowsRepository` 覆盖切换仓库后旧查询的成功与失败结果。选中 `46f35518fc` 后显示 11 个文件、+800、−189。`TestWideGraphKeepsCommitColumnsVisible` 覆盖 90 轨历史的列边界、平移、滚动选中和窗口缩放，`TestDetailFollowsSelection` 覆盖双栏和上下布局以及旧请求延迟返回。

本地 Windows 已通过 Go 检查、开发构建、GNU Make 发布验证和模拟 CI 分支构建。已核对空仓库摘要、版本注入与 SHA-256。临时仓库测试覆盖发布标签的主干校验。三端分支构建已通过。推送 `v主.次.补丁` 或 `v主.次.补丁-beta.N` 标签后，流水线核对主干归属与各包校验值，自动发布 GitHub Release。Beta 版标记为预发布，Latest 指向稳定版。macOS、Linux 实机交互待验收。[复现步骤](docs/engineering/development.md)

后续交接在此更新影响下一次开发的验证结果与缺口。单次任务的命令输出和复现步骤放在对应 PR 中。[协作约定](AGENTS.md)
