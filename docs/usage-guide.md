# 用户使用教程

入口：`/guide`，未登录可阅读；用户侧边栏与默认/简洁首页均提供入口。登录后沿用控制台布局。

教程涵盖密钥和额度准备、客户端接入、完成验证和常见错误，包含 DeepSeek Harness、Codex（含 CC Switch）、Claude Code、OpenCode 和 ZCode。

- API 地址从公开设置 `api_base_url` 读取，未设置时使用当前页面 origin；保留部署路径前缀，统一处理末尾 `/v1`，避免重复路径。
- 示例模型为当前站点近期使用的 `gpt-6.1-sol`。页面明确提示实际权限以密钥分组和模型目录为准。
- 教程只包含 `YOUR_API_KEY` 占位符，不读取用户密钥、不自动发起模型调用。Windows 使用 PowerShell，macOS/Linux 使用 bash/zsh。
- Codex 自定义 provider 使用 Responses、`SUB2API_API_KEY` 环境变量；OpenCode 使用 `@ai-sdk/openai` 的 Responses 协议，避免将 Chat Completions 当作 Responses。
- 无需后端接口或数据库迁移，不改已有充值、分组和网关配置。

## ZCode

在「API 密钥 → 使用密钥 → ZCode」复制分组对应的 Base URL 和本站 API Key。在 ZCode「设置 → 模型设置」添加自定义供应商，选择显示的 API 格式，再手动添加该密钥分组支持的完整模型 ID。

| 密钥分组 | ZCode API 格式 | Base URL 后缀 |
| --- | --- | --- |
| OpenAI、Grok | Responses | `/v1` |
| Claude | Anthropic Messages | `/v1` |
| Antigravity | Anthropic Messages | `/antigravity/v1` |
| Gemini | Google generateContent | `/v1beta` |
| 聚合、DeepSeek 等其他兼容分组 | Chat Completions | `/v1` |

ZCode 会补全请求路径，不要在 Base URL 附加具体端点。仅限 Claude Code 或 System One 的分组不显示 ZCode 配置。多分组密钥的选择器只改变接入示例，不改变请求的分组顺序、模型权限或计费。

使用命令行发行包时，可以运行 `zcode --web` 并按同样步骤配置。纯终端用户可参考 [ZCode CLI 个人模型配置](https://github.com/zai-org/ZCode/blob/82a618d43999f50b22115cfba5d602ec2c6b9e8b/apps/zcode-cli/docs/usage/03-config.md)，在 `~/.zcode/v2/provider_config.json` 中配置 `api.baseUrl`、`api.type`、密钥和模型。不要覆盖已有供应商配置或把含密钥的文件提交到 Git。

## 内容参考

2026-10-12 查阅以下公开教程的入门组织方式，以本站实际接入流程重新撰写；未复制对方页面源码、图片或整篇正文：

- [Sub2API 客户端接入教程](https://page.easytokencc.cn/codex-guide.html)
- [Sub2API 开发工具接入文档](https://sub2.h4rvey.com/docs)

页面顶部提供 [AI工程师-DIV 的 CC Switch 视频教程](https://www.bilibili.com/video/BV15PVb6gE9k/)外部链接，新窗口打开并标注作者。视频覆盖供应商配置、客户端切换及 Codex；页面提示使用本站的 API 地址、密钥和模型，并沿用 Codex 章节中的官方工具下载入口。

2026-10-12 检索时，Bilibili 公开页面索引快照显示约 25.1 万播放、7,518 赞、1.7 万收藏，作为选择依据；网页及公开 API 的实时抓取返回 HTTP 412，未核实实时统计或评论口碑。页面不展示易过期的互动数字，不嵌入播放器或加载第三方视频资源。

配置字段和客户端行为核对以下项目的官方文档，页面底部保留官方资料入口：

- [Codex CLI](https://developers.openai.com/codex/cli/)
- [Codex 自定义 provider](https://developers.openai.com/codex/config-advanced/)
- [Cherry Studio 模型服务设置](https://www.cherryai.com/docs/en/pre-basic/settings/providers/)
- [OpenCode providers](https://opencode.ai/docs/providers/)
- [ZCode 自定义供应商格式（v4.2.0 源码）](https://github.com/zai-org/ZCode/blob/82a618d43999f50b22115cfba5d602ec2c6b9e8b/packages/ui/src/settings/model-provider-section/ProviderApiFormatSelect.tsx)
- [CC Switch](https://github.com/farion1231/cc-switch)

## 验证

检查中英翻译键、首页/侧边栏/路由回归、类型与生产构建。浏览器检查匿名及登录入口、桌面/手机/暗色主题、中英切换、客户端与操作系统切换、展开手动配置、复制地址/代码/测试问题及长代码局部滚动。教程本身不消耗模型额度。
