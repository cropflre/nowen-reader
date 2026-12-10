# 飞牛应用中心上架资料

应用名称：弄文阅读

一句话简介：把飞牛 NAS 里的漫画和小说整理成私人书架，换台设备也能接着读。

## 应用简介

**把飞牛 NAS 里的漫画和小说，变成随手可读的书架。**

把漫画和小说放进飞牛共享目录，弄文阅读会自动扫描入库。打开浏览器，就能按封面挑书、用标签找书，也能接着上次的进度读。弄文阅读免费开源，书籍和阅读记录保存在自己的 NAS。

## 主要功能

- **漫画和小说都能读。** 漫画支持单页、双页和竖向滚动，小说按章节阅读。支持无 DRM 的本地文件，包括 ZIP、CBZ、CBR、RAR、7Z、CB7、PDF 漫画及 TXT、EPUB、MOBI、AZW3、HTML 电子书。
- **藏书多，也好找。** 按封面浏览，用标签、收藏和评分整理书架。支持编辑书籍信息、批量管理和重复检测。
- **换个屏幕，接着读。** 电脑、平板和手机都能用浏览器打开书架，同一账号同步阅读进度。也支持 PWA、配套客户端及兼容 OPDS 的第三方阅读器。
- **全家共用一台飞牛，各读各的。** 为家人分别创建账号，按书库分配访问权限，每个人都有自己的阅读状态和进度。

按需配置 AI 服务，可使用语义搜索、智能摘要和标签建议。AI 与在线元数据服务需要联网，AI 服务可能另行收费。

## 安装与使用

本 FPK 为 Docker 应用包，安装时需要联网拉取镜像；镜像包含 amd64 与 arm64 版本。默认访问地址为 `http://飞牛IP:6680`，也可点击飞牛桌面图标打开。

首次访问按页面引导创建管理员账号。安装后，应用创建 `nowen-reader` 共享目录；将漫画放入其中的 `comics` 文件夹，将小说放入 `novels` 文件夹。也可通过网页上传书籍。数据库和缩略图缓存放在应用的运行时数据目录，与共享书籍分开保存。

默认挂载应用自己的 `nowen-reader` 共享目录（容器内路径 `/library`）。如需接入 NAS 上其他已有书库或远程挂载（网盘）目录，可在飞牛「应用设置 → 可访问的文件」中添加对应目录并重启应用；应用会自动读取飞牛注入的 `TRIM_DATA_ACCESSIBLE_PATHS`，按原路径透传挂载进容器，随后即可在弄文阅读 WebUI 的书库设置中直接粘贴原路径添加书库。卸载前请备份书籍和应用数据，并仔细确认飞牛卸载界面的数据清理选项。

## 项目信息

- 项目主页：<https://github.com/cropflre/nowen-reader>
- 问题反馈：<https://github.com/cropflre/nowen-reader/issues>
- QQ 交流群：1093473044
- 微信公众号：Nowen 开源实验室
- 开源协议：GPL-3.0

## 图标设计

深海军蓝底上，白色书页折出 Nowen 的 N，亮蓝色右页用一道分格呼应漫画。飞牛图标采用透明圆角，保留纸白与亮蓝的对比，方便在桌面小尺寸下识别。

源图：`docs/assets/nowen-reader-fnos-icon.png`。飞牛包使用 64、256 像素 PNG，另提供 512 和 1024 像素版本用于上架。Web 和 Flutter 客户端沿用同一图形，iOS 和支持系统裁切的 Web 图标使用不透明底色。

使用内置 imagegen 生成。完整生成提示词见 `docs/assets/nowen-reader-fnos-icon-prompt.txt`。

## v1.2.4 更新说明（相对 v1.2.3）

- **书库管理与大书库性能**：增加书库子目录浏览、分页与系列层级管理能力，改进大规模图书列表的加载和定位。
- **标签筛选与展示**：改善作品标签点击筛选、颜色显示及书库标签刷新体验。
- **Web 阅读与管理**：优化作品详情、书架和目录导航相关交互与数据一致性。
- **Android 客户端**：修复小说阅读页面底部文字裁切和页码遮挡；此修复属于单独的 Android APK，**不包含在飞牛 FPK 包体内**。

飞牛 FPK 为 Docker 自托管服务端/Web 应用，安装时拉取固定的 `v1.2.4` 双架构镜像；已有数据目录不应在升级时被清空。首次升级前建议备份数据库和书库。

## 打包

GitHub Actions 的 **Build signed fnOS FPK** 在稳定版 **Release Docker & Android** 成功后自动运行。已有稳定版也可在该工作流中输入版本号手动重打。工作流核对正式标签、Docker Hub 镜像的源码与双架构信息，并将签名包保存为 Actions 产物 `release-fpk`。

本地打包使用 Python 3、OpenSSL 和官方 fnpack 1.3.4。传入飞牛开发者中心签发的证书及对应私钥。

```bash
python3 scripts/fpk/build-fpk.py --fnpack /path/to/fnpack \
  --signing-key /path/to/developer.key --signing-cert /path/to/developer.crt
```

输出 `nowen-reader-<版本>-fnos-signed.fpk`、`SHA256SUMS` 与 `package-info.json`。本地默认版本及镜像摘要见 `scripts/fpk/release.json`。GitHub 的签名材料来自 `release-fpk-signing` 环境中的 `FNOS_DEVELOPER_KEY` 和 `FNOS_DEVELOPER_CERT` Secrets。 应用中心简介来自 `scripts/fpk/app-description.html`。打包脚本会检查归档中的配置、脚本权限和图标，并写入构建记录。

`install_init` 不创建数据目录；平台准备好应用运行时目录和权限后，由 `install_callback` 以应用用户身份创建数据库目录及 `cache/thumbnails`、`cache/pages`。升级时沿用已有数据目录。

Linux 下可运行安装时序回归测试，覆盖平台尚未创建应用目录、回调目录权限和重复初始化保留数据的场景：

```bash
python3 -B scripts/fpk/test_lifecycle.py -v
```

包结构遵循飞牛官方文档：[Docker 应用案例](https://developer.fnnas.com/docs/examples/docker/)、[Manifest](https://developer.fnnas.com/docs/core-concepts/manifest/)、[应用资源](https://developer.fnnas.com/docs/core-concepts/resource/)。本地打包和容器测试不能代替真实飞牛设备的安装、启动、升级与卸载验收。

## 原生版 FPK（无需 Docker）

原生版由飞牛应用中心直接管理 Go 服务。Web 页面和 SQLite 已内嵌，包内含 7-Zip、Poppler、MuPDF、WebP 和 FFmpeg 工具。手动安装时按设备架构选择对应文件。

| 飞牛设备 | Linux 架构 | 正式包 |
| --- | --- | --- |
| Intel 或 AMD | `amd64`（`x86_64`） | `nowen-reader-<版本>-fnos-native-amd64-signed.fpk` |
| ARM 64 位 | `arm64`（`aarch64`） | `nowen-reader-<版本>-fnos-native-arm64-signed.fpk` |

在飞牛「应用中心 → 手动安装」选择 FPK。安装后从桌面打开「弄文阅读（原生版）」，也可访问 `http://飞牛IP:6681`。首次访问创建管理员账号。默认书库在 `nowen-reader-native` 共享目录下的 `comics` 和 `novels`。授权另外的 NAS 目录后，可在弄文阅读中按目录原路径添加书库。原生版使用独立的应用 ID、数据目录和端口，可以和 Docker 版并存。已有 Docker 版用户可先授权原有书籍目录，再在原生版中添加书库；现有账号、阅读进度和其他数据库记录留在原实例。

原生版升级沿用其数据库和共享目录。数据库位于 `${TRIM_PKGVAR}/data/nowen-reader.db`，应用配置与缓存位于 `${TRIM_PKGVAR}/cache`，进程日志位于 `${TRIM_PKGVAR}/logs/server.log`。应用以飞牛分配的应用用户运行，目录权限和卸载时的数据保留选项由飞牛管理。

### 本地构建和验证

需要官方 fnpack 1.3.4、Python 3.12+、Go、Node.js 和 Docker。Docker 用于构建机上提取 Linux 媒体工具，飞牛直接运行 FPK 中的二进制。以下命令在所选源码的 Git 工作树根目录执行。交叉打包时将 `arch` 改为另一个架构，并确认构建机能运行相应架构的 Linux 容器。

```bash
version=0.0.0
arch=amd64                       # 或 arm64
commit=$(git rev-parse HEAD)
mkdir -p dist/fpk-native
(cd frontend && npm ci && npm run build:all)
CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -trimpath \
  -ldflags "-s -w -X main.Version=v$version -X main.GitCommit=$commit" \
  -o "dist/fpk-native/nowen-reader-$arch" ./cmd/server
scripts/fpk/native/build-runtime.sh "$arch" "dist/fpk-native/runtime-$arch.tar.gz"
python3 -B scripts/fpk/build-native-fpk.py --fnpack /path/to/fnpack \
  --arch "$arch" --version "$version" --commit "$commit" build \
  --binary "dist/fpk-native/nowen-reader-$arch" \
  --runtime "dist/fpk-native/runtime-$arch.tar.gz" --out dist/fpk-native
```

用对应架构的 Linux 设备以普通用户运行下面的冒烟测试。测试会解包实际产物，检查原生服务启停、重复启动、Web 页面、管理员创建、数据库升级后保留及包内媒体工具。测试用的数据库和书库在临时目录内。

```bash
python3 -B scripts/fpk/test-native-fpk.py --arch "$arch" --version "$version" \
  "dist/fpk-native/nowen-reader-$version-fnos-native-$arch-unsigned.fpk"
```

### GitHub Actions 发布和真机验收

**fnOS Native FPK** 在相关 PR 上构建双架构候选包，并分别在 x86_64 和 ARM64 Linux 上运行冒烟测试。也可手动运行该工作流并留空版本号生成测试包。测试产物在 `native-fpk-candidates` 中。

稳定版 **Release Docker & Android** 成功发布后，原生流水线核对 GitHub Release 和 tag 对应的源码提交，重新构建并验证两个架构。两个架构通过后，`release-fpk-signing` 环境使用现有的 `FNOS_DEVELOPER_KEY` 和 `FNOS_DEVELOPER_CERT` 签名，校验签名前后的包体，上传 `release-fpk-native` Actions 产物，再将两份签名 FPK 和各自的 `.sha256` 附到同一个 GitHub Release。可从 `main` 手动传入已发布的稳定版本补发。重试会核验已有的同名资产并补齐缺失文件。

在两种架构的飞牛上做手动安装验收时，检查签名是否被系统接受、桌面入口、重启后自启动、共享目录授权、停止和启动、保留数据的升级与卸载。以下项目以飞牛真机结果为准：最低支持系统版本、外部目录授权行为和应用中心审核。Linux 冒烟结果记录在 Actions 的 Linux smoke 作业日志中。

飞牛参考：[应用框架](https://developer.fnnas.com/docs/core-concepts/framework/) · [应用资源](https://developer.fnnas.com/docs/core-concepts/resource/) · [应用签名](https://developer.fnnas.com/docs/quick-started/app-signing/)。
