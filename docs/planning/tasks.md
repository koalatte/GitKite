# GitKite 任务看板

[当前能力](../../CONTEXT.md) · [产品需求](../product/PRD.md) · [版本路线](roadmap.md) · [协作约定](../../AGENTS.md) · [测试规范](../quality/testing.md)

## 领取任务

在 GitKite 项目会话中直接发给 AI，按需要选一句。

- 自动挑选并执行：「领取并完成下一个可执行任务，验收后更新看板。」
- 指定任务：「领取并完成 GK-008，按关联规格测试并记录结果。」
- 只登记负责人：「只认领 GK-008，登记后暂停。」
- 接续已有工作：「继续 GK-008，先核对交接记录和当前改动。」

手动领取时，按表格顺序选第一个依赖已完成、无人认领的「待办」，或按指定编号查找并核对依赖。把状态改为「进行中」，在「负责人 / 交接」栏填写姓名或 AI 名称与分支或会话标识，保存本页。多个会话并行时先同步看板，核对负责人。Markdown 文件本身没有并发锁。

默认一次完成一项，交接时指出下一项。

## 原生工作台导航与差异

本批任务（GK-068 至 GK-071）均已完成，详见下方「已完成」。

## 本轮 · 原生工作台内存优化

先修复关闭和刷新仓库时的历史页滞留，再测首屏绘制、提交搜索、轨道和差异的开销。按表格顺序领取，每项独立提交。下列数值为本轮对照目标，发布验收沿用 [NFR-001](../product/PRD.md#质量要求)。[样本与测量方法](../quality/performance.md#原生工作台内存复测)

| 编号 | 状态 | 入口与验收条件 | 依赖 | 负责人 / 交接 |
| --- | --- | --- | --- | --- |
| GK-052 | 已完成 | [NFR-001](../quality/performance.md#gk-052-关闭预览与仓库标签) 关闭差异和仓库标签释放大对象，复用解析行，合并后台回收。Ctrl+F 搜索至全量后关闭搜索，再按 Ctrl+W。覆盖关闭最后一页、关闭后台页和关闭其他页。旧回调仍存活时也能释放历史、图和预览，其他页的选择、滚动和草稿可恢复。 | GK-008、GK-018 | `projectTab` 显式持有 `hist *historyPage`，新增 `historyPage.release()`、`detailPanel.release()`、`diffView.release()`、`commitSearch.release()` 与 `released` 防护。通过 `TestCloseTabReleasesHistoryPage`、`TestCloseFullHistoryHeapRelease` 及全量 `go run ./tools/build check`。四轮关闭 27,154 条全量历史且保留旧闭包后活跃堆回收至 `13.96 MiB`（含测试 `rows` 切片）。 |
| GK-062 | 已完成 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) F5 刷新或[外部切换分支](../specs/branch-navigation.md)替换历史页时释放旧页。连续刷新十次后仅保留当前页的大对象。按完整 ID 恢复仍可达的选择，旧请求最后成功或失败都不能覆盖新结果。覆盖空仓库和失败重试。 | GK-052 | `reload` 与 `setHistory` 复用 `releaseHistory()` 并释放 `commit.empty` 与 `diffView`，在 `view` / `emptyView` 的 `commit.update` 后与 `content` 入口防护已释放页。通过 `TestReloadReleasesOldHistoryPage`（含 10 次连续刷新、乱序结果丢弃、空仓与失败重试、普通切标签不释放）及全量 `go run ./tools/build check`。 |
| GK-063 | 待验收 | [NFR-001、NFR-002](../product/PRD.md#质量要求) 实测仓库首屏工具栏及侧栏图标开销。对比现有绘制和保留全部图标的原型，记录三角形数、活跃堆、私有工作集、GPU 内存和滚动 P95。深浅主题、100%、125%、200% 下核对清晰度、颜色及按钮命中。 | GK-010、GK-049 | 已实现有容量上限的预栅格化位图图标缓存（`internal/workbench/icon_cache.go`，上限 256 条 / 1 MiB，切主题或缩放自动清空）并接入高频 `ui.Icon` 入口，`art.go` 复用 `folderPath`。`TestIconOverheadMeasure` 验证三角形 `17,565 → 0`，活跃堆增量 `+4.29 → +0.29 MiB`，缓存 `193.4 KiB`。待实机深浅主题、100%/125%/200% DPI 核对清晰度、GPU 内存与滚动 P95。 |
| GK-064 | 已完成 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) 在 [Ctrl+F 搜索框](../product/workbench.md) 左侧选择提交信息（默认）、用户或 ID。保留关键词切换范围，隔离正文请求，上下箭头按历史顺序循环定位，单个 × 清空或关闭。十万条末项静置可达，正文晚到保持选中提交并更新序号，Unicode 作者可查。清空、Esc、切库释放匹配集合，切回恢复选择。 | GK-020、GK-052 | TestCommitSearchScope、TestSearchLateBodyMatches、TestSearchProgressWithoutInput、TestSearchBatchPerformanceAndRelease 及跨页测试通过。十万条临时 Git 仓库从续读到定位末条用时 3.37 秒。 [二次复测](../quality/performance.md#gk-064-至-gk-067-二次改造2026-12-22) |
| GK-065 | 已完成 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) 修正 84 轨样本，使用唯一提交 ID 和后续真实父节点。核对第 65,535、65,536、65,537 条连接及下一行，保留 32 字节行结构。AutoGPT 时间与拓扑排序逐行对照，图活跃堆各 ≤ 4 MiB。 | GK-037 | TestCompactThroughOverflowAndWideLanes、TestLinkCountAcrossUint16Boundary 通过。两种排序各 27,154 行一致，图堆分别为 1.32 和 2.69 MiB。 [二次复测](../quality/performance.md#gk-064-至-gk-067-二次改造2026-12-22) |
| GK-066 | 已完成 | [FR-004](../product/PRD.md#fr-004-提交详情与文件差异) 在“查看全部文件”打开未改动的空文件应显示“空文件”，可切换文件、Esc 返回。区分加载中、读取失败、空快照。单双栏共享原文，12 万行含原文 ≤ 4 MiB，回归极短行、超大行号、复制、F7 和追溯。 | GK-033、GK-055 | TestEmptySnapshotPreview、TestDiffStoreCompressionAndEdgeCases、复制、跳转及追溯测试通过。12 万行含原文独立测量 2.76 MiB。 [二次复测](../quality/performance.md#gk-064-至-gk-067-二次改造2026-12-22) |
| GK-067 | 待验收 | [NFR-001](../product/PRD.md#质量要求) [同进程关页复测](../quality/performance.md#原生工作台内存复测)。从空主页开始，记录首次、第五次、第十次关闭 AutoGPT 后 2 秒和 30 秒的私有工作集、提交量、Go 堆和 GPU。核对多标签、刷新、十轮大 Diff、万条首屏与十万条历史、空闲 CPU 和滚动 P95。 | GK-052、GK-062 至 GK-066 | 同进程关页、十次刷新、双库、模拟大 Diff、滚动和发布版五组启动对照已测。仍需两版各五个进程的十轮关页对照、真实大 Diff 组合操作、Git 子进程峰值和 GK-063 实机验收。 [二次复测](../quality/performance.md#gk-064-至-gk-067-二次改造2026-12-22) |

## 验收与环境

| 编号 | 状态 | 验收条件 | 依赖 | 负责人 / 交接 |
| --- | --- | --- | --- | --- |
| GK-043 | 待验收 | [发布核对](../engineering/development.md#发布核对) 推送 `vX.Y.Z-beta.N` 后验证主干归属，生成八个安装包并发布为 GitHub 预发布版，Latest 指向稳定版 | GK-041 | TestCIVersion、actionlint、完整检查和 Windows 开发构建通过。使用临时文件模拟正式版、Beta 和无效标签，核对包名、校验清单和发布参数。待首次实际发布 Beta 时核对安装包和 GitHub 标记。 |
| GK-042 | 待验收 | [FR-001](../product/PRD.md#fr-001-主页与仓库管理) macOS 从主页或 ⌘O 选择仓库，确认后只打开一次并进入仓库，取消后可重新选择 | GK-001 | Codex / 01a28f0e。TestChooseFolderOnceBeforeRepaint 修复前打开两个标签，修复后只打开一个。TestChooseFolderDuringRepaint、TestHomeAndChooseFolder 和相关竞态检测通过。待 macOS 实机核对 Open 后无第二个弹窗、无闪退及取消后重选，记录窗口尺寸、缩放和截图。 |
| GK-011 | 待验收 | [NFR-002](../product/PRD.md#质量要求) Windows 实测系统目录选择、取消、资源管理器拖放和跨屏缩放，附窗口尺寸、缩放与截图 | GK-001 | Codex / 01a28f35。系统取消、Ctrl+O 重选、确认单标签、125% 和 200% 固定缩放与窄窗通过。桌面工具拦截跨窗口拖放，当前会话只有一屏。待手动从资源管理器拖入目录，在两块不同 DPI 的扩展屏间往返并补图。[记录与截图](../quality/performance.md#gk-011-windows-交互) |
| GK-040 | 待验收 | [FR-001](../product/PRD.md#fr-001-主页与仓库管理) 无参数启动从 `session.json` 恢复全部已打开的仓库标签页，非激活标签延迟加载，会话缺失或损坏时回退 `recent.json`，修复 Windows 路径大小写匹配 | GK-018、GK-039 | 会话恢复系列测试、`TestRestoreRecentRepository`、完整检查和 Windows 开发构建通过；待 Windows 实机重启核对双仓库标签恢复与延迟切换 |

## 已完成

以下记录按本地实现和验证范围填写。原生界面的系统交互、托管 CI 各有独立验收项。

| GK-039 | [FR-001](../product/PRD.md#fr-001-主页与仓库管理) 原生窗口、Windows 程序和 macOS 应用包统一使用珊瑚风筝图标，无参数启动恢复上次成功使用的仓库，可从主页逐条移除最近记录。依赖 GK-001、GK-018 | TestCoralLogoUsesRasterIcon、TestRestoreRecentRepository、TestRemoveRecentRepository、TestRecentSaveFailureKeepsRepositoryOpen、TestHomeAndChooseFolder、TestAddWindowsIcon 和 TestAddMacOSIcon 通过；go fmt、完整 build check、Windows 开发构建通过。Windows 96 DPI、1120 × 740 与 540 × 510 实测主页、增大后的图标和最近记录按钮。macOS 图标封装交叉编译检查通过。 |

| 编号 | 交付范围 | 验证结果与证据 |
| --- | --- | --- |
| GK-070 | [FR-010](../product/operations.md#冲突解决工作台) 分支旁打开冲突，逐块解决、复核并暂存，过期拒绝写入。依赖 GK-034 | `TestConflictMergeResolveAndUndo`、`TestConflictRejectsStaleWrite`、`TestConflictModifyDeleteAndCherryPick`、`TestConflictBinary`、`TestConflictWorkbenchResolveAndStage`、`TestConflictWorkbenchRejectsStaleWrite`、`TestConflictWorkbenchModifyDelete` 通过。支持 Merge / Rebase / Cherry-pick / Revert / Stash apply 识别、共同祖先展开、逐块采用左侧/右侧/保留双方/手工编辑/撤销、上一/下一冲突、删除修改与二进制冲突处理及过期拒绝写入。 |
| GK-068 | [FR-003](../specs/branch-navigation.md) 左栏工作树与子模块支持搜索、展开和打开。依赖 GK-031 | `TestRelatedWorktrees`、`TestRelatedSubmoduleIndex`、`TestRelatedCancellation`、`TestSidebarRelatedOpen`、`TestSidebarRelatedSearch`、`TestSidebarRelatedFailure`、`TestSidebarRelatedShortWindow`、`TestSidebarStashPreview`、`TestNavigationFollowsRepository`、`TestLocateBeyondFirstPage` 通过；补齐英文翻译。 |
| GK-069 | [FR-004](../product/workbench.md#原生设置) 调整代码字体、字号、行距与 Tab 后预览并持久化。依赖 GK-033 | 已提交 `b77cf02`。覆盖等宽字体、字号、行距、Tab 宽度即时预览与持久化，以及行号/追溯同步和复制保留制表符。 |
| GK-071 | [FR-004](../product/PRD.md#fr-004-提交详情与文件差异) 右栏汇总和文件行按增删数显示五格条。依赖 GK-027 | 已提交 `4dd718e`。为树形和平铺文件列表预留统计宽度，覆盖小计、比例与单侧变更。 |
| GK-061 | [FR-005](../product/workbench.md#原生工作区与提交) 勾选 Amend 回填说明并预览修改 HEAD。依赖 GK-057 | TestAmendPanel、TestWorktreeAmend 通过。覆盖普通草稿恢复、仅修改空提交说明、保留合并父提交、已暂存与磁盘内容分离、预览失效。 |
| GK-060 | [FR-007](../specs/pick.md) 右键执行 Cherry-pick，支持多选、合并提交和冲突恢复。依赖 GK-034 | TestCherryPickMenu、TestCherryPickMainline、TestPickMerge、TestCherryPickRestart、TestPickRecovery 通过。覆盖重启后继续、跳过、中止、序列过期。 |
| GK-059 | [FR-006](../product/operations.md) 快捷栏直接快进拉取，原位显示进度。依赖 GK-022 | TestPullWithoutDialog、TestQuickSync 通过。覆盖已同步、本地领先、快进与分叉。Windows 106 DPI、1236 × 817 像素核对拉取按钮转圈。 |
| GK-058 | [FR-003、FR-009](../specs/branch-navigation.md) 同步外部检出，双击切换，覆盖编辑前可选贮藏。依赖 GK-032 | TestExternalCheckout、TestDoubleClickSwitch、TestSwitchStashChoice、TestSwitchProtectsWorktree 通过。Windows 106 DPI、1236 × 817 像素核对目标行进度和 HEAD 标记。 |
| GK-057 | [FR-005](../product/workbench.md#原生工作区与提交) 统一图标目录，单框输入多行提交信息。依赖 GK-034、GK-039 | TestCoralLogoUsesRasterIcon、TestAddWindowsIcon、TestCommitPanel、TestInitialCommitPanel 通过。按新需求将摘要和正文两项输入改为检查单框及提交后两段内容。 |
| GK-056 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) 暂时移除手动作者头像和文件选择流程，保留在线加载和首字回退。依赖 GK-020、GK-025 | Windows 106 DPI、1860 × 910 像素复现取消后退出。TestCommitMenuWithoutAvatarPicker 修改前检出设置入口，修改后通过。按新需求将 TestLocalAvatar 从设置及删除图片改为核对旧文件保留且停用本地覆盖。TestOnlineAvatars 和完整检查通过，实机 Esc 后可继续浏览历史。 |
| GK-055 | [FR-004](../product/PRD.md#fr-004-提交详情与文件差异) 右键差异行号同时开关两侧逐行追溯，按各自版本显示日期和作者，切换文件清除旧结果。依赖 GK-033 | TestReadBlame、TestDiffBlame、TestDiffBlameRejectsStaleResults 和完整检查通过。Windows 106 DPI、1860 × 910 像素核对 d928000 的 home.go，两侧同步显示，右侧第 97–99 行只在新增侧标注。[跨平台回归](https://github.com/koalatte/GitKite/actions/runs/50765614337)复测时，Linux 下作者被省略后通过悬停核对全名，两个追溯用例在 DejaVu Sans、Ubuntu 字体下各通过 10 轮。 |
| GK-054 | [FR-001](../product/workbench.md) 本地发布自动识别版本标签，主页隐藏构建信息。依赖 GK-039 | TestLocalReleaseVersion、TestCIVersion、TestHomeVersion 和完整检查通过。Windows 106 DPI、1236 × 817 像素核对主页显示 `v0.0.4-beta.1`，与 Git 标签一致。 |
| GK-053 | [FR-002](../product/workbench.md) 移除状态栏的可见轨道范围，保留图列水平滚动和选中定位。依赖 GK-031 | TestWideGraphKeepsCommitColumnsVisible、TestColumnDrag 直接核对可见轨道和总数。Windows 106 DPI、1236 × 817 像素核对 13 个分支的图列和状态栏。 |
| GK-051 | [FR-001–003](../product/workbench.md) 仓库选择器切换打开的标签，合并引用展开与折叠，默认显示作者、时间，收紧时间列右侧空白。依赖 GK-035、GK-049 | TestToolbarSelectors、TestSidebarGroupActions、TestHistoryColumnDefaults、TestHistoryColumnMenu、TestHistoryDateUsesSearchSpace、TestColumnDrag、完整检查和 Windows 开发构建通过。106 DPI、1236 × 817 像素核对标签切换、按钮状态及英文日期。Linux 宽 1456 时复现表头中心被分隔线覆盖。改按节点边界和实际字宽检查，日期用例在 DejaVu Sans、Ubuntu 字体下各通过 10 轮。 |
| GK-050 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) 鼠标侧键与[快捷栏](../product/workbench.md#原生仓库页--历史与快捷操作)共用当前标签的提交访问记录，隐藏按钮后仍可前进后退，到达首尾时保留选择。依赖 GK-021 | TestMouseHistoryNavigation、TestQuickBarSettings 连续三轮通过，覆盖隐藏按钮、弹窗、写入、切换标签和后退后另选提交。完整检查及 Windows 开发构建通过。1236 × 817 像素、106 DPI，向窗口发送 XBUTTON1、XBUTTON2 消息，选中行和详情依次显示 cc56adab、87ea945c、cc56adab。 |
| GK-049 | [FR-001、002](../product/workbench.md#原生设置) 齿轮入口和分类设置，覆盖外观、布局、日期、环境、分支、头像、差异与快捷栏。依赖 GK-048 | TestSettingsPages、TestPreferenceSaveFailure、TestGroupedBranchBadge、TestAvatarProviderIsolation 通过。Windows 106 DPI 实测 1236 × 817、597 × 564，核对深浅主题、120% 文字缩放、窄窗滚动和重启恢复。 |
| GK-048 | [FR-001](../product/PRD.md#fr-001-主页与仓库管理) 原生工作台切换简体中文和 English，保存语言偏好。依赖 GK-047 | TestLanguageSettings、TestSettingsSaveFailure、TestEnglishDiagnostics 通过。Windows 106 DPI 实测切换语言、重启进入英文工作台和 597 × 564 像素窄窗提示。 |
| GK-047 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) 标题栏设置、头像开关与 GitHub 作者匹配。依赖 GK-029 | TestGitHubCommitAvatar 修复前查询次数为 0，修复后为 1，TestOnlineAvatars 通过。Windows 106 DPI、1236 × 817 像素核对 GitKite 仓库作者头像在历史与详情均可见。 |
| GK-046 | [FR-001](../product/PRD.md#fr-001-主页与仓库管理) 主页打开本地仓库、普通目录确认初始化、指定目标目录克隆。依赖 GK-001 | TestRepositoryCreation、TestCloneRepository、TestInitializeFolder、TestHomeAndChooseFolder 通过。临时仓库复测拒绝和确认、非空目录重试、克隆后 HEAD 一致。Windows 106 DPI 核对主页、克隆窗口和初始化提示。 |
| GK-045 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) 提交图慢拨精确定位，快速同向连拨增加步长，松手平稳减速，反向和直接输入清除加速。依赖 GK-044 | TestHistoryWheel、TestHistoryWheelAcceleration 连续三轮通过。普通滚轮 5 格按间隔从 180 ms 缩至 15 ms，距离从 240 增至 534 逻辑像素。Windows 1120 × 740、96 DPI 核对跨页续读和保留选择。[测试记录](../quality/performance.md#gk-045-滚轮加速与阻尼) |
| GK-044 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) 提交历史普通滚轮分帧平滑移动，连续滚动累计距离，反向立即响应，点击和定位中止动画，精细输入直接跟随。依赖 GK-009 | TestHistoryWheel、TestHistoryBackToTop、TestScrollBeyondFirstPage、TestTabsAndScrollbars 和完整检查通过。Windows 1120 × 740、96 DPI，连续 20 格滚轮的有效更新由 20 帧增至 247 帧。[测试记录](../quality/performance.md#gk-044-提交图滚轮) |
| GK-010 | [NFR-001](../product/PRD.md#质量要求) 十万条历史的跨页合并、大文件切换及 Windows 发布版首屏、内存、CPU 和帧耗时。依赖 GK-008、GK-009 | 21011c7 逐行比对 200 个合并所在的完整历史，十轮差异预览通过。热启动中位数 318.18 ms，末轮静置私有工作集 153.24 MB，空闲 CPU 0.025%。发布参数定速补测 99.75 FPS，帧间隔 P95 为 14.20 ms。[超预算项、测量口径与原始数据](../quality/performance.md#gk-010-windows-21011c7) |
| GK-001 | [FR-001](../product/PRD.md#fr-001-主页与仓库管理) 主页、目录选择、空仓库、重试、返回及最近记录 | Windows 无参数启动实测通过，`TestHomeAndChooseFolder` 和 `TestRecentSaveFailureKeepsRepositoryOpen` 通过。[窗口测试](../../internal/workbench/window_test.go) |
| GK-009 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) 跨页浏览、定位和搜索 | [分页测试](../../internal/workbench/paging_test.go) 与 TestContinueHistory 通过，覆盖连续下拉自动续读、总数与展示数更新、切库取消和跨页合并线。AutoGPT 实测定位第 11,425 条并搜索到第 26,764 条。 |
| GK-002 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) 后台读取最多 500 条提交，切库取消旧请求 | `TestReadLocalHistory` 和 `TestDropCancelsPreviousRead` 通过。[历史测试](../../internal/history/log_test.go) · [切库测试](../../internal/workbench/window_test.go) |
| GK-003 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) 单批历史的彩色提交图、作者圆标和虚拟列表，宽图独立平移并跟随选择 | `TestGraphKeepsAuthorAvatars` 在 540、1120、1600 宽度下通过。`TestBranchJoinsAfterUnrelatedRows`、`TestHistoryWithTwoBranches` 和 `TestWideGraphKeepsCommitColumnsVisible` 通过。Windows 0.1.0-dev 默认窗口 1120 × 740 逻辑像素、约 110% 缩放下实测 AutoGPT 500 条提交、134 轨，摘要、作者与日期均可见。[图布局测试](../../internal/graph/layout_test.go) · [窗口测试](../../internal/workbench/window_test.go) |
| GK-004 | Go 与 Makefile 构建、Windows 图形模式检查、发布校验 | 本地 `make release VERSION=0.1.0-dev` 通过，核对了版本、提交数量与 SHA-256。[构建测试](../../tools/build/build_test.go) · [验证逻辑](../../tools/build/verify.go) |
| GK-005 | [FR-003](../product/PRD.md#fr-003-当前分支与导航) 显示当前分支或分离 HEAD 短 ID，切库时清除旧状态。[检出点场景](../specs/branch-navigation.md#gk-005-当前检出点) | `TestReadCheckout`、`TestHomeAndChooseFolder`、`TestNavigationFollowsRepository` 和 `TestNavigationFailureKeepsHistory` 通过，覆盖空仓库、旧查询延迟成功与失败。 |
| GK-006 | [FR-003](../product/PRD.md#fr-003-当前分支与导航) 左栏可搜索和定位本地分支、远端分支和标签，范围外保留原选择。[导航场景](../specs/branch-navigation.md#gk-006-浏览引用) | `TestHistoryWithTwoBranches`、`TestSidebarSearchAndRange` 通过，已比对 HEAD、索引、工作区。Windows 0.1.0-dev 在 225% 缩放、2548 × 1332 物理像素窗口实测三栏。 |
| GK-007 | [FR-004](../product/PRD.md#fr-004-提交详情与文件差异) 紧凑历史、右侧提交说明和文件统计。根提交与空树比较，合并提交与第一父提交比较，快速切换仅展示最后一次选择 | `TestReadDetail`、`TestDetailFollowsSelection` 和 `TestDetailRetry` 通过。Windows 0.1.0-dev 在 225% 缩放、2548 × 1332 物理像素窗口实测双栏。无窗口复核 AutoGPT `46f35518fc` 共 11 个文件，+800、−189。[历史测试](../../internal/history/log_test.go) · [窗口测试](../../internal/workbench/window_test.go) |
| GK-013 | 将项目方案整理为产品需求文档，关联版本路线与任务 | 13 项功能需求和 3 项质量要求均可在路线图中定位。已校验本地链接、看板章节链接和任务编号。[产品需求文档](../product/PRD.md) |
| GK-014 | 整理功能规格及任务领取说明 | 已核对分支导航的任务链接、拣选文档引用及任务编号。[功能规格](../specs/README.md) |
| GK-015 | 将文档分工、任务管理、工程与验收约束写入协作约定 | 本地文档链接与任务编号校验通过。Go 格式化、完整检查、开发构建及 `0.1.0-dev` 发布验证通过。[协作约定](../../AGENTS.md) |
| GK-016 | [FR-004](../product/PRD.md#fr-004-提交详情与文件差异) 右侧变更文件按项目目录展示，支持逐级折叠、文件计数与提交切换 | `TestChangedFileTree`、`TestDetailFollowsSelection` 和 `TestDetailRetry` 通过。100% 缩放下核对 540 × 900、1120 × 900 和 1600 × 1020，AutoGPT `7af703bfc5` 共 15 个文件，+391、−210。Windows 0.1.0-dev 实机 1252 × 858 物理像素、106 DPI（约 110%）核对五级目录。[窗口测试](../../internal/workbench/window_test.go) |
| GK-008 | [FR-004](../product/PRD.md#fr-004-提交详情与文件差异) 文件差异、二进制提示和返回定位 | TestReadPatch、TestFileDiffReturnsToHistory、TestPatchComparison、TestDiffRejectsStaleResults 通过，覆盖切库和旧结果。Windows 上核对 AutoGPT 的 widgetStore.ts 双栏预览。 |
| GK-017 | [工作台](../product/workbench.md) FR-001–004、NFR-002 一体化标题栏、主页、工具栏、三栏及搜索 | TestWorkbenchNavigation、TestRefreshFollowsCommitID、TestWideGraphKeepsCommitColumnsVisible 通过。Windows 106 DPI 实测 1120 × 740 主页、1600 × 900 三栏和 600 × 740 窄窗。跨屏验收见 GK-011。 |
| GK-018 | [工作台](../product/workbench.md) FR-001–004、FR-011 子集、NFR-002 多项目标签、双向滚动、右键跳转、复制和 HEAD 比较 | TestTabsAndScrollbars、TestWideGraphKeepsCommitColumnsVisible、TestComparisonMenu 通过。Windows 106 DPI、1440 × 840 实测 GitKite 与 AutoGPT 双项目。 |
| GK-019 | [工作台](../product/workbench.md) FR-004 变更文件切换树形与列表，保留折叠、文件选择和差异 | TestChangedFileTree、TestFileDiffReturnsToHistory 通过。Windows 106 DPI、1440 × 840 核对 55 个变更文件的列表，600 × 740 核对窄窗树形。 |
| GK-020 | [工作台](../product/workbench.md) FR-002–004 分支标签独立列、本地头像、提交与变更搜索 | TestLocalAvatar、TestGraphKeepsAuthorAvatars、TestMatchChanges、TestComparisonMenu 通过。 |
| GK-021 | [工作台](../product/workbench.md) FR-001、FR-006、FR-009 自定义快捷栏与基础写入 | TestQuickBarCentered、TestQuickBarSettings、TestQuickActions、TestQuickSync 通过。Windows 96 DPI 验证宽窄窗口居中，106 DPI、860 × 740 验证设置。同步使用本地临时远端。 |
| GK-022 | [工作台](../product/workbench.md) FR-002、NFR-002 表头调宽与重置、轨道同步 | TestColumnDrag、TestWideGraphKeepsCommitColumnsVisible 通过。Windows 106 DPI、1440 × 860 拖宽两列，可见轨道从 4 增加至 6。 |
| GK-023 | [工作台](../product/workbench.md) FR-002 提交历史滚动后点击「回到顶部」返回首行，保留选择。依赖 GK-003 | TestHistoryBackToTop 通过。Windows 96 DPI、1440 × 740 核对了按钮位置。 |
| GK-024 | [工作台](../product/workbench.md) FR-004 详情树形与列表左侧按 Git 文件状态显示无底色图标。依赖 GK-019 | TestReadDetail、TestChangedFileTree 通过，覆盖空文件、只追加行、二进制删除、重命名及两种视图的文件名。Windows 96 DPI、1440 × 740 核对铅笔、加减号和箭头。 |
| GK-025 | [工作台](../product/workbench.md) FR-002、FR-004 提交图与详情自动加载头像，支持本地覆盖、缺图回退和关闭联网。依赖 GK-020 | TestOnlineAvatars、TestLocalAvatar 通过。Windows 96 DPI、1440 × 740 首次打开临时仓库，图与详情均显示 GitHub 的 Octocat 头像。 |
| GK-026 | [工作台](../product/workbench.md) FR-004 提交详情区分标题、说明和展开操作，按实际换行决定是否折叠。依赖 GK-007 | TestDescriptionPreview、TestDetailFollowsSelection 通过。Windows 96 DPI、1440 × 880 核对四行预览和展开按钮。 |
| GK-027 | [工作台](../product/workbench.md) FR-004 文件栏显示分类统计，使用图标排序和切换视图，可查看并搜索全部文件。依赖 GK-019、GK-024 | TestSnapshot、TestFileBrowser、TestSnapshotSelection 通过，覆盖历史内容、排序、切换、搜索、失败重试和过期结果。Windows 96 DPI、1440 × 740、1120 × 740、540 × 740 核对两组图标和全部文件状态。 |
| GK-028 | [工作台](../product/workbench.md) FR-004 仅全部文件树默认折叠，变更树默认展开，汇总各级变更，支持全部展开和折叠。依赖 GK-027 | TestChangedFileTree、TestFolderChangeCounts、TestFileBrowser、TestDetailFollowsSelection 通过。Windows 96 DPI、1440 × 1240 核对 AutoGPT 833a39c0 的 13 个修改和 1 个新增。 |
| GK-029 | [工作台](../product/workbench.md) FR-002、FR-004 原生提交图分支色带、右缘分段、实心首字及 GitHub 机器人头像。依赖 GK-022、GK-025 | TestGitHubAvatarURL、TestOnlineAvatars、TestGraphKeepsAuthorAvatars 通过。Windows 96 DPI、1440 × 820 核对 AutoGPT 八条 Dependabot 分支头像、色带和离线首字，540 × 820 核对窄窗箭头。 |
| GK-030 | [工作台](../product/workbench.md) FR-002–004 原生历史分列横向滚动，摘要省略，分组与详情上下拖动，左右栏自由调宽、拖窄收起并可恢复。依赖 GK-018、GK-022、GK-029 | TestTabsAndScrollbars、TestPanelDrag、TestWideGraphKeepsCommitColumnsVisible 通过。Windows 96 DPI 实测 1440、1840 和 540 × 820，核对分列滚动、左栏拉宽收起与上下拖动。 |
| GK-031 | [FR-002、FR-003、FR-009](../product/PRD.md) [分支导航](../specs/branch-navigation.md) 显示贮藏列表与详情，全部折叠、展开和定位当前分支，移除轨道左右移按钮。依赖 GK-006、GK-030 | TestReadStashes、TestSidebarStashPreview、TestSidebarGroupActions、TestSidebarDetachedWithStashFailure、TestLocateBeyondFirstPage、TestWideGraphKeepsCommitColumnsVisible 通过。Windows 96 DPI 实测 1440 × 820 和 540 × 510，核对旧贮藏预览、分组收放和当前分支定位。 |
| GK-032 | [FR-009](../product/PRD.md#fr-009-分支切换与贮藏) [分支导航](../specs/branch-navigation.md) 右键切换本地分支或检出远端跟踪分支，确认后刷新检出点，冲突时保留编辑。依赖 GK-021、GK-031 | TestSwitchBranch、TestSwitchProtectsWorktree、TestSwitchBranchMenu 通过。Windows 96 DPI、1440 × 820 验证 origin/dev 右键菜单、预览、检出、上游及 HEAD 刷新。 |
| GK-033 | [FR-002、004](../product/workbench.md) 右键历史表头设置可见列，右侧搜索，时间列左对齐。对比栏使用纯图标，隐藏补丁头，单栏和双栏均可切换全文与改动上下文，支持缩略图、空白标记、上下跳转。依赖 GK-008、GK-020 | TestDiffControls、TestFullDiffNavigation、TestHistoryColumnMenu、TestColumnDrag、TestFileDiffReturnsToHistory 通过。Windows 96 DPI、1440 × 820 核对列设置、SHA 和四处修改的历史文件，点击缩略图后缩至 540 × 510，核对第三处修改及空白标记。 |
| GK-034 | [FR-005](../product/PRD.md#fr-005-按文件暂存与提交) 原生工作区按文件预览、暂存与撤回，确认提交完整索引，失败保留草稿。依赖 GK-033 | TestWorktreeCommit、TestWorktreeRejectsChangedPreview、TestWorktreeBlockedAndBinary、TestCommitPanel、TestInitialCommitPanel 通过。Windows 96 DPI、1440 × 820 和 540 × 510 核对工作区两组文件和表单。 |
| GK-035 | [FR-001、FR-003、FR-005、FR-009](../product/PRD.md) [工具栏](../product/workbench.md) 仓库与分支选择器取代标题栏检出点，中文快捷栏中间打开提交面板，[左栏](../specs/branch-navigation.md)默认只展开本地分支。依赖 GK-021、GK-031、GK-034 | TestToolbarSelectors、TestQuickBarCentered、TestQuickBarLegacyCommit、TestSidebarDefaultGroups、TestCommitPanel 通过。Windows 96 DPI 实测 1440 × 820、1120 × 740、540 × 510。 |
| GK-036 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) [原生历史](../product/workbench.md) 默认三列、加宽提交图、引用细线、长引用省略并移除引用横滚、轨道色头像与合并圆点。依赖 GK-029、GK-030、GK-033 | TestGraphKeepsAuthorAvatars、TestConsecutiveMergeNodes、TestHistoryColumnMenu、TestTabsAndScrollbars、TestWideGraphKeepsCommitColumnsVisible、TestColumnDrag 通过。Windows 96 DPI 实测 1440 × 820 和 540 × 740。 |
| GK-037 | [FR-002](../product/PRD.md#fr-002-提交历史与分支图) [原生历史](../product/workbench.md) 默认按提交时间排列，表头可切换拓扑优先。复用共同父提交轨道，压缩行高与轨距，跨页维持选择和连线。依赖 GK-009、GK-036 | TestInterleavedHistory、TestHistoryOrderKeepsSelection、TestMergeReusesPendingParent、TestPagedGraphMatchesWholeHistory 通过。Windows 96 DPI 实测 AutoGPT 1640 × 940 及 540 × 740。 |
| GK-038 | [托管流水](../engineering/development.md#托管流水) 推送、PR 或手动运行时分别验证 Windows、macOS、Linux 原生构建，上传应用包和校验文件。依赖 GK-004 | actionlint、Windows 检查和 WSL Ubuntu 测试通过。[三端构建](https://github.com/koalatte/GitKite/actions/runs/50488686277) 全部成功，产物已上传。 |
| GK-012 | 验证分支构建、发布标签触发和下载产物校验值。依赖 GK-004 | [主干](https://github.com/koalatte/GitKite/actions/runs/50500234959)与[标签](https://github.com/koalatte/GitKite/actions/runs/50500767883)均通过。下载的 `SHA256SUMS` 与八个发布附件的 GitHub 摘要逐项一致。 |
| GK-041 | 六个原生任务打包 macOS、Windows 和 Linux 的 x64、ARM64 版本。依赖 GK-004、GK-012 | [v0.0.2](https://github.com/koalatte/GitKite/releases/tag/v0.0.2) 已发布两个 DMG、两个 NSIS、两个 DEB、两个 RPM 和 `SHA256SUMS`。DMG 挂载、NSIS 静默安装、DEB 安装、RPM 依赖及程序比对均通过。 |

## 更新规则

1. 新任务沿用 `GK-编号`，取下一个可用编号，写清入口、预期结果和依赖。产品任务在验收条件前链接对应的功能需求（FR）或质量要求（NFR）。按优先级插入对应表，保留原编号。版本目标见[路线图](roadmap.md)。
2. 开始时将「待办」改为「进行中」，填写执行者和分支或会话标识。接续已有工作时先核对改动和交接说明。多人并行时，通过共享分支或关联 Issue 确认认领情况。
3. 缺少验收结果时标「待验收」，写明还需验证的场景。遇到阻塞时标「阻塞」，写下原因、恢复条件和下一步。恢复后按实际进度更新状态。
4. 逐项验收通过后，将原行移入「已完成」，保留编号和范围，附测试名称、运行结果或可复核的记录。发现回归时，按原编号重新打开并写下复现步骤。
5. 本页维护任务状态。Issue 和 PR 引用任务编号，保存讨论及详细验证记录。需要确认是否已合并或发布时查对应 PR 和发布记录。
