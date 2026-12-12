<h1 align="center">Nowen Reader（弄文阅读）</h1>

<p align="center">
  <img src="https://img.shields.io/github/license/cropflre/nowen-reader?style=flat-square" alt="License" />
  <img src="https://img.shields.io/github/stars/cropflre/nowen-reader?style=flat-square" alt="Stars" />
  <img src="https://img.shields.io/docker/pulls/cropflre/nowen-reader?style=flat-square" alt="Docker Pulls" />
  <img src="https://img.shields.io/docker/image-size/cropflre/nowen-reader/latest?style=flat-square" alt="Image Size" />
  <img src="https://img.shields.io/badge/Go-1.23-00ADD8?style=flat-square&logo=go" alt="Go" />
  <img src="https://img.shields.io/badge/React-19-61DAFB?style=flat-square&logo=react" alt="React" />
</p>

<p align="center">
  <strong>高性能自托管漫画 & 小说管理阅读平台</strong><br>
  Go 单二进制构建 · 轻量极速 · AI 智能辅助 · NAS 友好
</p>

<p align="center">
  <a href="./README.md">简体中文</a> ·
  <a href="./README.en.md">English</a>
</p>

<p align="center">
  <a href="#-快速开始">快速开始</a> •
  <a href="#cloudflare-workers-一键部署">Cloudflare 一键部署</a> •
  <a href="./docs/INSTALL.md">安装指南</a> •
  <a href="./docs/CONFIGURATION.md">配置说明</a> •
  <a href="./docs/API.md">API</a> •
  <a href="./docs/DEVELOPMENT.md">开发</a> •
  <a href="./docs/FAQ.md">FAQ</a>
</p>

---

> **问题反馈 QQ 群：`1093473044`**

## 💡 项目简介

Nowen Reader（弄文阅读）是一个专为 NAS 与个人服务器场景优化的自托管漫画 / 小说管理阅读平台。

| 🏆 核心优势 | 说明 |
|:---|:---|
| 💾 **极致轻量** | 内存限制 512 MB 即可流畅运行，Docker 镜像仅约 30 MB |
| 📦 **零依赖部署** | Go 编译为单个静态二进制，前端通过 `go:embed` 嵌入其中 |
| 🐳 **Docker 一键启动** | 提供通用、生产、NAS 三种 Compose 配置 |
| 🤖 **AI 智能辅助** | 可选接入 17+ LLM 供应商（含主流国内大模型） |
| 📚 **全格式覆盖** | 漫画 ZIP / CBZ / CBR / RAR / 7Z / CB7 / PDF；小说 TXT / EPUB / MOBI / AZW3 / HTML |
| 🌐 **中文原生支持** | 中英双语界面、元数据中英翻译 |
| 📱 **多端访问** | Web PWA + Flutter 原生客户端（Android / iOS / 桌面） |
| 🏗️ **多平台架构** | amd64 / arm64，覆盖主流 NAS（群晖、威联通、绿联、铁威马等） |

## ✨ 核心特性

- **📚 内容管理** — 多格式支持、自动扫描入库、标签 & 分类、合并分组、收藏 & 评分、用户级阅读状态（想读/在读/已读完）、按阅读状态筛选、元数据编辑、文件上传、批量操作、重复检测、无效清理
- **🔍 元数据抓取** — AniList / Bangumi / MangaDex / MangaUpdates / Kitsu 五大数据源，支持 ComicInfo.xml 和小说元数据自动提取
- **🤖 AI 智能辅助（可选）** — 语义搜索、智能摘要、标签 / 分类建议、封面分析、文件名解析、阅读洞察、AI 对话、章节摘要、页面翻译等 18 项能力
- **📖 阅读体验** — 漫画多种阅读模式（单页/双页/条漫/Webtoon）、图片滤镜与预设、Webtoon 双击缩放、漫画书签、小说章节渲染、PDF 渲染、继续阅读、阅读统计、阅读目标、数据导出
- **📡 协议集成** — 支持 OPDS（KOReader / Moon+ Reader 等阅读器远程串流）
- **📱 多端支持** — Web PWA + Flutter 原生客户端（Material 3 设计、手势缩放、沉浸式阅读、阅读进度同步）
- **🛠️ 部署友好** — Go 单二进制、SQLite 零配置（WAL + FTS5）、Docker 多平台镜像、多语言、深浅主题、响应式布局
- **🔐 多用户书库权限** — 按书库分配访问权限，支持公开 / 私有 / 用户组继承，无权限内容 403 友好提示

## 🚀 快速开始

三步完成最小化部署：

```bash
# 1. 下载生产配置
curl -O https://raw.githubusercontent.com/cropflre/nowen-reader/main/docker-compose.prod.yml

# 2. 一键启动
docker compose -f docker-compose.prod.yml up -d

# 3. 打开浏览器访问
# http://localhost:6680
```

首次访问会引导注册管理员账号。将漫画放入 `./comics/`、小说放入 `./novels/` 目录即可自动扫描入库。

> 🔧 需要其他部署方式？参见 [安装指南](./docs/INSTALL.md)（NAS / 源码构建 / 二进制 / Docker Hub）。

需要部署到 `https://example.com/reader/` 时，设置 `BASE_PATH=/reader`，并让反向代理保留 `/reader` 前缀。完整 Docker 与 Nginx 示例见 [子路径部署说明](./docs/INSTALL.md#部署到子路径)。

### Cloudflare Workers 一键部署

轻量自托管版适合个人书库，可部署在 Cloudflare Workers Free，无需服务器或自有域名。管理员可上传 CBZ、ZIP、EPUB、TXT、PDF 和 HTML、整理分类和创建成员账号。每个账号都有独立的阅读进度、收藏与书签。书籍和账号资料保存在自己账号下的 SQLite Durable Object。

[![Deploy to Cloudflare](https://deploy.workers.cloudflare.com/button)](https://deploy.workers.cloudflare.com/?url=https://github.com/cropflre/nowen-reader/tree/main/deploy/cloudflare)

1. 点击按钮，登录 Cloudflare 并授权 GitHub，按页面提示创建并部署自己的 Worker。
2. 在 Worker 的 **Settings → Variables and Secrets** 添加名为 `ADMIN_PASSWORD` 的 **Secret**，设置至少 12 位的密码并部署。
3. 打开生成的 `*.workers.dev` 地址，用该密码登录，点击 **上传书籍**。

单本上限 64 MiB，书库上限 3,800 MiB，并受账号剩余免费配额约束。NAS 扫描、原生客户端同步、OPDS、AI 和服务端格式转换请使用 Docker 版。也可先体验 [公开演示站](https://reader.nowen.cn/)。

- [Cloudflare 轻量版部署和使用说明](./deploy/cloudflare/README.md)

## 📚 文档导航

| 文档 | 内容 |
|:---|:---|
| [安装指南](./docs/INSTALL.md) | 5 种部署方式：Docker Hub、NAS、源码构建、二进制、Docker Compose |
| [飞牛应用包](./docs/FNOS-APP.md) | FPK 安装说明、应用中心简介、图标与打包方法 |
| [配置说明](./docs/CONFIGURATION.md) | 环境变量、站点设置、AI 配置、扫描器参数、支持格式 |
| [API 文档](./docs/API.md) | 完整的 RESTful API 参考 |
| [开发指南](./docs/DEVELOPMENT.md) | 前置条件、项目结构、Makefile 命令、技术栈、CI/CD |
| [发布指南](./docs/RELEASING.md) | GitHub 构建 Docker 与签名安卓 APK、Secrets 配置和版本发布 |
| [常见问题](./docs/FAQ.md) | 部署、权限、缩略图、PDF、AI、OPDS 等常见问题 |
| [Flutter 客户端](./flutter_app/README.md) | 移动端开发与构建说明 |

## 📸 界面预览

以下桌面与阅读器截图来自 v1.2.3 的真实运行界面，书籍与阅读记录为演示数据。

### 首页 · 继续阅读

<p align="center">
  <img src="./docs/screenshots/01-home-reading-overview.jpg" alt="首页 - 继续阅读、最近添加与书库概览" width="100%" />
</p>

### 书库与作品详情

<table>
  <tr>
    <td align="center" width="50%"><b>书库总览 · 标签与阅读进度</b></td>
    <td align="center" width="50%"><b>作品详情 · 评分与元数据</b></td>
  </tr>
  <tr>
    <td valign="top"><img src="./docs/screenshots/02-library-grid.jpg" alt="书库总览 - 漫画与小说、标签筛选、收藏和阅读进度" width="100%" /></td>
    <td valign="top"><img src="./docs/screenshots/03-book-detail.jpg" alt="作品详情 - 封面、评分、阅读状态、简介与相似作品" width="100%" /></td>
  </tr>
</table>

### 漫画与小说阅读

<table>
  <tr>
    <td align="center" width="50%"><b>漫画阅读 · 沉浸式单页</b></td>
    <td align="center" width="50%"><b>小说阅读 · 纸色主题</b></td>
  </tr>
  <tr>
    <td valign="top"><img src="./docs/screenshots/04-comic-reader.jpg" alt="漫画阅读器 - 单页阅读与页码指示" width="100%" /></td>
    <td valign="top"><img src="./docs/screenshots/05-novel-reader.jpg" alt="小说阅读器 - 章节排版与米黄色纸面主题" width="100%" /></td>
  </tr>
</table>

### 书库管理与阅读设置

<table>
  <tr>
    <td align="center" width="50%"><b>书库管理 · 目录、扫描与权限</b></td>
    <td align="center" width="50%"><b>阅读设置 · 显示模式与滤镜</b></td>
  </tr>
  <tr>
    <td valign="top"><img src="./docs/screenshots/06-library-management.jpg" alt="书库管理 - 独立漫画与小说书库、自动扫描和私密权限" width="100%" /></td>
    <td valign="top"><img src="./docs/screenshots/07-comic-settings.jpg" alt="阅读器设置 - 适应显示、页面渲染、阅读方向和图片滤镜入口" width="100%" /></td>
  </tr>
</table>

### 移动端 / PWA

<p align="center">
  <img src="./docs/移动端1.png" alt="移动端 PWA 界面" width="40%" />
</p>

## 🏗️ 架构概览

```
┌─────────────────────────────────────────────────────────┐
│              Nowen Reader Architecture                  │
├──────────────────────┬──────────────────────────────────┤
│   Frontend (SPA)     │   Backend (Go)                   │
│  React 19 + Vite 6   │   Gin + SQLite (WAL + FTS5)      │
│  Tailwind CSS v4     │   ┌─────────────────────────┐    │
│  React Router v7     │   │ Handler / Middleware    │    │
│  PDF.js              │   │ Service / Store         │    │
│                      │   │ Archive (ZIP/RAR/7Z/..) │    │
│  go:embed ──────────►│   └─────────────────────────┘    │
├──────────────────────┼──────────────────────────────────┤
│   Flutter App        │      ← HTTP API →                │
│  (Android / iOS)     │                                  │
└──────────────────────┴──────────────────────────────────┘
```

## 🛠️ 技术栈

- **后端**：Go 1.23 · Gin · SQLite (`modernc.org/sqlite`) · FTS5 · fsnotify · go:embed
- **前端**：React 19 · Vite 6 · TypeScript 5 · Tailwind CSS v4 · React Router v7 · PDF.js
- **移动端**：Flutter 3.x · Riverpod 2.x · GoRouter · Dio · Material 3
- **部署**：Docker 多阶段构建（约 30 MB） · amd64 + arm64 · GitHub Actions CI/CD

> 详细技术栈与版本说明参见 [开发指南](./docs/DEVELOPMENT.md#技术栈)。

## 🤝 参与贡献

欢迎以任何形式参与贡献：

- 🐛 [提交 Bug](https://github.com/cropflre/nowen-reader/issues)
- 💡 [发起 Discussion](https://github.com/cropflre/nowen-reader/discussions)
- 🔧 提交 Pull Request
- 🌐 国际化翻译
- 📖 完善文档

详细开发流程参见 [开发指南](./docs/DEVELOPMENT.md)。

## ⭐ Star History

如果这个项目对你有帮助，欢迎点一个 Star ⭐ 支持一下！

[![Star History Chart](https://api.star-history.com/svg?repos=cropflre/nowen-reader&type=Date)](https://star-history.com/#cropflre/nowen-reader&Date)

## 📮 联系方式

- 🐛 Bug / 功能建议：[GitHub Issues](https://github.com/cropflre/nowen-reader/issues) / [Discussions](https://github.com/cropflre/nowen-reader/discussions)
- 💬 QQ 交流群：**1093473044**
- 📢 微信公众号：**Nowen 开源实验室**

## 💖 赞赏与交流

如果 Nowen Reader（弄文阅读）对你有帮助，欢迎通过支付宝或微信赞赏支持项目持续维护。也欢迎关注微信公众号「Nowen 开源实验室」或加入 QQ 群交流使用体验、反馈问题和新功能建议。

<table>
  <tr>
    <td align="center" width="50%"><b>支付宝赞赏</b><br><br><img src="https://raw.githubusercontent.com/cropflre/nowen-note/main/frontend/src/assets/sponsor/zhifubao.png" alt="支付宝赞赏码" width="240"></td>
    <td align="center" width="50%"><b>微信赞赏</b><br><br><img src="https://raw.githubusercontent.com/cropflre/nowen-note/main/frontend/src/assets/sponsor/weixin.jpg" alt="微信赞赏码" width="240"></td>
  </tr>
  <tr>
    <td align="center"><b>微信公众号 · Nowen 开源实验室</b><br><br><img src="https://raw.githubusercontent.com/cropflre/nowen-video/main/docs/assets/branding/nowen-open-lab-wechat.jpg" alt="微信公众号 · Nowen 开源实验室" width="240"></td>
    <td align="center"><b>QQ 交流群 · 1093473044</b><br><br><img src="https://raw.githubusercontent.com/cropflre/nowen-note/main/frontend/src/assets/feedback/qq-group.jpg" alt="Nowen QQ 交流群二维码" width="240"></td>
  </tr>
</table>

> 赞赏完全自愿，不影响项目的免费开源使用。感谢每一位支持 Nowen 开源项目的朋友 ❤️

## 📄 开源协议

本项目采用 [GNU General Public License v3.0](./LICENSE)（GPL-3.0）开源协议发布。基于本项目的派生作品在对外分发时必须同样以 GPL-3.0 协议开源，并保留原作者版权声明与许可证全文。
