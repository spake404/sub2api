# 内置 Open WebUI 网页对话

## 本分支的启用方式

内置工作台默认关闭。旧版 `deploy/webchat/` 与 `/api/v1/auth/webchat/{session,logout}` 保留。此分支未修改主镜像、Compose、安装器或线上配置，需在隔离构建环境安装主站前端锁定依赖，再运行 `bash deploy/web-chat/build.sh <全新输出目录>`。将输出作为主站嵌入资源的 `dist/chat/` 子目录。先构建主站，再放入工作台，避免主站构建清空目录。构建脚本会从主站打包 `webChatSync.ts` 及 `tokenRefresh.ts`。

仅在准备好独立 Open WebUI 0.13.5、可信身份头和私有模型连接后，设置 `WEB_CHAT_ENABLED=true`、`WEB_CHAT_OPEN_WEBUI_ORIGIN` 与至少 32 字符的 `WEB_CHAT_PROVIDER_SECRET` 或对应的 `WEB_CHAT_PROVIDER_FILE`。可用 `WEB_CHAT_SOCKET` 指定 Unix 套接字。私有模型连接指向主站 `/api/v1/web-chat/v1`，必须转发可信用户邮箱。保留 HTTPS 同源入口及 WebSocket 升级头。独立实例与旧桥不能同时接管同一站点的 `/chat/`。

| 配置 | 默认值 | 选择 |
| --- | --- | --- |
| `WEB_CHAT_KEY_MODE` | `manual` | 通用入口默认只列已有合规个人密钥。`auto` 使用单组专用键，`hybrid` 优先已有可用键。行入口始终只允许原密钥。 |
| `WEB_CHAT_REMEMBER_GROUP` | `false` | 显式开启时按用户和模型保存分组。有效的 `?group_id=` 优先预选，点选确认后方可发送。 |
| `WEB_CHAT_HISTORY_SCOPE` | `key` | 默认工作台身份为 `u{uid}-k{keyID}@chat.example.com`，通用入口的 keyID 为 0。`user` 使用 `u{uid}@chat.example.com`。切换作用域不会搬迁已有历史。 |
| `WEB_CHAT_EXTENDED_SYNC` | `false` | 使用主站现有刷新窗口与设备会话家族。20 分钟授权临近过期时同账号续签，离线退出只缓存非授权引用。 |

## 选择、续期与回退边界

- `GET /api/v1/web-chat/options` 只读。候选键 ID 为 0 时，`POST /api/v1/web-chat/route` 在实时授权校验后按用户与组串行查建 `WebChat (Auto) [组号]`。进程内合并并发，有 Redis 时用带期限和持有者校验的锁跨进程协调。沿用主站创建上限和 403。分组记忆及长周期同步依赖 Redis。记忆只从本次授权选项读回，不代替逐条授权。
- 草稿默认按主站用户和会话保存在当前标签页。发送前复核原密钥、模型、分组、倍率和授权版本。离线或验证失败保留输入与附件，原始文件仅在当前页面内存中保留。聊天和上传等写请求不会自动重试。
- `POST /api/v1/web-chat/device-logout` 使用 HttpOnly 设备 Cookie 与 `X-Chat-Logout-Ref` 双重匹配，撤销原家族并返回 204。引用失效或已换设备授权返回 409，不清除替代会话。存储故障保留队列。仅短期授权能转发请求，设备记录最多保留 28 天，不能单独登录。

## 可选图片生成与参考图编辑

默认不注册主站媒体回调，工作台图像按钮禁用。视频按钮始终禁用，代理拒绝视频 API。仅启用文本工作台无需添加图片连接。

1. 在干净的 Open WebUI 0.13.5 源码上运行 `node deploy/web-chat/integrate.mjs <源码目录>`，前后端使用同一版补丁。发行构建可运行 `WEB_CHAT_BACKEND_OUT=<新后端目录> bash deploy/web-chat/build.sh <新静态目录>`，将导出的 `open_webui/` 下三个文件按相对路径安装到专用实例的 Python 包。静态目录不包含后端代码、上传目录或凭据。
2. 在主站与专用 Open WebUI 同时设置 `WEB_CHAT_MEDIA_ENABLED=true` 并重启。专用实例设置 `ENABLE_IMAGE_GENERATION=true`、`ENABLE_IMAGE_EDIT=true`、`ENABLE_IMAGE_PROMPT_GENERATION=false`、`ENABLE_VIDEO_GENERATION=false`、`ENABLE_FORWARD_USER_INFO_HEADERS=true`。核实已有持久配置和普通用户的 `features.image_generation` 权限。前端配置还需主站代理注入的 `X-Sub2-Media`，浏览器不能自行指定。
3. 通过专用实例私有管理面配置唯一的 OpenAI 兼容图片连接。连接 ID 为 `sub2api-webchat-image`，URL 为主站内网地址加 `/api/v1/web-chat/media/v1`，Bearer 使用专用服务凭据，显式启用 `config.capabilities.image_generation` 和 `image_edit`，通过 `config.access_grants` 授予工作台用户读取连接的权限。留空静态模型列表、自定义请求头和额外参数。受信服务凭据只保存在服务端。公网反代禁止访问 `/api/v1/web-chat/media/` 和专用实例端口，保留内网回调。不要向公共静态文件写入凭据。
4. 可选的 `WEB_CHAT_IMAGE_EDIT_MODEL` 两端需一致，默认 `gpt-image-2`，可指定 `gpt-image-1` 或 `gpt-image-1.5`。实际可用性仍由分组目录决定。主站可选 `WEB_CHAT_IMAGE_EDIT_GROUP=53` 固定编辑组，留空时按有效倍率升序、组号升序选择。无效配置或失权后拒绝编辑。关闭图片时撤销两端开关并重启，停用专用图片连接，保留历史和防重记录。

主站根据当前会话、有效授权分组、可用目录、白名单与个人禁用模型计算图片选项，保留 0 倍率。通用入口的 `manual` 只读已有合规个人密钥，`auto` 和 `hybrid` 在实际写入时单独查建 `WebChat Media (组号)`。从密钥行进入仍固定原密钥。选组后只通过进程内网关提交，禁止出错换组。识题用本轮所选文本路由，绘图用图片组，两次调用均可能产生费用。预检只检查授权，不预留额度、不建键、不调用生成。达到密钥数量上限时主站返回 403。

上传图片优先，其次仅在当前父链内回看最多八轮。只支持本地 `DATA_DIR/uploads` 下本人所有且 SHA-256 匹配的 PNG、JPEG、WebP，最多四张，每张最多 20 MiB 和 2500 万像素，总计最多 24 MiB。网关回调限制 32 MiB。尺寸可选自动、1024×1024、1024×1536、1536×1024。编辑先保存未完成回复，再校验属主、分支与分组倍率。所有 Python 工作进程必须共享支持原子排他创建的持久 `DATA_DIR/webchat-edit-claims`。同一用户、会话和回复只能提交一次，识题失败不绘图，写入超时或失败不自动重放。发生 409 或结果不明时先核对历史与用量。新建回复属于新请求。

在隔离的打补丁源码上运行 `node deploy/web-chat/tests/media.mjs <源码目录>` 和 `python deploy/web-chat/tests/image_edit.py <源码目录>`。前者需要主站前端依赖，后者需要 0.13.5 Slim 依赖，使用临时 SQLite 和模拟上游。验证补丁时使用 `git apply --check --unidiff-zero`。

第四阶段双模式部署应让旧桥和内置模式使用独立入口、历史库、上传卷与服务凭据，切换时只保留一个入口接管同域路径。迁移前按用户及密钥作用域核对身份映射，在副本演练会话父链、附件属主与哈希、输出引用和防重记录迁移。核对计数与抽样读取后再切换，回退保留两套数据，不重放历史生成请求。


## 授权、模型和计费

主站 JWT、用户状态、密钥归属和后台模式通过后，由 Sub2API 在内部发起受信登录。首次使用可以建立独立的 Open WebUI 普通用户。浏览器只接收其工作台会话及 HttpOnly 授权 Cookie。个人 API 密钥不写入 URL 或工作台连接。头像和附件标签通过受路径限制的 Secure、HttpOnly 工作台 Cookie 鉴权，与当前授权摘要匹配后才转发。注销时清理此 Cookie。普通聊天与笔记接口仍要求 Bearer。浏览器请求需通过工作台授权和主站认证，代理重建允许的请求头，不转发主站 Cookie、JWT 或用户提供的身份头。

独立服务只使用本实例的文本连接和可选图片连接。工作台由 Sub2API 统一做模型授权，无需在 Open WebUI 中再建一套模型和用户授权。专用实例启用 BYPASS_MODEL_ACCESS_CONTROL，禁止套用于其他共享实例或添加额外模型连接。服务端模型目录取当前用户已有密钥与可绑定分组、本实例可调度模型、渠道限制、分组白名单、用户禁用清单和协议支持的交集。可选 WEB_CHAT_MODELS 仅作进一步限制。文本目录会去除重复项、通配符和已识别的独立媒体模型，保留视觉对话模型。无账号或目录不可用时不使用虚构默认模型。

每条消息携带密钥 ID、分组 ID、模型和会话版本。服务端检查专用服务凭据与用户身份，复查密钥状态、权限和选择，再移除路由字段，通过本实例进程内 /v1/chat/completions 进入原网关。网关通过 PinAPIKeyGroup 再次核对绑定并固定分组。禁止借外部请求头选组，禁止出错后自动换组。额度、模型、限速、排队、余额和计费沿用原网关。发送真实消息可能产生费用。禁用自动标题、自动标签及建议问题等额外推理。

仅支持单实例、单站点。限未设置 IP 黑白名单、已分组、有效且尚有额度的个人密钥，不含团队、应用和受 IP 限制密钥。未开放视频、客户端或活动服务。工作台和主站同源，不要安装不可信工作台插件或开启自定义外部连接。

## 管理员隐私默认值

在独立 Open WebUI 服务上显式设置以下值。升级现有部署时需更新原有服务环境并重建工作台容器或重新加载并重启对应服务。仅更新 Sub2API 可执行文件不会改变已运行的 Open WebUI 进程。

| 启动环境 | 作用 |
| --- | --- |
| `BYPASS_ADMIN_ACCESS_CONTROL=false` | 笔记搜索和标签统计按本人、群组及共享权限过滤，关闭管理员的全局工作区访问特权。 |
| `ENABLE_ADMIN_WORKSPACE_CONTENT_ACCESS=false` | 同时关闭旧配置名，避免缺少新变量时回落到宽松默认值。 |
| `ENABLE_ADMIN_CHAT_ACCESS=false` | 关闭管理员跨用户聊天列表和凭角色读取他人聊天的权限。 |
| `ENABLE_ADMIN_EXPORT=false` | 关闭全站聊天导出和 SQLite 整库下载。 |
| `ENABLE_ADMIN_ANALYTICS=false` | 不注册管理员分析路由。Sub2 自有用量记录与结算继续运行。 |
| `BYPASS_MODEL_ACCESS_CONTROL=true` | 仅专用实例使用。动态模型没有 Open WebUI 本地模型记录和授权条目。0.13.5 关闭此项会让普通用户看不到这些模型，调用也会被拒绝。授权由 Sub2 在目录、逐次转发和网关三处执行。 |

Sub2 登录桥只接受角色为 user 的工作台会话，主站管理员也不会因此取得 Open WebUI 管理员身份。代理额外拒绝管理员分析、按用户列出聊天、全库导出和独立模型管理接口。允许聊天模型目录和模型头像。不要开放内部端口、共用工作台实例或加入其他模型连接。

这些开关保留本人资料、正常分享、协作和原有用户权限内的操作。Open WebUI 0.13.5 的原生管理员若能直接访问内部服务，仍可按已知笔记 ID 读取、修改、调整共享权限或删除单篇笔记。拥有宿主机、数据库或备份权限的人也能接触底层数据。这些设置不提供端到端加密，不禁止已获授权的个人导出。

## 关闭和回退

关闭 `WEB_CHAT_ENABLED` 后，停止内置服务并恢复原有反代与旧版入口配置。保留各自的历史库和凭据。主站原有 CC Switch、Magpie 和旧工作台入口继续使用原配置。

## 工具栏与字号

工作台构建会将 deploy/web-chat/custom.css 打包到 /chat/static/custom.css。主窗口消息与输入字号为 1.0625rem，模型按钮为 1rem，遵循用户的文字缩放设置。模型选定后显示名称与当前分组倍率，完整分组和密钥信息保留在分组菜单中。窄屏把媒体工具与模型操作拆行，避免遮挡。

图像开关仅在站点、账号权限与当前模型均允许时可用。默认安装不附带专属图片服务，未开放时显示禁用开关。视频入口保持暂未开放。启用并提交图片请求后会进入主站网关。
