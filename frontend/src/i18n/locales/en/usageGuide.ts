export default {
  usageGuide: {
    nav: 'Getting started',
    eyebrow: 'QUICK START · YOUR FIRST REQUEST',
    title: 'New to our API gateway?',
    titleAccent: 'Let’s get you connected.',
    description: 'Welcome to {site}. Create an API key, then connect your favorite client. Find the addresses, settings and steps you need right here.',
    heroNote: 'Start with everyday chat, coding assistance, or your own application.',
    getKey: 'Create an API key',
    chooseClient: 'I already have a key',
    login: 'Sign in',
    copy: 'Copy',
    copyCode: 'Copy {label}',
    copyPrompt: 'Copy test prompt',
    contents: 'Guide contents',
    previewLabel: 'Connection example',
    previewComment: '# Three things to connect',
    previewModel: 'Group model ID',
    previewReply: 'Hello! Happy to help.',
    testPrompt: 'Hello! Please introduce yourself in one sentence.',
    sections: { prepare: 'Get a key', clients: 'Connect a client', verify: 'Verify it works', faq: 'Troubleshooting' },
    video: {
      title: 'Prefer a video? Follow along.',
      description: 'A Chinese CC Switch tutorial covering model providers, switching API configurations and connecting Codex.',
      watch: 'Watch on Bilibili',
      note: 'For this gateway, select Codex and replace the video’s API address, key and model with the address on this page, your own key from this site and a model supported by your group. Get CC Switch from the official project linked in the Codex instructions below.'
    },
    prepareTitle: 'Prepare these three things',
    prepareHint: 'The same starting point for every client',
    preparation: {
      account: { title: 'Sign in and check your credit', text: 'Check your balance or available subscription quota on the dashboard. Use the balance recharge or redeem entry in the sidebar if you need more credit.', action: 'Open console' },
      key: { title: 'Create your own API key', text: 'Open API Keys, click Create Key, give it a recognizable name and choose the group you need. Copy the complete generated key.', action: 'Open API Keys' },
      config: { title: 'Check the address and model', text: 'API Key is the credential you just copied. Base URL is this site’s API address. Use the exact Model ID supported by your key’s group.', action: 'View key configuration' }
    },
    clientsTitle: 'What would you like to do?',
    clientsHint: 'Select your client and follow the steps below to connect it to this gateway.',
    clientSummaries: { harness: 'Connect DeepSeek Harness Desktop to this gateway', codex: 'Get help reading and writing code', claude: 'Code with Claude models in your terminal', opencode: 'An AI coding assistant in your terminal', zcode: 'Connect custom models in ZCode' },
    os: 'Choose your operating system',
    fields: { name: 'Display name', keyValue: 'Paste your complete key from this site' },
    harness: {
      desktop: 'Desktop client',
      docs: 'Official model setup',
      installTitle: 'Install DeepSeek Harness Desktop',
      installText: 'Download the Windows or macOS desktop app from DeepSeek. Open the app after installation. If it is already installed, go straight to Settings.',
      download: 'Download the desktop app',
      providerTitle: 'Add this gateway as a model provider',
      providerText: 'In the app, open Settings → Models → Add model provider and select Custom model API. Enter the address and key below. Keep /v1 at the end of the Base URL.',
      baseUrl: 'Base URL',
      protocol: 'Choose the API protocol supported by your key’s group',
      protocols: {
        chat: 'Use this for DeepSeek and other groups that support Chat Completions.',
        responses: 'Use this for OpenAI, Codex, and other groups that support Responses.'
      },
      protocolNote: 'To use both protocols, add a separate provider for each. You can use sunworld-chat and sunworld-responses as their Provider IDs.',
      modelTitle: 'Add available models',
      modelText: 'In the model catalog, click Fetch available models, select the models you want, then click Update list. If the list is empty, check your key’s group in the Model Plaza or group description and enter at least one exact model ID manually.',
      chatTitle: 'Save and test the connection',
      chatText: 'Save, start a new conversation, select the provider and model you added, and say hello. After you receive a reply, check Usage on this site.',
      troubleshootingTitle: 'Troubleshoot connection or model errors',
      troubleshootingDocs: 'Official DeepSeek Harness troubleshooting',
      troubleshooting: {
        credential: 'For MISSING_CREDENTIAL or a 401 while fetching models, check that the active provider has a key from this site and that its Base URL ends in /v1.',
        model: 'For UNKNOWN_MODEL, check the exact model ID, group, and protocol. Select the saved model in a new conversation.',
        request: 'If a Chat Completions error names developer or max_completion_tokens, check your group’s protocol. For groups that require the older Chat request fields, follow the official instructions to set supportsDeveloperRole to false and maxTokensField to max_tokens.',
        thinking: 'Enable reasoning levels for a manually added model in its model options. If a DeepSeek Chat Completions model still reasons with Off selected, follow the official instructions to set compat.thinkingFormat to deepseek for that model.'
      }
    },
    codex: {
      installTitle: 'Install Codex',
      installText: 'Install Node.js LTS first if needed, then run this command in a terminal. Skip this step if you already have Codex.',
      easyTitle: 'Prefer a graphical setup? Try CC Switch',
      easyText: 'Install CC Switch, then return to API Keys on this site. Find your key, click Import to CC Switch, follow the prompts and activate the Codex provider. Use Key also shows the configuration generated for your key.',
      downloadSwitch: 'Get CC Switch',
      manualTitle: 'Configure manually (expand)',
      configText: 'Find the file below in your user directory. Create the .codex folder and config.toml if needed. Back up an existing configuration before merging these settings, and avoid duplicate entries. On Windows, enter %USERPROFILE%\\.codex in File Explorer’s address bar.',
      envText: 'Replace YOUR_API_KEY with your complete key and run these commands in the same terminal, then start Codex. Do not use your site login password.',
      startTitle: 'Activate the settings and start a chat',
      startText: 'Fully quit and reopen Codex after importing or editing settings. For the CLI, open a terminal in your project folder and run codex. Ask a simple question before starting a coding task. Existing desktop and editor extension users should also restart their client.'
    },
    envNote: 'These environment variables apply only to the current terminal and programs launched from it. Set them again after closing the terminal. For persistent use, save them in your user environment variables or shell configuration, then restart the client. Keep keys out of project repositories.',
    claude: {
      installTitle: 'Install Claude Code',
      installText: 'Run the command for your operating system. After installation, open a new terminal and run claude --version. If Claude Code is already installed, continue to configuration.',
      installDocs: 'Official Claude Code installation guide',
      configTitle: 'Set the gateway address and key',
      configText: 'Use a key in a group that serves Claude models over Anthropic Messages. Replace YOUR_API_KEY with that key and run these commands. Use the address as shown. Claude Code adds /v1/messages automatically.',
      startTitle: 'Choose a Claude model and verify the connection',
      startText: 'Select your key’s group in the Model Plaza and copy a Claude model ID. You can also use a model ID listed in the group’s description. Replace YOUR_CLAUDE_MODEL_ID with the exact ID and run this command in the terminal you just configured.',
      verifyText: 'Run /status in Claude Code to check that the API address points to this gateway. Say hello, then check Usage on this site after Claude responds.'
    },
    opencode: {
      installTitle: 'Install OpenCode',
      installText: 'Install Node.js LTS, then run this command. Skip it if OpenCode is already installed.',
      configTitle: 'Add the project configuration',
      configText: 'Create opencode.json in your project root and paste this configuration. Merge the provider and model settings if a file already exists. This example uses Responses and reads the key from an environment variable.',
      startTitle: 'Set your key and launch',
      startText: 'Replace YOUR_API_KEY with your key and run these commands in the same terminal in your project folder. In OpenCode, use /models to check and select the model under Sub2API, then ask a simple question.'
    },
    zcode: {
      installTitle: 'Install ZCode',
      project: 'Open the official ZCode project',
      providerTitle: 'Add a custom provider',
      providerText: 'In ZCode, open Settings → Model settings → Add provider → Create custom provider. Enter a provider name, the Base URL, and your API key from this site. Do not append /responses, /chat/completions, or /messages to the Base URL.',
      apiFormat: 'API format',
      protocolText: 'Choose Responses for OpenAI or Grok groups, Chat Completions for compatible groups such as DeepSeek, or Anthropic Messages for standard Claude groups. Use the format and address shown for your group in Use Key → ZCode. Claude Code-only and System One groups do not apply.',
      modelTitle: 'Add and test a model',
      modelText: 'Under Add model, enter the exact model ID available to your key’s group. Save and enable the provider, then use Test model or select the model in a new chat and send a message.'
    },
    modelNote: 'gpt-6.1-sol is an example, and may not be available in every group. Check the model catalog in Use Key, the synced client list and your group’s description. Model IDs must match exactly. Replace every YOUR_API_KEY with your own key.',
    verifyTitle: 'Got a reply? Check your usage too.',
    verifyText: 'After your client receives an answer, open Usage on this site to check the model, tokens and cost for the request. Records may take a moment to appear; refresh if needed.',
    viewUsage: 'View usage',
    tryPrompt: 'Try this for your first conversation',
    verifyNote: 'The preview above is an illustration. Verify your connection using your client’s actual answer and this site’s usage records.',
    faqTitle: 'Need a hand?',
    faq: {
      key: { q: 'What is an API key? Can I use my password?', a: 'An API key is a credential created on this site’s API Keys page. Paste the entire key without extra spaces. Your login password and keys from other platforms cannot replace it. Keep complete keys private and hide them in public screenshots.' },
      model: { q: 'model_not_allowed or model not found?', a: 'Check the exact Model ID, then your key’s group and model restrictions. A model shown in your client does not guarantee your group has access. Select an available model or create a key for an appropriate group.' },
      auth: { q: '401 / 403: authentication or permission problems?', a: 'Check that the API address points to this site and the key is from this site, with no extra spaces. Check whether the key is disabled, expired, out of quota or restricted by an IP allowlist. A 403 can also indicate group or model restrictions; read the full error.' },
      notFound: { q: '404 / missing endpoint: which address do I use?', a: 'Claude Code uses the gateway’s base address and adds the endpoint path automatically. DeepSeek Harness, Codex and OpenCode use an address ending in /v1. Copy the address shown in your client’s guide.' },
      rate: { q: '429, busy, or no available accounts?', a: 'Reduce concurrent chats or tasks and try again later. Check your concurrency, rate and subscription limits. If the issue continues, send the administrator the time, client, model and error with keys hidden so they can check the channel.' },
      balance: { q: 'Why am I out of quota with credit remaining?', a: 'Check your key’s own quota and expiry as well as the subscription associated with its group and any period limits. Your account, key and group limits all apply.' },
      context: { q: 'context_length_exceeded or the conversation is too long?', a: 'Start a new conversation or reduce the included history and files. Coding clients may offer context compaction. Client settings do not increase the model’s actual context window, and longer conversations also cost more.' },
      website: { q: 'Can I enter this key on the ChatGPT website?', a: 'Use a client that supports a custom API address, such as DeepSeek Harness, Codex, Claude Code or OpenCode. Your gateway credit pays for API calls here.' }
    },
    supportNote: 'For support, include the time, client name, Model ID and error text or screenshot. Hide complete API keys; a request_id helps the administrator find the issue.',
    sourcesNote: 'Adapted for this gateway · See official client documentation for details'
  }
}
