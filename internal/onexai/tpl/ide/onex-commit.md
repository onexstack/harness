---
description: Generate conventional commit (English) with concise body summarizing core changes, then commit and optionally push
argument-hint: "[message-or-hint] [--push] [--paths <files>]"
allowed-tools: Bash, Read
---

# 自动提交工具

根据当前 git 改动自动生成 conventional commit（英文），在 body 中分点总结核心功能或架构变更，并完成提交（可选推送）。

## 参数说明
- `[message-or-hint]`：可选自定义提示词（如 `/commit "重构鉴权模块"`），用于指导 message 与 body 的生成
- `--push`：提交成功后推送当前分支（`git push origin HEAD`）
- `--paths <files>`：只提交指定文件（可多传），未传时 `git add -A`

## 执行步骤

### 1. 前置检查
- `git rev-parse --is-inside-work-tree` 确认位于 git 仓库，否则报错退出。
- `git config user.name` / `git config user.email` 已配置，未配置则报错并提示设置方式。
- `git status --short` 与 `git diff --cached --stat` 确认工作区状态。

### 2. 收集改动信息
- `git status --short`（查看 staged / unstaged / untracked）
- `git diff HEAD` 与 `git diff HEAD --stat` 获取完整改动
  - 若 diff 超过 500 行：先看 `--stat` 与文件名列表，再按需查看关键文件 diff，避免一次性倾倒全部内容
- 若指定了 `--paths`：额外查看这些文件的 `git diff HEAD -- <files>`

### 3. 无改动判断
- staged 与 unstaged（含 untracked）都为空 → 回复"没有可提交的改动"，结束。

### 4. 生成 commit message（含 body）

**确定 type（优先按分支名）**
- 用 `git rev-parse --abbrev-ref HEAD` 获取当前分支名，取第一个 `/` 之前的部分作为前缀
  （如 `feat/chat-tui-enhancements` → `feat`）；前缀匹配忽略大小写。
- 按下表将分支前缀映射为 conventional commit 的 type，命中时直接采用：
  | 分支前缀 | type |
  |---|---|
  | feat/, feature/ | feat |
  | fix/, bugfix/, hotfix/ | fix |
  | refactor/ | refactor |
  | perf/ | perf |
  | test/ | test |
  | chore/, release/ | chore |
  | docs/ | docs |
  | ci/ | ci |
  | build/ | build |
  | style/, revert/, experiment/, spike/ | refactor |
- 若分支前缀不在表中（如 `main`、`master`、`develop` 或无 `/` 的分支），回退为根据改动内容推断 type。

**Subject（标题/第一行）**
- 英文、单行、≤ 72 字符（含前缀）
- 前缀 type 优先取上面「按分支名」映射的结果；仅在未命中分支映射时，才从 `feat:` / `fix:` / `refactor:` / `chore:` / `docs:` / `perf:` / `test:` / `build:` / `ci:` 等中按改动内容选择
- 内容具体，避免空泛（如 `update code`、`fix bugs`）
- 命令式语气，不加句号结尾

**Body（正文）**
- 当改动涉及**核心功能或架构级变更**时，用空行与 Subject 分隔后写入 body
- 使用 `- ` 分点总结，**每点一行、简洁具体**，聚焦：
  - 新增/调整的功能点
  - 架构或依赖变更（模块拆分、接口变化、数据模型调整、关键配置等）
  - 对使用者或系统行为有实质影响的注意事项
- **最多 15 条**；单条尽量 ≤ 72 字符
- 内容与 Subject 互补，不重复拼凑

**何时省略 body**
- 纯格式、注释、文档拼写、依赖版本小 bump、无明显功能/架构影响的琐碎改动 → 仅保留一行 Subject

**禁止项**
- 不追加 `Co-authored-by`、`Signed-off-by` 等 trailer，不写 footer

### 5. 暂存与提交
- 未指定 `--paths`：`git add -A`
- 指定了 `--paths`：`git add -- <files>`（若有 body，用 `git commit -m "<subject>" -m "<body>"` 或 `git commit -F -` 传入完整 message）
- 执行 `git commit -m "<subject>"` 或等效方式提交（确保 subject 与 body 的空行分隔正确）

### 6. 收尾与输出
- 提取并输出：短 hash、Subject、Body（如有）、`git status --short` 确认工作区干净
- 若指定 `--push`：`git push origin HEAD` 并展示结果

## 安全约束
- 禁止 amend / rebase / force push / 切换分支 / 修改历史
- 不绕过 pre-commit hook；hook 失败时原样展示错误并停止
- commit 失败：原样展示错误，不掩盖、不自动重试、不擅自修改
