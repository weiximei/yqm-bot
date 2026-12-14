<p align="center">
  <img src="design-assets/readme/github-hero.png" alt="YQM Bot，开发与测试一体化的本地 AI 工作台" width="960">
</p>
<h1 align="center">YQM Bot</h1>
<p align="center"><strong>开发与测试一体化的本地 AI 工作台</strong></p>
<p align="center">
  <code>🏠 本地优先</code>&nbsp;
  <code>🤝 多 Agent 协作</code>&nbsp;
  <code>❤️ 用爱发电</code>
</p>
<p align="center">
  <img src="design-assets/readme/agent-brands-1.png" alt="Codex、Claude Code、Gemini CLI" width="300">
  <img src="design-assets/readme/agent-brands-2.png" alt="OpenCode、GitHub Copilot CLI、Qwen Code" width="341">
  <img src="design-assets/readme/agent-brands-3.png" alt="Kimi Code CLI、Pi、Google Antigravity CLI" width="263">
</p>

YQM Bot 面向需要同时写代码、做验收的开发者和小团队。你可以在 Bot 里确认需求，让 Agent 在本地仓库实现，再用 AI 测试平台把确认过的规则变成浏览器用例。多个 Agent 并行时，按项目管理会话和独立工作区。

YQM Bot 以**高性能、低内存占用**为设计目标。

* <img src="design-assets/readme/golang.svg" alt="" width="32" height="20"> **Golang** 用于开发本地核心服务。
* <img src="design-assets/readme/mygo.svg" alt="" width="32" height="20"> **MyGo** 用于构建桌面端，启动时优先复用已运行的本地服务。

## 主要想解决什么问题

需求在聊天里确认，代码在仓库里修改，验收却常常要重新整理一遍。多人或多个 Agent 同时改代码时，还容易碰到同一目录或分支。测试失败后，如果只有一条报错，研发也很难知道当时的环境、操作步骤和实际结果。

YQM Bot 把**已确认的规则、代码变更、用例和运行证据**关联到同一个项目。规则改了，可以核对受影响的用例。代码改完，可以拿同一份规则验收。测试失败后，可以从报告定位和复测。

## 🧭 使用场景

| 场景 | 可以怎么用 |
| --- | --- |
| **独立开发者从需求做到上线** | 在 Bot 里确认业务规则，带着上下文交给 Agent。开发时就起草用例，功能完成后在真实浏览器里验收。 |
| **小团队让多个 Agent 并行开发** | 按项目组织会话，为独立任务创建 Git worktree，分别检查每个任务的差异，再确认合并。 |
| **QA 在发布前做回归** | 把关键路径存成用例和套件。失败时用报告里的步骤、截图和部署版本交给研发，修复后按原用例复测。 |

## 🧩 四大模块

![YQM Bot 的四大模块。Bot 负责需求讨论，Agent 工作台负责本地开发，AI 测试平台负责浏览器验收，多 Agent 管理负责组织并行任务。](design-assets/readme/github-modules.png)

### 🤖 Bot

用单聊梳理需求，用群聊组织不同角色评审方案。把需求分析、文档整理等角色保存成可复用的 Bot。群聊支持 @ 成员、@ 全员和任务接力，确认过的上下文可交给 Agent。

![Bot 工作台设计稿，展示角色列表、群聊入口和研究助手的总结](design-assets/readme/bot-workbench.png)

### 💻 Agent 工作台

在登记的本地项目里，用对话或原生 CLI 推进一个任务。工具调用、授权和输出可以随会话查看，原生终端保留键盘交互和会话归档。修改完成后，逐行检查 Git 差异，把批注意见交回原任务，再由你确认合并。

**从对话历史继续工作。** 打开聊天记录可以回到原会话继续追问。对支持恢复的 CLI，也可以从已归档的记录回到原生终端继续工作。后续消息仍归入原会话，便于回看完整上下文。

![Agent 工作台，左侧是对话模式，右侧是原生终端模式](design-assets/readme/agent-workbench.png)

### 🧪 AI 测试平台

从需求或 Markdown 起草测试点和用例，用表单或 YAML 编辑。把多个用例编排成流程，让前一步输出成为后一步的输入，再用 Playwright 在真实浏览器里执行。失败时可查看步骤、运行配置和已保存的截图或执行轨迹，也可复制缺陷摘要给研发。用例可纳入回归套件，按定时、部署或 CI 触发。

![AI 测试编排示例，展示订单取消流程中的执行顺序与参数传递](design-assets/readme/testing-workbench.png)

*AI 测试编排示例。前一步创建的订单 ID 可以传给后续的取消和验证环节。*

### 🗂️ 多 Agent 管理

支持的 CLI 包括 **Codex、Claude Code、Gemini CLI、OpenCode、GitHub Copilot CLI、Qwen Code、Kimi Code CLI、Pi 和 Google Antigravity CLI**。

在同一个工作台配置多个 Agent，按项目在会话或终端标签间切换。可以查找历史并交接上下文。多个独立任务需要修改同一仓库时，可创建不同的 Git worktree，各自保留工作目录和变更。

![多 Agent 管理，展示项目会话、Agent 标签和代理对话历史抽屉](design-assets/readme/multi-agent-workbench.png)

## 以订单取消功能为例

团队确认付款后 15 分钟内可取消订单。Agent 按规则实现功能，AI 测试把时间边界写成用例。测试失败时，开发者沿原报告查看失败步骤和证据，修复后沿用原配置复测。

![在 Bot 确认订单取消规则，经 Agent 实现与 Git 差异审查，再用浏览器验收并按原用例复测](design-assets/readme/github-workflow.png)

## 本地优先

- **7×24 小时后台待命。** 电脑保持运行时，关闭工作台窗口后，已启动的任务仍会继续执行。重新打开工作台，即可查看进度、处理待确认事项。
- 使用你自己的 AI 连接与账号，模型请求由你掌控。
- 主题色与亮暗模式、全局悬浮导航、草稿与阅读位置保留，为长时间沉浸工作而设计。
- 用量页按来源与 CLI 统计会话、Token 与费用，成本始终可见。

## 🔁 开发与测试闭环

- 关联开发任务后，在 Bot、Agent 或终端中确认的业务规则会被自动收集，测试 Agent 同步核对已有用例。
- 缺少覆盖就新增草稿，规则变化就修订草稿，开发与用例维护并行不悖。
- 代码就绪后按最新需求快照验收，报告完整追溯「需求来源 → 用例版本 → 被测版本 → 运行结果」。
- 测试从「开发之后的关卡」，变成「与开发同时发生的质量反馈」。

## 💾 数据存储

项目、会话、Bot 配置、批注和测试产物仅保存在本机。工作台不提供将这些数据上传到云端的入口。

## ❤️ 用爱发电

YQM Bot 是个用爱发电的项目。做它的初衷很简单，把日常开发里那些反复交接、重复验证的事做得省心一点。如果它帮到了你，欢迎给个 Star。遇到问题欢迎提 Issue，愿意一起改进也欢迎提交 PR。

本项目使用 **Claude Code** 和 **DeepSeek** 辅助开发。
