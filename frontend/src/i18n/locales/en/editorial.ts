export default {
  title: 'Account Workbench', welcome: 'Welcome back, {name}', balance: 'Account Balance', recharge: '+ Top Up', todayCost: 'Today’s Spend',
  support: 'Contact Support', supportUnavailable: 'Support contact details are unavailable.',
  settings: {
    title: 'Workbench Modules', local: 'These preview settings are saved in this browser until backend storage is connected.',
    checkin: 'Workbench Activities', webChat: 'WebChat Promo Card', webChatUrl: 'WebChat URL (optional)',
    video: 'AI Video Creation Card', videoUrl: 'Video Studio URL (optional)', support: 'Floating Support Button',
    rechargeEstimatorGroups: 'Recharge estimator groups', rechargeEstimatorGroupsHint: 'Select groups to show their token-priced models. Leave empty to use the default list.',
    rechargeEstimatorModels: 'Choose models by group', rechargeEstimatorModelsHint: 'Expand a group and select the models to show. Leave all models unchecked to show every eligible model in that group.',
    rechargeEstimatorModelsRetry: 'Model list failed to load. Retry', rechargeEstimatorModelsEmpty: 'This group has no eligible models.',
    qqGroupTrial: 'Header "Join QQ Group for $5 Trial" Button', qqGroupQrCode: 'QQ Group QR Code (Image URL or Upload)',
    qqGroupQrPlaceholder: 'Paste image URL https://... or upload a local QR image',
    uploadQr: 'Upload QR', clearQr: 'Clear', qrTooLarge: 'QR image must be 2MB or smaller', qrInvalidFile: 'Please select a PNG, JPG, WebP, or GIF image'
  },
  qqTrial: {
    button: 'Join QQ Group for $5 Trial',
    subtitle: 'Scan to join the QQ group and contact the admin for $5 trial credit',
    qrAlt: 'QQ Group QR Code',
    unconfigured: 'QQ group QR code not configured yet',
    goSettings: 'Upload QR code in Settings'
  },
  journal: {
    title: 'Activities', preview: 'Frontend Preview', history: 'Check-in History', emptyHistory: 'No check-ins yet',
    normal: 'Daily Check-in', days: '{count} / {total} days', day: 'Day {day}',
    checkin: '✓ Check In', checked: 'Checked In Today', checkedWithReward: 'Checked In Today +${amount}',
    checkingIn: 'Checking in...', disabled: 'Check-in is currently disabled', loadFailed: 'Failed to load check-in status', retry: 'Retry',
    dailyReward: 'Daily Reward', fullReward: '{total}-Day Reward',
    sourceQQ: 'QQ Bot', sourceWeb: 'Web',
    checkinSuccess: 'Checked in! Received ${amount} balance',
    checkinBonus: 'Checked in! Received ${amount} (includes ${bonus} streak bonus)',
    alreadyCheckedIn: 'Already checked in today (synced with QQ Bot)',
    previousActivity: 'Previous activity', nextActivity: 'Next activity', pageList: 'Activity pages', goToPage: 'Go to page {page}',
    periods: { once: 'One-time', daily: 'Daily', weekly: 'Weekly', periodic: 'Recurring' },
    status: { inProgress: 'In progress', completed: 'Completed', pending: 'Awaiting fulfillment', claimed: 'Reward issued', unbound: 'QQ unlinked' },
    cycles: 'Cycles settled: {count}', taskReward: 'Reward', cycleReward: 'Reward per cycle'
  },
  promo: {
    chat: 'Start an AI Conversation', download: 'Download Client', downloadUnavailable: 'The client download URL is unavailable.',
    start: 'Get Started', chatUnavailable: 'The WebChat URL is unavailable.', video: 'AI Video Creation', pricing: 'Plan Pricing',
    chatSample: 'Draft a concise outline and key points', chatGenerating: 'Generating document...', chatReady: 'Document ready',
    create: 'Start Creating', videoUnavailable: 'The video studio URL is unavailable.', prompt: 'Create a short sunset video', playback: 'Final Cut 00:12',
    quota: 'Plan Quota Usage', empty: 'No active subscriptions', subscriptions: 'Browse Plans', webChat: 'WebChat', api: 'API'
  },
  analytics: {
    distribution: 'Model Distribution', trend: 'Token Usage Trend', input: 'Input', output: 'Output',
    cacheRead: 'Cache Reads', cacheCreate: 'Cache Writes', cacheHitRate: 'Cache Hit Rate',
    actual: 'Actual', standard: 'Standard', hour: 'Hourly', day: 'Daily'
  },
  keys: {
    heroTitle: 'Manage Your API Keys',
    heroSubtitle: 'Review names, status, recent activity, and actual spend at a glance; quotas, rate limits, IP rules, and setup snippets live in details.',
    total: 'Total Keys',
    totalHint: 'Current filter result',
    active: 'Active on Page',
    todayCost: 'Today’s Spend (Page)',
    periodCost: 'Last 30 Days (Page)',
    pageScope: 'Current page scope',
    importTitle: 'Import API Key to Client',
    importSubtitle: 'Choose a client to auto-fill your API endpoint and key without manual copying.',
    importCcsTitle: 'Import to CC Switch',
    importCcsDesc: 'Supports multiple agents with automatic configuration',
    importMagpieTitle: 'Import to Magpie',
    importMagpieDesc: 'Open Magpie and pre-fill your configuration',
    importAction: 'Import',
    tryWebChatTitle: 'Try in Web Chat',
    tryWebChatDesc: 'Start chatting in your browser without client setup',
    tryWebChatAction: 'Try',
    importNeedKey: 'Create an API key first before importing',
    manageTitle: 'API Key Management',
    manageSubtitle: 'Manage your keys here. Endpoints, code snippets, quotas, rate limits, and IP rules remain in edit and usage dialogs.',
    badgePrimary: 'Name & Status First',
    badgeCost: 'Today / 30d Spend',
    badgeDetails: 'Advanced in Details'
  },
  usage: {
    heroSubtitle: 'Track requests, token volume, actual spend, and detailed call logs across any time range.',
    filterTitle: 'Filter Usage Records',
    filterSubtitle: 'Combine API key, model, group, request type, and billing filters or export CSV.'
  },
  plaza: {
    effectiveRate: '×{rate} effective rate',
    allGroupsHint: 'View all {count} groups'
  },
  sidebar: {
    space: 'Personal Space',
    billing: 'My Wallet',
    invite: 'Invite',
    archive: 'Other'
  },
  payment: {
    heroTitle: 'Top Up & Subscriptions',
    heroSubtitle: 'Top up pay-as-you-go balance here, or switch to Subscriptions for monthly plans.',
    balanceHint: 'Available for pay-as-you-go API usage',
    creditPreviewTitle: 'Credited Balance',
    creditPreviewDesc: 'Balance top-ups are for pay-as-you-go API usage. Switch to Subscriptions to purchase a plan.',
    bonusProgressTitle: 'Bonus Progress',
    bonusProgressSubtitle: 'Your bonus is calculated automatically',
    mascotSlot: 'Mascot Slot',
    estimatorModel: 'Select model to estimate',
    inputTokens: 'Input tokens',
    outputTokens: 'Output tokens',
    conversations: 'Conversations',
    officialPriceShare: 'About {share} of official price based on payment',
    baseOfficialPriceShare: 'Base cost about {share} of official price',
    baseDiscountTooltip: 'Uses the base recharge rate and reference exchange rate. Enter an amount for a comparison using the payment quote.',
    siteRate: 'Site rate ×{rate}',
    discountTooltip: 'Compares the CNY cost implied by this recharge with the official reference price for the same usage.',
    rateTooltip: 'Multiplier applied to this group’s site token prices.',
    estimatorFootnote: 'Estimated at 4K input + 1K output per turn. Actual usage varies with context length, tool calls, and model pricing.',
    estimatorUnavailable: 'No balance-payable models are available for estimation',
    recommended: 'Recommended',
    featuresTitle: 'Features',
    savePercent: 'Save {percent}%'
  },
  affiliate: {
    eyebrow: 'PARTNER PROGRAM · REFERRAL REBATES',
    heroTitle: 'Invite Friends',
    heroSubtitle: 'Share your personal invite link to earn automatic rebates on every top-up, transferable to your balance anytime.',
    letterEyebrow: 'INVITATION · BETTER, TOGETHER'
  },
  profile: {
    eyebrow: 'ACCOUNT PROFILE',
    heroTitle: 'Profile',
    heroSubtitle: 'Manage your account basics, avatar, balance alerts, and notification preferences.',
    goSecurityHint: 'Linked sign-in methods, password, two-factor authentication, passkeys, and security records are now managed under Security & Access.',
    goSecurityAction: 'Open Security & Access'
  },
  security: {
    navTitle: 'Security & Access',
    eyebrow: 'SECURITY & ACCESS',
    heroTitle: 'Security & Access',
    heroSubtitle: 'Manage linked sign-in methods, account password, two-factor authentication, passkeys, and security records in one place.'
  }
}
