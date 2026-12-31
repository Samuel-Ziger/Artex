import unittest

from c2.operations.engine import C2OperationsEngine


class FakeAdapter:
    name = "fake"

    def __init__(self):
        self.calls = []

    def perform(self, action, **kwargs):
        self.calls.append((action, kwargs))
        if action == "upload":
            return {"ok": True, "c2": self.name, "action": action, "result": kwargs}
        return {"ok": True, "c2": self.name, "action": action, "result": {"stdout": kwargs["command"]}}


class C2EngineTest(unittest.TestCase):
    def setUp(self):
        self.adapter = FakeAdapter()
        self.engine = C2OperationsEngine(c2_config_path="/nonexistent")
        self.engine._get_adapter = lambda c2_name=None: self.adapter

    def test_execute_technique_runs_real_adapter_command(self):
        result = self.engine.execute_technique("sess-1", "T1082", params={"os": "linux"})
        self.assertEqual(result["status"], "completed")
        self.assertEqual(result["command"], "uname -a")
        self.assertEqual(result["c2"], "fake")
        self.assertEqual(self.adapter.calls, [("execute", {"session": "sess-1", "command": "uname -a"})])

    def test_missing_command_fails_instead_of_queueing(self):
        result = self.engine.execute_technique("sess-1", "T1003.006")
        self.assertEqual(result["status"], "failed")
        self.assertIn("params.command", result["error"])
        self.assertEqual(self.adapter.calls, [])

    def test_file_transfer_uses_upload(self):
        result = self.engine.execute_technique(
            "sess-1", "T1570", params={"local": "/tmp/a", "remote": "C:/a"}
        )
        self.assertEqual(result["status"], "completed")
        self.assertEqual(self.adapter.calls[0][0], "upload")

    def test_unknown_adapter_returns_failure(self):
        def fail(_name=None):
            from c2.operations.engine import C2Error
            raise C2Error("unknown C2 adapter")

        self.engine._get_adapter = fail
        result = self.engine.execute_technique("sess-1", "T1082", params={"command": "whoami"})
        self.assertEqual(result["status"], "failed")
        self.assertIn("unknown C2 adapter", result["error"])


if __name__ == "__main__":
    unittest.main()
