# 公开演示站

演示站通过 Vite 的 `showcase` 模式使用 Docker／NAS 版的 React 应用。演示目录来源于 Bangumi 排行榜，漫画内页和小说正文使用示例内容。收藏、书签和阅读进度保存在访问者的浏览器里。

在 `frontend` 目录运行以下命令。准备目录和封面需要 Python 3、`curl` 和 `cwebp`。

```sh
python3 scripts/prepare-reader-demo.py
npm run build:showcase
node showcase/stage.mjs src/shelf-preview/catalog.json ../.cache/reader-demo/covers public/shelf-preview
```

Cloudflare Worker 入口为 `showcase/worker.mjs`。静态资产目录为 `dist-showcase`，绑定名称为 `ASSETS`，使用 SPA 回退，并让 `/api/*` 优先进入 Worker。部署时使用 `dist-showcase/_headers` 中的响应头配置。
