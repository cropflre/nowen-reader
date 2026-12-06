# 小说听书神经语音升级：设计与接口契约

> 适用范围：Go/Gin 后端、Flutter/Android 客户端、Next.js Web 前端。
> 本文是 M1–M5 五个里程碑的共同契约。字段名、错误码、目录结构一旦在某个里程碑落地，后续里程碑只做向后兼容的扩展。
>
> 状态（2026-12-05）：M1–M5 均已完成，第 2、5、6、7、8 节已按实际实现更新。

## 0. 阅读现有代码后的关键结论

| 位置 | 现状 | 对本次升级的影响 |
| --- | --- | --- |
| `internal/service/audiobook_prepare.go` | 剧本只有内存缓存（24h，重启即失效）；按**字节**截断 50000（会切断 UTF-8 多字节字符，前情提要同理）；长章节单次调用 `maxTokens` 4000/8000，容易被截断后解析失败 | M1：磁盘持久化、按 rune 截断、长章节分块调用、超长部分规则分段兜底（不丢正文） |
| `internal/handler/audiobook_handler.go` | EPUB 章节以 HTML 原文送入 LLM；**未校验书库可见性**（有 AI 权限即可读任意书库章节）；AI 失败时把整章塞进一个 segment | M1：转纯文本、补 `checkComicAccess`、兜底改为规则分段 |
| `internal/handler/routes_comics.go` | GET 树上已有 `/comics/:id/chapter/:chapterIndex` | 新的 GET 子路由必须沿用 `:chapterIndex` 参数名，否则 gin 启动即 panic |
| Flutter `NovelListeningController` | 逐句调用 `TtsService.speak()`，由 `ReaderTtsBridge`（Android `TextToSpeech`）直接出声；有音频焦点但无前台服务/MediaSession | M2：统一为「每个引擎产出音频文件/URL → 同一个 just_audio 播放器」 |
| Flutter 离线缓存 | 扁平文件 `offline_cache/novel_<id>_chapter_<n>.json`；`OfflineBookManifest` 存 SharedPreferences | M4：音频放到新的嵌套目录，旧文件与旧 JSON 原样可读 |
| Web `TextReaderView.tsx` | 只用 `speechSynthesis`；AI 分段只消费 `pauseAfterMs` | M5：清单 + `<audio>` 滑动窗口，`speechSynthesis` 保留为回退 |

工作区里已有未提交的听书改动（`novel_listening.dart`、`tts_native.dart`、`ReaderTtsBridge.kt` 等）。M1 只改 Go 后端，不触碰这些文件；M2 在其基础上演进，而不是推倒重写。

## 1. 总体架构

```
                 ┌─────────────────────────── App（Flutter）───────────────────────────┐
章节请求 ──────▶ │ AudioBookEngineRouter（可在设置中锁定偏好）                          │
                 │  1. OfflinePackEngine   离线音频包 offline_cache/<id>/audio/<ch>/     │
                 │  2. ServerNeuralEngine  在线：清单 + 逐段音频 URL，边播边写入本地     │
                 │  3. OnDeviceEngine      Sherpa-ONNX（独立 Isolate，2~3 句预合成）     │
                 │  4. SystemTtsEngine     ReaderTtsBridge（兜底，并温和引导下载语音包） │
                 │                │  每个引擎都产出「文件路径或 URL」                    │
                 │                ▼                                                      │
                 │  AudiobookAudioHandler（audio_service + just_audio + audio_session）  │
                 │  息屏/锁屏/通知栏/耳机线控/音频焦点/变速/定时/断点/句级高亮           │
                 └───────────────────────────────────────────────────────────────────────┘
                                  │ HTTPS
                 ┌────────────────▼──────────── Go 后端 ─────────────────────────────────┐
                 │ /api/comics/:id/chapter/:chapterIndex/audiobook/manifest  章节清单     │
                 │ /api/comics/:id/chapter/:chapterIndex/audiobook/audio/:n 逐段音频      │
                 │ /api/tts/{status,config,voices,synthesize,test,cache}                  │
                 │ TTSProvider: EdgeTTSProvider（原生 WebSocket）| OpenAICompatible       │
                 │ 磁盘 LRU：DATA_DIR/tts/      剧本持久化：DATA_DIR/audiobook/           │
                 └───────────────────────────────────────────────────────────────────────┘
```

`DATA_DIR` 默认为 `<cwd>/.cache`，因此缓存目录即需求中的 `.cache/tts/` 与 `.cache/audiobook/`。

设计要点：

- **服务端音频一律按 1.0 倍速合成**，变速交给客户端（just_audio / `<audio>.playbackRate` 都能保持音高）。同一段音频因此可以跨语速复用，离线包也不用按语速各存一份。
- **清单是确定性的**：同一章节内容、同一份 TTS 配置、同一份剧本，必然得到同样的分段和 `audioKey`。音频接口据此**无状态地**重算并校验 `k`：内容或配置变了就返回 `409 manifest_stale`，客户端重新拉清单即可。服务端不用为每章额外存一份清单。
- 音频缓存按内容寻址（`sha256(provider 指纹, voice, rate, emotion, style, format, text)` 取前 32 位十六进制），不同章节、不同接口之间重复的句子天然共享缓存。

## 2. 改动文件清单

### M1 Go 后端（已完成）

新增：

| 文件 | 职责 |
| --- | --- |
| `internal/service/tts_config.go` | `TTSConfig` 持久化（`DATA_DIR/tts-config.json`，权限 0600）、默认值、OpenAI 兼容预设、校验、API Key 脱敏与「留空不覆盖」合并 |
| `internal/service/tts_provider.go` | `TTSProvider` 接口、`TTSError` 错误码、情绪归一化、多角色音色分配 `ResolveTTSVoice`、文本清洗 |
| `internal/service/tts_websocket.go` | 标准库实现的最小 RFC 6455 客户端（TLS、掩码、分片重组、ping/pong、关闭帧），不引入新依赖 |
| `internal/service/tts_edge.go` | `EdgeTTSProvider`：Sec-MS-GEC 令牌与时钟偏差自校正、SSML 构造、按 4096 字节分块、二进制音频帧解析、内置中文音色表与在线音色表 |
| `internal/service/tts_openai.go` | `OpenAICompatibleTTSProvider`：`POST {baseUrl}/audio/speech`，情绪透传（`instructions` / `emotion` 字段可选），错误信息脱敏 |
| `internal/service/tts_cache.go` | 磁盘 LRU（`DATA_DIR/tts/<2位分片>/<key>.<ext>`，原子写入，按访问时间淘汰到上限的 90%，启动时从磁盘重建索引） |
| `internal/service/tts_service.go` | 编排：配置 → Provider → 规格/key → 缓存 → 同 key 并发合并 → 全局并发上限 → 落盘 |
| `internal/service/audiobook_segment.go` | 纯文本抽取（EPUB/HTML → 段落文本）、规则分段（与 Flutter `splitNovelSpeech` 同一套规则）、对白识别 |
| `internal/service/audiobook_store.go` | 剧本持久化 `DATA_DIR/audiobook/<comic>/<chapter>-<contentHash>-r<0|1>.json`、按数量修剪 |
| `internal/service/audiobook_manifest.go` | 章节清单生成（AI 剧本优先、规则分段兜底、音色分配、音频 URL） |
| `internal/handler/tts_handler.go`、`internal/handler/routes_tts.go` | `/api/tts/*` |
| 测试：`internal/service/tts_*_test.go`、`audiobook_*_test.go`，`internal/handler/tts_handler_test.go`、`audiobook_handler_test.go` | 见第 8 节 |

修改：

| 文件 | 改动 |
| --- | --- |
| `internal/service/audiobook_prepare.go` | `AudiobookSegment` 增加 `gender`、`emotion`（`omitempty`，旧字段与旧 JSON 不变）；提示词增加性别/情绪；内存 → 磁盘两级缓存；按 rune 截断；分块调用 LLM |
| `internal/handler/audiobook_handler.go` | `Prepare` 补书库可见性校验、HTML 转纯文本、规则分段兜底；新增 `Manifest`、`SegmentAudio` |
| `internal/handler/routes_comics.go` | 注册清单与逐段音频路由（仅需登录，不要求 AI 权限） |
| `internal/handler/router.go` | 注册 `registerTTSRoutes` |

### M2 Flutter 统一播放 + 后台锁屏播控（已完成）

依赖（`pubspec.yaml`）：`just_audio ^0.10.6`、`audio_service ^0.18.19`、`audio_session ^0.2.4`。

新增（`flutter_app/lib/features/audiobook/`）：

| 文件 | 职责 |
| --- | --- |
| `audiobook_models.dart` | `AudioBookSegment`、`AudioBookChapterScript`、`AudioBookTtsInfo`、`AudioBookCasting`、`AudioBookResumePoint`、`AudioBookChapterRef`。`fromJson` 容错：数字可以是字符串，空文本段会被丢弃并重新编号，停顿上限 10 秒 |
| `audiobook_text.dart` | 文本规范化；`audioBookContentHash`（sha256 前 8 字节，与 Go 一致）；规则分段 `buildRuleAudioBookSegments`（与 Go `SplitSpeechText` 规则相同）；`buildLocalAudioBookScript` |
| `audiobook_casting.dart` | FNV-1a 角色哈希、`audioBookVoiceRoleFor`、`audioBookVoiceSlot`、端侧说话人映射 `OnDeviceSpeakerMap` |
| `audiobook_preferences.dart` | 引擎偏好、AI 剧本开关、多角色开关、语音包提示节流（30 天一次）；`AudioBookResumeStore` 负责断点 |
| `audiobook_listening_session.dart` | 把路由器、各引擎、播放器、定时器和断点串起来，在线阅读器和离线阅读器共用 |
| `audiobook_settings_screen.dart` | 设置 → 听书（`/settings/audiobook`）：锁定引擎、AI 剧本、多角色、语音包入口 |
| `engine/audiobook_engine.dart` | 引擎接口、`AudioBookEngineCapabilities`、纯函数 `selectAudioBookEngine`、`SegmentAudio` |
| `engine/audiobook_engine_router.dart` | `AudioBookEngineRouter`：探测能力 → 决策 → 引擎链。探测失败时退回系统朗读 |
| `engine/server_neural_engine.dart` | 拉清单（`source=ai` 或 `auto`）。逐段 URL 一边播放一边写入临时目录 `audiobook_stream/`（按体积修剪）；遇到 409 自动重拉清单 |
| `engine/system_tts_engine.dart` | 封装 `TtsService`：能导出文件时走统一播放器，不能导出时直接朗读 |
| `player/audiobook_audio_handler.dart` | `AudiobookAudioHandler extends BaseAudioHandler`：把通知栏、锁屏、耳机线控的操作转给会话 |
| `player/audiobook_output.dart` | `JustAudioOutput`（`setSpeed` 变速保持音高）与 `SpeakOnlyOutput`（不支持统一播放器的平台） |
| `player/sleep_timer.dart` | 定时关闭：15/30/60 分钟，或本章结束 |

修改：

- `novel_listening.dart`：控制器改为委托给「引擎链 + 播放器」。预加载窗口为 3 句；播放中途出错时自动切到链上的下一个引擎。`splitNovelSpeech` / `novelSpeechLanguage` 保留。
- `novel_panels.dart`：倍速 0.75–2.5、定时关闭、引擎标识。
- `novel_reader_screen.dart`：当前句高亮并自动跟随翻页，长按段落可从该段开始听。
- `router.dart`、`settings_screen.dart`、`app_localizations.dart`。
- `tts_service.dart` / `tts_native.dart`：新增 `synthesizeToFile`。
- `AndroidManifest.xml`：
  - 权限：`WAKE_LOCK`、`FOREGROUND_SERVICE`、`FOREGROUND_SERVICE_MEDIA_PLAYBACK`、`POST_NOTIFICATIONS`；
  - `AudioService` 前台服务（`mediaPlayback`）与 `MediaButtonReceiver`；
  - `TTS_SERVICE` 查询声明。
- `MainActivity.kt`：改为继承 `AudioServiceActivity`。
- `ReaderTtsBridge.kt`：新增 `synthesizeToFile` / `cancelExports`，并处理音频焦点。

### M3 Flutter 端侧 Sherpa-ONNX（已完成）

依赖：`sherpa_onnx ^2.0.3`；`archive ^4.7.1` 用于解包 tar.bz2/zip。导入文件用项目已有的 `file_picker`。

新增（`lib/features/audiobook/ondevice/`，以及 `engine/ondevice_neural_engine.dart`）：

| 文件 | 职责 |
| --- | --- |
| `voice_pack_catalog.dart` | 内置目录，见 5.3：官方 URL、SHA256、体积、模型类型、文件布局、说话人映射。`pack.json` 容错解析 |
| `voice_pack_manager.dart` | 下载：`.part` 文件配合 `Range` 断点续传。<br>校验：在后台 Isolate 中逐块计算 SHA256，不一致立即删除文件并提示重新下载。<br>解包、手动导入（tar.bz2 / zip / 声码器 `.onnx`）、删除、切换当前语音包 |
| `voice_pack_screen.dart` | 设置 → 听书 → 离线语音包（`/settings/voice-packs`）：下载进度、试听、删除、导入、切换 |
| `ondevice_tts_worker.dart`（条件导入 `_native` / `_stub`） | 常驻后台 Isolate，模型只加载一次；主 Isolate 维护队列，每次只发送一句，可以取消；关闭时等模型加载完成再释放原生内存 |
| `engine/ondevice_neural_engine.dart` | 端侧引擎：按 `voiceRole` 和角色哈希选择说话人，合成 WAV 交给统一播放器 |

模型只存放在 `<应用支持目录>/voice_packs/<id>/`。下载中的文件位于 `voice_packs/.downloads/`。

### M4 离线音频包 + 多角色统一（已完成）

新增：

| 文件 | 职责 |
| --- | --- |
| `offline/offline_audio_pack.dart` | `OfflineAudioPackStore`：读写章节清单，只认 `complete=true` 且每段都有文件的章节。<br>`OfflineAudioPackService`：后台下载队列，支持暂停、继续；单段遇到网络抖动或 `tts_retry` 时自动重试两次，清单过期时重拉一次；书被删除或缓存被清空时立即取消；删除音频前会等待正在进行的写入结束。<br>`OfflinePackEngine` |
| `offline/offline_audio_ui.dart` | 「仅文本 / 文本+音频（后续 10 章 / 后续 30 章 / 全书）」选择面板、状态行、下载 / 继续 / 仅删除音频的入口。离线时不能下载；缓存来自其他服务器时也拒绝下载 |

修改：

- `offline_library_service.dart`：新增 `OfflineAudioPlan`，`OfflineBookManifest` 增加可选字段 `audio`（见 5.5）。
- `cache_service.dart`：
  - 新增 `audioDirectory`、`updateAudioStats`、`deleteAudio`；
  - `CacheEntry` 新增 `audioBytes` / `audioChapters`；
  - 删除书籍或清空缓存时会连同音频一起删除，并通知下载任务取消；
  - 音频占用变化时通过回调通知列表刷新，数据层不依赖 `features/`。
- `cache_provider.dart`：保存音频计划，音频占用变化时刷新。
- `comic_detail_screen.dart`、`cache_screen.dart`：下载时可选择是否包含音频；小说条目下方显示音频状态行；删除提示中说明音频会一起删除。
- `offline_novel_reader_screen.dart`：接入同一套听书会话与面板。
- Android：新增 `res/xml/backup_rules.xml` 与 `data_extraction_rules.xml`，把 `voice_packs` 排除在云备份和设备迁移之外，避免数百 MB 的模型超出 25 MB 备份配额。
- `.gitignore`（根目录与 `flutter_app/`）：忽略 `*.onnx`、`*.onnx.data`、`voice_packs/`、各模型解包目录和 `*.tar.bz2`。

### M5 Web（已完成）

| 文件 | 改动 |
| --- | --- |
| 新增 `frontend/src/lib/tts-api.ts` | `/api/tts/*` 与清单接口的类型和请求，错误统一转换为 `TtsApiError(status, code)`。<br>状态缓存：可用时 120 秒，不可用时 20 秒。<br>本地偏好（`nowen-tts-web-preferences-v1`）。<br>跨端角色哈希与浏览器多角色选音 `pickBrowserVoice` |
| 新增 `frontend/src/hooks/useNeuralTtsPlayer.ts` | 清单 + 单个复用的 `<audio>` 滑动窗口播放器，见第 6 节 |
| 新增 `frontend/src/components/settings/TtsSettingsPanel.tsx` | 个人部分：引擎偏好、多角色、旁白音色、试听。<br>管理员部分：服务端配置、角色音色编辑、试听未保存的配置、缓存统计与清理 |
| 修改 `frontend/src/app/settings/page.tsx` | 新增「听书语音」标签页（个人分组，所有用户可见；服务端配置仅管理员可见） |
| 修改 `frontend/src/components/reader/TextReaderView.tsx` | 优先使用神经语音，不可用时回退到原有的 AI 分段 + `speechSynthesis` 路径。<br>顺带修复两个既有问题：自动下一章从未生效（计时器被 `[currentPage]` effect 清掉）；「本章结束」定时不会停止播放 |
| 新增 `frontend/scripts/test-tts.mjs`，修改 `package.json` | `npm run test:tts`，已接入 `npm run lint` |

### 追加：多种男声（2026-12-05）

| 文件 | 改动 |
| --- | --- |
| `internal/service/tts_edge.go` | Edge 声线变体 `音色@变体`（`deep` 低沉、`elder` 苍老、`bright` 清亮、`calm` 沉稳），在同一原生音色上叠加固定的音高 / 语速 / 音量偏移；音色列表追加 12 个精选变体 |
| `internal/service/tts_config.go` | Edge 默认男声池从 3 个扩到 8 个；OpenAI 预设男声池扩到 6 个；`castingVersion` 与旧默认男声池的加载时升级 |
| 新增 `internal/service/audiobook_cast.go` | 每本书的角色表 `cast.json`：男、女角色按首次出场编号，清单段带 `castIndex` |
| `internal/service/audiobook_manifest.go`、`tts_provider.go`、`audiobook_store.go` | 清单按 `castIndex` 在池中轮转；修剪剧本缓存时保留 `cast.json` |
| `internal/service/tts_service.go` | `/api/tts/voices` 返回 `defaultCasting`（推荐音色池） |
| `flutter_app/.../voice_pack_catalog.dart`、`voice_pack_screen.dart` | 新增 3 个带男声的离线语音包；Kokoro v1.1 男角色池扩到 12 个；卡片显示男 / 女声数量，可按男声 / 女声筛选；旁白音色按男女分组，可选 45 个男声 |
| `flutter_app/.../audiobook_models.dart`、`audiobook_casting.dart` | 分段增加 `castIndex`，端侧多说话人模型按它轮转 |
| `frontend/src/lib/tts-api.ts`、`useNeuralTtsPlayer.ts`、`TtsSettingsPanel.tsx` | 浏览器朗读兜底按 `castIndex` 选系统音色，音色不够时用音高区分；管理页「恢复推荐音色池」 |

## 3. 后端 API 契约

除特别说明外，错误响应统一为 `{"error": "<人类可读>", "code": "<机器可读>"}`。

### 3.1 `GET /api/tts/status`（登录即可）

客户端路由器据此判断「在线神经语音」是否可用。

```json
{
  "enabled": true,
  "canUse": true,
  "provider": "edge",
  "format": "mp3",
  "mimeType": "audio/mpeg",
  "defaultRate": 1.0,
  "restrictToAIUsers": false,
  "maxTextLength": 3000,
  "casting": {"narrator": "zh-CN-XiaoxiaoNeural", "male": ["zh-CN-YunxiNeural"], "female": ["zh-CN-XiaoyiNeural"], "thought": "zh-CN-XiaoxiaoNeural", "system": "zh-CN-YunyangNeural"}
}
```

`canUse = enabled && (!restrictToAIUsers || 管理员 || 用户已开通 AI)`。

### 3.2 `GET /api/tts/config` / `PUT /api/tts/config`（管理员）

```json
{
  "enabled": true,
  "provider": "edge",
  "restrictToAIUsers": false,
  "defaultRate": 1.0,
  "cacheMaxMB": 1024,
  "maxConcurrency": 3,
  "timeoutSec": 30,
  "edge": {"casting": {}, "pitch": 0, "volume": 0},
  "openai": {
    "preset": "openai",
    "baseUrl": "https://api.openai.com/v1",
    "apiKey": "sk-a****wxyz",
    "model": "gpt-4o-mini-tts",
    "format": "mp3",
    "voices": ["alloy", "nova"],
    "emotionField": "instructions",
    "casting": {}
  },
  "castingVersion": 2,
  "hasApiKey": true,
  "presets": [{"id": "openai", "name": "OpenAI", "baseUrl": "...", "model": "...", "voices": ["..."], "emotionField": "instructions", "casting": {}}]
}
```

- `castingVersion` 由服务端维护，保存时总是写入当前版本。加载版本低于 2 的配置文件时，如果 Edge 男声池原样是旧默认值（云希、云健、云扬），就升级为新的 8 音色默认池；管理员自定义过的池不变。升级只发生在内存里，管理员下次保存时落盘。

- GET 中 `openai.apiKey` 一律脱敏：长度大于 8 时为「前 4 位 + `****` + 后 4 位」，否则为 `****`，与 AI 设置一致。
- PUT 使用**合并语义**：请求体解析到当前配置之上，未出现的字段保持原值。`openai.apiKey` 为空串或包含 `****` 时保留原 Key；显式传 `"clearApiKey": true` 才会清空。
- 配置非法返回 `400 invalid_config`，例如 provider 未知、URL 不是 http(s)、Edge 选了非 mp3 格式、音色名含非法字符、数值越界。
- `emotionField`：`""` 表示不透传情绪；`"instructions"` 为 OpenAI gpt-4o-mini-tts 风格的自然语言指令；`"emotion"` 把情绪关键词放进 `emotion` 字段，适配部分自托管 CosyVoice / IndexTTS 网关。

### 3.3 `GET /api/tts/voices?provider=&refresh=1&locale=zh`（登录即可）

```json
{
  "provider": "edge",
  "source": "builtin",
  "voices": [
    {"id": "zh-CN-XiaoxiaoNeural", "name": "晓晓", "locale": "zh-CN", "gender": "female", "description": "温暖 · 新闻/小说", "roles": ["narrator", "female"]},
    {"id": "zh-CN-YunjianNeural@deep", "name": "云健·低沉", "locale": "zh-CN", "gender": "male", "description": "声音更低、语速稍慢：中年、硬汉、反派", "roles": ["male"]}
  ],
  "casting": {},
  "defaultCasting": {"narrator": "zh-CN-XiaoxiaoNeural", "male": ["zh-CN-YunxiNeural", "…"], "female": ["…"], "thought": "…", "system": "…"}
}
```

- `source` 取值：`builtin` 为内置精选表，`remote` 为 Edge 在线全量表（`refresh=1`，内存缓存 24h），`config` 为 OpenAI 兼容配置中的音色列表。
- Edge 列表末尾追加声线变体，写法为 `音色@变体`，只为列表中已有的音色追加。变体名属于音色字符串的一部分，因而进入缓存 key，不同声线的音频不会混用。所有接受音色的地方（配置、`voice` 参数、试听）都接受变体，未知变体返回 `400`。

  | 变体 | 名称 | 音高 | 语速 | 音量 |
  | --- | --- | --- | --- | --- |
  | `deep` | 低沉 | −10 Hz | −4% | — |
  | `elder` | 苍老 | −15 Hz | −12% | −6% |
  | `bright` | 清亮 | +10 Hz | +6% | — |
  | `calm` | 沉稳 | −4 Hz | −12% | — |

- `defaultCasting` 是推荐的角色音色：Edge 为内置默认，OpenAI 兼容服务为当前预设的默认，自定义服务没有这个字段。

### 3.4 `POST /api/tts/synthesize`（登录 + TTS 访问权限）

请求：

```json
{"text": "……", "voice": "", "role": "", "speaker": "", "gender": "", "type": "", "rate": 1.0, "emotion": "", "format": "mp3"}
```

- `voice` 为空时按 `role` 或 `type` + `gender` + `speaker` 走多角色分配（见第 4 节），仍为空则使用旁白音色。
- `text` 不超过 3000 字符，且须含可朗读字符；`rate` 取值 0.5–3.0（0 表示使用默认值）；`format` 必须是当前 Provider 支持的格式。
- 响应体为音频二进制，`Content-Type` 与格式对应。响应头：`X-TTS-Key`、`X-TTS-Cache: hit|miss`、`X-TTS-Voice`、`X-TTS-Provider`。

### 3.5 `POST /api/tts/test`（管理员）

请求：`{"config": {<可选，未保存的配置，合并语义同 PUT>}, "text": "可选", "voice": "可选"}`。不走缓存，直接调用 Provider。

```json
{"success": true, "provider": "edge", "voice": "zh-CN-XiaoxiaoNeural", "format": "mp3", "mimeType": "audio/mpeg", "bytes": 21504, "latencyMs": 812, "audio": "data:audio/mpeg;base64,..."}
```

失败时按错误码返回对应状态（见 3.10），例如上游失败 `502`：`{"success": false, "error": "...", "code": "provider_error"}`，未保存的配置不合法 `400 invalid_config`。试听不会保存配置。

### 3.6 `GET /api/tts/cache` / `DELETE /api/tts/cache`（管理员）

GET 返回 `{"entries": 1234, "bytes": 52428800, "maxBytes": 1073741824}`；DELETE 清空音频缓存，剧本缓存不受影响。

### 3.7 `GET /api/comics/:id/chapter/:chapterIndex/audiobook/manifest`（登录 + 书库可见）

| 查询参数 | 说明 |
| --- | --- |
| `source` | `auto`（默认）：有已缓存的 AI 剧本就用，否则用规则分段，**不花 Token**。`ai`：没有剧本时，若用户有 AI 权限且 AI 可用则现场生成。`plain`：只用规则分段 |
| `voice` | 覆盖旁白音色（心理活动若与旁白同音色则一起覆盖） |
| `rate` | 默认 1.0，建议保持 1.0，由客户端变速 |
| `format` | 默认取 Provider 的默认格式 |
| `multiVoice` | `0` 表示关闭多角色，全部使用旁白音色 |

响应：

```json
{
  "version": 1,
  "comicId": "abc",
  "chapterIndex": 3,
  "title": "第四章 ……",
  "contentHash": "1f2e3d4c5b6a7980",
  "source": "ai",
  "model": "gpt-4o-mini",
  "recap": "",
  "tts": {"enabled": true, "provider": "edge", "format": "mp3", "mimeType": "audio/mpeg", "rate": 1.0, "multiVoice": true, "casting": {}},
  "segmentCount": 2,
  "cachedCount": 1,
  "segments": [
    {
      "index": 0, "type": "narration", "speaker": "", "text": "……", "pauseAfterMs": 450,
      "paragraph": 0, "voiceRole": "narrator", "voiceSlot": 0,
      "voice": "zh-CN-XiaoxiaoNeural", "audioKey": "9f86d081884c7d659a2feaa0c55ad015",
      "audioUrl": "/api/comics/abc/chapter/3/audiobook/audio/0?k=9f86d081884c7d659a2feaa0c55ad015&source=ai",
      "cached": true
    },
    {
      "index": 1, "type": "dialogue", "speaker": "林舟", "gender": "male", "emotion": "angry", "text": "“站住！”", "pauseAfterMs": 600,
      "paragraph": -1, "voiceRole": "male", "voiceSlot": 1, "castIndex": 1, "voice": "zh-CN-YunjianNeural", "audioKey": "…", "audioUrl": "…", "cached": false
    }
  ],
  "warning": "",
  "generatedAt": "2026-12-05T08:00:00Z"
}
```

- `audioUrl` 与其它接口返回的 URL（`downloadUrl`、章节 `url` 等）约定相同：相对部署根、**不含 `BASE_PATH`**。App 用 `serverUrl + audioUrl`（`serverUrl` 已含子路径），Web 用 `apiPath(audioUrl)`。客户端应把 `audioUrl` 当作不透明字符串原样请求，不要自行拼参数。
- `paragraph` 是规则分段时该句在纯文本中的非空段落序号，用于句级高亮定位；AI 剧本可能改写文本，此时为 `-1`，客户端改用文本匹配。
- `voiceRole` 取值 `narrator | male | female | thought | system`，`voiceSlot` 是该角色在服务端音色池中的位置。
- `castIndex` 是说话人在本书角色表中的序号（男、女分别从 0 起，按首次出场分配，见第 4 节），只有多角色开启、来自 AI 剧本、带名字的男女角色才有；值为 0 时也会输出。端侧多说话人模型按 `voiceRole` 选说话人组后，有 `castIndex` 时取 `组[castIndex % 组大小]`，没有时对 `speaker` 做 FNV-1a 32 位哈希后对组大小取模。旧客户端忽略这个字段即可。
- TTS 关闭时 `tts.enabled=false`，`voice`、`audioKey`、`audioUrl` 为空，分段与角色信息照常返回，供端侧引擎使用。
- 只含标点或符号的片段（例如「……」）不会进入清单，其停顿并入上一段。
- `warning` 只给出第一个问题，取值：`ai_unavailable`（要求 AI 但不可用或生成失败，已回退规则分段）、`ai_not_permitted`（用户没有 AI 权限，已回退规则分段）、`tts_forbidden`（开启了「仅限 AI 用户」且当前用户无权，清单不带音频）、`tts_unavailable`（TTS 配置无效，清单不带音频）、`tts_segment_skipped`（个别段无法合成，这些段的 `audioUrl` 为空，客户端对这些段回落到端侧/系统朗读）。

### 3.8 `GET /api/comics/:id/chapter/:chapterIndex/audiobook/audio/:segment`（登录 + 书库可见 + TTS 访问权限）

- 查询参数与清单中 `audioUrl` 携带的一致：`k`（期望的 audioKey）、`source`（`ai|plain`，即清单解析后的来源）、`format`、`rate`、`voice`、`multiVoice`；与清单接口同名，非默认值才出现。`:segment` 也接受 `3.mp3` 写法。
- 服务端用同样的参数重算该段：`k` 不一致返回 `409 manifest_stale`，客户端应重新拉清单；段号越界时带 `k` 返回 `409 manifest_stale`，不带 `k` 返回 `404 segment_not_found`；章节不存在返回 `404 chapter_not_found`。`source=ai` 时只读已缓存的剧本，**绝不触发 LLM**。
- 命中缓存时直接返回，未命中时现场合成并落盘。支持 Range 与 ETag；带 `k` 时返回 `Cache-Control: private, max-age=31536000, immutable`。
- TTS 关闭返回 `503 tts_disabled`；开启了 `restrictToAIUsers` 而用户无 AI 权限时返回 `403 tts_forbidden`；缓存文件在读取瞬间被淘汰时返回 `503 tts_retry`，客户端直接重试即可。
- 不带 `k` 的请求返回 `Cache-Control: private, no-cache`。

### 3.9 `POST /api/comics/:id/chapter/:index/audiobook/prepare`（升级，向后兼容）

请求与响应结构不变，segment 可能多出 `gender`、`emotion` 两个可选字段。变化：

- 增加书库可见性校验，无权访问返回 403。
- EPUB/HTML 章节先转纯文本再送入 LLM。
- 剧本落盘，重启后命中，响应中 `cached: true`；`forceRefresh: true` 时重新生成并覆盖。
- 长章节按约 1800 字分块调用（并发 2），超过 30000 字的部分直接规则分段，正文不丢。
- AI 失败时仍返回 `source: "fallback"` 和 `error`，但 `segments` 变为规则分段，不再是整章一段。

### 3.10 错误码

| code | HTTP | 含义 |
| --- | --- | --- |
| `invalid_request` | 400 | 参数不合法，例如空文本、超长、越界、格式不支持、音色非法 |
| `unspeakable_text` | 400 | 文本中没有可朗读字符 |
| `invalid_config` | 400 | 配置不合法 |
| `tts_forbidden` | 403 | 已开启「仅限 AI 用户」，当前用户无 AI 权限 |
| `chapter_not_found` | 404 | 章节不存在 |
| `segment_not_found` | 404 | 段号越界（请求未带 `k`） |
| `manifest_stale` | 409 | 清单已过期，需重新拉取 |
| `provider_error` | 502 | 上游 TTS 失败，错误信息中的 Key 已脱敏 |
| `provider_auth` | 502 | 上游返回 401/403，Key 或权限有误 |
| `provider_no_audio` | 502 | 上游没有返回音频 |
| `tts_disabled` | 503 | 服务端 TTS 未开启 |
| `tts_retry` | 503 | 音频文件刚被缓存淘汰，立即重试 |
| `provider_timeout` | 504 | 上游超时 |

## 4. 多角色音色分配

`ResolveTTSVoice(casting, {voice, role, type, gender, speaker, castIndex})` 的规则：

1. 显式 `voice` 优先。
2. 角色：先取 `role`；没有时，`type=dialogue` 时按 `gender` 映射为 `male` / `female`，性别未知则归为旁白；`thought` 对应 `thought`；`system` 对应 `system`；其余为旁白。
3. `male` / `female` 是音色池：
   - 有 `castIndex` 时取 `池[castIndex % len(池)]`；
   - 否则池中有多个音色且 `speaker` 非空时，用 `FNV-1a32(speaker) % len(池)` 选择；
   - 池为空时回落到旁白。
4. `thought` 默认与旁白同音色；Edge 下额外放慢 3%、音量降低 12%，模拟内心独白。
5. 情绪（`happy / sad / angry / fear / surprise / gentle / serious / whisper`）：Edge 免费端点不支持 `mstts:express-as`，因此映射为韵律微调（语速、音高、音量）；OpenAI 兼容 Provider 按 `emotionField` 透传。Edge 的声线变体偏移与情绪、管理员的全局音高 / 音量叠加。

**每本书的角色表**（`DATA_DIR/audiobook/<comic>/cast.json`）：

- 只按名字哈希时，3 个男声的池里两三个主角就可能撞声。现在生成清单（多角色、AI 剧本）时，按段落顺序给有名字的男、女角色各自编号：已在表中的沿用原编号，新角色追加到末尾。跨章节按清单生成的先后编号，通常就是阅读顺序。名字去空白、转小写后比较。
- 编号持久保存，同一角色跨章节音色不变；池里有几个音色，前几个同性别角色就一定互不撞声，之后轮转。
- 逐段音频接口用同一张表重算清单校验 `k`，因此清单与音频始终一致。表被删除或损坏时会重新编号，音色可能变化，旧清单的请求返回 `409 manifest_stale`，客户端重拉即可。
- 全局互斥锁保护读写，原子写入（临时文件 + rename）；修剪剧本缓存时跳过 `cast.json`；`清空剧本缓存`（`ClearAudiobookScriptStore`）会连同角色表一起删除。
- 每种性别最多记录 2000 个角色，超出的回落到名字哈希。

**默认音色池**：Edge 免费端点的普通话成年男声只有云希、云健、云扬与台湾国语雲哲（云夏是童声，不进默认池）。默认男声池的顺序就是分配顺序：前 3 个男角色分别用 3 个原生音色，之后依次是声线变体与雲哲。完整顺序为：云希、云健、云扬、云健·低沉、云希·清亮、雲哲、云扬·苍老、云希·沉稳。OpenAI 预设的男声池为 onyx、echo、ash、ballad、verse、fable（ballad、verse 仅 gpt-4o-mini-tts 支持，即该预设的默认模型）。

## 5. Flutter 契约（M2–M4，已落地）

### 5.1 引擎与路由

```dart
enum AudioBookEngineKind { offlinePack, serverNeural, onDeviceNeural, system }
enum AudioBookEnginePreference { auto, offlinePack, serverNeural, onDeviceNeural, system }

class AudioBookEngineCapabilities {
  final bool hasOfflineAudioPack;   // 本章离线清单完整（complete=true 且每段都有文件）
  final bool isOnline;              // /api/tts/status 在 3 秒内可达
  final bool serverTtsUsable;       // /api/tts/status 的 canUse
  final bool onDeviceModelReady;    // 已安装并激活通过校验的语音包
  final bool chapterTextAvailable;  // 内存或离线缓存中有本章文本
  final bool systemTtsSupported;
  final bool onDeviceSupported;     // 平台能运行端侧模型（Web 与不支持的平台为 false）
}

class AudioBookRouteDecision {
  final AudioBookEngineKind? engine;          // null 表示没有可用引擎
  final List<AudioBookEngineKind> fallbacks;  // 播放中途失败时按顺序切换
  final bool preferenceHonored;
  // engine == system && onDeviceSupported && !onDeviceModelReady && 偏好不是 system
  final bool suggestVoicePackDownload;
}

AudioBookRouteDecision selectAudioBookEngine(
  AudioBookEngineCapabilities caps, {
  AudioBookEnginePreference preference = AudioBookEnginePreference.auto,
});

abstract class AudioBookEngine {
  AudioBookEngineKind get kind;
  Future<AudioBookChapterScript> loadScript(AudioBookChapterRef chapter);
  Future<SegmentAudio> prepareSegment(AudioBookChapterScript script, int index, {required AudioBookCancelToken cancel});
  Future<void> cancelPending() async {}  // 切句、停止时放弃未完成的准备
  Future<void> dispose() async {}
}

sealed class SegmentAudio {}
final class FileSegmentAudio extends SegmentAudio { final String path; final bool temporary; }
final class UrlSegmentAudio extends SegmentAudio { final Uri uri; final Map<String, String> headers; final String? cacheFile; }
final class SpeakSegmentAudio extends SegmentAudio { final String text; final String language; }  // 系统 TTS 无法导出文件时直接朗读
```

各引擎的可用条件如下，固定优先级为 离线包 > 在线 > 端侧 > 系统：

| 引擎 | 可用条件 | 界面标识 |
| --- | --- | --- |
| offlinePack | `hasOfflineAudioPack`（不需要文本，飞行模式下只有音频也能播放） | 离线音频 |
| serverNeural | `isOnline && serverTtsUsable` | 在线神经语音 |
| onDeviceNeural | `onDeviceModelReady && chapterTextAvailable` | 离线神经语音 |
| system | `systemTtsSupported && chapterTextAvailable` | 系统语音 |

- 锁定偏好时，偏好的引擎可用就用它，其余引擎仍按固定优先级作为兜底；偏好的引擎不可用时按优先级降级，并置 `preferenceHonored = false`。
- 能力探测失败时，路由器按「只有系统朗读」决策，听书不会直接报错。

### 5.2 播放服务

- `AudiobookAudioHandler`（audio_service）：`mediaItem` 携带书名、章节和封面。上一曲、下一曲对应上一句、下一句；耳机和蓝牙线控由 audio_service 映射为播放、暂停、切句。
- `audio_session` 使用 `AudioSessionConfiguration.speech()`：来电或导航播报时暂停（或降低音量），中断结束后恢复。
- 预加载当前句之后的 3 句（`prefetchWindow = 3`）。两句之间按 `pauseAfterMs` 停顿。倍速档位为 0.75 / 1.0 / 1.25 / 1.5 / 1.75 / 2.0 / 2.5，由 `player.setSpeed` 实现，保持音高。
- 定时关闭：15/30/60 分钟，或本章结束。
- 断点：`AudioBookResumeStore` 的键为 `audiobook_resume_v1::<server>::[<userId>::]<comicId>`，值为 `{chapterIndex, segmentIndex, contentHash, textHint, updatedAt}`。
  - `contentHash` 一致时按分段序号恢复。
  - 不一致时先用 `textHint` 在新剧本中找回原句，找不到就回到章首，不会错位。
- 偏好存储的键：`audiobook_engine_preference_v1`、`audiobook_ai_script_v1`、`audiobook_multi_voice_v1`、`audiobook_voice_pack_hint_v1`。

### 5.3 端侧语音包目录（2026-12 按官方 checksum 核对）

| id | 模型 | 下载体积 | 采样率 | 声音 | 说明 |
| --- | --- | --- | --- | --- | --- |
| `kokoro-int8-multi-lang-v1_1` | kokoro | 147,052,523 B | 24 kHz | 男 45 / 女 55 | 中英双语，103 个音色。旁白 3；男声池 12 个：59/87/63/91/81/95/78/71/67/85/102/66；女声池 4–9；系统 58 |
| `kokoro-int8-multi-lang-v1_0` | kokoro | 132,353,410 B | 24 kHz | 男 3 / 女 4 | 中英双语，中文音色为 45–52。旁白 47（xiaoxiao）；男声池 50/49/52（yunxi、yunjian、yunyang）；女声池 48/46/45；系统 52。童声 51（yunxia）不进男声池 |
| `vits-piper-zh_CN-chaowen-medium-int8` | vits（Piper） | 14,011,298 B | 22.05 kHz | 男 1 | 单一男声，中高音、偏年轻；体积最小 |
| `vits-zh-hf-fanchen-wnj` | vits | 119,159,130 B | 16 kHz | 男 1 | 单一男声，中低音 |
| `matcha-icefall-zh-baker` | matcha + `hifigan_v2.onnx` 声码器 | 75,455,267 + 3,749,714 B | 22.05 kHz | 女 1 | 单一女声 |
| `vits-melo-tts-zh_en` | vits | 167,006,755 B | 44.1 kHz | 女 1 | 中英混读，单一女声 |

- 下载地址为 `https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/<文件>`，声码器在 `vocoder-models/` 下。
- 目录顺序为：多角色包，然后是男声包，最后是女声包。
- 语音包页面：
  - 卡片显示「多角色 / 男声 N 个 / 女声 N 个 / 中英」标签；
  - 顶部可按「全部 / 男声 / 女声」筛选；
  - 「旁白音色」把说话人分成男声、女声、其他三组，Kokoro v1.1 可选 45 个男声。
- 男声后标注的音高，是用官方示例音频测得的基频中位数划分的：
  - 低于 110 Hz 为低音，110–125 Hz 为中低音，125–140 Hz 为中音，140–160 Hz 为中高音，160 Hz 及以上为高音；
  - Kokoro v1.1 男声池让中音、高音、低音交替出现，前几个男角色的音高差异最大；
  - 音高最高的 zm_020（约 205 Hz）放在池的最后，留给少年角色。
- 单一音色的语音包只有一个说话人。开启多角色时，所有角色都用这个声音朗读；要区分男女角色请用 Kokoro。
- 收录标准：只收录官方文档或示例音频能确认性别的模型。以下模型暂未收录：
  - AISHELL-3（174 人）：男声编号没有官方标注；
  - `vits-zh-hf-fanchen-C`（187 人）、`zh-ll`：说话人性别未知；
  - `vits-zh-hf-fanchen-ZhiHuiLaoZhe`：没有示例音频和文档；
  - 游戏角色音色克隆模型：有版权风险。
- sherpa-onnx 2.x 不再使用 espeak-ng，`dataDir`、`lang`、`dictDir` 都会被忽略；VITS 与 Kokoro 的中文靠 lexicon、tokens 和规则 FST 完成。
- 安装后在 `voice_packs/<id>/pack.json` 保存与目录项同格式的说明。
- 手动导入时，按压缩包文件名匹配内置目录，以获得说话人映射；声码器 `.onnx` 必须与内置的 SHA256 一致。

### 5.4 离线音频包目录

```
<应用文档目录>/offline_cache/<comicId 安全化>/audio/<chapterIndex>/
  manifest.json
  0000.mp3
  0001.mp3
  …
```

- `manifest.json` 与服务端章节清单同构，区别如下：
  - 每段增加 `file` 和 `bytes`，`audioUrl` 不再使用；
  - 顶层增加 `complete`、`createdAt`、`voiceSignature`（音色配置指纹：provider / format / multiVoice / casting）。
- 写入顺序：先写音频，`manifest.json` 最后写入并带上 `complete=true`。因此下载中断的章节不会被当作可用。
- 服务端更换音色后，旧离线包仍然可以播放。`voiceSignature` 记录下载时的音色配置；目前只写入不比对，以后可以据此提示重新下载。
- `<comicId 安全化>` 是把 `comicId` 中 `[A-Za-z0-9_.-]` 以外的字符替换为 `_`。
- 旧的扁平章节文件 `offline_cache/novel_<id>_chapter_<n>.json` 位置与格式都不变。

### 5.5 向后兼容的模型扩展（已用测试锁定）

- `OfflineBookManifest` 新增可选字段 `audio`，类型为 `OfflineAudioPlan`：`{"mode": "next10|next30|all", "fromChapter": 5, "toChapter": 15, "requestedAt": "...", "multiVoice": true}`（区间为 `[fromChapter, toChapter)`）。
  - 旧 JSON 没有这个字段时为 `null`，即「仅文本」，`toJson` 也不会输出这个键。
  - 字段损坏（类型不对、区间非法）时忽略，其余数据照常解析。
- `CacheEntry` 新增 `audioBytes`、`audioChapters`，缺省为 0；只有大于 0 时才写入 JSON，所以旧元数据序列化后与原来完全一致。

## 6. Web 契约（M5，已落地）

- **设置页「听书语音」**
  - 个人：
    - 引擎「优先服务器神经语音 / 仅浏览器朗读」；
    - 多角色开关；
    - 旁白音色；
    - 试听：先用 `/api/tts/synthesize`，失败时回退 `speechSynthesis`。
  - 管理员：
    - 开关、仅限 AI 用户、Provider；
    - 默认语速、缓存上限、并发、超时；
    - Edge 音色表（可在线刷新）、音高与音量；
    - OpenAI 兼容预设：baseUrl、apiKey（留空保留原 Key，可勾选清除）、model、format、情绪字段、音色列表；
    - 角色音色编辑；
    - 「恢复推荐音色池」：Edge 用 `defaultCasting`，OpenAI 兼容用当前预设的默认值；与推荐一致时显示「已是推荐音色池」；
    - 用未保存的配置试听；
    - 隐私说明；
    - 缓存统计与清理。
  - 偏好保存在 `localStorage["nowen-tts-web-preferences-v1"]`，保存后广播 `nowen-tts-preferences-change` 事件，已打开的阅读器即时生效。
- **阅读器**
  - 开始播放：
    - 在用户点击的同一调用栈内先 `prime()` 解锁 `<audio>`（iOS Safari）；
    - 然后请求状态与清单：启用 AI 时用 `source=ai`（超时 180 秒），否则用 `auto`（超时 20 秒）；
    - 按偏好传 `multiVoice` 与 `voice`；从章首开始时，先播放清单里的前情提要。
  - 逐句播放：
    - 每句以 Blob 方式获取，从而能读到 409、503 等状态码；
    - 预取当前句和后 2 句，并释放已播放的句子；
    - 整章复用一个 `<audio>` 元素；
    - `playbackRate` 配合 `preservesPitch`（含 webkit / moz 前缀）实现变速，改语速不重启；
    - `pauseAfterMs` 通过生成的静音 WAV 播放，停顿时长随倍速缩短。
  - 错误处理：
    - `409 manifest_stale`：重拉一次清单，并按文本找回当前句；
    - `503 tts_retry`：重试；
    - 401 / 403 / `tts_disabled`：本章剩余部分改用浏览器朗读；
    - 其他错误：连续 2 句失败才降级，单句失败时只用 `speechSynthesis` 读这一句（按角色选音）。
  - 状态不可用、未启用，或清单里没有任何 `audioUrl` 时，走原有的 AI 分段或普通 `speechSynthesis` 路径，行为与升级前一致。
  - 锁屏与媒体键：通过 MediaSession 处理 play / pause / previoustrack / nexttrack / stop。
  - 断点：记录 `mode: "neural"` 和 `contentHash`；正文变化时从章首开始。
  - 面板：显示引擎标识（神经语音 / 神经语音·AI / 神经语音·部分回退）、进度 `i/n`、当前句字幕与说话人；倍速档位 0.5–2.5。
- **浏览器朗读的多角色选音**（降级或单句回退时，见 `pickBrowserVoiceProfile`）
  - 旁白用首选中文音色；心理活动、系统提示沿用旁白音色，音高分别为 0.95 和 0.9。
  - 男、女角色在同性别的系统音色中轮转：有 `castIndex` 时按它，否则按 `speakerHash(speaker)`。
  - 第一轮保持原音高，之后每轮换一档：
    - 男声：1 → 0.82 → 1.12 → 0.9 → 1.05；
    - 女声：1 → 1.12 → 0.9 → 1.06 → 0.95。
    - 例如只有 2 个系统男声时，前 10 个男角色的「音色 + 音高」组合互不相同。
  - 系统里没有该性别的音色时，借用旁白音色：男声音高乘 0.72，女声乘 1.2。

## 7. 飞行模式手工验收清单（定稿）

准备：服务端开启 TTS（设置 → 听书语音）；手机登录同一服务器；准备一本至少 15 章的小说。

1. **离线音频包**
   - 操作：
     1. 在详情页点「缓存」，选择「文本 + 音频：后续 10 章」；
     2. 在缓存管理页等待音频状态行显示「离线音频 10 章 · xx MB」；
     3. 开启飞行模式，打开这本书并开始听书。
   - 预期：
     - 引擎标识为「离线音频」，句间衔接无缝；
     - 息屏 10 分钟后仍在播放，并能自动翻到下一章；
     - 播完第 10 章后，有语音包时切到「离线神经语音」，没有时切到「系统语音」，并继续播放。
2. **只缓存了文本、已装语音包**
   - 操作：在设置 → 听书 → 离线语音包中，先在线下载 Matcha（约 75 MB），或用「导入」选择 PC 上下载好的 `.tar.bz2`；然后开启飞行模式，打开一本只缓存了文本的书。
   - 预期：
     - 引擎标识为「离线神经语音」，首句在 2 秒内出声，后续句子没有停顿；
     - 快速滑动正文时界面不卡顿（推理在后台 Isolate 中进行）。
3. **只缓存了文本、未装语音包**
   - 操作：删除语音包后重复第 2 项。
   - 预期：
     - 降级为「系统语音」，并出现一次温和的「下载离线真人语音包」提示；
     - 30 天内不会再次提示。
4. **在线 → 断网**
   - 操作：在线播放（「在线神经语音」）时开启飞行模式。
   - 预期：已缓存的句子继续播放，之后自动切到端侧或系统引擎，不弹出错误框。
5. **锁屏与通知栏**
   - 预期：锁屏界面显示书名、章节和封面；上一句、暂停、下一句都可用。
6. **蓝牙耳机**
   - 预期：单击切换播放/暂停，双击跳到下一句；断开蓝牙时自动暂停。
7. **音频焦点**
   - 操作：模拟来电或导航播报。
   - 预期：播放暂停（或降低音量），中断结束后恢复。
8. **变速**
   - 操作：分别切到 0.75x 和 2.5x。
   - 预期：人声不变调；在「离线音频」与「离线神经语音」下都成立。
9. **定时关闭**
   - 预期：「15 分钟」与「本章结束」两种方式都能准时停止。
10. **断点续听**
    - 操作：
      1. 播放到某一句后杀掉进程，重新进入；
      2. 长按任意段落，选择「从这里听」。
    - 预期：
      - 重新进入后，从上次的章节和句子继续，高亮落在同一句；
      - 长按后从该段开始播放。
11. **多角色**
    - 操作：开启「AI 多角色剧本」，选一章有 3 个以上男角色的章节，在线播放并下载为离线音频。
    - 预期：
      - 男、女角色与旁白的音色明显不同，同一角色跨章节音色一致；
      - 使用 Edge 默认音色池时，最先出场的 3 个男角色音色互不相同，之后的男角色使用声线变体；
      - 飞行模式下离线音频保持同样的音色分配。
12. **权限**
    - 预期：Android 13+ 首次播放时申请通知权限；拒绝后仍能播放，只是不显示通知。Android 14 上前台服务类型为 `mediaPlayback`，不会崩溃。
13. **清理**
    - 操作：在缓存管理页对某本书点「仅清理音频」。
    - 预期：
      - 只删除音频，文本仍可离线阅读；
      - 下载进行中删除整本书时，后台任务立即停止，不会在已删除的目录中写入文件。
14. **体积与备份**
    - 操作：执行 `unzip -l app-release.apk | grep -i onnx`。
    - 预期：
      - 输出为空，APK 不含任何模型文件；
      - 系统备份（`adb shell bmgr backupnow`）不包含 `voice_packs`。
15. **离线男声语音包**
    - 操作：
      1. 在离线语音包页点「男声」筛选；
      2. 下载「Piper 中文男声·超文」（约 13 MB），点「设为当前」，再点「试听」；
      3. 开启飞行模式，听一本只缓存了文本的书；
      4. 下载 Kokoro v1.1 后点「旁白音色」。
    - 预期：
      - 筛选后只显示带男声的语音包，卡片上有「男声」或「男声 N 个」标签；
      - 试听和飞行模式下的旁白都是男声；
      - Kokoro 的旁白音色分为男声、女声两组，男声组有 45 个，名字后标注音高。

## 8. 测试矩阵（实际运行结果见各里程碑汇报）

- **Go（M1）**
  - 配置：默认值、保存与重载、脱敏、Key 留空或脱敏值不覆盖、`clearApiKey`、校验失败。
  - Provider：
    - Edge：SSML 转义、长音色名、韵律映射、Sec-MS-GEC 已知向量，以及伪 WebSocket 服务器上的完整协议（分片、ping、403 时钟偏差重试、无音频报错）；
    - OpenAI 兼容：请求体、URL 归一化、错误脱敏、返回 200 但内容为 JSON 时报错。
  - 缓存：命中与未命中、LRU 淘汰顺序、重启后重建索引、同 key 并发只合成一次。
  - 剧本：gender/emotion 归一化、旧 JSON 兼容、落盘后「重启」命中且不调用 LLM、分块合并、超长部分兜底。
  - 清单：规则分段、AI 剧本选音色、`audioKey` 确定性、`k` 不一致返回 409、权限 403、TTS 关闭时不返回 URL、`audioUrl` 不含 `BASE_PATH`。
  - HTTP（`internal/handler`）：
    - `/api/tts/*`：登录与管理员权限、配置脱敏与合并、合成接口的缓存头与 Range、试听不写缓存、缓存清理；
    - 清单与逐段音频：书库权限，以及 409/404/400/503 分支；
    - `Prepare` 书库权限回归，已做变异验证：去掉校验后该用例失败。
- **Flutter（M2–M4）**
  - `test/audiobook_engine_router_test.dart`：
    - 固定优先级；
    - 穷举 128 种能力组合，断言首选、兜底顺序、可用性和语音包提示；
    - 锁定偏好遵从与降级；
    - 路由器的探测结果与探测失败兜底。
  - `test/audiobook_models_test.dart`：
    - 服务端清单完整解析与容错；
    - 离线包清单往返（`complete`、`voiceSignature`、`file`、`bytes`）；
    - 旧 `OfflineBookManifest` 与旧 `CacheEntry` JSON 兼容：解析不出错，序列化不新增字段；
    - 损坏的音频计划；
    - 「后续 10 章 / 30 章 / 全书」的范围；
    - 与 Go 一致的分段用例和 `contentHash` 向量；
    - FNV-1a 向量；
    - 断点恢复（序号、正文变化、文本找回）。
  - `test/voice_pack_catalog_test.dart`：
    - 目录有效性（官方 URL、64 位 SHA256、体积、id 唯一）；
    - `pack.json` 往返与容错；
    - kokoro 男女音色池互不重叠；
    - 按文件名匹配导入；
    - 下载文件 SHA256 不一致时删除文件且不安装；
    - 导入无法识别的 `.onnx` 或不支持的格式时报错。
  - `test/novel_listening_test.dart`：控制器在各引擎之间的分段、续听和兜底。
- **Web（M5）**：`tsc -b`、`npm run lint`（其中 `test:tts` 测试跨端哈希向量、多角色选音、偏好容错、清单 URL 与 `BASE_PATH`、409 错误码透传、离线状态）、`npm run build`。
- **多种男声（2026-12-05）**
  - Go（`tts_voice_variety_test.go`、`audiobook_cast_test.go`）：
    - Edge 声线变体：
      - 解析变体，偏移在 ±20 Hz、±15% 以内；
      - 音色列表包含变体，且不修改内置表；
      - 在伪服务器上检查 SSML：变体与情绪、全局音高叠加，`@` 不会发给 Edge，未知变体在连接前报错。
    - 默认音色池：
      - 男声池至少 8 个、互不重复，前 3 个是不同的原生音色，不含童声；
      - OpenAI 预设男声池至少 6 个。
    - 旧默认男声池升级：没有版本号或版本 1 时升级；自定义的池、管理员用新版本保存过的旧池都保持不变。
    - `castIndex` 轮转与推荐音色池。
    - 角色表：
      - 按首次出场编号，`castIndex: 0` 也照常输出；
      - 重建清单时编号不变，后续章节的新角色追加在后，名字不区分大小写；
      - 单音色清单与普通清单不带编号；
      - 修剪剧本缓存时保留 `cast.json`；
      - 16 个协程并发时编号一致；
      - 损坏的文件会重建，未知性别被忽略，不安全的 id 不会越出目录。
  - Flutter：
    - `castIndex` 的解析、往返与端侧轮转；
    - Kokoro v1.1 男声池：12 个，取自 58–102 号，前 3 个音高各不相同；
    - 4 个带男声的语音包，其中有 20 MB 以下的单一男声包；标签与排序；
    - 所有多说话人包的男女池互不重叠。
  - Web：
    - `castIndex` 轮转，每轮换音高；
    - 只有 2 个男声时，前 6 个男角色互不相同；
    - 没有男声时借用旁白音色并压低音高。

## 9. 风险与取舍

- **Edge 端点**：Edge 朗读端点属于非官方用法，可能变更或限流。Sec-MS-GEC 的版本号集中定义在 `tts_edge.go`；失败时客户端自动降级到端侧或系统引擎。OpenAI 兼容 Provider 是正式的替代方案。
- **隐私**：使用 Edge 或云端 Provider 时，章节文本会发送给第三方。管理员可以关闭服务端 TTS，或改用自托管的 OpenAI 兼容服务。设置页有相应说明。
- **成本**：`source=auto` 永远不花 Token；只有显式 `source=ai` 且用户有 AI 权限时才会生成剧本。
- **APK 体积**：
  - 模型权重不进 APK，也不进 Git（已用 `unzip -l` 验证 APK 中没有 `.onnx`）。
  - 但 `sherpa_onnx` 自带原生库，每个 ABI 约 27 MB（`libonnxruntime.so` 约 22 MB，`libsherpa-onnx-c-api.so` 约 5 MB）。插件总是打包全部 ABI，`--target-platform` 也不会裁剪。
  - 发布时请使用 `flutter build apk --release --split-per-abi` 或 AAB，让每台设备只下载自己的 ABI。
- **离线音频包与正文**：离线音频包播放的是下载时的文本。如果之后服务端正文有改动，在重新下载音频之前听到的仍是旧文本；断点会按 `contentHash` 与 `textHint` 校正位置。
- **男声数量**：
  - Edge 免费端点只有 4 个普通话成年男声。第 5 个男角色起靠声线变体，即在同一说话人上叠加音高和语速偏移，区分度不如换说话人。需要更多真实音色时，可以用 OpenAI 兼容服务或端侧 Kokoro v1.1。
  - 单一音色的语音包（Piper 超文、VITS wnj、Matcha、Melo）不区分角色。
  - 角色表只保存在服务端。清空剧本缓存会重新编号，之后生成的音频音色可能变化；已下载的离线音频不受影响。
- **Web 端**：Web 没有端侧模型。服务端不可用时，回退到浏览器自带的 `speechSynthesis`，音质取决于浏览器与系统音色。
