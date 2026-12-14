# Bot 工作台原始素材

来源：[Figma · 02 Bot 工作台](https://www.figma.com/design/XsCS4NZICbFchAU43ZUypx/bot-ai?node-id=208-724)。通过 Figma MCP 返回的临时下载源落地，运行时仅引用本地构建资源，不在源码保存临时 URL。

`portraits/` 保存研究员、写作者、开发者、设计师、协调机器人和顾问的独立原图。头像选择器按角色 ID 引入，所有角色共用 `BotAvatar` 的圆形容器与实际尺寸，保留图片自身淡彩。[手绘头像组件](https://www.figma.com/design/XsCS4NZICbFchAU43ZUypx/bot-ai?node-id=4050-5465&m=dev)

| 文件                                                       | Figma 角色／图层                                                 | 实际使用与几何                                                                                          |
| ---------------------------------------------------------- | ---------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `avatars.png`                                              | Avatar：208:229，Research／Writer／Builder／Planner／General     | BotAvatar；3×2 原图，40px 容器，群聊按 27px 错位组合                                                    |
| `extra-avatars.png`                                        | Bot avatar / 01 月芽：289:197；头像选择器 293:1057               | BotAvatar；4×3 原图，保留 12 个扩展角色；幸运头像按原稿额外裁切                                         |
| `codex.svg`、`claude.svg`                                  | Brand/Codex 301:242、Brand/Claude Code 301:250                   | 单聊工具、模型菜单、列表品牌；14／16／18px 槽，Claude 保留原色                                          |
| `collapse.svg`                                             | 收缩侧栏 275:497                                                 | 标题栏 20px 图标槽，有效路径内缩                                                                        |
| `cpu.svg`、`cpu-ring.svg`、`memory.svg`、`memory-ring.svg` | 系统占用 519:7650                                                | CPU 与内存图标为 20px；18px 进度环按 Go 的实时占用绘制                                                  |
| `reasoning.svg`                                            | Web 模型与思考等级 3085:33847 内的 ActionIcon16/brain/Foreground | 模型入口 16px 槽；沿用原图并继承主题前景                                                                |
| `search.svg`                                               | Icon/search 208:68                                               | 20px 槽位、原 Group 路径 16px；搜索输入的绝对包装层不参与行高                                           |
| `add-bot.svg`、`new-chat.svg`、`more.svg`、`chevron.svg`   | 新增 Bot、358:491、448:993、208:74                               | 对应新增、会话加号、设置省略号、模型下拉；沿用原始路径内缩，不重画                                      |
| `running.svg`、`waiting.svg`、`unread.svg`                 | List execution status 1372:2544、Unread indicator                | 执行环 12px、等待标记 10px，置于 18px 头像右下容器；未读 8px 独立在行右侧                               |
| `input-plus.svg`                                           | 输入功能 341:356                                                 | 输入功能 20px；新版发送／停止使用下表的 16px 动作原图                                                   |
| `paperclip.svg`、`target.svg`、`teach.svg`                 | 输入菜单 427:2339                                                | 20px 槽，分别对应附加文件、做到完成、教任务                                                             |
| `menu-bot.svg`、`templates.svg`、`group.svg`               | 新增菜单 436:2654                                                | 20px 槽，分别对应创建、模板和群聊                                                                       |
| `shield.svg`                                               | Icon/shield-check 208:96                                         | 授权卡、授权说明的 20px 槽，保留 Group 内缩                                                             |
| `check-check.svg`、`file.svg`、`arrow-right.svg`           | 结果确认 352:973                                                 | 20px 槽，对应确认、文件及查看；文件 Group 按原始内缩                                                    |
| `list-more.svg`、`list-edit.svg`、`list-trash.svg`         | 1783:3513、菜单项 1783:3543／1783:3551；列表菜单 1789:3500       | 新版原始 SVG，均置于 16px 槽；更多按钮 24px，时间／动作占位 28px；BotIcon mask 使用主题前景和危险语义色 |
| `book.svg`                                                 | Icon/book-open 208:169                                           | 模板包含内容的 20px 图标                                                                                |

PNG 不重绘、不染色、不缩放覆盖整页。SVG 文件保持原始根宽高和路径；BotIcon 使用原文件的 alpha mask 继承语义颜色，有效容器尺寸与裁切单独声明。原生窗口按钮和既有悬浮导航继续使用既有实现，没有重复绘制系统控件。

历史抽屉原始资源位于 `../navigation/history-*.svg`。交接按钮的 `../navigation/history-handoff.svg` 与 Web 画板 3085:34435 的原始 16px Action icon 字节一致，使用主题前景。

## 2026-12-07 动作图标更新

以下 18 个文件直接下载自本次设计上下文的 `Action icon` 图层。均保持原始 16×16 根属性、1.5px 描边及路径；通过 `BotIcon` 的 alpha mask 继承所在按钮的前景色。主题切换不修改 SVG，危险／主按钮分别消费已有语义颜色。文字按钮的图标槽为 16px，图文间距为 4px。未修改原有 20px 导航和菜单图标。

| 文件                  | Figma 节点／图层                            | 使用位置                                     |
| --------------------- | ------------------------------------------- | -------------------------------------------- |
| `action-grid.svg`     | `I211:293;340:343` · layout-grid            | 全部筛选、模板全部分类、使用模板             |
| `action-mail.svg`     | `I211:295;340:355` · mail                   | 未读筛选                                     |
| `action-send.svg`     | `I211:457;208:392;340:331` · arrow-up       | 发送，替换旧版发送原图                       |
| `action-image.svg`    | `I293:891;293:260;340:343` · image          | 选择／更换头像                               |
| `action-cancel.svg`   | `I293:891;293:291;340:343` · x              | 取消、拒绝本次                               |
| `action-bot.svg`      | `I293:891;293:293;340:331` · bot            | 创建 Bot                                     |
| `action-save.svg`     | `I211:706;340:331` · save                   | 保存新版本、保存群聊、保存设置               |
| `action-code.svg`     | `I436:2761;433:908;340:355` · code          | 编程分类                                     |
| `action-flask.svg`    | `I436:2761;433:912;340:355` · flask-conical | 研究分类                                     |
| `action-pen.svg`      | `I436:2761;433:916;340:355` · pen-line      | 写作分类                                     |
| `action-user.svg`     | `I436:2761;433:920;340:355` · user-round    | 个人助理分类                                 |
| `action-users.svg`    | `I436:2806;433:1043;340:331` · users        | 创建群组                                     |
| `action-reset.svg`    | `I448:1064;340:343` · rotate-ccw            | 重置对话设置                                 |
| `action-trash.svg`    | `I1789:5519;1783:3655;340:367` · trash      | 删除 Bot／群聊确认                           |
| `action-check.svg`    | `211:733` · check                           | 允许本次                                     |
| `action-stop.svg`     | `211:733` · square                          | 停止执行（仅隔离设计预览），替换旧版停止原图 |
| `action-continue.svg` | `352:973` · circle-play                     | 继续处理（仅隔离设计预览）                   |
| `action-plug.svg`     | `572:7400` · plug                           | 不可用群成员的检查连接                       |

映射与调用保持在 Bot 私有目录，公共 Button、App 外壳及 Agent 页面无需依赖这些文件。分类图标使用 `Record<BotTemplateCategory, BotIconName>` 穷尽映射，新增分类时由类型检查提示补齐。

新增 Bot 的 `field-help.svg` 来自 `2349:4370`（ActionIcon16/circle-question-mark/Muted），原始 16×16／1.5px SVG；使用在 `BotFieldHelp.vue` 的 20px 命中区，形状不改，mask 继承 muted 前景，悬浮／固定时继承 foreground。Lucide 授权文本随附于 `icons-LICENSE.txt`。对应 Figma 规范 `2351:4415`。
