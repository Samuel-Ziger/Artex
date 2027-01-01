# Contributing to NeuroArtex

Thank you for your interest in contributing to NeuroArtex! This document provides guidelines and instructions for contributing.

## Table of Contents

- [Code of Conduct](#code-of-conduct)
- [Getting Started](#getting-started)
- [Development Setup](#development-setup)
- [Project Structure](#project-structure)
- [Making Changes](#making-changes)
- [Pull Requests](#pull-requests)
- [Adding Skills](#adding-skills)
- [Adding C2 Adapters](#adding-c2-adapters)
- [Adding MCP Configs](#adding-mcp-configs)
- [Frontend Development](#frontend-development)
- [Testing](#testing)

## Code of Conduct

- Be respectful and constructive in all interactions
- This is a security research tool — use it responsibly and only on systems you have authorization to test
- Do not submit real credentials, API keys, or sensitive data in pull requests

## Getting Started

1. Fork the repository
2. Clone your fork: `git clone https://github.com/YOUR_USERNAME/NeuroArtex.git`
3. Create a feature branch: `git checkout -b feature/your-feature`
4. Make your changes
5. Push and open a Pull Request

## Development Setup

### Prerequisites

- Go 1.26+
- Node.js 22+
- PostgreSQL 16+
- Python 3.11+ (for tools)

### Backend

```bash
go build ./...
go vet ./...
```

### Frontend

```bash
cd web
npm install
npm run dev  # Development server on port 3000

# With mock data (no backend needed)
NEXT_PUBLIC_MOCK=1 npm run dev
```

### Python Tools

```bash
pip install frida-tools r2pipe playwright adb-shell
```

## Project Structure

| Directory | Language | Purpose |
|-----------|----------|---------|
| `cmd/` | Go | Binary entry points |
| `server/` | Go | HTTP API handlers, native C2 hub, custom arsenal, attack chains |
| `integration/` | Go | Worker capability + C2 tool bridges |
| `adpath/` | Go | AD attack path graph + executable steps |
| `cloudattack/` | Go | Cloud privilege-escalation chains + executable steps |
| `execx/` | Go | Executor interface used by AD/cloud execution |
| `c2/adapters/` | Python | C2 framework adapters (including native beacon) |
| `c2/operations/` | Python | Autonomous C2 operations |
| `tools/` | Python | Tool integrations (Radare2, Frida, etc.) |
| `skills/` | Markdown | Offensive skill definitions |
| `agents_md/` | Markdown | Agent definitions |
| `mcp/configs/` | JSON | MCP tool configurations |
| `web/` | TypeScript | Next.js frontend |

## Making Changes

### Go Code

- Run `go vet ./...` before committing
- Follow standard Go conventions
- New packages should compile independently: `go build ./your-package/...`
- Use `sync.RWMutex` for concurrent data structures

### Python Code

- Follow PEP 8
- Use type hints
- New tool modules go in `tools/your-tool/`
- Each module should be importable: `python3 -c "from tools.your_tool import YourClass"`

### Frontend

- Use shadcn/ui components from `@/components/ui/`
- Use lucide-react for icons
- Pages go in `web/src/app/(main)/your-page/page.tsx`
- Update sidebar in `web/src/navigation/sidebar/sidebar-items.ts`
- Run `npx next build` to verify compilation

## Pull Requests

1. Describe what changed and why
2. Include test results (build output, screenshots for UI changes)
3. Reference any related issues
4. Keep PRs focused — one feature per PR

### PR Checklist

- [ ] Go packages compile (`go build ./...`)
- [ ] Go vet passes (`go vet ./...`)
- [ ] Python modules import cleanly
- [ ] Frontend builds (`npm run build`)
- [ ] No secrets or credentials committed
- [ ] README updated if adding new features

## Adding Skills

Skills are Markdown files in `skills/` with YAML frontmatter:

```markdown
---
name: your-skill-name
description: What this skill does
category: web|ad|mobile|cloud|exploit|recon|redteam|post-exploitation
mitre_techniques:
  - T1234
  - T5678
tools:
  - tool1
  - tool2
platforms:
  - windows
  - linux
---

# Skill Name

## Overview
Description of the skill...

## Steps
1. Step one...
2. Step two...
```

## Adding C2 Adapters

C2 adapters go in `c2/adapters/your_c2.py`:

```python
class YourC2Adapter:
    def __init__(self, config: dict):
        self.config = config

    def connect(self) -> bool: ...
    def disconnect(self) -> None: ...
    def list_sessions(self) -> list: ...
    def execute_command(self, session_id: str, command: str) -> dict: ...
```

## Adding MCP Configs

MCP configs go in `mcp/configs/your-tool-mcp.json`:

```json
{
  "name": "your-tool",
  "description": "What this MCP integration does",
  "tools": [
    {
      "name": "your_tool_action",
      "description": "What this action does",
      "parameters": {
        "type": "object",
        "properties": {
          "target": {"type": "string", "description": "Target"}
        },
        "required": ["target"]
      }
    }
  ]
}
```

Register it in `mcp/configs/index.json`.

## Frontend Development

### Adding a New Page

1. Create `web/src/app/(main)/your-section/page.tsx`
2. Add to sidebar in `web/src/navigation/sidebar/sidebar-items.ts`
3. Use mock data with `NEXT_PUBLIC_MOCK=1`
4. Test with `npx next build`

### Available UI Components

```typescript
import { Button } from "@/components/ui/button"
import { Card, CardHeader, CardTitle, CardContent } from "@/components/ui/card"
import { Badge } from "@/components/ui/badge"
import { Input } from "@/components/ui/input"
import { Tabs, TabsList, TabsTrigger, TabsContent } from "@/components/ui/tabs"
import { Table, TableHeader, TableBody, TableRow, TableHead, TableCell } from "@/components/ui/table"
import { Dialog, DialogContent, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog"
```

## Testing

```bash
# Full verification
go build ./...
go vet ./...
cd web && npm run build
python3 -c "from tools.radare2.client import Radare2Client"
python3 -c "from c2.operations.engine import C2OperationsEngine"
```

## License

By contributing, you agree that your contributions will be licensed under the AGPL-3.0 License.
