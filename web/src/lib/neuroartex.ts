// Types and browser helpers for the NeuroArtex C2 / Custom Arsenal / Attack Chains APIs.

export interface NeuroartexC2Stats {
  ready?: boolean;
  profiles?: number;
  sessions_active?: number;
  sessions_total?: number;
  tasks_queued?: number;
  tasks_total?: number;
  [key: string]: unknown;
}

export interface NeuroartexC2Adapter {
  name: string;
  framework: string;
  url?: string;
  token?: string;
  enabled: boolean;
  mode?: string;
  timeout_seconds?: number;
  state_dir?: string;
  stats?: NeuroartexC2Stats;
}

export interface NeuroartexC2Config {
  default: string;
  adapters: NeuroartexC2Adapter[];
}

export interface NeuroartexC2AdapterInput {
  name: string;
  framework: string;
  url?: string;
  token?: string;
  token_env?: string;
  enabled: boolean;
  mode?: string;
  timeout_seconds?: number;
  verify_tls?: boolean;
  state_dir?: string;
}

export interface NeuroartexTestResult {
  ok: boolean;
  status?: Record<string, unknown>;
  error?: string;
}

export interface NeuroartexC2Session {
  id: string;
  framework?: string;
  profile_id?: string;
  hostname?: string;
  username?: string;
  ip?: string;
  os?: string;
  arch?: string;
  pid?: number;
  integrity?: string;
  status?: string;
  sleep?: string;
  sleep_seconds?: number;
  jitter?: number;
  first_seen?: number;
  last_checkin?: number;
  metadata?: Record<string, unknown>;
}

export interface NeuroartexC2SessionsResponse {
  ok: boolean;
  sessions?: NeuroartexC2Session[];
  error?: string;
}

export interface NeuroartexC2Profile {
  id: string;
  name: string;
  protocol: string;
  host: string;
  port: number;
  beacon_key: string;
  sleep: number;
  jitter: number;
  created_at: number;
  updated_at: number;
}

export interface NeuroartexC2ProfileInput {
  id?: string;
  name: string;
  protocol: string;
  host: string;
  port: number;
  sleep: number;
  jitter: number;
}

export interface NeuroartexNativeTask {
  id: string;
  session_id: string;
  kind: string;
  command?: string;
  remote?: string;
  filename?: string;
  status: string;
  output?: string;
  exit_code?: number | null;
  error?: string;
  created_at: number;
  dispatched_at?: number;
  completed_at?: number;
  has_result?: boolean;
}

export interface NeuroartexActionResult {
  ok: boolean;
  queued?: boolean;
  wait_error?: string;
  task?: NeuroartexNativeTask;
  result?: Record<string, unknown>;
  content_base64?: string;
  filename?: string;
  error?: string;
  output?: string;
  exit_code?: number;
  [key: string]: unknown;
}

export interface NeuroartexGeneratedPayload {
  ok?: boolean;
  filename?: string;
  content?: string;
  profile_id?: string;
  protocol?: string;
  host?: string;
  port?: number;
  sleep?: number;
  jitter?: number;
  error?: string;
  output?: string;
  [key: string]: unknown;
}

export interface NeuroartexTaskDetail {
  task: NeuroartexNativeTask;
  content_base64?: string;
}

export interface NeuroartexArsenalArtifact {
  id: string;
  name: string;
  type: string;
  platform: string;
  arch?: string;
  description?: string;
  tags?: string[];
  mitre?: string[];
  filename: string;
  sha256: string;
  size: number;
  source: string;
  created_at: number;
}

export interface NeuroartexArsenalInput {
  name: string;
  type: string;
  platform: string;
  arch?: string;
  description?: string;
  tags?: string[];
  mitre?: string[];
  filename: string;
  source?: string;
  content_base64: string;
}

export interface NeuroartexChain {
  name: string;
  description: string;
  category: string;
  source?: string;
  triggers?: string;
  chains?: string;
  steps: number;
  dir: string;
}

export const NATIVE_FRAMEWORK_ALIASES = [
  "native",
  "artex",
  "artex-native",
  "artex_native",
  "neuroartex",
  "artex_beacon",
  "beacon",
];

export function isNativeFramework(framework: string | undefined): boolean {
  return NATIVE_FRAMEWORK_ALIASES.includes(String(framework ?? "").toLowerCase());
}

export function formatBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 B";
  const units = ["B", "KiB", "MiB", "GiB"];
  let value = bytes;
  let index = 0;
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024;
    index++;
  }
  return `${value >= 10 || index === 0 ? value.toFixed(0) : value.toFixed(1)} ${units[index]}`;
}

export function formatUnixTime(unix?: number): string {
  if (!unix) return "—";
  try {
    return new Date(unix * 1000).toLocaleString();
  } catch {
    return "—";
  }
}

export function readFileAsBase64(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onerror = () => reject(reader.error ?? new Error("file read failed"));
    reader.onload = () => {
      const result = String(reader.result ?? "");
      const comma = result.indexOf(",");
      resolve(comma >= 0 ? result.slice(comma + 1) : result);
    };
    reader.readAsDataURL(blob);
  });
}

export function base64ToBlob(base64: string, type = "application/octet-stream"): Blob {
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return new Blob([bytes], { type });
}

export function triggerBlobDownload(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

export function downloadBase64(base64: string, filename: string, type = "application/octet-stream") {
  triggerBlobDownload(base64ToBlob(base64, type), filename);
}

export function downloadText(content: string, filename: string, type = "text/plain") {
  triggerBlobDownload(new Blob([content], { type }), filename);
}

export function splitList(value: string): string[] {
  return value
    .split(",")
    .map((part) => part.trim())
    .filter(Boolean);
}
