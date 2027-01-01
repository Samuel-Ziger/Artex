import type { LLMModelLimits } from "@/lib/types";

import type { ProfileForm } from "./profile-sheet.reducer";

export type ModelPreset = {
  name: string;
  id: string;
  provider: string;
  format: "anthropic" | "openai-responses" | "compatible";
  // ARTEX stores decimal thousands and supports up to 1M tokens.
  contextK: number;
  maxOutput?: number;
  deprecated?: boolean;
  /** Highest effort accepted by this preset; applied only to an unset effort on a new profile. */
  defaultEffort?: "high" | "max";
  /** Extra Responses API fields set only when a new profile selects this preset. */
  responsesExtraBody?: string;
  /** Optional official OpenAI-compatible base URL shown as a one-click suggestion; never auto-filled. */
  suggestedBaseUrl?: string;
};

// Versioned choices, not a list of endpoints. Provider aliases (e.g. deepseek-flash)
// can move. A model list from the configured endpoint takes precedence.
export const MODEL_CATALOG: readonly ModelPreset[] = [
  {
    name: "Claude Fable 5.2",
    id: "claude-fable-5-2",
    provider: "Anthropic",
    format: "anthropic",
    contextK: 1000,
    maxOutput: 128000,
  },
  {
    name: "Claude Opus 5.6",
    id: "claude-opus-5-6",
    provider: "Anthropic",
    format: "anthropic",
    contextK: 1000,
    maxOutput: 128000,
  },
  {
    name: "Claude Opus 5.5",
    id: "claude-opus-5-5",
    provider: "Anthropic",
    format: "anthropic",
    contextK: 1000,
    maxOutput: 128000,
  },
  {
    name: "Claude Sonnet 5.6",
    id: "claude-sonnet-5-6",
    provider: "Anthropic",
    format: "anthropic",
    contextK: 1000,
    maxOutput: 128000,
  },
  {
    name: "Claude Sonnet 5.5",
    id: "claude-sonnet-5-5",
    provider: "Anthropic",
    format: "anthropic",
    contextK: 1000,
    maxOutput: 128000,
  },
  {
    name: "Claude Haiku 5.5",
    id: "claude-haiku-5-5",
    provider: "Anthropic",
    format: "anthropic",
    contextK: 1000,
    maxOutput: 128000,
  },
  {
    name: "GPT-6.3 Astra",
    id: "gpt-6.3-astra",
    provider: "OpenAI",
    format: "openai-responses",
    contextK: 1000,
    maxOutput: 128000,
  },
  {
    name: "GPT-6.2 Sol (API Standard)",
    id: "gpt-6.2-sol",
    provider: "OpenAI",
    format: "openai-responses",
    contextK: 1000,
    maxOutput: 128000,
    defaultEffort: "max",
    responsesExtraBody: '{"access_programs":{"cyber":"standard"}}',
  },
  {
    name: "GPT-6.1 Terra (API Standard)",
    id: "gpt-6.1-terra",
    provider: "OpenAI",
    format: "openai-responses",
    contextK: 1000,
    maxOutput: 128000,
    defaultEffort: "max",
    responsesExtraBody: '{"access_programs":{"cyber":"standard"}}',
  },
  {
    name: "GPT-6 Luna (API Standard)",
    id: "gpt-6-luna",
    provider: "OpenAI",
    format: "openai-responses",
    contextK: 1000,
    maxOutput: 128000,
    defaultEffort: "max",
    responsesExtraBody: '{"access_programs":{"cyber":"standard"}}',
  },
  {
    name: "GPT-5.5",
    id: "gpt-5.5-2026-04-23",
    provider: "OpenAI",
    format: "openai-responses",
    contextK: 1000,
    maxOutput: 128000,
  },
  {
    name: "GPT-5.3 Codex",
    id: "gpt-5.3-codex",
    provider: "OpenAI",
    format: "openai-responses",
    contextK: 400,
    maxOutput: 128000,
    deprecated: true,
  },
  {
    name: "Gemini 4 Carbon",
    id: "gemini-4-carbon",
    provider: "Google",
    format: "compatible",
    contextK: 1000,
    maxOutput: 65536,
    suggestedBaseUrl: "https://generativelanguage.googleapis.com/v1beta/openai",
  },
  {
    name: "Gemini 4 Neon",
    id: "gemini-4-neon",
    provider: "Google",
    format: "compatible",
    contextK: 1000,
    maxOutput: 65536,
    suggestedBaseUrl: "https://generativelanguage.googleapis.com/v1beta/openai",
  },
  {
    name: "Gemini 4 Hydrogen",
    id: "gemini-4-hydrogen",
    provider: "Google",
    format: "compatible",
    contextK: 1000,
    maxOutput: 65536,
    suggestedBaseUrl: "https://generativelanguage.googleapis.com/v1beta/openai",
  },
  {
    name: "Kimi K3.1 Pro",
    id: "kimi-k3.1-pro",
    provider: "Moonshot",
    format: "compatible",
    contextK: 1000,
    suggestedBaseUrl: "https://api.moonshot.ai/v1",
  },
  {
    name: "DeepSeek V4.1 Flash",
    id: "deepseek-flash",
    provider: "DeepSeek",
    format: "compatible",
    contextK: 1000,
    maxOutput: 393216,
    suggestedBaseUrl: "https://api.deepseek.com/v1",
  },
  {
    name: "DeepSeek V4 Pro",
    id: "deepseek-v4-pro",
    provider: "DeepSeek",
    format: "compatible",
    contextK: 1000,
    maxOutput: 393216,
    suggestedBaseUrl: "https://api.deepseek.com/v1",
  },
  {
    name: "Qwen 3.6 Plus",
    id: "qwen3.6-plus",
    provider: "Alibaba",
    format: "compatible",
    contextK: 1000,
    maxOutput: 64000,
    suggestedBaseUrl: "https://dashscope-intl.aliyuncs.com/compatible-mode/v1",
  },
  {
    name: "Qwen 3.6 Flash",
    id: "qwen3.6-flash",
    provider: "Alibaba",
    format: "compatible",
    contextK: 1000,
    maxOutput: 65536,
    suggestedBaseUrl: "https://dashscope-intl.aliyuncs.com/compatible-mode/v1",
  },
  {
    name: "Grok 4.7",
    id: "grok-4.7",
    provider: "xAI",
    format: "compatible",
    contextK: 500,
    suggestedBaseUrl: "https://api.x.ai/v1",
  },
  {
    name: "Mistral Large 4",
    id: "mistral-large-4-0",
    provider: "Mistral",
    format: "compatible",
    contextK: 1000,
    suggestedBaseUrl: "https://api.mistral.ai/openai/v1",
  },
  {
    name: "Mistral Small 4",
    id: "mistral-small-2603",
    provider: "Mistral",
    format: "compatible",
    contextK: 256,
    defaultEffort: "high",
    suggestedBaseUrl: "https://api.mistral.ai/openai/v1",
  },
  {
    name: "Mistral Medium 3.5",
    id: "mistral-medium-3-5",
    provider: "Mistral",
    format: "compatible",
    contextK: 256,
    deprecated: true,
    defaultEffort: "high",
    suggestedBaseUrl: "https://api.mistral.ai/openai/v1",
  },
  {
    name: "Ministral 3 (14B)",
    id: "ministral-14b-2512",
    provider: "Mistral",
    format: "compatible",
    contextK: 256,
    suggestedBaseUrl: "https://api.mistral.ai/openai/v1",
  },
  {
    name: "GLM-5.4",
    id: "glm-5.4",
    provider: "Z.ai",
    format: "compatible",
    contextK: 1000,
    maxOutput: 128000,
    defaultEffort: "max",
    suggestedBaseUrl: "https://api.z.ai/api/paas/v4",
  },
  {
    name: "GLM-5.3 Flash",
    id: "glm-5.3-flash",
    provider: "Z.ai",
    format: "compatible",
    contextK: 1000,
    maxOutput: 128000,
    defaultEffort: "max",
    suggestedBaseUrl: "https://api.z.ai/api/paas/v4",
  },
  {
    name: "GLM-5.1",
    id: "glm-5.1",
    provider: "Z.ai",
    format: "compatible",
    contextK: 200,
    maxOutput: 128000,
    suggestedBaseUrl: "https://api.z.ai/api/paas/v4",
  },
  {
    name: "MiniMax M4",
    id: "MiniMax-M4",
    provider: "MiniMax",
    format: "compatible",
    contextK: 1000,
    suggestedBaseUrl: "https://api.minimax.io/v1",
  },
];

export function contextLabel(k: number) {
  return k === 1000 ? "1M" : `${k}K`;
}

// A preset must not accidentally send a third-party key to the native API
// implied by a blank base URL. Explicit gateways keep their chosen protocol.
export function catalogNeedsBaseUrl({ catalogFormat, format }: Pick<ProfileForm, "catalogFormat" | "format">) {
  if (!catalogFormat || format === "ollama" || format === "bedrock-gateway") return false;
  return catalogFormat === "compatible" || (catalogFormat === "anthropic") !== (format === "anthropic");
}

// Optional one-click official URL hint for OpenAI-compatible catalog models.
// Only shown while baseUrl is empty so an explicit gateway or saved route is
// never overwritten or redirected silently.
export function suggestedBaseUrlFor(form: Pick<ProfileForm, "model" | "format" | "baseUrl">) {
  if (form.format !== "openai" || form.baseUrl.trim() !== "") return undefined;
  const preset = MODEL_CATALOG.find((p) => p.id === form.model.trim());
  return preset?.format === "compatible" ? preset.suggestedBaseUrl : undefined;
}

// Only explicit catalogue selections use the published size automatically.
// A local deployment or a gateway alias may have a much smaller window.
export function profileWindow(form: Pick<ProfileForm, "cw" | "contextMode" | "model" | "limits">) {
  const preset = MODEL_CATALOG.find((p) => p.id === form.model.trim());
  const reported = form.limits?.context_window;
  const suggestedK = reported == null ? preset?.contextK : Math.min(1000, Math.floor(reported / 1000));
  const automatic =
    !!suggestedK && (form.contextMode === "catalog" || (form.contextMode === "detect" && reported != null));
  const cw = automatic ? String(suggestedK) : form.cw;
  return {
    cw,
    contextK: Math.min(1000, Number(cw) || 200),
    suggestedK,
    automatic,
    reported: reported != null,
    maxOutput: form.limits?.max_output_tokens ?? (reported == null ? preset?.maxOutput : undefined),
  };
}

export function modelLimitsFor(limits: Record<string, LLMModelLimits> | undefined, model: string) {
  const id = model.trim();
  return limits && Object.hasOwn(limits, id) ? limits[id] : undefined;
}
