# GitKite 设计与开发文档

[任务看板](planning/tasks.md) · [版本路线](planning/roadmap.md) · [开发上下文](../CONTEXT.md) · [协作规则](../AGENTS.md)

| 想了解什么 | 入口 |
| --- | --- |
| 下一个任务、负责人、阻塞原因、完成证据 | [任务看板](planning/tasks.md) |
| 版本目标和验收条件 | [版本路线](planning/roadmap.md) |
| 产品目标、优先级与需求验收条件 | [产品需求文档（PRD）](product/PRD.md) |
| 交互设计与 Git 操作 | [工作台](product/workbench.md) · [操作与恢复](product/operations.md) |
| 功能边界和可复现的验收场景 | [规格索引](specs/README.md) · [分支导航](specs/branch-navigation.md) · [拣选](specs/pick.md) |
| 模块职责、技术选型、构建与发布 | [技术设计](engineering/architecture.md) · [开发与 CI](engineering/development.md) |
| 测试约束、验收场景与性能实测 | [测试规范](quality/testing.md) · [性能与验收](quality/performance.md) |

接手开发时先看当前可用能力和任务记录，再按任务查阅对应设计和验收场景。新增文档按用途放入 `planning/`、`product/`、`specs/`、`engineering/` 或 `quality/`，在对应索引补充入口。

## 交互评审

工作台设计结合 GitKraken 的图形历史视图与 IntelliJ IDEA 的按对象操作方式。通过提交图、分支树或文件列表选中对象，顶部始终标出当前检出的分支。用浏览器打开样稿，所有更改只保存在本页内存中，刷新即可复原。[交互样稿](workbench.html)

1. 点「专注看图」，沿五条彩色支线追踪到共同祖先 v1.4.0。点「展开侧栏」恢复三栏。
2. 点左侧 `feature/cache`，看中央定位到该分支，当前分支仍显示 `main`。打开右侧文件，按 Esc 检查是否回到刚选中的提交。
3. 点「工作区」，打开 `cache.go`，只暂存第一个改动块。检查同一文件能否同时出现在两组中，以及两组显示的比较基准。
4. 在已暂存组检查将提交的内容，取消暂存，再回到历史。检查提交草稿和行选择。样稿包含规划到 v0.2 的按块操作。

5. 按 Ctrl 选中 sync/status、fix/parser 两行，右键打开 Cherry-pick，核对源提交和 main 目标，确认模拟拣选后试用 Undo、Redo。
6. 刷新后打开 sync/status 的 sync.go，取第 25 行改动块，核对工作区。用 Stash 暂存工作进度，再用 Pop 恢复。
