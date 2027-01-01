import {
  Activity,
  Ban,
  BellRing,
  Bot,
  Brain,
  Bug,
  ClipboardList,
  Cpu,
  Crosshair,
  FolderOpen,
  FolderSync,
  Gauge,
  Globe,
  HardDrive,
  LayoutDashboard,
  type LucideIcon,
  MessageSquare,
  Monitor,
  Network,
  Package,
  Plug,
  Radio,
  ScrollText,
  Send,
  Server,
  Settings2,
  ShieldAlert,
  Smartphone,
  Sparkles,
  Target,
  Terminal,
  Users,
  Webhook,
  Workflow,
  Wrench,
} from "lucide-react";

import { t } from "@/i18n";

export type NavBadge = "new" | "soon";

export interface NavSubItem {
  id: string;
  title: string;
  url: string;
  icon?: LucideIcon;
  badge?: NavBadge;
  disabled?: boolean;
  newTab?: boolean;
}

interface NavItemBase {
  id: string;
  title: string;
  icon?: LucideIcon;
  badge?: NavBadge;
  disabled?: boolean;
  newTab?: boolean;
}

export interface NavMainLinkItem extends NavItemBase {
  url: string;
  subItems?: never;
}

export interface NavMainParentItem extends NavItemBase {
  subItems: NavSubItem[];
}

export type NavMainItem = NavMainLinkItem | NavMainParentItem;

export interface NavGroup {
  id: number;
  label?: string;
  items: NavMainItem[];
}

export const sidebarItems: NavGroup[] = [
  {
    id: 1,
    label: t("Overview"),
    items: [
      { id: "dashboard", title: t("Dashboard"), url: "/dashboard", icon: LayoutDashboard },
      { id: "chat", title: t("Chat"), url: "/chat", icon: MessageSquare },
    ],
  },
  {
    id: 2,
    label: t("Engagements"),
    items: [
      { id: "tasks", title: t("Tasks"), url: "/function/tasks", icon: Target },
      { id: "findings", title: t("Findings"), url: "/function/findings", icon: Bug },
      { id: "assets", title: t("Assets"), url: "/function/assets", icon: Network },
      { id: "sync", title: t("Asset Sync"), url: "/function/sync", icon: FolderSync },
      { id: "workspace", title: t("Workspace"), url: "/function/workspace", icon: FolderOpen },
    ],
  },
  {
    id: 3,
    label: t("Evidence"),
    items: [
      { id: "traffic", title: t("Traffic"), url: "/function/traffic", icon: Activity },
      { id: "browser", title: t("Browser"), url: "/function/browser", icon: Globe },
      { id: "browser-pentest", title: t("Browser Pentest"), url: "/tools/browser", icon: Monitor },
      { id: "commands", title: t("Tool Execution"), url: "/function/commands", icon: Terminal },
      { id: "llm-records", title: t("LLM Recording"), url: "/function/llm-records", icon: Radio },
    ],
  },
  {
    id: 4,
    label: t("Red Team"),
    items: [
      { id: "c2-hub", title: t("C2 Hub"), url: "/redteam/c2", icon: Crosshair },
      { id: "c2-sessions", title: t("C2 Sessions"), url: "/redteam/c2/sessions", icon: Terminal },
      { id: "custom-arsenal", title: t("Custom Arsenal"), url: "/arsenal/custom", icon: Package },
      { id: "attack-chains", title: t("Attack Chains"), url: "/redteam/chains", icon: Workflow },
    ],
  },
  {
    id: 5,
    label: t("Mobile Pentest"),
    items: [
      { id: "mobsf", title: t("MobSF"), url: "/mobile/mobsf", icon: Smartphone },
      { id: "emulators", title: t("Emulators"), url: "/mobile/emulators", icon: HardDrive },
      { id: "frida", title: t("Frida Hooks"), url: "/mobile/frida", icon: Webhook },
      { id: "binary-analysis", title: t("Binary Analysis"), url: "/mobile/binary", icon: Cpu },
    ],
  },
  {
    id: 6,
    label: t("AI & Tools"),
    items: [
      { id: "llm", title: t("LLM"), url: "/system/llm", icon: Brain },
      { id: "agents", title: t("Agent"), url: "/system/agents", icon: Bot },
      { id: "skills", title: t("Skill"), url: "/system/skills", icon: Sparkles },
      { id: "tools", title: t("Tools"), url: "/system/tools", icon: Wrench },
      { id: "mcp", title: t("MCP"), url: "/system/mcp", icon: Plug },
    ],
  },
  {
    id: 8,
    label: t("Workers"),
    items: [
      { id: "worker-pool", title: t("Worker Pool"), url: "/workers/pool", icon: Server },
      { id: "worker-queue", title: t("Job Queue"), url: "/workers/queue", icon: Gauge },
      { id: "subscriptions", title: t("Subscriptions"), url: "/workers/subscriptions", icon: Users },
    ],
  },
  {
    id: 9,
    label: t("Guardrails"),
    items: [
      { id: "intercept", title: t("Interception Rules"), url: "/system/intercept", icon: ShieldAlert },
      { id: "asset-intercept", title: t("Asset Interception"), url: "/system/intercept/assets", icon: Ban },
      { id: "approvals", title: t("Approval Records"), url: "/system/intercept/approvals", icon: ClipboardList },
    ],
  },
  {
    id: 10,
    label: t("Administration"),
    items: [
      { id: "notify", title: t("Notifications"), url: "/system/notify", icon: BellRing },
      { id: "chat-bridge", title: t("Chat bot"), url: "/system/chat-bridge", icon: Send },
      { id: "logs", title: t("Logs"), url: "/system/logs", icon: ScrollText },
      { id: "settings", title: t("System Settings"), url: "/system/settings", icon: Settings2 },
    ],
  },
];
