# GoogleChrome/modern-web-guidance 中立评测

> 评测对象：`modern-web-guidance@1.0.4`（npm 最新版，2026-12-07 更新）
> 安装位置：`/home/user/.doubao/agent_mode/workspace/.skills/modern-web-guidance`
> 项目内通过 `.mwgrc` 设置 `"telemetry": false` 关闭遥测。

## 它是什么

一套面向编程 Agent 的「现代 Web 平台」技能包，把浏览器新 API、CSS 布局、表单、可访问性、性能与兼容性建议做成可检索的指南，通过 CLI 的 `search` / `retrieve` / `legacy-scan` 注入到编码上下文中。

- 内容规模：215 篇 Markdown 指南，分 17 个分类（UI 行为 39、性能 29、UI 组件 25、视觉设计 22、表单 19、CSS 18、安全 17、UI 原子组件 13、HTML 8、JS 6，以及内置 AI、WebMCP、PWA、WASM、隐私等）。
- 覆盖特性：README 宣称覆盖 280 个现代 Web 特性（CSS/布局 147、HTML/DOM 38、JS/API 95）。
- 分发形式：npm 包解压约 17 MB；要求 Node.js 22+；仓库内另含 `chrome-extensions` 技能。
- 许可：代码 Apache-2.0，`guides/` 文档 CC-BY-4.0（部分内容源自 MDN、W3C、WHATWG、IETF）。
- 署名与治理：由 Google Chrome、Microsoft Edge、Mozilla Firefox、MDN 团队与社区共同维护，但仓库与发布入口在 `GoogleChrome` 组织下。
- 遥测：默认收集匿名使用数据（安装次数、调用 Agent 名称、指南检索 ID、CLI 查询词）；可用 `.mwgrc` 的 `"telemetry": false`、`--telemetry=false` 或 `DISABLE_TELEMETRY=1` 关闭。

## 做得好的地方

1. **对症下药。** 代码模型确实容易输出十年前的写法（手写焦点陷阱、`div` 按钮、全局监听关闭下拉、几十行 polyfill）。这套指南直接给出原生 `<dialog>`、Popover、`:user-invalid`、`field-sizing`、容器查询、`content-visibility` 等替代写法，并明确说明「不要做什么」。
2. **不是 API 字典，而是决策建议。** 每篇指南通常包含「何时用 / 何时不用」、可复制的代码、常见错误和降级策略。例如 dialog 指南要求不写 `role="dialog"`、不手动锁滚动；toast 指南要求 `popover="manual"`、焦点停留时暂停消失、`prefers-reduced-motion` 降级。这些细节比大多数博客和模型记忆更准确。
3. **兼容性标注清晰。** 每篇末尾给出 Baseline 状态、具体浏览器版本和支持缺口，并区分「渐进增强」与「必须加载 polyfill」，不像很多文章把新特性当成全平台可用。
4. **对 Agent 友好。** 指南按主题切得很碎，`search` 用 2-5 个英文词就能找到对应条目，`retrieve` 输出紧凑，不会一次塞进几万 token；也提供离线脚本，适合在无外网环境使用。
5. **覆盖面向未来。** WebMCP、Prompt API、View Transitions、Anchor Positioning、Scroll-driven Animations 等前沿内容都有涉及，并且较新版本更新快（本项目使用期间 12 月初刚发版）。

## 局限与需要警惕的地方

1. **Chrome 视角仍然明显。** 虽然宣称多厂商共建，但条目里内置 AI（Prompt API / Translator / Summarizer）、WebMCP、Chrome 扩展等明显是 Chrome 路线图优先；部分 Baseline「Newly Available」特性的 Safari / Firefox 支持是最近才补齐的。国内大量旧版 Android WebView、360/QQ 内核、旧 Electron/WebView2 用户未必能用，照单全收会造成兼容性回归。
2. **是编码规范，不是设计系统。** 它不提供设计 token、组件库、状态管理、路由、构建方案，也不覆盖 Vue/React 的工程实践。想做「好看的后台」仍然要靠自己的设计能力；它只能保证交互和语义不落伍。
3. **「现代」本身有保质期。** 215 篇短指南里，WebMCP、内置 AI、Anchor Positioning 等处于快速变化期，内容过时速度会快于 HTML/CSS 基础条目；目前只是 1.0.x 版本，社区使用反馈和纠错机制还在早期。
4. **效果数据主要来自项目自评。** README 的 Eval Dashboard 与「token-efficient」结论由维护方自己给出，缺少第三方复现。对具体团队是否有效，仍要看模型、技术栈和浏览器支持策略。
5. **工程与隐私成本。** 需要 Node 22+ 和 npm 流程；默认遥测对合规敏感的企业环境不友好（好在可以一行配置关闭）；17 MB 的包体对只写静态页面的人来说偏重；全部内容为英文，检索时要用英文动作词。
6. **不设定浏览器支持基线时会「过度现代化」。** 指南默认使用 Baseline Widely available，但也会推荐很多新特性。如果不先定好目标浏览器（例如「只支持近两年 Chrome/Edge」还是「兼容老旧安卓 WebView」），容易被带着上一些不必要的特性或额外的 polyfill。

## 结论

**值得装，但把它当「参考规范」而不是「标准答案」。**

- 对原生 HTML/CSS/JS 项目、内嵌式管理面板、表单和可访问性场景，它的性价比很高，能明显减少凭记忆写出的过时模式；本项目里的登录表单 autocomplete、密码显示切换、可访问通知容器、响应式表格滚动区、`:focus-visible`、`:user-invalid`、`prefers-reduced-motion` 等写法都直接来自它的指南。
- 对框架项目或设计驱动型产品，它的作用有限，只能作为交互与可访问性检查清单；视觉和组件体系仍需自己的设计规范。
- 建议使用前明确三件事：目标浏览器基线、是否接受 Baseline Newly Available 特性、是否关闭遥测。满足这三点后，它是一个质量稳定、维护活跃的现代前端知识库。
- 厂商立场上，它更准确的描述是「Chrome 发起、多浏览器团队参与」而非完全中立的标准组织文档；对 WebKit/Firefox 的差异要回到 MDN 或 caniuse 再核实。

## 参考

- npm: https://www.npmjs.com/package/modern-web-guidance
- 官方文档: https://developer.chrome.com/docs/modern-web-guidance
- 仓库: https://github.com/GoogleChrome/modern-web-guidance （源码: https://github.com/GoogleChrome/modern-web-guidance-src）