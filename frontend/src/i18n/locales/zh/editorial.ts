export default {
  title: '账户工作台', welcome: '欢迎回来，{name}', balance: '账户余额', recharge: '+ 充值', todayCost: '今日消耗',
  support: '联系客服', supportUnavailable: '暂未配置客服联系方式',
  settings: {
    title: '工作台模块', local: '这些设置保存在当前浏览器中，后端持久化接入前仅供预览。',
    checkin: '工作台活动', webChat: 'WebChat 推广卡片', webChatUrl: 'WebChat 地址（可选）',
    video: 'AI 视频创作卡片', videoUrl: '视频创作地址（可选）', support: '悬浮客服按钮',
    rechargeEstimatorGroups: '充值估算器可选分组', rechargeEstimatorGroupsHint: '勾选后只显示这些分组里有有效 Token 价格的模型。留空时沿用默认列表。',
    rechargeEstimatorModels: '按分组选择模型', rechargeEstimatorModelsHint: '展开分组，勾选要展示的模型。某个分组不勾选任何模型时，展示该分组所有符合条件的模型。',
    rechargeEstimatorModelsRetry: '模型列表加载失败，点击重试', rechargeEstimatorModelsEmpty: '此分组暂无符合条件的模型。',
    qqGroupTrial: '顶栏「添加QQ群获得5余额试用」按钮', qqGroupQrCode: 'QQ 群二维码（图片链接或本地上传）',
    qqGroupQrPlaceholder: '输入图片链接 https://... 或点击右侧上传本地二维码',
    uploadQr: '上传二维码', clearQr: '清除', qrTooLarge: '二维码图片不能超过 2MB', qrInvalidFile: '请选择 PNG / JPG / WebP / GIF 格式的图片'
  },
  qqTrial: {
    button: '添加QQ群获得5余额试用',
    subtitle: '微信/QQ 扫码加入交流群，联系群主领取 5 余额试用',
    qrAlt: 'QQ 群二维码',
    unconfigured: '暂未配置 QQ 群二维码',
    goSettings: '前往系统设置上传二维码'
  },
  journal: {
    title: '活动', preview: '前端预览', history: '签到记录', emptyHistory: '暂无签到记录',
    normal: '每日签到', days: '{count} / {total} 天', day: '第 {day} 天',
    checkin: '✓ 签到', checked: '今日已签', checkedWithReward: '今日已签 +${amount}',
    checkingIn: '签到中...', disabled: '签到活动暂未开启', loadFailed: '签到状态加载失败，请重试', retry: '重试',
    dailyReward: '每日奖励', fullReward: '集满 {total} 天',
    sourceQQ: 'QQ群', sourceWeb: '网页',
    checkinSuccess: '签到成功，获得 ${amount} 余额',
    checkinBonus: '签到成功，获得 ${amount}（含连签奖励 ${bonus}）',
    alreadyCheckedIn: '今日已完成签到（含 QQ 机器人签到）',
    previousActivity: '上一个活动', nextActivity: '下一个活动', pageList: '活动页码', goToPage: '切换到第 {page} 页',
    periods: { once: '一次性', daily: '每日', weekly: '每周', periodic: '循环' },
    status: { inProgress: '进行中', completed: '已达标', pending: '待发放', claimed: '奖励已发放', unbound: 'QQ 未绑定' },
    cycles: '已结算 {count} 轮', taskReward: '奖励', cycleReward: '每轮奖励'
  },
  promo: {
    chat: '开始智能对话', download: '下载客户端', downloadUnavailable: '暂未配置客户端下载地址',
    start: '立即开始', chatUnavailable: '暂未配置 WebChat 地址', video: 'AI 视频创作', pricing: '套餐价格',
    chatSample: '请你帮我生成方案大纲与要点', chatGenerating: '正在生成文档...', chatReady: '文档已生成',
    create: '开始创作', videoUnavailable: '暂未配置视频创作地址', prompt: '生成一段日落短片', playback: '成片 00:12',
    quota: '套餐额度消耗', empty: '暂无活跃订阅', subscriptions: '查看套餐', webChat: 'WebChat', api: 'API'
  },
  analytics: {
    distribution: '模型分布', trend: 'Token 使用趋势', input: '输入', output: '输出',
    cacheRead: '缓存读取', cacheCreate: '缓存创建', cacheHitRate: '缓存命中率',
    actual: '实扣', standard: '标准', hour: '按小时', day: '按天'
  },
  keys: {
    heroTitle: '管理你的 API 密钥',
    heroSubtitle: '先看名称、状态、最近使用和实扣摘要；额度、速率、IP 与接入示例放在详情里慢慢查。',
    total: '密钥总数',
    totalHint: '当前筛选结果',
    active: '本页活跃',
    todayCost: '本页今日消费',
    periodCost: '本页近30天',
    pageScope: '当前页口径',
    importTitle: '把 API Key 导入客户端',
    importSubtitle: '选择一个客户端，自动填入 API 地址和 Key，无需手动复制。',
    importCcsTitle: '导入到 CC Switch',
    importCcsDesc: '支持多种 Agent，选择后自动填入',
    importMagpieTitle: '导入到 Magpie',
    importMagpieDesc: '打开 Magpie 并自动填入配置',
    importAction: '导入',
    tryWebChatTitle: '在网页对话中试用',
    tryWebChatDesc: '无需配置客户端，直接在网页内开始对话',
    tryWebChatAction: '试用',
    importNeedKey: '请先创建一个 API 密钥后再导入',
    manageTitle: 'API Key 管理',
    manageSubtitle: '这里管理密钥本体。接口地址、示例配置、额度、速率限制和 IP 规则保留在详情、编辑或使用密钥弹层中。',
    badgePrimary: '名称与状态优先',
    badgeCost: '今日/近30天实扣',
    badgeDetails: '高级信息进详情'
  },
  usage: {
    heroSubtitle: '按时间范围与粒度查看请求次数、Token 消耗、实际扣费与完整调用明细。',
    filterTitle: '调用明细筛选',
    filterSubtitle: '支持按 API 密钥、模型、分组、请求类型与计费模式组合筛选并导出 CSV。'
  },
  plaza: {
    effectiveRate: '×{rate} 有效倍率',
    allGroupsHint: '查看全部 {count} 个分组'
  },
  sidebar: {
    space: '个人空间',
    billing: '我的钱包',
    invite: '邀请',
    archive: '其他'
  },
  payment: {
    heroTitle: '充值与订阅',
    heroSubtitle: '默认先处理余额充值；需要套餐时切到订阅，支付流程和订单记录保持一致。',
    balanceHint: '余额可用于按量消费',
    creditPreviewTitle: '到账余额',
    creditPreviewDesc: '充值金额仅用于直接 API 消费；如需订阅套餐，请切换到「订阅」页直接购买。',
    bonusProgressTitle: '赠金进度',
    bonusProgressSubtitle: '你的赠金将自动计算',
    mascotSlot: '吉祥物预留位',
    estimatorModel: '选择估算模型',
    inputTokens: '输入 tokens',
    outputTokens: '输出 tokens',
    conversations: '次对话',
    officialPriceShare: '按实付约为官方价的 {share}',
    baseOfficialPriceShare: '基础约为官方价的 {share}',
    baseDiscountTooltip: '按基础充值比例和参考汇率折算人民币成本。输入金额后按实付报价计算。',
    siteRate: '站内倍率 ×{rate}',
    discountTooltip: '按本次实付与到账余额折算人民币成本，与同等用量的官方参考价比较。',
    rateTooltip: '该分组对站内 Token 单价应用的倍率。',
    estimatorFootnote: '按每轮 4K 输入 + 1K 输出估算对话次数，实际消耗会随上下文长度、工具调用和模型计费变化。',
    estimatorUnavailable: '当前暂无支持余额按量消费的模型可供估算',
    recommended: '推荐',
    featuresTitle: '功能特性',
    savePercent: '立省 {percent}%'
  },
  affiliate: {
    eyebrow: 'PARTNER PROGRAM · 邀请返佣',
    heroTitle: '邀请朋友',
    heroSubtitle: '分享专属邀请链接，好友每次充值自动按比例结算佣金，支持一键划转至可用余额。',
    letterEyebrow: '邀请函 · BETTER, TOGETHER'
  },
  profile: {
    eyebrow: 'ACCOUNT PROFILE · 个人档案',
    heroTitle: '个人资料',
    heroSubtitle: '管理账户基础信息、头像昵称、余额提醒与站内通知偏好。',
    goSecurityHint: '登录方式绑定、修改密码、双因素认证、通行密钥与安全记录已统一收纳至「安全与访问」。',
    goSecurityAction: '前往安全与访问'
  },
  security: {
    navTitle: '安全与访问',
    eyebrow: 'SECURITY & ACCESS · 安全与访问',
    heroTitle: '安全与访问',
    heroSubtitle: '集中管理第三方登录方式绑定、账户密码、双因素认证、通行密钥与模型请求安全记录。'
  }
}
