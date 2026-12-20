import importlib.util
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

MODULE_PATH = Path(__file__).with_name("queue_runner.py")
spec = importlib.util.spec_from_file_location("queue_runner", MODULE_PATH)
queue_runner = importlib.util.module_from_spec(spec)
spec.loader.exec_module(queue_runner)


class QueueRunnerSafetyTest(unittest.TestCase):
    def test_submission_identity_is_stable_for_exact_payload_and_changes_with_revision(self):
        with tempfile.TemporaryDirectory() as tmp:
            payload = Path(tmp) / "payload.json"
            item = {"slug": "episode-a", "payload": str(payload)}
            payload.write_text(json.dumps({"items": [{"project": "series-a"}]}))
            first = queue_runner.submission_identity(item)
            self.assertEqual(first, queue_runner.submission_identity(item))
            self.assertEqual(first[0], "series-a")
            payload.write_text(json.dumps({"items": [{"project": "series-a", "revision": 2}]}))
            self.assertNotEqual(first[2], queue_runner.submission_identity(item)[2])

    def test_running_without_id_and_cancelled_rows_are_not_resubmitted(self):
        with tempfile.TemporaryDirectory() as tmp:
            state = Path(tmp) / "queue_state.json"
            manifest = Path(tmp) / "queue_manifest.json"
            manifest.write_text("[]")
            items = [
                {"slug": "cancelled", "payload": "unused", "status": "cancelled"},
                {"slug": "ambiguous", "payload": "unused", "status": "running", "retries": 1},
                {"slug": "failed", "payload": "unused", "status": "failed"},
                {"slug": "done", "payload": "unused", "status": "done"},
            ]
            with patch.object(queue_runner, "STATE", state), \
                 patch.object(queue_runner, "MANIFEST", manifest), \
                 patch.object(queue_runner, "load_items", return_value=items), \
                 patch.object(queue_runner, "get_auth_token", return_value="token"), \
                 patch.object(queue_runner, "run_submit_and_poll") as submit, \
                 patch.object(queue_runner, "log"):
                queue_runner.main()
            submit.assert_not_called()
            self.assertEqual(items[1]["status"], "running")

    def test_submit_uses_payload_project_and_stable_idempotency_key(self):
        with tempfile.TemporaryDirectory() as tmp:
            payload = Path(tmp) / "payload.json"
            state = Path(tmp) / "queue_state.json"
            payload.write_text(json.dumps({"items": [{"project": "series-a"}]}))
            with patch.object(queue_runner, "STATE", state), \
                 patch.object(queue_runner.subprocess, "run") as run:
                run.return_value.returncode = 0
                run.return_value.stdout = '{"job_id":"job-1","status":"SUCCEEDED"}\n'
                run.return_value.stderr = ""
                rc, info = queue_runner.run_submit_and_poll(str(payload), "episode-a")
            self.assertEqual(rc, 0)
            self.assertEqual(info["job_id"], "job-1")
            self.assertEqual(run.call_args.args[0][2], "series-a")
            self.assertEqual(run.call_args.args[0][3], info["idempotency_key"])


if __name__ == "__main__":
    unittest.main()
