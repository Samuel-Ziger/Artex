import json, os, time, subprocess, shutil, hashlib, base64, random, string
from typing import Optional, Dict, List, Any


class C2OperationsEngine:
    """Autonomous C2 operations engine - bridges NeuroArtex workers with connected C2 frameworks."""

    def __init__(self, config=None):
        self.config = config or {}
        self.connected_c2 = {}
        self.active_sessions = {}
        self.operation_log = []

    # === C2 Connection Management ===

    def register_c2(self, name: str, adapter_type: str, connection_config: dict) -> dict:
        """Register a C2 framework connection."""
        self.connected_c2[name] = {
            "type": adapter_type,
            "config": connection_config,
            "status": "connected",
            "registered_at": time.time(),
        }
        return {"status": "registered", "name": name, "type": adapter_type}

    def list_c2(self) -> list:
        """List all connected C2 frameworks."""
        return [{"name": k, "type": v["type"], "status": v["status"]} for k, v in self.connected_c2.items()]

    # === Beacon/Implant Generation ===

    def generate_beacon(self, c2_name: str, config: dict) -> dict:
        """Generate a beacon/implant through connected C2."""
        c2 = self.connected_c2.get(c2_name)
        if not c2:
            return {"error": f"C2 '{c2_name}' not connected"}

        result = {
            "c2": c2_name,
            "type": c2["type"],
            "config": config,
            "format": config.get("format", "shellcode"),
            "arch": config.get("arch", "x64"),
            "evasion_level": config.get("evasion_level", 2),
            "generated": True,
        }

        self._log("beacon_generation", c2_name, config)
        return result

    def generate_shellcode(self, payload_type: str = "reverse_https", arch: str = "x64",
                           encoder: str = None, iterations: int = 3,
                           bad_chars: str = "\\x00", evasion: dict = None) -> dict:
        """Generate shellcode with optional encoding and evasion."""
        result = {
            "payload_type": payload_type,
            "arch": arch,
            "encoder": encoder,
            "iterations": iterations,
            "bad_chars": bad_chars,
            "evasion_techniques": evasion or {},
            "status": "generated",
        }
        self._log("shellcode_generation", "local", result)
        return result

    # === Post-Exploitation Operations ===

    def credential_dump(self, session_id: str, techniques: list = None) -> dict:
        """Execute credential dumping through C2 session."""
        default_techniques = [
            "lsass_dump", "sam_dump", "cached_creds", "vault_creds",
            "browser_creds", "wifi_passwords", "ssh_keys"
        ]
        techniques = techniques or default_techniques

        results = {}
        for tech in techniques:
            results[tech] = {
                "technique": tech,
                "status": "queued",
                "requires_elevation": tech in ["lsass_dump", "sam_dump", "dcsync"],
            }

        self._log("credential_dump", session_id, {"techniques": techniques})
        return {"session_id": session_id, "techniques": results}

    def persistence(self, session_id: str, methods: list = None) -> dict:
        """Install persistence mechanisms through C2 session."""
        default_methods = ["registry_run", "scheduled_task", "service"]
        methods = methods or default_methods

        results = {}
        for method in methods:
            results[method] = {
                "method": method,
                "status": "queued",
                "stealth_level": self._stealth_rating(method),
                "survives_reboot": method not in ["com_hijack"],
            }

        self._log("persistence", session_id, {"methods": methods})
        return {"session_id": session_id, "persistence_methods": results}

    def privilege_escalation(self, session_id: str, techniques: list = None) -> dict:
        """Execute privilege escalation through C2 session."""
        default_techniques = [
            "juicy_potato", "sweet_potato", "printspoofer",
            "uac_bypass", "token_impersonation"
        ]
        techniques = techniques or default_techniques

        results = {}
        for tech in techniques:
            results[tech] = {
                "technique": tech,
                "status": "queued",
                "target_priv": "SYSTEM" if "potato" in tech or tech == "printspoofer" else "admin",
                "requires": self._priv_esc_requirements(tech),
            }

        self._log("privilege_escalation", session_id, {"techniques": techniques})
        return {"session_id": session_id, "techniques": results}

    def lateral_movement(self, session_id: str, target: str, methods: list = None) -> dict:
        """Execute lateral movement through C2 session."""
        default_methods = ["psexec", "wmiexec", "pass_the_hash"]
        methods = methods or default_methods

        results = {}
        for method in methods:
            results[method] = {
                "method": method,
                "target": target,
                "status": "queued",
                "opsec_rating": self._opsec_rating(method),
            }

        self._log("lateral_movement", session_id, {"target": target, "methods": methods})
        return {"session_id": session_id, "target": target, "methods": results}

    def execute_technique(self, session_id: str, technique: str, params: dict = None) -> dict:
        """Execute any MITRE ATT&CK technique through C2 session."""
        technique_map = {
            "T1003": {"name": "OS Credential Dumping", "action": "credential_dump"},
            "T1003.001": {"name": "LSASS Memory", "action": "lsass_dump"},
            "T1003.002": {"name": "SAM", "action": "sam_dump"},
            "T1003.006": {"name": "DCSync", "action": "dcsync"},
            "T1053.005": {"name": "Scheduled Task", "action": "scheduled_task"},
            "T1543.003": {"name": "Windows Service", "action": "service_persist"},
            "T1548.002": {"name": "UAC Bypass", "action": "uac_bypass"},
            "T1055": {"name": "Process Injection", "action": "process_inject"},
            "T1059.001": {"name": "PowerShell", "action": "powershell_exec"},
            "T1021.002": {"name": "SMB/Windows Admin Shares", "action": "smb_lateral"},
            "T1021.006": {"name": "Windows Remote Management", "action": "winrm_lateral"},
            "T1558.003": {"name": "Kerberoasting", "action": "kerberoast"},
            "T1558.004": {"name": "AS-REP Roasting", "action": "asreproast"},
            "T1134": {"name": "Access Token Manipulation", "action": "token_theft"},
            "T1087": {"name": "Account Discovery", "action": "account_enum"},
            "T1082": {"name": "System Information Discovery", "action": "sysinfo"},
            "T1016": {"name": "System Network Configuration", "action": "netinfo"},
            "T1049": {"name": "System Network Connections", "action": "netstat"},
            "T1057": {"name": "Process Discovery", "action": "process_list"},
            "T1083": {"name": "File and Directory Discovery", "action": "file_search"},
            "T1046": {"name": "Network Service Discovery", "action": "port_scan"},
            "T1570": {"name": "Lateral Tool Transfer", "action": "file_transfer"},
            "T1071.001": {"name": "Web Protocols C2", "action": "http_c2"},
            "T1071.004": {"name": "DNS C2", "action": "dns_c2"},
            "T1041": {"name": "Exfiltration Over C2 Channel", "action": "exfil_c2"},
        }

        info = technique_map.get(technique, {"name": technique, "action": "generic"})
        result = {
            "session_id": session_id,
            "technique": technique,
            "name": info["name"],
            "action": info["action"],
            "params": params or {},
            "status": "queued",
        }

        self._log("technique_execution", session_id, result)
        return result

    # === Evasion & Artifact Generation ===

    def generate_artifact(self, artifact_type: str, config: dict = None) -> dict:
        """Generate evasion artifacts."""
        config = config or {}
        artifacts = {
            "loader": {
                "description": "Shellcode loader with configurable injection technique",
                "techniques": ["CreateRemoteThread", "NtMapViewOfSection", "QueueUserAPC",
                               "EarlyBird", "ThreadHijack", "Fibers", "Callbacks"],
                "languages": ["c", "csharp", "rust", "go", "nim"],
            },
            "dropper": {
                "description": "Payload dropper with staged download and execution",
                "techniques": ["http_download", "dns_download", "smb_fetch", "certutil", "bitsadmin"],
                "languages": ["powershell", "vbscript", "hta", "js"],
            },
            "amsi_bypass": {
                "description": "AMSI bypass for PowerShell/dotnet execution",
                "techniques": ["patch_amsi_dll", "reflection", "hardware_bp", "clr_hook"],
                "languages": ["powershell", "csharp"],
            },
            "etw_bypass": {
                "description": "ETW bypass to avoid telemetry",
                "techniques": ["patch_ntdll", "syscall_direct", "unhook"],
                "languages": ["c", "csharp"],
            },
            "unhooker": {
                "description": "Unhook EDR/AV hooks from ntdll",
                "techniques": ["fresh_copy", "syscall_direct", "heaven_gate"],
                "languages": ["c", "csharp", "rust"],
            },
            "syscall_stub": {
                "description": "Direct/indirect syscall stubs",
                "techniques": ["direct_syscall", "indirect_syscall", "hell_gate", "halo_gate", "tartarus_gate"],
                "languages": ["c", "asm", "rust"],
            },
            "shellcode_runner": {
                "description": "Memory-only shellcode execution",
                "techniques": ["VirtualAlloc", "HeapAlloc", "MapViewOfFile", "fiber", "threadpool"],
                "languages": ["c", "csharp", "go", "rust", "nim", "python"],
            },
        }

        info = artifacts.get(artifact_type, {"description": artifact_type, "techniques": [], "languages": []})
        result = {
            "type": artifact_type,
            "info": info,
            "config": config,
            "technique": config.get("technique", info["techniques"][0] if info["techniques"] else "default"),
            "language": config.get("language", info["languages"][0] if info["languages"] else "c"),
            "status": "ready",
        }

        self._log("artifact_generation", "local", result)
        return result

    # === Autonomous Operation Workflow ===

    def plan_operation(self, target: str, scope: dict, objectives: list = None) -> dict:
        """Plan a full autonomous red team operation."""
        default_objectives = ["credential_access", "privilege_escalation", "lateral_movement", "persistence"]
        objectives = objectives or default_objectives

        operation = {
            "id": hashlib.md5(f"{target}{time.time()}".encode()).hexdigest()[:12],
            "target": target,
            "scope": scope,
            "objectives": objectives,
            "status": "planned",
            "phases": [
                {
                    "phase": 1,
                    "name": "initial_access",
                    "workers": ["recon", "web_exploit", "phishing"],
                    "description": "Gain initial foothold through vulnerability exploitation or social engineering",
                    "tasks": [
                        {"task": "external_recon", "worker": "recon", "tools": ["nmap", "nuclei", "http_toolkit"]},
                        {"task": "vulnerability_scan", "worker": "web_exploit", "tools": ["nuclei", "sqlmap"]},
                        {"task": "exploit_delivery", "worker": "exploit", "tools": ["metasploit", "c2_beacon"]},
                    ],
                },
                {
                    "phase": 2,
                    "name": "establish_c2",
                    "workers": ["c2", "evasion"],
                    "description": "Deploy C2 implant with evasion, establish persistent callback",
                    "tasks": [
                        {"task": "generate_beacon", "worker": "c2", "tools": ["c2_framework"]},
                        {"task": "evasion_wrapper", "worker": "evasion", "tools": ["artifact_generator"]},
                        {"task": "deploy_implant", "worker": "c2", "tools": ["c2_framework"]},
                    ],
                },
                {
                    "phase": 3,
                    "name": "discovery",
                    "workers": ["recon", "ad_attack"],
                    "description": "Internal network and AD enumeration",
                    "tasks": [
                        {"task": "internal_recon", "worker": "recon", "tools": ["nmap", "bloodhound"]},
                        {"task": "ad_enumeration", "worker": "ad_attack", "tools": ["bloodhound", "ldap"]},
                        {"task": "service_discovery", "worker": "recon", "tools": ["nmap"]},
                    ],
                },
                {
                    "phase": 4,
                    "name": "credential_access",
                    "workers": ["exploit", "ad_attack"],
                    "description": "Harvest credentials through various techniques",
                    "tasks": [
                        {"task": "credential_dump", "worker": "exploit", "tools": ["mimikatz", "lsass"]},
                        {"task": "kerberoast", "worker": "ad_attack", "tools": ["rubeus", "impacket"]},
                        {"task": "password_spray", "worker": "ad_attack", "tools": ["crackmapexec"]},
                    ],
                },
                {
                    "phase": 5,
                    "name": "lateral_movement",
                    "workers": ["pivot", "ad_attack"],
                    "description": "Move laterally to high-value targets",
                    "tasks": [
                        {"task": "lateral_move", "worker": "pivot", "tools": ["psexec", "wmiexec", "pth"]},
                        {"task": "pivot_setup", "worker": "pivot", "tools": ["c2_pivot"]},
                        {"task": "target_access", "worker": "exploit", "tools": ["c2_session"]},
                    ],
                },
                {
                    "phase": 6,
                    "name": "privilege_escalation",
                    "workers": ["exploit"],
                    "description": "Escalate to SYSTEM/Domain Admin",
                    "tasks": [
                        {"task": "local_privesc", "worker": "exploit", "tools": ["potato", "printspoofer", "uac"]},
                        {"task": "domain_privesc", "worker": "ad_attack", "tools": ["dcsync", "delegation"]},
                    ],
                },
                {
                    "phase": 7,
                    "name": "objectives",
                    "workers": ["exploit", "persistence"],
                    "description": "Achieve objectives: data access, persistence, domain dominance",
                    "tasks": [
                        {"task": "data_access", "worker": "exploit", "tools": ["file_search", "db_access"]},
                        {"task": "persistence_install", "worker": "persistence", "tools": ["golden_ticket", "skeleton_key"]},
                        {"task": "evidence_collection", "worker": "general", "tools": ["screenshot", "keylog"]},
                    ],
                },
            ],
            "created_at": time.time(),
        }

        self._log("operation_plan", target, operation)
        return operation

    # === Tool Installation (Docker Runtime) ===

    def install_tool(self, tool_name: str) -> dict:
        """Install a tool at runtime in the Docker container."""
        tool_installers = {
            "nmap": "apt-get install -y nmap",
            "masscan": "apt-get install -y masscan",
            "sqlmap": "pip3 install sqlmap",
            "nuclei": "go install -v github.com/projectdiscovery/nuclei/v3/cmd/nuclei@latest",
            "ffuf": "go install -v github.com/ffuf/ffuf/v2@latest",
            "gobuster": "go install -v github.com/OJ/gobuster/v3@latest",
            "subfinder": "go install -v github.com/projectdiscovery/subfinder/v2/cmd/subfinder@latest",
            "httpx": "go install -v github.com/projectdiscovery/httpx/cmd/httpx@latest",
            "amass": "go install -v github.com/owasp-amass/amass/v4/...@master",
            "hydra": "apt-get install -y hydra",
            "john": "apt-get install -y john",
            "hashcat": "apt-get install -y hashcat",
            "radare2": "apt-get install -y radare2",
            "frida": "pip3 install frida-tools",
            "objection": "pip3 install objection",
            "impacket": "pip3 install impacket",
            "crackmapexec": "pip3 install crackmapexec",
            "responder": "pip3 install Responder",
            "bloodhound": "pip3 install bloodhound",
            "certipy": "pip3 install certipy-ad",
            "playwright": "pip3 install playwright && python3 -m playwright install chromium",
            "wfuzz": "pip3 install wfuzz",
            "nikto": "apt-get install -y nikto",
            "dirb": "apt-get install -y dirb",
            "netcat": "apt-get install -y netcat-openbsd",
            "socat": "apt-get install -y socat",
            "tcpdump": "apt-get install -y tcpdump",
            "wireshark": "apt-get install -y tshark",
            "adb": "apt-get install -y android-tools-adb",
            "apktool": "apt-get install -y apktool",
        }

        if tool_name not in tool_installers:
            return {"error": f"Unknown tool: {tool_name}", "available": list(tool_installers.keys())}

        check_cmd = f"which {tool_name} 2>/dev/null || command -v {tool_name} 2>/dev/null"
        try:
            check = subprocess.run(check_cmd, shell=True, capture_output=True, text=True, timeout=5)
            if check.returncode == 0 and check.stdout.strip():
                return {"tool": tool_name, "status": "already_installed", "path": check.stdout.strip()}
        except Exception:
            pass

        install_cmd = tool_installers[tool_name]
        try:
            result = subprocess.run(
                install_cmd, shell=True, capture_output=True, text=True, timeout=300
            )
            if result.returncode == 0:
                return {"tool": tool_name, "status": "installed", "command": install_cmd}
            else:
                return {"tool": tool_name, "status": "failed", "error": result.stderr[:500]}
        except subprocess.TimeoutExpired:
            return {"tool": tool_name, "status": "timeout"}
        except Exception as e:
            return {"tool": tool_name, "status": "error", "error": str(e)}

    def check_tools(self, tools: list = None) -> dict:
        """Check which tools are installed and which need installation."""
        default_tools = [
            "nmap", "masscan", "sqlmap", "nuclei", "ffuf", "hydra",
            "radare2", "frida", "impacket", "crackmapexec", "bloodhound",
            "adb", "playwright", "netcat", "socat", "tcpdump"
        ]
        tools = tools or default_tools

        installed = []
        missing = []
        for tool in tools:
            # shutil.which: Python puro, sem shell — elimina a injecao de comando
            # (o antigo `which {tool}` com shell=True interpolava input nao validado).
            path = shutil.which(str(tool))
            if path:
                installed.append({"tool": tool, "path": path})
            else:
                missing.append(tool)

        return {"installed": installed, "missing": missing, "total": len(tools)}

    def install_missing(self) -> dict:
        """Install all missing tools."""
        check = self.check_tools()
        results = []
        for tool in check["missing"]:
            result = self.install_tool(tool)
            results.append(result)
        return {"installed": results, "total_missing": len(check["missing"])}

    # === Worker Task Mapping ===

    def get_worker_capabilities(self) -> dict:
        """Map worker types to their C2 capabilities."""
        return {
            "recon": {
                "c2_actions": ["port_scan", "service_enum", "ad_enum", "network_map"],
                "tools": ["nmap", "masscan", "bloodhound", "ldapsearch"],
                "mitre": ["T1046", "T1087", "T1082", "T1016"],
            },
            "exploit": {
                "c2_actions": ["exploit_run", "shellcode_inject", "credential_dump", "privesc"],
                "tools": ["metasploit", "mimikatz", "rubeus", "certutil"],
                "mitre": ["T1003", "T1055", "T1548", "T1068"],
            },
            "c2": {
                "c2_actions": ["beacon_generate", "listener_create", "session_manage", "pivot_create"],
                "tools": ["cobalt_strike", "sliver", "havoc", "mythic"],
                "mitre": ["T1071", "T1572", "T1090"],
            },
            "evasion": {
                "c2_actions": ["artifact_generate", "amsi_bypass", "etw_patch", "unhook"],
                "tools": ["artifact_generator", "syscall_generator", "packer"],
                "mitre": ["T1027", "T1562", "T1140"],
            },
            "ad_attack": {
                "c2_actions": ["kerberoast", "asreproast", "dcsync", "golden_ticket", "relay"],
                "tools": ["rubeus", "impacket", "crackmapexec", "certipy"],
                "mitre": ["T1558", "T1003.006", "T1134"],
            },
            "pivot": {
                "c2_actions": ["psexec", "wmiexec", "ssh_lateral", "port_forward", "socks_proxy"],
                "tools": ["impacket", "chisel", "ligolo", "ssh"],
                "mitre": ["T1021", "T1570", "T1090"],
            },
            "persistence": {
                "c2_actions": ["registry_persist", "service_persist", "scheduled_task", "golden_ticket"],
                "tools": ["sc", "schtasks", "reg", "mimikatz"],
                "mitre": ["T1053", "T1543", "T1547", "T1556"],
            },
            "mobile": {
                "c2_actions": ["adb_shell", "frida_hook", "app_install", "ssl_bypass"],
                "tools": ["adb", "frida", "objection", "apktool"],
                "mitre": ["T1398", "T1407", "T1417"],
            },
            "web_exploit": {
                "c2_actions": ["sqli", "xss", "ssrf", "rce", "file_upload"],
                "tools": ["sqlmap", "nuclei", "http_toolkit", "playwright"],
                "mitre": ["T1190", "T1059"],
            },
            "cloud": {
                "c2_actions": ["iam_enum", "bucket_access", "metadata_ssrf", "lambda_inject"],
                "tools": ["aws_cli", "az_cli", "gcloud"],
                "mitre": ["T1580", "T1530", "T1078.004"],
            },
        }

    # === Helper Methods ===

    def _stealth_rating(self, method: str) -> str:
        high_stealth = ["dll_hijack", "com_hijack", "wmi_subscription", "shadow_credentials"]
        medium_stealth = ["scheduled_task", "registry_run", "appinit_dll"]
        if method in high_stealth:
            return "high"
        if method in medium_stealth:
            return "medium"
        return "low"

    def _opsec_rating(self, method: str) -> str:
        noisy = ["psexec", "rdp"]
        medium = ["wmiexec", "smbexec", "atexec"]
        quiet = ["pass_the_hash", "pass_the_ticket", "winrm", "ssh", "dcomexec"]
        if method in quiet:
            return "quiet"
        if method in medium:
            return "medium"
        if method in noisy:
            return "noisy"
        return "medium"

    def _priv_esc_requirements(self, tech: str) -> str:
        reqs = {
            "juicy_potato": "SeImpersonatePrivilege (service account)",
            "sweet_potato": "SeImpersonatePrivilege",
            "printspoofer": "SeImpersonatePrivilege",
            "god_potato": "SeImpersonatePrivilege",
            "efspotato": "Any user (uses EfsRpc)",
            "rogue_potato": "SeImpersonatePrivilege + network",
            "uac_bypass": "Local admin (medium integrity)",
            "token_impersonation": "SeImpersonatePrivilege",
        }
        return reqs.get(tech, "varies")

    def _log(self, action: str, target: str, details: dict):
        self.operation_log.append({
            "action": action,
            "target": target,
            "details": details,
            "timestamp": time.time(),
        })
