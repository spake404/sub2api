<template>
  <div ref="rootRef" class="hf-portal-root" :data-hf-theme="portalTheme">
    <!-- Honor admin custom home_content override on /home if ever configured -->
    <div v-if="activePane === 'home' && hasHomeContent" class="min-h-screen w-full overflow-auto bg-black">
      <iframe
        v-if="isHomeContentUrl"
        :src="homeContent.trim()"
        class="h-screen w-full border-0"
        allowfullscreen
      ></iframe>
      <!-- eslint-disable-next-line vue/no-v-html -->
      <div v-else v-html="homeContent"></div>
    </div>

    <div v-show="!(activePane === 'home' && hasHomeContent)" class="hf-app">
      <!-- ======================== TOP HEADER: BRAND + 5 DESENSITIZED KPIs + CLEAN NAV ======================== -->
      <header class="hf-header">
        <div class="brand">
          <div class="brand-avatar">
            <img :src="displayLogo" alt="Logo" @error="onLogoError" />
          </div>
          <div class="brand-txt">
            <h1>{{ displaySiteName }}</h1>
            <p>
              <i ref="liveDotRef" class="live-dot"></i>
              <span ref="liveSubTxtRef">正在同步网关实时状态...</span>
            </p>
          </div>
        </div>

        <div class="kpi">
          <div class="k">服务可用率</div>
          <div ref="k0Ref" class="v">--</div>
          <div class="seg"><i :ref="setKpiSegRef(0)"></i></div>
        </div>
        <div class="kpi">
          <div class="k">平均吞吐</div>
          <div ref="k1Ref" class="v pink">--</div>
          <div class="seg"><i :ref="setKpiSegRef(1)"></i></div>
        </div>
        <div class="kpi">
          <div class="k">峰值速率</div>
          <div ref="k2Ref" class="v">--</div>
          <div class="seg"><i :ref="setKpiSegRef(2)"></i></div>
        </div>
        <div class="kpi">
          <div class="k">缓存命中</div>
          <div ref="k3Ref" class="v">--</div>
          <div class="seg"><i :ref="setKpiSegRef(3)"></i></div>
        </div>
        <div class="kpi">
          <div class="k">在线引擎</div>
          <div ref="k4Ref" class="v teal">--</div>
          <div class="seg"><i :ref="setKpiSegRef(4)"></i></div>
        </div>

        <div class="hdr-cmds">
          <router-link v-if="showModelOverviewEntry" to="/model-overview" class="hbtn hf-overview-entry">
            模型总览
          </router-link>
          <a
            v-if="docUrl"
            :href="docUrl"
            target="_blank"
            rel="noopener noreferrer"
            class="hbtn"
          >
            使用文档
          </a>
          <router-link v-if="isAuthenticated" :to="dashboardPath" class="hbtn teal-act">
            控制台 →
          </router-link>
          <div class="hf-theme-seg" role="group" aria-label="主题模式">
            <button
              type="button"
              :class="{ on: !isDark }"
              :aria-pressed="!isDark"
              @click="setPreference('light')"
            >
              <span aria-hidden="true">☀</span> {{ t('nav.lightMode') }}
            </button>
            <button
              type="button"
              :class="{ on: isDark }"
              :aria-pressed="isDark"
              @click="setPreference('dark')"
            >
              <span aria-hidden="true">☾</span> {{ t('nav.darkMode') }}
            </button>
          </div>
          <button type="button" class="hbtn hf-color-trigger" :aria-expanded="colorPopOpen" @click.stop="colorPopOpen = !colorPopOpen">
            ◎ 光环配色
          </button>
        </div>
      </header>

      <!-- ======================== CENTER STAGE: GIANT HALO RING + LEFT SPHERE CABIN ======================== -->
      <div ref="stageWrapRef" class="stage" @click="colorPopOpen = false">
        <canvas ref="stageCanvasRef" class="hf-stage-canvas"></canvas>
        <div ref="focusVeilRef" class="hf-focus-veil" aria-hidden="true"></div>

        <!-- 5-Model Halo Color Customizer Popover -->
        <div v-show="colorPopOpen" class="color-pop" :class="{ open: colorPopOpen }" @click.stop>
          <div class="cp-head">
            <label style="cursor: pointer; display: flex; align-items: center; gap: 6px">
              <input v-model="modelColorEnabled" type="checkbox" @change="onToggleModelColor" />
              模型光环染色
            </label>
            <span ref="cpActiveFamRef" style="color: var(--teal)">AUTO</span>
          </div>
          <div class="cp-row">
            <button type="button" @click="pinFamily('gpt')">GPT / Codex</button>
            <input type="color" value="#ffffff" @input="onColorPick('gpt', $event)" />
          </div>
          <div class="cp-row">
            <button type="button" @click="pinFamily('gemini')">Gemini</button>
            <input type="color" value="#4285f4" @input="onColorPick('gemini', $event)" />
          </div>
          <div class="cp-row">
            <button type="button" @click="pinFamily('claude')">Claude</button>
            <input type="color" value="#d97757" @input="onColorPick('claude', $event)" />
          </div>
          <div class="cp-row">
            <button type="button" @click="pinFamily('deepseek')">DeepSeek</button>
            <input type="color" value="#4d6bfe" @input="onColorPick('deepseek', $event)" />
          </div>
          <div class="cp-row">
            <button type="button" @click="pinFamily('grok')">Antigravity / Sakura</button>
            <input type="color" value="#f0a6c6" @input="onColorPick('grok', $event)" />
          </div>
          <div style="display: flex; gap: 6px; margin-top: 8px; padding-top: 7px; border-top: 1px solid var(--line)">
            <button type="button" class="hbtn" style="flex: 1; justify-content: center; padding: 5px" @click="followLiveColor">
              跟随实时调用
            </button>
          </div>
          <div class="hf-control-group">
            <label>
              运镜
              <select v-model="cameraMode" @change="controller?.setCamera(cameraMode)">
                <option value="hybrid">自动+手动</option>
                <option value="auto_only">自动运镜</option>
                <option value="manual">手动运镜（不会自动恢复）</option>
              </select>
            </label>
            <label v-if="cameraMode === 'manual'">
              缩放 {{ manualZoom.toFixed(1) }}×
              <input v-model.number="manualZoom" type="range" min="1" max="3" step="0.1"
                @input="controller?.setCamera('manual', manualZoom)" />
            </label>
            <label>
              灵敏度
              <input v-model.number="sensitivity" type="range" min="0.2" max="2.5" step="0.1"
                @input="controller?.setAudioSensitivity(sensitivity)" />
            </label>
            <button type="button" class="hbtn" :disabled="audioPending" @click="toggleAudio">
              {{ audioActive ? '关闭律动' : audioLabel }}
            </button>
            <span v-if="audioHint" role="status">{{ audioHint }}</span>
          </div>
        </div>

        <!-- Leader-Line Callout -->
        <div ref="chkElRef" class="ov chk">
          <b ref="chkKRef">AI GATEWAY · LIVE</b>
          <span ref="chkVRef">正在同步实时状态...</span>
        </div>

        <!-- Bottom-Right Live Summary -->
        <div class="ov status">
          <div ref="stBigRef" class="big">网关在线 · 同步中...</div>
          <div ref="stSmRef" class="sm">多模型统一接入 · 原生流式低延迟直连</div>
        </div>

        <section v-if="showAudioPrompt && !colorPopOpen" class="hf-audio-prompt"
          aria-label="实时音乐律动" @click.stop>
          <strong>开启实时音乐律动？</strong>
          <p role="status">{{ audioHint || (useMic ? '仅在本机分析麦克风声音' : '共享时请勾选系统或标签页音频') }}</p>
          <div>
            <button type="button" class="hbtn teal-act" :disabled="audioPending" @click="toggleAudio">
              {{ audioLabel }}
            </button>
            <button type="button" class="hbtn" @click="dismissAudio">暂不开启</button>
          </div>
        </section>

        <!-- LEFT SPHERE CORE CABIN (Equal-Height CSS Grid Stack -> 0.00px Shift + Hacker Dissolve/Rebuild) -->
        <aside ref="cabinDockRef" class="hf-cabin">
          <div class="v1-crown-bar"></div>
          <i class="v1-corner tl"></i>
          <i class="v1-corner tr"></i>
          <i class="v1-corner bl"></i>
          <i class="v1-corner br"></i>

          <div class="v1-mode-tabs">
            <button
              type="button"
              class="v1-tab"
              :class="{ on: activePane === 'home' }"
              @click="goHome"
            >
              站点首页 <em>/HOME</em>
            </button>
            <button
              type="button"
              class="v1-tab"
              :class="{ on: activePane === 'login' }"
              @click="isAuthenticated ? goDashboard() : goLogin()"
            >
              {{ isAuthenticated ? '控制台' : '账号登录' }}
              <em>{{ isAuthenticated ? '/CONSOLE' : '/LOGIN' }}</em>
            </button>
          </div>

          <div class="v1-pane-stack">
            <canvas ref="hackerCanvasRef" class="v1-hacker-canvas"></canvas>

            <!-- ======================== /HOME PANE ======================== -->
            <div ref="paneHomeRef" class="hud-pane-home">
              <div>
                <div class="v1-hero-head" data-hmod>
                  <div class="v1-avatar-box">
                    <img :src="displayLogo" alt="Logo" @error="onLogoError" />
                  </div>
                  <div class="v1-hero-titles">
                    <div class="hud-title" data-hacker-txt>{{ displaySiteName }}</div>
                    <div class="v1-badge-row">
                      <span class="v1-sakura-pill" data-hacker-txt>{{ displaySubtitle }}</span>
                      <span class="v1-relay-tag" data-hacker-txt>AI API GATEWAY</span>
                    </div>
                  </div>
                </div>

                <div class="v1-intro-box" data-hmod>
                  <div class="hud-desc">
                    一个密钥，一站式畅用 <strong>Claude · GPT · Gemini · Deepseek</strong> 全系旗舰模型。免去多平台重复订阅与限流、降智困扰，智能负载均衡，按量计费、即配即用。
                  </div>
                </div>

                <div
                  class="hud-ep-bar"
                  data-hmod
                  title="点击一键复制 API Base URL"
                  @click="copyApiEndpoint"
                >
                  <span class="ep-tag">API 端点</span>
                  <span class="ep-url" data-hacker-txt>{{ apiEndpoint }}</span>
                  <em>复制地址</em>
                </div>

                <div class="hud-models-strip" data-hmod>
                  <div
                    class="hm-chip"
                    @mouseenter="hoverFamily('claude')"
                    @click="pinFamily('claude')"
                  >
                    <i style="background: #d97757; color: #d97757"></i>CLAUDE
                  </div>
                  <div
                    class="hm-chip"
                    data-preview-fam="gpt"
                    @mouseenter="hoverFamily('gpt')"
                    @click="pinFamily('gpt')"
                  >
                    <i style="background: #ffffff; color: #ffffff"></i>GPT
                  </div>
                  <div
                    class="hm-chip"
                    @mouseenter="hoverFamily('gemini')"
                    @click="pinFamily('gemini')"
                  >
                    <i style="background: #4285f4; color: #4285f4"></i>GEMINI
                  </div>
                  <div
                    class="hm-chip"
                    @mouseenter="hoverFamily('deepseek')"
                    @click="pinFamily('deepseek')"
                  >
                    <i style="background: #4d6bfe; color: #4d6bfe"></i>DEEPSEEK
                  </div>
                </div>
              </div>

              <div class="v1-bottom-dock">
                <div class="hud-btn-row" data-hmod>
                  <button
                    v-if="!isAuthenticated"
                    type="button"
                    class="hud-exec-btn"
                    data-hacker-txt
                    @click="goLogin"
                  >
                    立即登录 · SIGN IN →
                  </button>
                  <button
                    v-else
                    type="button"
                    class="hud-exec-btn"
                    data-hacker-txt
                    @click="goDashboard"
                  >
                    {{ autoEnteringConsole ? '已识别登录状态 · 正在进入控制台 →' : '进入控制台 · DASHBOARD →' }}
                  </button>
                </div>

                <div class="hud-btn-row" data-hmod>
                  <button
                    v-if="githubOAuthEnabled && !backendModeEnabled"
                    type="button"
                    class="hud-sec-btn"
                    style="flex: 1"
                    :disabled="authActionDisabled"
                    @click="startEmailOAuth('github')"
                  >
                    <svg viewBox="0 0 24 24" fill="currentColor">
                      <path
                        d="M12 .5a12 12 0 0 0-3.8 23.38c.6.11.82-.26.82-.58v-2.03c-3.34.73-4.04-1.61-4.04-1.61-.55-1.39-1.34-1.76-1.34-1.76-1.09-.75.08-.73.08-.73 1.2.08 1.84 1.24 1.84 1.24 1.07 1.83 2.81 1.3 3.5 1 .1-.78.42-1.3.76-1.6-2.67-.3-5.47-1.33-5.47-5.93 0-1.31.47-2.38 1.24-3.22-.13-.3-.54-1.52.12-3.18 0 0 1.01-.32 3.3 1.23a11.5 11.5 0 0 1 6.02 0c2.28-1.55 3.29-1.23 3.29-1.23.66 1.66.25 2.88.12 3.18.77.84 1.24 1.91 1.24 3.22 0 4.61-2.81 5.63-5.48 5.92.43.37.81 1.1.81 2.22v3.29c0 .32.21.7.82.58A12 12 0 0 0 12 .5Z"
                      />
                    </svg>
                    GitHub 快捷登录
                  </button>
                  <button
                    v-if="googleOAuthEnabled && !backendModeEnabled"
                    type="button"
                    class="hud-sec-btn"
                    style="flex: 1"
                    :disabled="authActionDisabled"
                    @click="startEmailOAuth('google')"
                  >
                    <svg viewBox="0 0 24 24" fill="currentColor">
                      <path
                        d="M21.35 11.1H12v2.9h5.35c-.24 1.38-1.02 2.55-2.18 3.33v2.77h3.53c2.07-1.9 3.26-4.7 3.26-8.02 0-.66-.06-1.3-.16-1.98ZM12 22c2.97 0 5.46-.98 7.28-2.66l-3.53-2.77c-.98.66-2.24 1.06-3.75 1.06-2.88 0-5.32-1.95-6.19-4.57H2.16v2.86A10 10 0 0 0 12 22Zm-6.19-6.94a6.02 6.02 0 0 1 0-3.82V8.38H2.16a10 10 0 0 0 0 8.94l3.65-2.38ZM12 6.38c1.62 0 3.07.56 4.21 1.65l3.15-3.15C17.45 3.1 14.97 2 12 2A10 10 0 0 0 2.16 7.53l3.65 2.85C6.68 7.76 9.12 6.38 12 6.38Z"
                      />
                    </svg>
                    Google 快捷登录
                  </button>
                  <button
                    v-if="!githubOAuthEnabled && !googleOAuthEnabled"
                    type="button"
                    class="hud-sec-btn"
                    style="flex: 1"
                    @click="registrationEnabled && !backendModeEnabled ? goRegister() : goLogin()"
                  >
                    {{ registrationEnabled && !backendModeEnabled ? '免费注册新账号 →' : '账号密码登录 →' }}
                  </button>
                </div>

                <div class="hud-meta-links" data-hmod>
                  <div class="v1-agent-line">
                    支持 <strong>Claude · Codex · Antigravity · Hermes · DSH · Workbuddy</strong> 等 Agent
                  </div>
                </div>
              </div>
            </div>

            <!-- ======================== /LOGIN PANE ======================== -->
            <div ref="paneLoginRef" class="hud-pane-login">
              <div class="v1-hero-head" data-hmod style="margin-bottom: 0">
                <div class="v1-avatar-box">
                  <img :src="displayLogo" alt="Logo" @error="onLogoError" />
                </div>
                <div class="v1-hero-titles">
                  <div
                    class="hud-title"
                    style="font-size: clamp(26px, 1.58vw, 31px); margin-bottom: 5px"
                    data-hacker-txt
                  >
                    登录 {{ displaySiteName }}
                  </div>
                  <div class="v1-badge-row">
                    <span
                      class="v1-relay-tag"
                      :class="{ err: Boolean(errorMessage) }"
                      data-hacker-txt
                    >
                      {{ authStatusLine }}
                    </span>
                  </div>
                </div>
              </div>

              <form
                style="display: flex; flex-direction: column; justify-content: space-between; flex: 1"
                @submit.prevent="handleLogin"
              >
                <div style="display: flex; flex-direction: column; justify-content: center; gap: 16px; flex: 1; padding: 8px 0">
                  <div class="hud-field" data-hmod>
                    <label for="hf-email">
                      <b style="font-weight: 700" data-hacker-txt>账号邮箱</b>
                      <span>EMAIL · 必填</span>
                    </label>
                    <div class="hud-input-row" :class="{ 'has-err': Boolean(errors.email) }">
                      <span class="pfx">ID&gt;</span>
                      <input
                        id="hf-email"
                        v-model="formData.email"
                        type="email"
                        required
                        autocomplete="email"
                        :disabled="authActionDisabled"
                        class="hud-input"
                        placeholder="请输入注册邮箱地址"
                        @focus="onInputFocus"
                        @input="onKeystroke"
                      />
                    </div>
                  </div>

                  <div class="hud-field" data-hmod>
                    <label for="hf-password">
                      <b style="font-weight: 700" data-hacker-txt>访问密码</b>
                      <span>PASSWORD · 输入密码</span>
                    </label>
                    <div class="hud-input-row" :class="{ 'has-err': Boolean(errors.password) }">
                      <span class="pfx">PW&gt;</span>
                      <input
                        id="hf-password"
                        v-model="formData.password"
                        :type="showPassword ? 'text' : 'password'"
                        required
                        autocomplete="current-password"
                        :disabled="authActionDisabled"
                        class="hud-input"
                        placeholder="请输入登录密码"
                        @focus="onInputFocus"
                        @input="onKeystroke"
                      />
                      <button
                        type="button"
                        class="hud-eye"
                        :disabled="authActionDisabled"
                        @click="showPassword = !showPassword"
                      >
                        {{ showPassword ? '隐藏' : '显示' }}
                      </button>
                    </div>
                  </div>

                  <!-- Optional Captcha / Login Agreement when enabled in admin settings -->
                  <div v-if="captchaEnabled" v-show="!showAgreementModal">
                    <TurnstileWidget
                      ref="turnstileRef"
                      :turnstile-enabled="turnstileEnabled"
                      :turnstile-site-key="turnstileSiteKey"
                      :tencent-enabled="tencentCaptchaEnabled"
                      :tencent-app-id="tencentCaptchaAppId"
                      :tencent-region="tencentCaptchaRegion"
                      :aliyun-enabled="aliyunCaptchaEnabled"
                      :aliyun-scene-id="aliyunCaptchaSceneId"
                      :aliyun-prefix="aliyunCaptchaPrefix"
                      :aliyun-region="aliyunCaptchaRegion"
                      @verify="onTurnstileVerify"
                      @expire="onTurnstileExpire"
                      @error="onTurnstileError"
                    />
                  </div>

                  <LoginAgreementPrompt
                    v-if="loginAgreementEnabled"
                    :accepted="agreementAccepted"
                    :documents="loginAgreementDocuments"
                    :mode="loginAgreementMode"
                    :updated-at="loginAgreementUpdatedAt"
                    :visible="showAgreementModal"
                    @accept="acceptLoginAgreement"
                    @reject="rejectLoginAgreement"
                    @open="showAgreementModal = true"
                  />
                </div>

                <div class="v1-bottom-dock">
                  <div class="hud-btn-row" data-hmod>
                    <button
                      type="submit"
                      class="hud-exec-btn"
                      :disabled="authActionDisabled || (turnstileEnabled && !turnstileToken)"
                      data-hacker-txt
                    >
                      {{ isLoading ? '正在验证登录...' : '立即登录 · 进入控制台 →' }}
                    </button>
                  </div>

                  <div class="hud-btn-row" data-hmod>
                    <button
                      v-if="githubOAuthEnabled && !backendModeEnabled"
                      type="button"
                      class="hud-sec-btn"
                      style="flex: 1"
                      :disabled="authActionDisabled"
                      @click="startEmailOAuth('github')"
                    >
                      <svg viewBox="0 0 24 24" fill="currentColor">
                        <path
                          d="M12 .5a12 12 0 0 0-3.8 23.38c.6.11.82-.26.82-.58v-2.03c-3.34.73-4.04-1.61-4.04-1.61-.55-1.39-1.34-1.76-1.34-1.76-1.09-.75.08-.73.08-.73 1.2.08 1.84 1.24 1.84 1.24 1.07 1.83 2.81 1.3 3.5 1 .1-.78.42-1.3.76-1.6-2.67-.3-5.47-1.33-5.47-5.93 0-1.31.47-2.38 1.24-3.22-.13-.3-.54-1.52.12-3.18 0 0 1.01-.32 3.3 1.23a11.5 11.5 0 0 1 6.02 0c2.28-1.55 3.29-1.23 3.29-1.23.66 1.66.25 2.88.12 3.18.77.84 1.24 1.91 1.24 3.22 0 4.61-2.81 5.63-5.48 5.92.43.37.81 1.1.81 2.22v3.29c0 .32.21.7.82.58A12 12 0 0 0 12 .5Z"
                        />
                      </svg>
                      GitHub 登录
                    </button>
                    <button
                      v-if="googleOAuthEnabled && !backendModeEnabled"
                      type="button"
                      class="hud-sec-btn"
                      style="flex: 1"
                      :disabled="authActionDisabled"
                      @click="startEmailOAuth('google')"
                    >
                      <svg viewBox="0 0 24 24" fill="currentColor">
                        <path
                          d="M21.35 11.1H12v2.9h5.35c-.24 1.38-1.02 2.55-2.18 3.33v2.77h3.53c2.07-1.9 3.26-4.7 3.26-8.02 0-.66-.06-1.3-.16-1.98ZM12 22c2.97 0 5.46-.98 7.28-2.66l-3.53-2.77c-.98.66-2.24 1.06-3.75 1.06-2.88 0-5.32-1.95-6.19-4.57H2.16v2.86A10 10 0 0 0 12 22Zm-6.19-6.94a6.02 6.02 0 0 1 0-3.82V8.38H2.16a10 10 0 0 0 0 8.94l3.65-2.38ZM12 6.38c1.62 0 3.07.56 4.21 1.65l3.15-3.15C17.45 3.1 14.97 2 12 2A10 10 0 0 0 2.16 7.53l3.65 2.85C6.68 7.76 9.12 6.38 12 6.38Z"
                        />
                      </svg>
                      Google 登录
                    </button>
                    <button
                      v-if="showPasskeyLogin && !githubOAuthEnabled && !googleOAuthEnabled"
                      type="button"
                      class="hud-sec-btn"
                      style="flex: 1"
                      :disabled="authActionDisabled"
                      @click="handlePasskeyLogin"
                    >
                      {{ passkeyLoading ? t('auth.passkeySigningIn') : t('auth.passkeySignIn') }}
                    </button>
                  </div>

                  <div class="hud-meta-links" data-hmod>
                    <a @click="goHome">← 返回首页</a>
                    <span v-if="!backendModeEnabled">
                      <a v-if="registrationEnabled" class="accent-link" @click="goRegister">注册新账号</a>
                      <template v-if="registrationEnabled && passwordResetEnabled"> · </template>
                      <a v-if="passwordResetEnabled" @click="goForgotPassword">找回密码</a>
                    </span>
                  </div>
                </div>
              </form>
            </div>
          </div>
        </aside>
      </div>

      <!-- ======================== BOTTOM 8-PANEL LIVE TELEMETRY CONSOLE ======================== -->
      <section class="panels">
        <div class="p">
          <h3>
            <span>实时调用流</span>
            <span style="color: var(--teal); font-size: 11.5px">LIVE</span>
          </h3>
          <div ref="feedElRef" class="feed"></div>
        </div>
        <div class="p">
          <h3><span>TOKEN 流体场 / 实时状态</span></h3>
          <canvas ref="cAdvRef"></canvas>
          <div class="btns">
            <span :ref="setAdvBtnRef(0)" class="on">待机 IDLE</span>
            <span :ref="setAdvBtnRef(1)">活跃 ACTIVE</span>
            <span :ref="setAdvBtnRef(2)">高峰 BURST</span>
          </div>
        </div>
        <div class="p">
          <h3>
            <span>网关集群 / 节点池健康度</span>
            <span style="color: var(--teal); font-size: 11.5px">ONLINE</span>
          </h3>
          <div ref="codeElRef" class="hf-p3-code"></div>
        </div>
        <div class="p">
          <h3><span>流量 / 延迟热力图（30分钟）</span></h3>
          <canvas ref="cDiffRef"></canvas>
        </div>
        <div class="p">
          <h3><span>今日模型 / 热度占比</span></h3>
          <div ref="routesElRef" class="routes"></div>
        </div>
        <div class="p">
          <h3>
            <span>实时波形 / 脉冲监测</span>
            <span style="color: var(--teal); font-size: 11px">60Hz · SYNC</span>
          </h3>
          <canvas ref="cValRef"></canvas>
        </div>
        <div class="p">
          <h3><span>近期调用 / 输出速率</span></h3>
          <div ref="agentsElRef" class="agents"></div>
        </div>
        <div class="p">
          <h3><span>模型活跃矩阵（×24小时）</span></h3>
          <canvas ref="cIdxRef"></canvas>
        </div>
      </section>
    </div>

    <!-- 2FA TOTP Verification Modal -->
    <TotpLoginModal
      v-if="show2FAModal"
      ref="totpModalRef"
      :temp-token="totpTempToken"
      :user-email-masked="totpUserEmailMasked"
      @verify="handle2FAVerify"
      @cancel="handle2FACancel"
    />
  </div>
</template>

<script setup lang="ts">
import {
  computed,
  onBeforeUnmount,
  onMounted,
  reactive,
  ref,
  watch,
  type ComponentPublicInstance,
} from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useMediaQuery } from '@vueuse/core'
import LoginAgreementPrompt from '@/components/auth/LoginAgreementPrompt.vue'
import TotpLoginModal from '@/components/auth/TotpLoginModal.vue'
import TurnstileWidget from '@/components/CaptchaChallenge.vue'
import { useAppStore, useAuthStore } from '@/stores'
import { useSiteColorMode } from '@/composables/useSiteTheme'
import {
  buildOAuthLoginStartURL,
  getPublicSettings,
  isTotp2FARequired,
  startOAuthLogin,
  type OAuthLoginStart,
} from '@/api/auth'
import type {
  ActionCaptchaRequestProof,
  LoginAgreementDocument,
  TotpLoginResponse,
} from '@/types'
import { extractI18nErrorMessage } from '@/utils/apiError'
import {
  clearAllAffiliateReferralCodes,
  resolveAffiliateReferralCode,
  storeOAuthAffiliateCode,
} from '@/utils/oauthAffiliate'
import {
  createHaloFluxController,
  type HaloFluxController,
  type HaloModelFamily,
  type HaloThemeMode,
} from './haloflux/halofluxEngine'
import type { CameraMode } from './haloflux/halofluxManualCam'
import './haloflux/halofluxPortal.css'

const FALLBACK_LOGO_SVG =
  "data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 64 64'><rect width='64' height='64' fill='%23101319'/><circle cx='32' cy='32' r='22' fill='none' stroke='%2398e0cf' stroke-width='2.5'/><circle cx='32' cy='32' r='11' fill='%23f0a6c6'/></svg>"

const LOGIN_AGREEMENT_STORAGE_KEY = 'sub2api_login_agreement_consent'
const EMAIL_OAUTH_PENDING_PROVIDER_KEY = 'email_oauth_pending_provider'

const { t } = useI18n()
const router = useRouter()
const route = useRoute()
const authStore = useAuthStore()
const appStore = useAppStore()
const { isDark, setPreference } = useSiteColorMode()
const portalTheme = computed<HaloThemeMode>(() => (isDark.value ? 'dark' : 'light'))
const isPhone = useMediaQuery('(max-width: 740px), (pointer: coarse) and (max-height: 540px)')

// ==================== DOM Refs for HaloFlux Canvas & Telemetry ====================
const rootRef = ref<HTMLElement | null>(null)
const stageWrapRef = ref<HTMLElement | null>(null)
const stageCanvasRef = ref<HTMLCanvasElement | null>(null)
const focusVeilRef = ref<HTMLElement | null>(null)
const cabinDockRef = ref<HTMLElement | null>(null)
const hackerCanvasRef = ref<HTMLCanvasElement | null>(null)
const paneHomeRef = ref<HTMLElement | null>(null)
const paneLoginRef = ref<HTMLElement | null>(null)
const chkElRef = ref<HTMLElement | null>(null)
const chkKRef = ref<HTMLElement | null>(null)
const chkVRef = ref<HTMLElement | null>(null)
const stBigRef = ref<HTMLElement | null>(null)
const stSmRef = ref<HTMLElement | null>(null)
const liveDotRef = ref<HTMLElement | null>(null)
const liveSubTxtRef = ref<HTMLElement | null>(null)
const k0Ref = ref<HTMLElement | null>(null)
const k1Ref = ref<HTMLElement | null>(null)
const k2Ref = ref<HTMLElement | null>(null)
const k3Ref = ref<HTMLElement | null>(null)
const k4Ref = ref<HTMLElement | null>(null)
const kpiSegEls: Array<HTMLElement | null> = [null, null, null, null, null]
const setKpiSegRef =
  (idx: number) => (el: Element | ComponentPublicInstance | null) => {
    kpiSegEls[idx] = el as HTMLElement | null
  }
const feedElRef = ref<HTMLElement | null>(null)
const cAdvRef = ref<HTMLCanvasElement | null>(null)
const advBtnEls: Array<HTMLElement | null> = [null, null, null]
const setAdvBtnRef =
  (idx: number) => (el: Element | ComponentPublicInstance | null) => {
    advBtnEls[idx] = el as HTMLElement | null
  }
const codeElRef = ref<HTMLElement | null>(null)
const cDiffRef = ref<HTMLCanvasElement | null>(null)
const routesElRef = ref<HTMLElement | null>(null)
const cValRef = ref<HTMLCanvasElement | null>(null)
const agentsElRef = ref<HTMLElement | null>(null)
const cIdxRef = ref<HTMLCanvasElement | null>(null)
const cpActiveFamRef = ref<HTMLElement | null>(null)

let controller: HaloFluxController | null = null

// ==================== Route & Branding State ====================
const activePane = computed<'home' | 'login'>(() =>
  route.path.startsWith('/login') ? 'login' : 'home'
)

const isAuthenticated = computed(() => authStore.isAuthenticated)
const dashboardPath = computed(() =>
  authStore.isAdmin ? '/admin/dashboard' : authStore.isObserver ? '/admin/accounts' : '/dashboard'
)

const AUTO_ENTER_CONSOLE_DELAY_MS = 420
const autoEnteringConsole = ref(false)
let isPortalMounted = false
let autoEnterTimer: ReturnType<typeof setTimeout> | null = null

function clearAutoEnterTimer(): void {
  if (autoEnterTimer !== null) {
    clearTimeout(autoEnterTimer)
    autoEnterTimer = null
  }
  autoEnteringConsole.value = false
}

function canAutoEnterConsole(): boolean {
  if (activePane.value !== 'home' || !isAuthenticated.value) return false
  const effectiveBackendMode =
    backendModeEnabled.value || appStore.cachedPublicSettings?.backend_mode_enabled === true
  if (effectiveBackendMode && !authStore.isAdmin && !authStore.isObserver) {
    return false
  }
  return true
}

function scheduleAutoEnterConsole(): void {
  clearAutoEnterTimer()
  if (!isPortalMounted || !canAutoEnterConsole()) return

  autoEnteringConsole.value = true
  controller?.triggerAuthSuccessPulse()
  autoEnterTimer = setTimeout(() => {
    autoEnterTimer = null
    if (!isPortalMounted || !canAutoEnterConsole()) {
      autoEnteringConsole.value = false
      return
    }
    const redirectTo = (route.query.redirect as string) || dashboardPath.value
    void router.replace(redirectTo)
  }, AUTO_ENTER_CONSOLE_DELAY_MS)
}

const logoBroken = ref(false)
function onLogoError(): void {
  logoBroken.value = true
}

const displayLogo = computed(() => {
  if (logoBroken.value) return FALLBACK_LOGO_SVG
  const fromSettings =
    (appStore.cachedPublicSettings?.site_logo as string | undefined) || appStore.siteLogo
  return fromSettings || '/spake404-logo.png'
})

const displaySiteName = computed(() => {
  const raw =
    (appStore.cachedPublicSettings?.site_name as string | undefined) ||
    appStore.siteName ||
    'SPAKE404的小站'
  return raw.toUpperCase()
})

const displaySubtitle = computed(
  () =>
    (appStore.cachedPublicSettings?.site_subtitle as string | undefined) ||
    '蹬蹬蹬蹬蹬蹬蹬蹬蹬蹬'
)

const apiEndpoint = computed(() => {
  const rawBase =
    (appStore.cachedPublicSettings?.api_base_url as string | undefined) ||
    (typeof window !== 'undefined' ? window.location.origin : 'https://spake404api.me')
  const trimmed = rawBase.trim().replace(/\/+$/, '')
  return trimmed.endsWith('/v1') ? trimmed : `${trimmed}/v1`
})

const docUrl = computed(
  () => (appStore.cachedPublicSettings?.doc_url as string | undefined) || appStore.docUrl || ''
)

const homeContent = computed(
  () => (appStore.cachedPublicSettings?.home_content as string | undefined) || ''
)
const hasHomeContent = computed(() => Boolean(homeContent.value.trim()))
const isHomeContentUrl = computed(() => /^https?:\/\//i.test(homeContent.value.trim()))

const showModelOverviewEntry = computed(() => {
  const settings = appStore.cachedPublicSettings
  if (!settings?.model_plaza_enabled || !settings.model_overview_allow_anonymous) return false
  if (settings.backend_mode_enabled && (!authStore.isAuthenticated || !authStore.isAdmin)) {
    return false
  }
  return true
})

// ==================== Color Popover Controls ====================
const colorPopOpen = ref(false)
watch(isPhone, (phone) => {
  if (phone) colorPopOpen.value = false
})
const modelColorEnabled = ref(true)
const cameraMode = ref<CameraMode>('hybrid')
const manualZoom = ref(1)
const sensitivity = ref(1)
const coarsePointer = useMediaQuery('(pointer: coarse)')
const useMic = computed(() => isPhone.value || coarsePointer.value)
const showAudioPrompt = ref(true)
const audioActive = ref(false)
const audioPending = ref(false)
const audioHint = ref('')
let audioRequest = 0
const audioLabel = computed(() => {
  if (audioPending.value) return '等待授权…'
  if (audioHint.value) return '重试'
  return useMic.value ? '开启麦克风律动' : '开启律动'
})

function dismissAudio() {
  audioRequest++
  showAudioPrompt.value = false
  audioHint.value = ''
  audioPending.value = false
  controller?.stopAudio()
}

function onEscape(event: KeyboardEvent) {
  if (event.key !== 'Escape') return
  if (colorPopOpen.value) colorPopOpen.value = false
  else if (showAudioPrompt.value) dismissAudio()
}

async function toggleAudio() {
  if (!controller || audioPending.value) return
  if (audioActive.value) return dismissAudio()
  const id = ++audioRequest
  audioPending.value = true
  const mic = useMic.value
  const result = await controller.startAudio(mic ? 'mic' : 'system')
  if (!controller || id !== audioRequest) return
  audioPending.value = false
  audioActive.value = result === 'ok'
  if (audioActive.value) {
    showAudioPrompt.value = false
    audioHint.value = ''
  } else if (result === 'unsupported') {
    audioHint.value = '当前浏览器不支持此音频来源'
  } else if (result === 'missing') {
    audioHint.value = mic ? '未检测到麦克风音频' : '未收到音频，请勾选共享音频后重试'
  } else {
    audioHint.value = mic ? '请允许麦克风访问后重试' : '共享未开启，请重试并勾选音频'
  }
}

function hoverFamily(fam: HaloModelFamily): void {
  modelColorEnabled.value = true
  controller?.setPreviewFamily(fam)
}
function pinFamily(fam: HaloModelFamily): void {
  modelColorEnabled.value = true
  controller?.setPreviewFamily(fam)
}
function onToggleModelColor(): void {
  controller?.setModelColorEnabled(modelColorEnabled.value)
}
function onColorPick(fam: HaloModelFamily, ev: Event): void {
  const hex = (ev.target as HTMLInputElement).value
  modelColorEnabled.value = true
  controller?.setCustomFamilyColor(fam, hex)
}
function followLiveColor(): void {
  controller?.setPreviewFamily('auto')
}

async function copyApiEndpoint(): Promise<void> {
  try {
    await navigator.clipboard.writeText(apiEndpoint.value)
    appStore.showSuccess(`已复制 API 接入地址: ${apiEndpoint.value}`)
  } catch {
    appStore.showSuccess(`API 接入地址: ${apiEndpoint.value}`)
  }
}

// ==================== Navigation ====================
function goHome(): void {
  if (activePane.value === 'home') return
  void router.push({ path: '/home', query: route.query })
}

function goLogin(): void {
  if (isAuthenticated.value) {
    void router.push(dashboardPath.value)
    return
  }
  if (activePane.value === 'login') return
  void router.push({ path: '/login', query: route.query })
}

function goDashboard(): void {
  clearAutoEnterTimer()
  void router.push(dashboardPath.value)
}

function goRegister(): void {
  void router.push({ path: '/register', query: route.query })
}

function goForgotPassword(): void {
  void router.push('/forgot-password')
}

// ==================== Real Sub2 Authentication State ====================
const isLoading = ref(false)
const passkeyLoading = ref(false)
const errorMessage = ref('')
const authFocusPrompt = ref(false)
const authSuccessGranted = ref(false)
const showPassword = ref(false)
const publicSettingsLoaded = ref(false)

const registrationEnabled = ref(true)
const passwordResetEnabled = ref(true)
const githubOAuthEnabled = ref(true)
const googleOAuthEnabled = ref(true)
const backendModeEnabled = ref(false)
const passkeyEnabled = ref(false)

const turnstileEnabled = ref(false)
const turnstileSiteKey = ref('')
const tencentCaptchaEnabled = ref(false)
const tencentCaptchaAppId = ref('')
const tencentCaptchaRegion = ref('cn')
const aliyunCaptchaEnabled = ref(false)
const aliyunCaptchaSceneId = ref('')
const aliyunCaptchaPrefix = ref('')
const aliyunCaptchaRegion = ref('cn')

const loginAgreementEnabled = ref(false)
const loginAgreementMode = ref<'modal' | 'checkbox' | string>('modal')
const loginAgreementUpdatedAt = ref('')
const loginAgreementRevision = ref('')
const loginAgreementDocuments = ref<LoginAgreementDocument[]>([])
const agreementAccepted = ref(true)
const showAgreementModal = ref(false)

const turnstileRef = ref<InstanceType<typeof TurnstileWidget> | null>(null)
const turnstileToken = ref('')
const tencentCaptchaRandstr = ref('')

const aliyunCaptchaReady = computed(
  () =>
    aliyunCaptchaEnabled.value &&
    Boolean(aliyunCaptchaSceneId.value) &&
    Boolean(aliyunCaptchaPrefix.value)
)
const actionCaptchaEnabled = computed(
  () =>
    (tencentCaptchaEnabled.value && Boolean(tencentCaptchaAppId.value)) ||
    aliyunCaptchaReady.value
)
const captchaEnabled = computed(
  () =>
    (turnstileEnabled.value && Boolean(turnstileSiteKey.value)) || actionCaptchaEnabled.value
)

const show2FAModal = ref(false)
const totpTempToken = ref('')
const totpUserEmailMasked = ref('')
const totpModalRef = ref<InstanceType<typeof TotpLoginModal> | null>(null)

const formData = reactive({
  email: '',
  password: '',
})

const errors = reactive({
  email: '',
  password: '',
  turnstile: '',
})

const authStatusLine = computed(() => {
  if (errorMessage.value) return `⚠ ${errorMessage.value}`
  if (authSuccessGranted.value) return '● 登录验证通过 · ACCESS GRANTED'
  if (isLoading.value) return '● 正在核验身份 · VERIFYING...'
  if (authFocusPrompt.value) return '● 请输入账号凭据 · ACCOUNT SIGN IN'
  return '● 欢迎回来 · 统一账号登录'
})

const agreementGateActive = computed(
  () => loginAgreementEnabled.value && !agreementAccepted.value
)

const authActionDisabled = computed(
  () => isLoading.value || passkeyLoading.value || agreementGateActive.value
)

const showPasskeyLogin = computed(
  () =>
    passkeyEnabled.value &&
    typeof window !== 'undefined' &&
    typeof window.PublicKeyCredential !== 'undefined'
)

let lastKeyTs = 0
function onInputFocus(): void {
  authFocusPrompt.value = true
  controller?.triggerFocusWake()
}
function onKeystroke(): void {
  if (errorMessage.value) errorMessage.value = ''
  const now = performance.now()
  if (now - lastKeyTs > 160) {
    lastKeyTs = now
    controller?.triggerKeystrokeComet()
  }
}

function applyPublicSettingsSnapshot(settings: Record<string, unknown>): void {
  registrationEnabled.value = settings.registration_enabled === true
  passwordResetEnabled.value = settings.password_reset_enabled === true
  githubOAuthEnabled.value = settings.github_oauth_enabled === true
  googleOAuthEnabled.value = settings.google_oauth_enabled === true
  backendModeEnabled.value = settings.backend_mode_enabled === true
  passkeyEnabled.value = settings.passkey_enabled === true

  turnstileEnabled.value = settings.turnstile_enabled === true
  turnstileSiteKey.value = (settings.turnstile_site_key as string) || ''
  tencentCaptchaEnabled.value = settings.tencent_captcha_enabled === true
  tencentCaptchaAppId.value = (settings.tencent_captcha_app_id as string) || ''
  tencentCaptchaRegion.value = (settings.tencent_captcha_region as string) || 'cn'
  aliyunCaptchaEnabled.value = settings.aliyun_captcha_enabled === true
  aliyunCaptchaSceneId.value = (settings.aliyun_captcha_scene_id as string) || ''
  aliyunCaptchaPrefix.value = (settings.aliyun_captcha_prefix as string) || ''
  aliyunCaptchaRegion.value = (settings.aliyun_captcha_region as string) || 'cn'

  applyLoginAgreementSettings({
    login_agreement_enabled: settings.login_agreement_enabled as boolean | undefined,
    login_agreement_mode: settings.login_agreement_mode as string | undefined,
    login_agreement_updated_at: settings.login_agreement_updated_at as string | undefined,
    login_agreement_revision: settings.login_agreement_revision as string | undefined,
    login_agreement_documents: settings.login_agreement_documents as
      | LoginAgreementDocument[]
      | undefined,
  })
}

function applyLoginAgreementSettings(settings: {
  login_agreement_enabled?: boolean
  login_agreement_mode?: string
  login_agreement_updated_at?: string
  login_agreement_revision?: string
  login_agreement_documents?: LoginAgreementDocument[]
}): void {
  const documents = Array.isArray(settings.login_agreement_documents)
    ? settings.login_agreement_documents.filter((doc) => doc.title?.trim())
    : []
  loginAgreementDocuments.value = documents
  loginAgreementEnabled.value = settings.login_agreement_enabled === true && documents.length > 0
  loginAgreementMode.value = settings.login_agreement_mode === 'checkbox' ? 'checkbox' : 'modal'
  loginAgreementUpdatedAt.value = settings.login_agreement_updated_at || ''
  loginAgreementRevision.value =
    settings.login_agreement_revision ||
    `${loginAgreementUpdatedAt.value}:${documents.map((doc) => `${doc.id}:${doc.title}`).join('|')}`

  agreementAccepted.value =
    !loginAgreementEnabled.value || hasAcceptedLoginAgreement(loginAgreementRevision.value)
  showAgreementModal.value =
    loginAgreementEnabled.value &&
    !agreementAccepted.value &&
    loginAgreementMode.value !== 'checkbox'
}

function hasAcceptedLoginAgreement(revision: string): boolean {
  if (!revision) return false
  try {
    const raw = localStorage.getItem(LOGIN_AGREEMENT_STORAGE_KEY)
    if (!raw) return false
    const parsed = JSON.parse(raw) as { revision?: string }
    return parsed.revision === revision
  } catch {
    return false
  }
}

function acceptLoginAgreement(): void {
  if (loginAgreementRevision.value) {
    localStorage.setItem(
      LOGIN_AGREEMENT_STORAGE_KEY,
      JSON.stringify({
        revision: loginAgreementRevision.value,
        accepted_at: new Date().toISOString(),
      })
    )
  }
  agreementAccepted.value = true
  showAgreementModal.value = false
}

function rejectLoginAgreement(): void {
  localStorage.removeItem(LOGIN_AGREEMENT_STORAGE_KEY)
  agreementAccepted.value = false
  showAgreementModal.value = false
  appStore.showWarning(t('legal.loginAgreementPrompt.loginRejectedWarning'))
}

function onTurnstileVerify(token: string, randstr = ''): void {
  turnstileToken.value = token
  tencentCaptchaRandstr.value = randstr
  errors.turnstile = ''
}
function onTurnstileExpire(): void {
  turnstileToken.value = ''
  tencentCaptchaRandstr.value = ''
  errors.turnstile = t('auth.turnstileExpired')
}
function onTurnstileError(): void {
  turnstileToken.value = ''
  tencentCaptchaRandstr.value = ''
  errors.turnstile = t('auth.turnstileFailed')
}
function resetCaptchaProof(): void {
  turnstileRef.value?.reset()
  turnstileToken.value = ''
  tencentCaptchaRandstr.value = ''
  errors.turnstile = ''
}
async function acquireActionProof(): Promise<boolean> {
  if (!actionCaptchaEnabled.value) return true
  const proof = await turnstileRef.value?.verifyAction()
  if (!proof) return false
  turnstileToken.value = proof.token
  tencentCaptchaRandstr.value = proof.randstr
  return true
}

function validateForm(): boolean {
  errors.email = ''
  errors.password = ''
  errors.turnstile = ''

  if (agreementGateActive.value) {
    appStore.showWarning(t('legal.loginAgreementPrompt.loginRequiredWarning'))
    if (loginAgreementMode.value !== 'checkbox') {
      showAgreementModal.value = true
    }
    return false
  }

  let isValid = true
  if (!formData.email.trim()) {
    errors.email = t('auth.emailRequired')
    isValid = false
  } else if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(formData.email)) {
    errors.email = t('auth.invalidEmail')
    isValid = false
  }

  if (!formData.password) {
    errors.password = t('auth.passwordRequired')
    isValid = false
  } else if (formData.password.length < 6) {
    errors.password = t('auth.passwordMinLength')
    isValid = false
  }

  if (turnstileEnabled.value && !turnstileToken.value) {
    errors.turnstile = t('auth.completeVerification')
    isValid = false
  }

  const firstErr = errors.email || errors.password || errors.turnstile
  if (!isValid && firstErr) {
    errorMessage.value = firstErr
    appStore.showError(firstErr)
    controller?.triggerAuthErrorShake()
  }
  return isValid
}

async function handleLogin(): Promise<void> {
  errorMessage.value = ''
  if (!validateForm()) return
  if (!(await acquireActionProof())) return

  isLoading.value = true
  try {
    const response = await authStore.login({
      email: formData.email.trim(),
      password: formData.password,
      turnstile_token:
        turnstileEnabled.value || aliyunCaptchaEnabled.value ? turnstileToken.value : undefined,
      tencent_captcha_ticket: tencentCaptchaEnabled.value ? turnstileToken.value : undefined,
      tencent_captcha_randstr: tencentCaptchaEnabled.value
        ? tencentCaptchaRandstr.value
        : undefined,
    })

    if (isTotp2FARequired(response)) {
      const totpResponse = response as TotpLoginResponse
      totpTempToken.value = totpResponse.temp_token || ''
      totpUserEmailMasked.value = totpResponse.user_email_masked || ''
      show2FAModal.value = true
      isLoading.value = false
      return
    }

    dismissAudio()
    authSuccessGranted.value = true
    controller?.triggerAuthSuccessPulse()
    clearAllAffiliateReferralCodes()
    appStore.showSuccess(t('auth.loginSuccess'))

    const redirectTo = (router.currentRoute.value.query.redirect as string) || dashboardPath.value
    await router.push(redirectTo)
  } catch (error: unknown) {
    errorMessage.value = extractI18nErrorMessage(error, t, 'auth.errors', t('auth.loginFailed'))
    appStore.showError(errorMessage.value)
    controller?.triggerAuthErrorShake()
  } finally {
    if (captchaEnabled.value) resetCaptchaProof()
    isLoading.value = false
  }
}

function startEmailOAuth(provider: 'github' | 'google'): void {
  if (authActionDisabled.value) return
  const redirectTo = (route.query.redirect as string) || '/dashboard'
  const affiliateCode = resolveAffiliateReferralCode(
    undefined,
    route.query.aff,
    route.query.aff_code
  )
  storeOAuthAffiliateCode(affiliateCode)
  window.sessionStorage.setItem(EMAIL_OAUTH_PENDING_PROVIDER_KEY, provider)
  const params: Record<string, string> = { redirect: redirectTo }
  if (affiliateCode) params.aff_code = affiliateCode
  void handleOAuthStart({ provider, params })
}

async function handleOAuthStart(request: OAuthLoginStart): Promise<void> {
  if (authActionDisabled.value) return

  if (!actionCaptchaEnabled.value) {
    window.location.href = buildOAuthLoginStartURL(request)
    return
  }

  isLoading.value = true
  try {
    const proof = await turnstileRef.value?.verifyAction()
    if (!proof) return
    const result = await startOAuthLogin(
      request,
      tencentCaptchaEnabled.value
        ? {
            tencent_captcha_ticket: proof.token,
            tencent_captcha_randstr: proof.randstr,
          }
        : { turnstile_token: proof.token }
    )
    window.location.href = result.authorize_url
  } catch (error: unknown) {
    errorMessage.value = extractI18nErrorMessage(
      error,
      t,
      'auth.errors',
      t('auth.turnstileFailed')
    )
    appStore.showError(errorMessage.value)
  } finally {
    resetCaptchaProof()
    isLoading.value = false
  }
}

async function handlePasskeyLogin(): Promise<void> {
  if (agreementGateActive.value) {
    appStore.showWarning(t('legal.loginAgreementPrompt.loginRequiredWarning'))
    if (loginAgreementMode.value !== 'checkbox') showAgreementModal.value = true
    return
  }

  passkeyLoading.value = true
  try {
    let proof: ActionCaptchaRequestProof | undefined
    if (actionCaptchaEnabled.value) {
      const result = await turnstileRef.value?.verifyAction()
      if (!result) return
      proof = tencentCaptchaEnabled.value
        ? { tencent_captcha_ticket: result.token, tencent_captcha_randstr: result.randstr }
        : { turnstile_token: result.token }
    }
    await authStore.loginWithPasskey(proof)
    dismissAudio()
    clearAllAffiliateReferralCodes()
    appStore.showSuccess(t('auth.loginSuccess'))
    const redirectTo = (router.currentRoute.value.query.redirect as string) || dashboardPath.value
    await router.push(redirectTo)
  } catch (error: unknown) {
    const fallback =
      error instanceof DOMException && error.name === 'NotAllowedError'
        ? t('auth.passkeyCancelled')
        : t('auth.passkeyFailed')
    errorMessage.value = extractI18nErrorMessage(error, t, 'auth.errors', fallback)
    appStore.showError(errorMessage.value)
  } finally {
    if (actionCaptchaEnabled.value) resetCaptchaProof()
    passkeyLoading.value = false
  }
}

async function handle2FAVerify(code: string): Promise<void> {
  totpModalRef.value?.setVerifying(true)
  try {
    await authStore.login2FA(totpTempToken.value, code)
    dismissAudio()
    show2FAModal.value = false
    clearAllAffiliateReferralCodes()
    appStore.showSuccess(t('auth.loginSuccess'))
    const redirectTo = (router.currentRoute.value.query.redirect as string) || dashboardPath.value
    await router.push(redirectTo)
  } catch (error: unknown) {
    const err = error as { message?: string; response?: { data?: { message?: string } } }
    const message = err.response?.data?.message || err.message || t('profile.totp.loginFailed')
    totpModalRef.value?.setError(message)
    totpModalRef.value?.setVerifying(false)
  }
}

function handle2FACancel(): void {
  show2FAModal.value = false
  totpTempToken.value = ''
  totpUserEmailMasked.value = ''
}

// ==================== Watchers & Lifecycle ====================
watch(activePane, (next, prev) => {
  if (next !== prev) {
    errorMessage.value = ''
    controller?.setRouteMode(next, true)
  }
})

watch([activePane, isAuthenticated], () => {
  if (isPortalMounted) {
    scheduleAutoEnterConsole()
  }
})

watch(portalTheme, (next) => {
  controller?.setThemeMode(next)
})

onMounted(async () => {
  document.addEventListener('keydown', onEscape)
  // Check session expiry banner
  const expiredFlag = sessionStorage.getItem('auth_expired')
  if (expiredFlag) {
    sessionStorage.removeItem('auth_expired')
    const message = t('auth.reloginRequired')
    errorMessage.value = message
    appStore.showWarning(message)
  }

  // Boot HaloFlux Canvas & Live Telemetry Engine
  if (
    rootRef.value &&
    stageWrapRef.value &&
    stageCanvasRef.value &&
    focusVeilRef.value &&
    cabinDockRef.value &&
    hackerCanvasRef.value &&
    paneHomeRef.value &&
    paneLoginRef.value &&
    chkElRef.value &&
    chkKRef.value &&
    chkVRef.value &&
    stBigRef.value &&
    stSmRef.value &&
    liveDotRef.value &&
    liveSubTxtRef.value &&
    k0Ref.value &&
    k1Ref.value &&
    k2Ref.value &&
    k3Ref.value &&
    k4Ref.value &&
    feedElRef.value &&
    cAdvRef.value &&
    codeElRef.value &&
    cDiffRef.value &&
    routesElRef.value &&
    cValRef.value &&
    agentsElRef.value &&
    cIdxRef.value
  ) {
    controller = createHaloFluxController(
      {
        root: rootRef.value,
        stageWrap: stageWrapRef.value,
        stageCanvas: stageCanvasRef.value,
        focusVeil: focusVeilRef.value,
        cabinDock: cabinDockRef.value,
        hackerCanvas: hackerCanvasRef.value,
        paneHome: paneHomeRef.value,
        paneLogin: paneLoginRef.value,
        chkEl: chkElRef.value,
        chkK: chkKRef.value,
        chkV: chkVRef.value,
        stBig: stBigRef.value,
        stSm: stSmRef.value,
        liveDot: liveDotRef.value,
        liveSubTxt: liveSubTxtRef.value,
        kpis: [k0Ref.value, k1Ref.value, k2Ref.value, k3Ref.value, k4Ref.value],
        kpiSegs: kpiSegEls.filter((el): el is HTMLElement => el !== null),
        feedEl: feedElRef.value,
        cAdv: cAdvRef.value,
        advBtns: advBtnEls.filter((el): el is HTMLElement => el !== null),
        codeEl: codeElRef.value,
        cDiff: cDiffRef.value,
        routesEl: routesElRef.value,
        cVal: cValRef.value,
        agentsEl: agentsElRef.value,
        cIdx: cIdxRef.value,
        cpActiveFam: cpActiveFamRef.value,
        cameraChanged(mode, zoom) {
          cameraMode.value = mode
          manualZoom.value = zoom
        },
        audioStopped() {
          audioActive.value = false
        },
      },
      activePane.value,
      portalTheme.value
    )
  }

  // Hydrate auth & site settings immediately from cache, then refresh from API
  if (appStore.cachedPublicSettings) {
    applyPublicSettingsSnapshot(appStore.cachedPublicSettings as unknown as Record<string, unknown>)
  }
  isPortalMounted = true
  scheduleAutoEnterConsole()
  try {
    const settings = await getPublicSettings()
    applyPublicSettingsSnapshot(settings as unknown as Record<string, unknown>)
  } catch (error) {
    console.error('Failed to load public settings:', error)
    loginAgreementEnabled.value = false
    agreementAccepted.value = true
  } finally {
    publicSettingsLoaded.value = true
  }
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onEscape)
  isPortalMounted = false
  clearAutoEnterTimer()
  controller?.destroy()
  controller = null
})
</script>
