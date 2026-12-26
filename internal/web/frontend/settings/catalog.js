import { API_BASE, authFetch } from '../api/http.js';

// ── Provider Settings Modal ──

// Configuration for each provider's settings fields.
// Each entry defines the form fields shown in the modal.
export const providerSettingsConfig = {
  anthropic: {
    title: 'Anthropic',
    desc: 'Configure how OrbitRun collects Anthropic usage data. Changes take effect after daemon restart.',
    fields: [
      { id: 'source', label: 'Data Source', type: 'select', options: [
        { value: 'auto', text: 'Auto (statusline + API fallback)' },
        { value: 'statusline', text: 'Statusline Only (no API calls for Claude Code logins)' },
        { value: 'api', text: 'API Only (no statusline)' },
      ], default: 'auto', hint: 'Applies to the Claude Code logins on this machine. Auto uses Claude Code\'s statusline for live data and polls the API every N cycles for supplementary quotas. Accounts added through ANTHROPIC_TOKEN_* variables or profile files are always polled through the API.' },
      { id: 'api_poll_cycle_interval', label: 'API Poll Cycle Interval', type: 'number', min: 1, max: 100, default: 10, hint: 'Full API poll every N cycles (e.g., 10 = every 10th poll). Only applies in Auto mode.' },
      { id: 'staleness_minutes', label: 'Statusline Staleness (minutes)', type: 'number', min: 1, max: 60, default: 5, hint: 'How old the statusline data can be before falling back to API polling.' },
      { id: 'cc_detection', label: 'Claude Code Detection', type: 'select', options: [
        { value: 'on', text: 'On (skip OAuth refresh when CC is running)' },
        { value: 'off', text: 'Off (always attempt OAuth refresh)' },
      ], default: 'on', hint: 'When enabled, OrbitRun skips OAuth token refresh while Claude Code is running to prevent login disruption.' },
      { id: 'auto_start_5h', label: 'Auto-start five-hour session (Beta)', type: 'select', options: [
        { value: 'off', text: 'Off' },
        { value: 'on', text: 'On' },
      ], default: 'off', noRestart: true, hint: 'Beta: when no five-hour session is running, OrbitRun runs your Claude Code CLI once (claude -p, Haiku) with a one-line prompt so the next window starts counting down right away. Uses your Claude subscription, never API billing, and needs the claude CLI installed and logged in on this machine, on the same account. Each turn counts toward weekly limits like any other tiny message. Works with the auto or API data source, not statusline-only. No daemon restart needed.' },
    ],
  },
  codex: {
    title: 'Codex',
    desc: 'Configure Codex profile discovery and display. Display changes take effect immediately; directory changes require a daemon restart.',
    fields: [
      { id: 'profiles_dir', label: 'Profiles Directory', type: 'text', placeholder: 'Auto-detected (default)', hint: 'Override the auto-detected Codex profiles directory. Leave blank to use the default.' },
      { id: 'display_mode', label: 'Quota Display', type: 'select', options: [
        { value: '', text: 'Use global default' },
        { value: 'usage', text: 'Usage (show utilization %)' },
        { value: 'available', text: 'Available (show remaining %)' },
      ], default: '', noRestart: true, hint: 'Override the global Quota Display setting (Settings → General) for Codex only. Choose "Use global default" to follow the global setting.' },
      { id: 'pace_mode', label: 'Weekly Pace Mode', type: 'select', options: [
        { value: 'calendar', text: 'Calendar (7-day)' },
        { value: '6-day', text: '6-day (Mon-Sat)' },
        { value: '5-day', text: '5-day (Mon-Fri)' },
      ], default: 'calendar', noRestart: true, hint: 'Distributes 100% expected pace across selected work days only. Non-work days show "off day - pace paused".' },
      { id: 'auto_start_5h', label: 'Auto-start 5h window (Beta)', type: 'select', options: [
        { value: 'off', text: 'Off' },
        { value: 'on', text: 'On' },
      ], default: 'off', noRestart: true, hint: 'Beta: when the 5-hour window resets, OrbitRun sends a tiny Codex request to start the window so the fresh limit begins immediately. This consumes a small amount of quota each reset. Applies on the next reset - no daemon restart needed.' },
      { id: 'auto_start_7d', label: 'Auto-start weekly window (Beta)', type: 'select', options: [
        { value: 'off', text: 'Off' },
        { value: 'on', text: 'On' },
      ], default: 'off', noRestart: true, hint: 'Beta: when the weekly (7-day) window resets, OrbitRun sends a tiny Codex request to start the window so you keep the full reserve even if you do not use Codex right away. Consumes a small amount of quota. Applies on the next reset - no daemon restart needed.' },
    ],
  },
  copilot: {
    title: 'Copilot',
    desc: 'Configure GitHub Copilot quota tracking. Changes take effect after daemon restart.',
    fields: [
      { id: 'token', label: 'GitHub PAT', type: 'password', placeholder: 'Not configured', hint: 'GitHub Personal Access Token with the copilot scope. Overrides COPILOT_TOKEN from .env.', sensitive: true },
    ],
  },
  zai: {
    title: 'Z.ai',
    desc: 'Configure Z.ai (ZhipuAI) quota tracking. Changes take effect after daemon restart.',
    fields: [
      { id: 'api_key', label: 'API Key', type: 'password', placeholder: 'Not configured', hint: 'Z.ai API key. Overrides ZAI_API_KEY from .env.', sensitive: true },
      { id: 'region', label: 'Region', type: 'select', options: [
        { value: 'global', text: 'Global (api.z.ai)' },
        { value: 'cn', text: 'China (open.bigmodel.cn)' },
      ], default: 'global', hint: 'Selects the API endpoint. Overrides ZAI_REGION from .env.' },
    ],
  },
  minimax: {
    title: 'MiniMax',
    desc: 'Manage MiniMax accounts and API keys. Add multiple accounts to track separate subscriptions.',
    fields: [],
    hasAccountManagement: true,
  },
  alibaba: {
    title: 'Alibaba Token Plan',
    desc: 'Manage Alibaba Token Plan accounts. Paste login_aliyunid_ticket=... from the Alibaba Cloud Model Studio console (that cookie alone is enough), or a full Cookie header or Netscape cookies.txt. It is your full browser session, so treat it like a password. Cookies expire, so re-paste them when polling reports an expired session.',
    fields: [],
    hasAccountManagement: true,
  },
  openrouter: {
    title: 'OpenRouter',
    desc: 'Configure OpenRouter usage tracking. Changes take effect after daemon restart.',
    fields: [
      { id: 'api_key', label: 'API Key', type: 'password', placeholder: 'Not configured', hint: 'OpenRouter API key. Overrides OPENROUTER_API_KEY from .env.', sensitive: true },
    ],
  },
  synthetic: {
    title: 'Synthetic',
    desc: 'Configure Synthetic quota tracking. Changes take effect after daemon restart.',
    fields: [
      { id: 'api_key', label: 'API Key', type: 'password', placeholder: 'Not configured', hint: 'Synthetic API key (must start with syn_). Overrides SYNTHETIC_API_KEY from .env.', sensitive: true },
    ],
  },
  antigravity: {
    title: 'Antigravity',
    desc: 'Choose where quota data comes from. All Antigravity variants share one Google-account quota, so OrbitRun shows a single card and labels the active source.',
    fields: [
      { id: 'source', label: 'Data Source', type: 'select', options: [
        { value: 'both', text: 'Both (prefer agy CLI, fall back to IDE)' },
        { value: 'cli', text: 'agy CLI only (richer weekly + 5h data)' },
        { value: 'ide', text: 'IDE only (desktop language server)' },
      ], default: 'both', noRestart: true, hint: 'The agy CLI exposes richer weekly + 5-hour quota data but auto-launches a managed agy process. IDE uses the running Antigravity desktop app. Equivalent to ANTIGRAVITY_SOURCE.' },
      { id: 'base_url', label: 'Base URL', type: 'text', placeholder: 'Auto-detected', hint: 'Override the auto-detected Antigravity server URL (e.g. for Docker). Equivalent to ANTIGRAVITY_BASE_URL.' },
      { id: 'csrf_token', label: 'CSRF Token', type: 'password', placeholder: 'Auto-detected', hint: 'Override the CSRF token for the Antigravity server. Equivalent to ANTIGRAVITY_CSRF_TOKEN.', sensitive: true },
    ],
  },
  gemini: {
    title: 'Gemini',
    desc: 'Gemini is auto-detected from your local credentials. Use the telemetry toggle to enable or disable tracking.',
    fields: [],
  },
  mistral: {
    title: 'Mistral', desc: 'Track included API and Vibe allowances plus separate pay-as-you-go charges. Authentication and display changes apply immediately.',
    fields: [
      {id:'enabled',label:'Enable Mistral',type:'select',options:[{value:'true',text:'Enabled'},{value:'false',text:'Disabled'}],default:'false'},
      {id:'auth_mode',label:'Authentication',type:'select',options:[{value:'automatic',text:'Automatic browser import'},{value:'manual',text:'Manual cookies'}],default:'automatic'},
      {id:'browser',label:'Browser',type:'select',options:[{value:'auto',text:'Automatic'},{value:'chrome',text:'Chrome'},{value:'firefox',text:'Firefox'},{value:'safari',text:'Safari (macOS)'},{value:'edge',text:'Edge'}],default:'auto'},
      {id:'browser_profile',label:'Browser profile',type:'text',placeholder:'First working profile',hint:'Profile directory or name. Firefox containers: append ::container=ID. The selected source remains fixed until these settings change.'},
      {id:'auth_cookie',label:'Manual Cookie header',type:'password',placeholder:'Not configured',sensitive:true,hint:'Must contain an ory_session_ cookie. Only sent to Mistral. Overrides MISTRAL_AUTH_COOKIE.'},
      {id:'show_payg',label:'Show pay-as-you-go spend',type:'select',options:[{value:'true',text:'Show'},{value:'false',text:'Hide'}],default:'true',noRestart:true,hint:'Hide the PAYG card and menu bar amount if you only use included allowances. This does not change billing at Mistral.'},
    ]
  },
  opencode: {
    title: 'OpenCode Go',
    desc: 'Configure OpenCode Go quota tracking. OrbitRun reads your plan\'s 5-hour, weekly and monthly meters from the OpenCode console, using a service-account key or your browser session. Changes apply immediately.',
    fields: [
      { id: 'api_key', label: 'Usage API Key', type: 'password', placeholder: 'Not configured', hint: 'OpenCode console service-account key (oc_sk_...) of the account with the Go subscription. Used instead of the session cookie when set. Overrides OPENCODE_GO_API_KEY from .env.', sensitive: true },
      { id: 'workspace_id', label: 'Workspace ID', type: 'text', placeholder: 'wrk_...', hint: 'Session mode: your OpenCode Go workspace ID (wrk_...). Overrides OPENCODE_GO_WORKSPACE_ID from .env.' },
      { id: 'auth_cookie', label: 'Session Cookie', type: 'password', placeholder: 'Not configured', hint: 'Session mode: the __Host-console_session cookie value from opencode.ai (the old auth cookie no longer works). Overrides OPENCODE_GO_AUTH_COOKIE from .env.', sensitive: true },
    ],
  },
  ollama: {
    title: 'Ollama Cloud',
    desc: 'Configure Ollama Cloud included usage tracking. Changes take effect after daemon restart.',
    fields: [
      { id: 'api_key', label: 'API Key', type: 'password', placeholder: 'Not configured', hint: 'Ollama API key from https://ollama.com/settings/keys. Overrides OLLAMA_API_KEY from .env.', sensitive: true },
      { id: 'monthly_limit', label: 'Monthly Limit', type: 'text', placeholder: 'API or environment', hint: 'Optional monthly included-usage limit in USD. Leave empty to use OLLAMA_MONTHLY_LIMIT, or the limit reported by Ollama if unset. Does not apply to session/weekly plans.' },
      { id: 'reset_day', label: 'Reset Day', type: 'text', placeholder: 'API or environment', hint: 'Optional monthly reset day (1-31) at 00:00 UTC. Days beyond the end of a month use its last day. Leave empty to use OLLAMA_RESET_DAY, or the reset reported by Ollama if unset. Does not apply to session/weekly plans.' },
    ],
  },
  muse: {
    title: 'Muse',
    desc: 'Configure Meta Muse coding-plan quota tracking. Auto-detected from `muse login` when no key is set. Changes take effect after daemon restart.',
    fields: [
      { id: 'api_key', label: 'API Key', type: 'password', placeholder: 'Auto-detected', hint: 'Meta API key. Leave empty to use your `muse login` session. Overrides META_API_KEY from .env.', sensitive: true },
      { id: 'model', label: 'Probe Model', type: 'text', placeholder: 'muse-spark-1.3', hint: 'Model used for the usage probe (for example muse-spark-1.3-contributor). Leave empty to use your Muse settings model. Overrides META_MUSE_MODEL.' },
    ],
  },
  zenmux: {
    title: 'Zenmux',
    desc: 'Track subscription limits and personal account model usage with a Zenmux Management API Key. Standard API keys cannot read these endpoints.',
    fields: [
      { id: 'api_key', label: 'Management API Key', type: 'password', placeholder: 'Not configured', hint: 'Overrides ZENMUX_MANAGEMENT_API_KEY. Changes apply immediately.', sensitive: true },
    ],
  },
  commandcode: {
    title: 'Command Code',
    desc: 'Configure Command Code credit and rate-limit tracking. Auto-detected from the Command Code CLI login (or the pi / OMP auth store) when no key is set. Changes take effect after daemon restart.',
    fields: [
      { id: 'api_key', label: 'API Key', type: 'password', placeholder: 'Auto-detected', hint: 'Command Code API key (user_...). Leave empty to use the key saved by the cmd CLI. Overrides COMMAND_CODE_API_KEY from .env.', sensitive: true },
      { id: 'base_url', label: 'Base URL', type: 'text', placeholder: 'https://api.commandcode.ai', hint: 'Override the API base URL for a proxy or a compatible endpoint. Leave empty for the default. Overrides COMMANDCODE_BASE_URL.' },
    ],
  },
};

// isProviderConfigured reports whether the daemon currently treats a
// provider as switched on, from whatever source (settings, .env or a key).
export async function isProviderConfigured(key) {
  try {
    const res = await authFetch(`${API_BASE}/api/providers/status`);
    if (!res.ok) return false;
    const data = await res.json();
    const p = (Array.isArray(data.providers) ? data.providers : []).find(x => x.key === key);
    return !!(p && p.configured);
  } catch (e) {
    return false;
  }
}
