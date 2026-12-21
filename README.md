<div align="center">

<img src="frontend/src/assets/logo-128.png" width="96" height="96" alt="ClipHub Logo" />

# ClipHub

**跨平台原生剪贴板历史管理器 & 本地命令自动化工作台**

*Lightweight cross-platform clipboard history manager & local command automation hub*

[![Go & Wails v3](https://img.shields.io/badge/Go%20%2B%20Wails-v3.1.0-00ADD8?style=flat-square&logo=go)](https://wails.io/)
[![Vue 3 & TypeScript](https://img.shields.io/badge/Vue%203%20%2B%20TypeScript-5.9-4FC08D?style=flat-square&logo=vue.js)](https://vuejs.org/)
[![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Windows%20%7C%20Linux-6366F1?style=flat-square)](#-下载与平台说明)
[![License: MIT](https://img.shields.io/badge/License-MIT-F59E0B?style=flat-square)](LICENSE)

</div>

---

## 🖼️ 界面预览

| 浅色主题 | 深色主题 |
| :---: | :---: |
| ![ClipHub 浅色主题](docs/screenshots/preview-light.jpg) | ![ClipHub 深色主题](docs/screenshots/preview-dark.jpg) |

---

## ✨ 为什么选择 ClipHub

大多数剪贴板工具只停留在“记录与粘贴”，而 **ClipHub** 将**全格式剪贴板历史**与**本地命令自动化引擎**融为一体：

- **不止“存与贴”，更是本地自动化工作台**：把剪贴板、当前选区和交互表单直接接入代码片段、动态模板、多语言脚本与 HTTP / 系统动作，一键清洗 URL、格式化 JSON、生成笔记或发送请求。
- **零依赖内置 JS 引擎 + 剪贴板自动改写**：内嵌 [Goja](https://github.com/dop251/goja) JavaScript 运行时，无需安装 Node.js 即可编写脚本；支持监听剪贴板变更或按关键词 / 正则自动改写并回写剪贴板（内置防循环抑制与冷却机制）。
- **原生轻量架构**：基于 **Go + Wails v3 + Vue 3 + 纯 Go SQLite（FTS5）** 构建，不打包 Electron / Chromium，启动迅速、资源占用低。
- **100% 本地与隐私优先**：历史记录、图片文件、命令与执行日志全部存储在本地；内置无痕模式、自动跳过密码管理器隐藏 / 临时内容、忽略应用列表与 Go RE2 正则敏感信息过滤。
- **真跨平台原生细节**：针对 macOS、Windows、Linux 分别适配了原生菜单栏 / 系统托盘交互、macOS 辅助功能权限引导、Wayland / X11 双栈支持与全平台原生安装包。

---

## 🚀 核心功能

### 1. 全格式剪贴板历史 & 批量粘贴工作流

- **5 种内容类型全覆盖**：
  - `纯文本 (Text)`、`富文本 (HTML)`、`RTF`
  - `图片 (Image)`：自动生成缩略图并持久化存储，同时支持识别并预览本地图片路径、macOS 截图与单张图片文件
  - `文件与文件夹列表 (Files)`：保留文件元数据与路径列表
- **11 种语义自动识别**：自动归类 `纯文本`、`链接 (URL)`、`颜色 (Color，带色块预览)`、`JSON`、`代码`、`邮箱`、`路径`、`图片路径`、`Markdown`、`XML`、`电话`。
- **SQLite FTS5 全文检索**：基于 `unicode61` 分词器的即时全文搜索，支持按内容类型、语义、来源应用、置顶 / 收藏多维度筛选，并实时高亮标记当前系统剪贴板中的活跃条目。
- **高效粘贴与复制机制**：
  - **顺序粘贴队列（Paste Queue）**：将多条历史按顺序入队，支持逆序、长按拖拽排序、单项移除，并通过全局快捷键、托盘或快捷操作逐条弹出并粘贴。
  - **合并粘贴（Merge & Paste）**：多选历史条目并自定义分隔符，一键拼接粘贴。
  - **可定制触发行为**：支持 `仅复制（默认）`、`粘贴`、`粘贴为纯文本` 三种默认操作，独立配置“触发后隐藏主面板”、粘贴后自动恢复原剪贴板以及按键延迟时序。

### 2. 四合一命令系统 & 自动化引擎

将重复文本处理、开发小工具和快捷操作收进同一个命令库，支持多级文件夹拖拽整理、内建 **Dry Run 测试面板**、**执行审计日志**与 **JSON 导入导出**。

#### 四种命令形态

| 类型 | 能力说明 | 适用场景 |
| :--- | :--- | :--- |
| **片段 (`snippet`)** | 高频静态文本一键复用 | PR Review 清单、常用签名、SQL 模板 |
| **动态模板 (`template`)** | 丰富内置变量 + 运行时交互表单 | 带日期 / UUID / 剪贴板变量的结构化笔记 |
| **多语言脚本 (`script`)** | 内嵌 **Goja JS**（零外部依赖），同时支持 Node.js、Python、Shell (`zsh`/`bash`/`sh`/`cmd`)、PowerShell、macOS AppleScript | 清洗 URL 追踪参数、格式化 JSON、文本转换 |
| **系统动作 (`action`)** | 支持 `open_url`（打开链接）、`launch_app`（启动应用）、`http`（自定义 Method / Headers / Body 请求）与 `simulate_keys`（模拟按键） | 查公网 IP、调用 Webhook、一键打开工具 |

<details>
<summary><b>展开查看：模板变量、交互表单与脚本上下文示例</b></summary>

1. **内置模板变量**：
   - 时间日期：`{{date}}`、`{{time}}`、`{{datetime}}`、`{{datetime:YYYY-MM-DD HH:mm:ss}}`、`{{timestamp}}`、`{{timestamp_ms}}`、`{{year}}`、`{{month}}`、`{{day}}`、`{{weekday}}`
   - 剪贴板与上下文：`{{clipboard}}`、`{{clipboard_html}}`、`{{clipboard_trim}}`、`{{clipboard_upper}}`、`{{clipboard_lower}}`、`{{selection}}`、`{{source_app}}`
   - 随机生成：`{{uuid}}`、`{{random}}`、`{{random:10-99}}`、`{{random_str}}`、`{{random_str:16}}`

2. **运行时交互表单模板**（全局快捷键触发时自动弹出表单输入）：
   ```text
   # {{input:title|标题|text|}}
   Date: {{date}}
   Priority: {{input:priority|优先级|select|Medium|Low,Medium,High}}

   {{clipboard}}
   ```
   > 支持 `text`、`textarea`、`select`、`number`、`checkbox`、`date` 共 6 种表单控件类型。

3. **嵌入式 JavaScript（Goja，无需安装 Node.js）**：
   ```javascript
   // 一键格式化剪贴板中的 JSON
   JSON.stringify(JSON.parse(cliphub.clipboard), null, 2);
   ```
   嵌入式 JS 可直接访问 `cliphub.clipboard`、`cliphub.clipboardHtml`、`cliphub.selection`、`cliphub.vars`、`cliphub.sourceApp`、`cliphub.readEnv()`；外部脚本（Shell / Python / PowerShell / Node.js / AppleScript）会自动注入 `CLIPHUB_CLIPBOARD`、`CLIPHUB_SELECTION`、`CLIPHUB_SOURCE_APP`、`CLIPHUB_INPUT_*` 等环境变量，并通过 `stdin` 传入剪贴板文本。

</details>

#### 触发方式、输出模式与开箱即用预设

- **4 种触发器**：`手动运行`、`全局快捷键 (hotkey)`、`剪贴板变更异步触发 (clipboard_change)`、`关键词 / 正则改写 (keyword_rewrite)`，支持按内容类型、来源应用、关键词和正则表达式精准过滤。
- **5 种输出模式**：`粘贴 (paste)`、`复制 (copy)`、`改写剪贴板 (rewrite)`、`应用内通知 (notify)`、`无输出 (none)`。
- **首次启动预置 8 条精选命令**：`Paste Current Date/Time`、`Clean Tracking Params from URL`、`Format JSON`、`Runtime Note Template`、`HTTP IP Lookup`、`Generate UUID`、`Wrap in Markdown Code Block`、`PR Review Checklist`。

### 3. 隐私保护与存储治理

- **无痕模式**：支持通过侧边栏、托盘菜单或全局快捷键随时开关，支持设置定时自动关闭；开启后托盘图标与窗口顶部横幅实时提示。
- **密码管理器与敏感内容过滤**：
  - 自动忽略密码管理器标记的隐藏 / 临时内容类型。
  - 预置忽略 1Password、Bitwarden、Keychain Access、KeePassXC，支持按应用标识或进程名自由增删。
  - 支持 **Go RE2 正则敏感规则**，命中规则的文本不会落盘。
- **精细化存储治理**：可配置最大条目数（默认 1000）、保留天数（默认 30 天）、单条体积上限（默认 10 MB）、重复内容合并、保留置顶 / 收藏、退出时自动清空历史，并内置存储分布与常用来源应用统计视图。

### 4. 原生桌面体验与界面定制

- **系统托盘 / 菜单栏深度集成**：
  - **Windows**：双击托盘图标显示 / 隐藏主界面，右键打开快捷菜单。
  - **macOS**：以 Accessory 模式常驻菜单栏（不占用 Dock 栏），Template 图标自动适配系统深浅色，点击打开菜单。
  - **Linux**：基于 StatusNotifierItem，左键切换显示 / 隐藏主界面，右键打开 D-Bus 菜单。
- **外观与本地化**：支持跟随系统 / 浅色 / 深色主题（修改即时预览）、简体中文 & English 一键切换、界面缩放、紧凑模式、自定义界面字体与代码等宽字体。

---

## ⌨️ 快捷键速查

### 全局默认快捷键

| 功能 | 默认快捷键 | 说明 |
| :--- | :--- | :--- |
| 显示 / 隐藏主界面 | `Alt+X` | macOS 下 `Alt` 对应 `⌥ Option` |
| 打开命令面板 | `Alt+Shift+V` | 打开主界面并直接进入命令页面 |
| 粘贴为纯文本 | `Ctrl+Shift+V` | 去除当前剪贴板内容格式后直接粘贴（macOS 为 `⌃ Control`） |
| 切换无痕模式 | 未绑定 | 可在「设置 → 快捷键」中自定义 |

> 所有全局快捷键及单条命令快捷键均可在设置页面中点击录制、自定义或恢复默认。

### 应用内快捷键

| 快捷键 | 功能 |
| :--- | :--- |
| `Cmd/Ctrl + 1` / `2` / `3` | 切换 历史 / 命令 / 设置 标签页 |
| `Cmd/Ctrl + ,` | 打开设置 |
| `Cmd/Ctrl + S` | 保存当前设置 |
| `Esc` | 清空搜索或隐藏主窗口 |
| `↑` / `↓` | 在历史列表中移动选择 |
| `Enter` / `Shift + Enter` | 执行默认操作（默认仅复制，可在设置中改为粘贴） / 以纯文本执行 |
| `Cmd/Ctrl + C` | 复制所选条目 |
| `Cmd/Ctrl + P` / `Cmd/Ctrl + D` | 置顶 / 收藏所选条目 |
| `Cmd/Ctrl + Backspace` | 删除所选条目 |
| `Cmd/Ctrl + F` | 聚焦搜索框 |

---

## 📦 下载与平台说明

前往 [GitHub Releases](https://github.com/wefantasy/cliphub/releases) 下载对应平台的预编译安装包（每次发布均附带 `SHA256SUMS.txt` 校验文件）：

| 平台 | 发布产物格式 | 说明 |
| :--- | :--- | :--- |
| **macOS** | Universal `.pkg` / `.dmg`（Apple Silicon + Intel） | 推荐使用 `.pkg` 安装或升级（会自动退出运行中的旧版本并在安装完成后重新启动）；使用 `.dmg` 手动替换前请先退出旧版本。默认操作为「仅复制」，无需权限即可使用；如需自动粘贴或 `{{selection}}` 选区捕获，请在「设置 → 关于」中按引导开启**辅助功能**权限 |
| **Windows** | `amd64` / `arm64` 安装包（`.exe`）与便携版（`.zip`） | 开箱即用，支持双击托盘图标快速呼出 / 隐藏 |
| **Linux** | `amd64` / `arm64` 的 `.deb`、`.rpm`、`.tar.gz` | 剪贴板读取需安装 `wl-clipboard`（Wayland）或 `xclip` / `xsel`（X11）；模拟粘贴需安装 `wtype` / `ydotool`（Wayland）或 `xdotool`（X11） |

---

## 🧱 技术栈与项目结构

| 层次 | 选型 |
| :--- | :--- |
| **桌面框架** | Go + [Wails v3](https://github.com/wailsapp/wails) (`v3.1.0`) |
| **前端界面** | Vue 3 + TypeScript + Pinia + Tailwind CSS v4 + Vue I18n + Lucide Icons |
| **本地存储** | 纯 Go SQLite（`modernc.org/sqlite` + FTS5 全文索引）+ 本地 Blob 文件存储 |
| **脚本引擎** | [Goja](https://github.com/dop251/goja)（内置 ES6+ JS 引擎）+ 外部解释器适配 |

```text
cliphub/
├── main.go                 # Wails v3 应用入口、窗口生命周期与系统托盘装配
├── internal/
│   ├── domain/             # 核心领域模型与默认配置（settings / clipboard / command）
│   ├── clipboard/          # 剪贴板监听、内容语义识别、缩略图生成与粘贴队列
│   ├── template/           # {{...}} 模板解析器与运行时表单字段提取
│   ├── runner/             # 片段 / 模板 / 内嵌 JS & 外部脚本 / HTTP & 系统动作执行器
│   ├── automation/         # 命令热键同步、剪贴板变更与关键词正则改写引擎
│   ├── storage/            # SQLite 迁移、FTS5 检索、Blob 存储与审计日志仓储
│   ├── platform/           # macOS / Windows / Linux 剪贴板、全局热键、按键模拟与焦点恢复
│   ├── service/            # Wails 绑定服务层（Clipboard / Command / Settings / Window）
│   └── assets/             # 应用图标与多平台托盘图标资源
├── frontend/src/           # Vue 3 前端界面、状态管理与中英双语国际化
├── scripts/                # 前端构建、图标生成与跨平台打包脚本
└── build/                  # macOS / Windows / Linux 打包清单与模板
```

### 本地数据目录

所有历史数据库、图片附件与命令配置均保存在各系统的用户配置目录中：

- **macOS**：`~/Library/Application Support/ClipHub`
- **Windows**：`%AppData%\ClipHub`
- **Linux**：`$XDG_CONFIG_HOME/ClipHub` 或 `~/.config/ClipHub`

---

## 🛠️ 本地开发与构建

### 环境要求

- **Go**：`1.27`（参见 [go.mod](go.mod)）
- **Node.js**：`22+`（含 `npm`）
- **Wails v3 CLI**：`v3.1.0`
- **Linux 额外编译依赖**：`libgtk-4-dev`、`libwebkitgtk-6.0-dev`、`pkg-config`

### 常用命令

```bash
# 1. 安装 Wails v3 CLI（Windows 可直接执行 go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0）
CGO_ENABLED=0 go install -tags purego github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0

# 2. 生成 TypeScript 绑定并构建前端资源
make frontend
# 等价于 ./scripts/build_frontend.sh

# 3. 构建桌面应用二进制
go build -o bin/cliphub .

# 4. 运行测试与前端类型检查
make test
npm --prefix frontend run typecheck

# 5. 打包当前平台发布产物（macOS / Linux 调用 scripts/package.sh；Windows 请使用 scripts/package.ps1）
make package

# 6. 依据 logo.png 重新生成全平台应用与托盘图标
make icons
```

---

## 📄 开源协议

本项目基于 [MIT License](LICENSE) 开源。

---

## 致谢

感谢 [LINUX DO 社区](https://linux.do/) 。
