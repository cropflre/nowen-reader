# 弄文阅读 Cloudflare 轻量版

在自己的 Cloudflare 账号部署私人书库。支持单管理员登录、上传自有书籍、在线阅读、按书名和作者搜索、编辑资料、下载原文件和删除书籍。原文件、书籍资料和阅读页码保存在 SQLite Durable Object，重新部署同一个 Worker 后仍可访问。

## 网页部署

[![Deploy to Cloudflare](https://deploy.workers.cloudflare.com/button)](https://deploy.workers.cloudflare.com/?url=https://github.com/cropflre/nowen-reader/tree/main/deploy/cloudflare)

1. 点击按钮，登录 Cloudflare 并授权 GitHub。保留 Cloudflare 自动填入的构建和部署命令，即可创建 Worker。SQLite Durable Object 会随 Worker 创建。
2. 部署成功后，进入该 Worker 的 **Settings → Variables and Secrets → Add**。类型选 **Secret**，名称填 `ADMIN_PASSWORD`，值填至少 12 位的自定义密码，然后点击 **Deploy**。书库在密码生效前保持锁定。
3. 打开 Worker 页面显示的 `*.workers.dev` 地址，输入刚才设置的密码，点击 **上传书籍**。

修改 `ADMIN_PASSWORD` 并重新部署后，旧的登录会话会失效。书库由 Worker 的 Durable Object 保存，请在删除 Worker 前导出需要保留的原文件。

## 格式与容量

| 项目 | 支持范围 |
| --- | --- |
| 漫画 | CBZ、ZIP，按文件名自然排序 |
| 小说 | EPUB 按目录顺序阅读正文，TXT 支持 UTF-8、UTF-16 BOM 和 GB18030 |
| 上传 | 单本最多 64 MiB，书库最多 900 MiB |
| 阅读 | 浏览器解压及渲染，EPUB 以正文排版阅读 |
| 账号 | 一个管理员密码，阅读进度跨浏览器保存 |

Docker 版提供完整格式、NAS 自动扫描、多用户权限、客户端同步和 AI 等功能。Cloudflare 使用量还受账号级配额约束。参见 [Cloudflare Durable Objects 限额](https://developers.cloudflare.com/durable-objects/platform/limits/)。

## 本地开发

在此目录用 Node.js 24.22 或更新的受支持 LTS：

```bash
npm ci
cp .dev.vars.example .dev.vars
# 在 .dev.vars 中为 ADMIN_PASSWORD 设置本地密码
npm run dev
```

构建与检查：

```bash
npm run build
npm run typecheck
npx cf deploy --prebuilt --dry-run
```
