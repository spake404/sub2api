# 内置 Open WebUI 网页对话

## Mode A 默认保留双桥，Mode B 显式启用

四套基础 Compose 模板均使用 `${WEB_CHAT_ENABLED:-false}`。Mode A 沿用 `deploy/webchat/`、原有代理及 `/api/v1/auth/webchat/{session,logout}`。基础模板不会创建双桥或启动内置工作台。已有站点先核对环境文件、安装脚本和 systemd 覆盖值，旧配置中的显式启用仍会生效。独立安装器须另行检查，不能从 Compose 默认值推断其行为。

Mode B 使用下文的 `compose.unified.yml`、独立卷和服务凭据。仅替换主镜像或设置开关不能完成部署。保留可信 HTTPS、原 Host、Origin 和 WebSocket 升级头，禁止公开工作台内部端口或服务凭据。备份工作台数据、签名文件和服务凭据时分开控制访问权限。主站就绪后仍需单独确认工作台健康。

在隔离构建环境安装主站前端锁定依赖，再运行 `bash deploy/web-chat/build.sh <全新输出目录>`。将输出作为主站嵌入资源的 `dist/chat/` 子目录。先构建主站，再放入工作台，避免主站构建清空目录。构建脚本会从主站打包 `webChatSync.ts` 及 `tokenRefresh.ts`。

仅在准备好独立 Open WebUI 0.13.5、可信身份头和私有模型连接后，设置 `WEB_CHAT_ENABLED=true`、`WEB_CHAT_OPEN_WEBUI_ORIGIN` 与至少 32 字符的 `WEB_CHAT_PROVIDER_SECRET` 或对应的 `WEB_CHAT_PROVIDER_FILE`。可用 `WEB_CHAT_SOCKET` 指定 Unix 套接字。私有模型连接指向主站 `/api/v1/web-chat/v1`，必须转发可信用户邮箱。保留 HTTPS 同源入口及 WebSocket 升级头。独立实例与旧桥不能同时接管同一站点的 `/chat/`。

| 配置 | 默认值 | 选择 |
| --- | --- | --- |
| `WEB_CHAT_KEY_MODE` | `manual` | 通用入口默认只列已有合规个人密钥。`auto` 使用单组专用键，`hybrid` 优先已有可用键。行入口始终只允许原密钥。 |
| `WEB_CHAT_REMEMBER_GROUP` | `false` | 显式开启时按用户和模型保存分组。有效的 `?group_id=` 优先预选，点选确认后方可发送。 |
| `WEB_CHAT_HISTORY_SCOPE` | `key` | 默认工作台身份为 `u{uid}-k{keyID}@chat.example.com`，通用入口的 keyID 为 0。`user` 使用 `u{uid}@chat.example.com`。切换作用域不会搬迁已有历史。 |
| `WEB_CHAT_EXTENDED_SYNC` | `false` | 使用主站现有刷新窗口与设备会话家族。20 分钟授权临近过期时同账号续签，离线退出只缓存非授权引用。 |

## 选择、续期与回退边界

- 主站唤醒、恢复联网或进入工作台时复查登录。进入前先处理待完成的内置设备登出，响应返回时再次核对用户。主站退出清除本地工作台令牌和授权信息。Mode A 的条件退出失败时保留原引用供重试。
- 全会话撤销同步删除该用户的工作台授权，并阻止正在等待可信登录结果的请求迟到签发。代理按授权到期时间关闭 WebSocket，每 5 秒复核授权版本，开启扩展同步时同时核对设备会话。已提交的生成请求仍需核对结果和用量。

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

## 第四阶段部署与回退手册

### 单域只选一个入口

| 模式 | 主站 | 同域 HTTPS 的唯一 `/chat/` 规则 | 数据 |
| --- | --- | --- | --- |
| A 独立双桥 | `compose.legacy.yml` 强制 `WEB_CHAT_ENABLED=false` | 剥离前缀给原桥 3081，编辑桥 3082 只走内网 | 保留原 WebUI 卷、原桥签名目录及原有六个只读 Python 挂载 |
| B 内置工作台 | `compose.unified.yml` 显式 `WEB_CHAT_ENABLED=true` | 保留前缀给主站，移除旧桥匹配，支持长连接、流式和 WebSocket | 项目独立命名卷 `web-chat`，挂到 `/app/backend/data`，其下 `web-chat/` 为 DATA_DIR |

以下命令从仓库根目录执行，仅生成和检查配置。使用支持 `!override` 的 Compose v2。先在私有环境核清旧卷实际名称 `OLD_VOLUME` 和项目名，禁止把 B 卷别名或绑定到原卷。不得把渲染结果发往日志、聊天或公共文件。代理负责人先检查生效规则，每条接管规则传一个 `--route`，包括默认转发和重叠的路径规则。脚本检查声明与 Compose 的一致性，不能自动读取外部代理。没有明确入口、存在两个入口或两个覆盖文件叠加都要停止。

```bash
set -eo pipefail
d=deploy/web-chat
# A 同项目时 OLD_BASE 是已有双桥定义，WEBCHAT_WORK_DIR 指向原构建目录。
docker compose -f deploy/docker-compose.yml -f "$OLD_BASE" -f deploy/webchat/compose.override.yml \
  -f "$d/compose.legacy.yml" config --format json |
  python "$d/check_mode.py" --route legacy --legacy-volume "$OLD_VOLUME"
# B 使用同一主站项目，单独替换覆盖清单。
docker compose -f deploy/docker-compose.yml -f "$d/compose.unified.yml" config --format json |
  python "$d/check_mode.py" --route unified --legacy-volume "$OLD_VOLUME"
```

A 的服务定义、签名材料、挂载与网络依照 [旧版说明](../deploy/webchat/README.md)。旧桥独立项目时仅在主站使用 legacy 覆盖，另行在旧项目核对三个服务、端口、六项 Python 挂载及卷。不要用 `--remove-orphans`。B 同一内部网络只容许主站和专用实例，禁止外部访问 WebUI 和主站私有回调。切换前清除客户端带入的受信身份头。模板保留主站原网络，另加内部网络，不发布 WebUI 端口。

B 需要先设置以下变量。

- `WEB_CHAT_MAIN_IMAGE` 为已内嵌同版静态资源的主站镜像，`WEB_CHAT_UI_IMAGE` 为包含上述三项后端补丁的专用 0.13.5 镜像。使用锁定版本，镜像入口须支持 `WEBUI_SECRET_KEY_FILE`。先在新卷内准备可写的数据目录，首次空库启动前确认私有管理员初始化方案，勿让首位业务用户成为管理员。
- `WEB_CHAT_PROVIDER_PATH` 指向独立只读服务凭据文件，至少 32 字符。仅主站挂载，私有连接在管理面另配，不复用旧桥令牌。WebUI 签名文件单独持久化。核实持久配置没有覆盖五项管理员限制和自动标题、标签、追问、自动补全四项关闭值。搜索、检索、图片提示改写和视频也关闭。
- 默认 `manual`、`key`、记忆与扩展同步及媒体关闭。需要完整扩展时可设 `WEB_CHAT_KEY_MODE=hybrid` 或 `auto`、`WEB_CHAT_REMEMBER_GROUP=true`、`WEB_CHAT_HISTORY_SCOPE=user`、`WEB_CHAT_EXTENDED_SYNC=true`。建议文本稳定后再用 `WEB_CHAT_MEDIA_ENABLED=true` 同步开启两端并复查媒体权限。迁移历史必须使用 `user`。

### 只读预检与离线导出

仅支持可信、已停写且已完成 SQLite checkpoint 的 0.13.5 快照（Alembic `5e7a2c9d4b13`）。用 Python 3.11+ 在隔离环境运行，源快照只读挂载，目标父目录独占可写。不要将主站数据库、生产卷或真实凭据挂入演练。映射表须由操作者逐人确认，例如 `{"user@example.invalid":42}`。目标账号是 `u42@chat.example.com`，WebUI 内部用户 ID 不变。新库写入绝对附件路径，容器内演练需把空白专用卷挂到与最终运行相同的路径。禁止把 Windows 演练库直接拷到 Linux 使用。

```bash
args=(--source-data-dir /snapshot --target-data-dir /app/backend/data/web-chat --user-map /input/map.json)
python deploy/web-chat/migrate_history.py "${args[@]}" --dry-run
python deploy/web-chat/migrate_history.py "${args[@]}" --apply
python deploy/web-chat/migrate_history.py "${args[@]}" --verify
```

- 仅在确认要降级迁移时，向上面的 `args` 追加 `--allow-admin-email <源管理员邮箱>`，每个邮箱单独指定，预检、导出和验证使用同一名单。源账号必须在映射表中且有效。目标仅生成普通用户，源角色保持不变，不迁移管理权限。
- 默认预检，无写入。只对不存在的目标目录执行创建，拒绝源目标重叠、活动日志、错误版本、重复 UID、缺失或停用身份、目标邮箱冲突、未经批准的非普通用户、父链断裂、越权引用和哈希不符。用户表和认证表同步映射，密码字段不可登录。未映射用户按数量报告并过滤。共享会话或文件夹会话需单独审查，遇到即停止。
- 仅复制所属聊天、消息、附件关联、文件记录和本地上传原件，按 `meta.file_hash` 校验 SHA-256。复制全部 `webchat-edit-claims` 标记，保留防重依据。不搬旧密码、会话、权限、连接、笔记等其他业务数据。内存中重建预期库，预留足够内存和磁盘。保管脱敏计数、源库摘要和快照文件清单。
- 首次创建自动校验，重复 `--apply` 仅复核。启动前单独 `--verify` 逐表、逐文件核对，启动后的运行库会产生新数据，不再视为原始副本。失败目录隔离留查，另选全新目录重演，绝不覆盖、合并或自动清理旧库。

### 升级、观察和回退

1. 记录 A 的镜像摘要、项目名、反代配置、卷名、挂载、签名文件及权限，备份并验证还原。先以关闭内置入口的主站验证原桥登录与注销，再准备 B 的镜像、专用网络、卷和配置。用合成副本完成演练。正式切换需另行批准。
2. 维护窗口冻结入口写入，排空生成请求与 WebSocket，保留结果未明的请求编号。停旧 WebUI 写入，固定一致性快照，检查文件清单，按需迁移并复核。启动 B 专用实例并检查内网健康、模型目录和权限。维护期间按通过检查的 B 清单仅重建工作台和主站服务，原子切换唯一反代，核实后解除维护。勿让同一浏览器沿用旧工作台会话。
3. 限定试点账号，非试点保持入口关闭，或使用独立灰度域。核对首次登录、换号、退出撤销、历史和附件属主、倍率及分组记忆、403/409、5xx、流式首字和断连、建键数量、每笔用量与账本对应、重复回复及视频拒绝。无真实扣费授权时只用模拟上游。串号、重复扣费、授权失效、历史缺失或持续错误即冻结并回退。
4. 回退先关入口并排空 B 写入，保存 B 的完整卷、签名、增量历史和防重记录。恢复已验 A 的主站镜像、legacy 覆盖与旧桥服务定义，确认 `WEB_CHAT_ENABLED=false`，挂回原卷及原桥签名目录，检查原桥 3081、编辑桥 3082、六项挂载、旧身份头与私有连接。按 A 清单仅恢复所需服务，恢复剥前缀规则并重载，停用 B 入口。禁止 `down -v`、删卷、删密钥、清账本、删 `_claim`、重放生成或回滚主站数据库。
5. 复核只有 A 接管、旧登录注销和 WebSocket 正常、原会话及附件可读、跨用户拒绝、历史防重有效、密钥与权限和账本无异常差异。B 期间的新会话只留在 B 卷，回切不自动反向合并。结果不明的回复先查用量，防止跨卷重复提交。原卷哈希不变仅证明离线回退基础，真实切换时长另测。

## 四阶段贡献范围与发布门槛

| 阶段 | 可以拆分送审的范围 | 默认行为 |
| --- | --- | --- |
| 一 `a05cc1649c` | 主站工作台入口、会话代理、撤销与嵌入资源，WebUI 构建补丁、许可与测试 | 内置关闭，保留原入口 |
| 二 `c49e7d65ac` | 专用键策略、分组记忆、历史作用域、会话同步和回归测试 | 手动已有键、按键历史，记忆和扩展同步关闭 |
| 三 `78773c6f30` | 可选媒体回调、分组倍率复核、参考图父链与防重、媒体测试 | 图片关闭，视频不可用 |
| 四 本文及 `deploy/web-chat/` 新增文件 | 可选覆盖、入口检查、脱敏副本迁移和演练、LF 规则 | 不改变默认部署，迁移默认只读 |

以 `6e1a36f2a3..78773c6f30` 的增量按阶段顺序提取。后端取 `backend/internal/{server/routes,server/middleware,handler,service,web}` 下 WebChat 文件及对应路由、网关、授权撤销和嵌入接线差异。前端取 `frontend/src/api/webChat*.ts`、入口组件、App、会话生命周期、仪表盘和密钥页的相关改动、国际化与测试。配套取 `deploy/web-chat/`、本文、`.gitattributes` 的对应规则、`LICENSES/Open-WebUI-*` 和第三方声明。四阶段覆盖和离线工具可单独送审。共享文件只取本系列增量，按目标仓库适配已有会话接口，勿整树覆盖。排除 `deploy/webchat/`、站点域名、实际组号和倍率策略、私有镜像、代理配置、卷、密钥、映射数据和本机演练输出。

离线回归可运行 `python deploy/web-chat/tests/compose_drill.py`（也可追加独立 Compose v2 可执行文件路径）和 `python deploy/web-chat/tests/migration_drill.py <已打补丁的隔离源码目录>`。后者使用 WebUI Slim 依赖，初始化真实 SQLite 结构和合成账号，以补丁代码验证父链、归属和 409。合成主库仅用于验证程序未写入，无真实支付或集群结论。

发布前仍需在干净 Linux 完成锁定依赖的 WebUI 全量前端发行构建、镜像和静态资源一致性核验，实测私有管理员初始化、真实 Redis/PG 集群锁与故障恢复、共享卷原子防重、生产反代和 WebSocket、真机休眠与弱网换号，核准账号小流量灰度及逐笔对账，并计时演练完整切回。
