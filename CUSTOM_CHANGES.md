# 分支自定义改动分类（release/0.5.15）

本分支基于上游 `1c9e1b8`（v0.6.0 发布前的主线）修改，主要定制内容集中在提交 `9d83a35`。下面按**风格类**和**功能类**拆分，方便后续并入上游新版本时按需移植。

> 说明：部分文件同时包含两类改动（例如 `sidebar.go`、`app.go`、`commandbar.go`、`session.go`、`locales/*.json`）。合并时需按功能条目而不是只看文件路径。

## 一、风格类（界面 / 布局 / 交互外观）

| 编号 | 改动内容 | 主要文件 | 并入注意 |
|---|---|---|---|
| S1 | 会话标签改为窗口顶部横向标签栏；左侧只保留连接面板；连接管理器、设置、新建连接改为连接面板右上角图标；移除左下会话列表，标签右键保留“移到新窗口/移到窗口” | `internal/app/sessiontabs.go`（新增）、`sidebar.go`、`conntree.go`、`layoutview.go`、`mainwin.go`、`app.go`、`rename.go`；相关 `*_test.go` | 与上游左侧会话列表改动强冲突；原“拖拽移出/移入窗口”和列表拖拽排序已移除，旧 `sessiondrag_test.go` 用 `t.Skip` 跳过。并入新版时应基于新版 `sidebar.go`/`layoutview.go` 重新适配 |
| S2 | 布局页把“会话列表”块改名为“连接”，预设“会话在上”改名“连接在上”；布局模型和槽位逻辑未变 | `locales/en.json`、`locales/zh-Hans.json`、`locales/catalog_gen.go`、`layoutpage_test.go`、`layoutarrange_test.go` | 布局底层仍用 `blockSessions` 和 `SessionListSlot`；如果上游重构布局块，只需同步文案和渲染的 `connectionPage` |
| S3 | 命令栏改为图标按钮：发送、粘贴并发送、命令历史、分屏；“粘贴并发送”读取剪贴板并立即发送、替换当前输入 | `internal/app/commandbar.go`、`options_commandbar.go`、`internal/icons/svg/{send,clipboard-send,history}.svg`、`locales/*.json`、`commandbar_test.go` | “粘贴并发送”的行为逻辑也在此项；与命令补全改同一个 `commandbar.go`，建议先合功能补全再改按钮 |
| S4 | 系统信息从左上按钮/弹窗改为右下方底部面板标签，移除旧按钮；监控栏负载靠左、运行时间靠右放在同一行 | `internal/app/app.go`（`tabSysInfo`）、`paneltab.go`、`sysinfo.go`、`monitorparts.go`、`locales/*.json`、`sysinfo_test.go`、`paneltab_test.go` 等 | `sysinfo.go` 同时把弹窗结构改成页面状态，如有上游弹窗改动需重新适配 |
| S5 | 命令预设分组支持勾选显示/隐藏，鼠标悬停显示命令说明 | `internal/app/quickpresets.go`、`quickcmds.go`、`quickcmds_editor.go`、`locales/*.json` | 预设内容本身属于 F4；此处只算交互展示部分 |

## 二、功能类（新增能力 / 数据 / 逻辑）

| 编号 | 改动内容 | 主要文件 | 并入注意 |
|---|---|---|---|
| F1 | 新增 Telnet 与串口连接（协议选择、串口参数、连接分支、非 SSH 会话的终端与不可用页面） | `internal/config/hosts.go`、`internal/app/editor.go`、`plain.go`（新增）、`app.go`、`session.go`、`local.go`、`files.go`、`network.go`、`processes.go`、`tunnels.go`、`internal/transport/{telnet,serial}.go`（新增）、`locales/*.json`、`go.mod`/`go.sum`（串口依赖）、相关测试 | 传输层相对独立；`editor.go` 和 `locales` 与上游冲突概率高。Telnet/串口没有 SFTP、监控和命令预设登录命令 |
| F2 | 支持 SSH 会话 ZMODEM 文件传输（rz/sz，自动识别、文件选择/下载目录、传输面板进度） | `internal/zmodem/*`（新增）、`internal/app/zmodem.go`（新增）、`session.go`（包装终端连接）、`locales/*.json`、`zmodem_test.go` 等 | 相对独立，优先移植；只需留意 `session.go` 中 `openPaneShell` 的 `newPaneConn(a.zmodemConn(...))` 挂点 |
| F3 | 新增命令补全（命令/子命令/选项/说明，默认自动弹出，可在“选项 › 命令栏”关闭） | `internal/app/commandbar_complete.go`（新增）、`internal/completion/*`（新增，含 `specs.json`）、`commandbar.go`、`commandbar_data.go`、`options_commandbar.go`、`internal/config/config.go`（`NoCommandBarAutoComplete`）、`locales/*.json`、相关测试 | `commandbar.go` 与 S3 共用；`commandbar_data.go` 提供补全来源。新增上游命令或设置时需要补 `specs.json`/文案 |
| F4 | 新增 OpenWrt/路由器命令预设与扩展命令预设，按 `opkg` / `apk` 分组（apk 用于 OpenWrt 25.12+） | `internal/app/quickpresets.go`（新增）、`quickcmds.go`、`quickcmds_editor.go`、`internal/config/quickcommands.go`、`sync.go`、`locales/*.json`、`quickpresets_test.go` | 预设数据与分组逻辑在此；界面勾选/悬停见 S5。合并时若上游改动快捷命令存储结构，需要同步迁移 |
| F5 | 修复服务器监控 CPU、内存、命令列表不显示数据的问题；新增内存占用百分比和进程内存占比列 | `internal/monitor/monitor.go`、`procs.go`、`internal/app/sidebar.go`（监控面板与 `memShare`）、`processes.go`、`sysinfo.go`、相关测试 | 监控数据修复建议优先；`sidebar.go` 同时被 S1 大幅改动，需手工拆分 hunk |
| F6 | 密钥导入默认名称改为私钥所在文件夹名（`~/.ssh` 或无有效目录名时回退到文件名） | `internal/app/keyimport.go`、`keymanager_test.go` | 只改命名逻辑，密钥管理核心未动；与上游密钥功能相容性高 |
| F7 | 主机/文件夹 ID 使用原子递增时间戳，避免同一时钟刻度生成重复 ID | `internal/config/hosts.go`（`nextIDStamp`、`NewHostID`、`NewFolderID`） | 与 F1 同文件，改动很小；可在冲突时保留上游实现后单独补入 |
| F8 | 版本与文档：固定版本号为 `0.5.15`、补充 CHANGELOG 与本分支说明 | `mygo.json`、`CHANGELOG.md`、`README.md`、`README.zh-CN.md`、`CUSTOM_CHANGES.md` | 发布前按需更新，不属于运行时代码 |
| F9 | 自定义版独立身份与更新隔离：应用名 `AFinallyshell`、identifier `dev.afinallyshell.app`；配置目录改为 `%APPDATA%\afinallyshell`，凭据服务改为 `afinallyshell`；自动检查更新默认关闭，更新源改为本 fork；窗口标题/托盘名称同步改为 AFinallyshell | `mygo.json`、`updates.go`、`updates_test.go`、`internal/config/config.go`、`keychain.go`、`main.go`、`locales/en.json`、`locales/zh-Hans.json`、`locales/catalog_gen.go` | 用于和官方 Finallyshell 共存；后续改动应用名/标识或更新源时需同步 `updates_test.go` 和安装脚本生成结果 |

## 三、后续并入上游新版本的建议

1. **先合上游，再按需移植**：先把上游新版本合并到工作分支并解决编译，再按上表挑选要保留的条目，不建议直接整分支覆盖。
2. **推荐移植顺序**：
   - 优先功能类中相对独立的：F2 ZMODEM → F1 Telnet/串口 → F3 命令补全 → F4 命令预设 → F6 密钥命名 → F5 监控修复；
   - 最后处理风格类：S1 顶部会话标签/左侧连接面板 → S2 布局文案 → S3 命令栏图标 → S4 系统信息与监控栏 → S5 预设勾选交互。
3. **高冲突文件**：`internal/app/app.go`、`session.go`、`sidebar.go`、`layoutview.go`、`commandbar.go`、`quickcmds.go`、`quickcmds_editor.go`、`editor.go`、`processes.go`、`files.go`、`local.go`、`internal/config/config.go`、`internal/config/hosts.go`、`internal/config/quickcommands.go`、`locales/en.json`、`locales/zh-Hans.json`。
4. **测试注意**：`internal/app/sessiondrag_test.go` 因左下会话列表移除而跳过；`editor_test.go`、`layoutpage_test.go`、`layoutarrange_test.go`、`monitor_test.go`、`procs_test.go` 等已按本分支行为调整，移植时一并带入或按新版重写。
5. **提交拆分建议**：当前 `9d83a35` 把风格类和功能类合在一个提交里，后续新增改动建议分别使用 `style:` / `feat:` 前缀提交，方便以后单独 cherry-pick。