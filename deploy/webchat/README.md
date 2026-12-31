# 独立网页聊天桥

本目录用于已部署独立 Open WebUI 工作台的实例。主站负责身份和分组授权，原桥负责可信登录、聊天与媒体路由，编辑桥只接受内部参考图编辑及预检。不要与内置工作台的登录接口混装。代码提交不会启用服务。

## 源码与依赖

- Open WebUI 使用 [v0.13.5](https://github.com/open-webui/open-webui/tree/926f826eaef6179c092a936eede6c7363e425975) 的官方源码。保留原有品牌、LICENSE、LICENSE_HISTORY、LICENSE_NOTICE 和前端依赖锁文件。补丁适配 /chat/ 路径、会话同步、分组、参考图与授权检查。不要直接替换其他版本的 Python 文件。
- 主站沿用当前仓库的 Go 模块和 frontend/pnpm-lock.yaml。客户端复用 frontend/src/api/tokenRefresh.ts 的锁、刷新和账号核对逻辑，不复制生成的 JS。独立桥使用各自的 go.mod。WebUI 后端使用相同版本的 requirements-slim.txt 或已配套的完整依赖。
- 推荐在干净 Linux 构建机使用 Node 22.18 或更高的 22.x 版本、pnpm 9、npm、Git、tar 和满足各模块声明的 Go 版本。先在仓库 frontend 中运行 pnpm install --frozen-lockfile。随后在本目录执行以下命令。

```bash
mkdir -p .work
curl -fL https://codeload.github.com/open-webui/open-webui/tar.gz/refs/tags/v0.13.5 -o .work/open-webui.tar.gz
node prepare.mjs
(cd .work/ui && npm ci)
bash build.sh
python tests/device_headers.py  # 在 WebUI 的 Python 环境中执行
```

prepare.mjs 验证源码包摘要，将补丁应用到新目录，再复制新增源码和测试。它不会覆盖已有 .work/ui。更新补丁时先另存已修改的工作目录。build.sh 生成 SSO 入口脚本，执行会话、草稿、切组、媒体分支和桥测试，再构建 Linux amd64 桥及 WebUI。前端原生构建包含依赖校验和资源准备，需要相应网络或缓存。产物位于 .work，不提交。两个 Go 服务必须先生成入口再编译。

## 配套部署

1. 主站先部署本分支的后端，确认已注册受 JWT、会话绑定和面板限流保护的 GET /api/v1/auth/webchat/session 与 POST /api/v1/auth/webchat/logout。使用主站现有 PostgreSQL、Redis 和有效的刷新会话家族，不改变登录期限。可在 backend 下运行 go test -tags=unit ./internal/service -run TestWebChatSession。另用全新空白回环 Redis 设置 CHAT_TEST_REDIS 后运行 go test -tags=unit ./internal/handler -run TestWebChatSessionChain。后者会写入测试数据，不要连接已有数据库。
2. 仅通过同源 HTTPS 的 /chat/ 访问，入口代理剥离 /chat 前缀、覆盖转发地址头、支持 WebSocket 和流式响应。只信任受控代理和原桥的必要地址。启用会话绑定时核实主站直接访问和桥转发看到的 IP 与 User-Agent 一致。不要公开桥、WebUI、数据库或内部模型回调端口。
3. 原桥服务名 sub2api-webchat-bridge，内部端口 3081。设置 SUB2API_URL、OPENWEBUI_URL、PUBLIC_BASE_PATH=/chat、LISTEN_ADDR、DATA_DIR 和 DATABASE_HOST、DATABASE_PORT、DATABASE_USER、DATABASE_PASSWORD、DATABASE_DBNAME、DATABASE_SSLMODE。使用同一主库，授予必要目录查询及事务级 advisory lock 权限。私有数据目录保存签名材料，不能装载到编辑桥。多实例仍需设备会话、WebSocket 及对应回调粘性路由。建键锁仅协调指向同一主库的桥。
4. 编辑服务名 sub2api-webchat-edit，内部端口 3082。两桥与 WebUI 的内部图片连接共享部署环境安全注入的 WEBCHAT_MEDIA_TOKEN，禁止放入仓库、浏览器或日志。WebUI 仅允许原桥作为受信身份来源，邮件头为 X-Sub2-User-Email，禁用密码表单与未受信入口。使用持久化 WebUI 数据卷和独立签名配置。普通连接指向原桥 /v1，图片连接 ID 为 sub2api-webchat-image，指向原桥 /media/v1，启用图片生成、编辑及对应用户权限。参考图需本人已保存的会话、gpt-image-2 和获准的 53 组。视频生成维持关闭。
5. compose.override.yml 仅提供增量挂载。将它与已有服务定义在同一项目目录合并，路径相对于首个 Compose 文件，使用支持 !override 的 Compose 版本。先在私有环境检查合并后的服务名、命令、只读目录、六个 Python 挂载及网络，确保没有旧的编辑桥数据卷。不要公开带环境变量展开结果的配置。

## 验收及回退

验证首次进入、跨期刷新、换号与离线退出、浏览器前后台切换、分组读回、无权拒绝、上传与重复回复。普通读缓存上限两秒，活动 Socket 每五秒复核，写操作和密钥准备强制验证。仅对只读预检做有界恢复，提交后结果未明先核对用量。聊天按组准备专用键，未命中时按用户协调建键，配额用尽保留 403。不要在真实用户上重放测试。

先按账号隔离灰度，检查 401、403、429、503、重复建键、错组和重复计费。异常时停止候选流量，先恢复原桥、编辑桥、匹配的 WebUI 静态文件与六个 Python 文件，再视旧版本需要撤回新增主站路由。保留密钥、账本与回复排他记录，不回滚业务库。

## 干净检出与补充回归

主站至少需要 Go 1.27.5，两个独立桥的模块最低版本均为 Go 1.24。补丁和脚本强制使用 LF。Windows 可以通过 Git Bash 执行上面的命令，Node 22.18+ 的 22.x 版本可直接加载 TypeScript 测试。首次运行 prepare.mjs 前先核对源码包，测试脚本从 .work 读取准备好的副本。

- 在本目录执行 python tests/device_headers.py 只需 Python 和 FastAPI。执行 python -B tests/image_edit.py 需要 Python 3.12 以及 Open WebUI 0.13.5 的 backend/requirements-slim.txt 依赖。它使用临时数据目录和模拟 HTTP 响应，不连接模型。
- 浏览器测试需要本地 playwright-core 和 Chrome，设置 CHROME_PATH 指向可执行文件。在生成两个入口脚本后运行 node tests/browser.cjs、NO_LOCKS=1 node tests/browser.cjs 与 node tests/return.cjs。浏览器网络均由合成路由接管。
- 在 original-bridge 下设置 CHAT_TEST_PG_DSN 指向一次性本地 PostgreSQL 后运行 go test -run TestPostgresKeyCreation -count=1。两个独立连接池使用真实事务锁，密钥接口由回环替身提供。不要使用生产连接。每个原桥实例的目录连接池上限为 4，首次建键会跨主站 HTTP 请求持有事务，注意并发占用和目录查询延迟。
- 显式设置 WEBCHAT_WORK_DIR 为构建机上 .work 的绝对路径，并在合并配置前核对基础文件。未设置时相对路径会按第一个 Compose 文件的目录解析。检查最终六个 Python 文件、两个程序及静态目录均可读且只读挂载。

```bash
export WEBCHAT_WORK_DIR="$(pwd)/.work"
docker compose -f "$BASE_COMPOSE" -f compose.override.yml config --quiet
```

已有侧栏只默认固定笔记，保留可用的日历。工作台管理、自动化和试验场不在定制用户菜单中展示。菜单收敛不替代后端权限校验。
