"""Tests for scripts/validate-clips-destination.sh (ticket 03)."""
import http.server
import json
import os
import pathlib
import subprocess
import threading

import pytest

SCRIPT = pathlib.Path(__file__).resolve().parents[3] / "scripts" / "validate-clips-destination.sh"
FOLDER_MIME = "application/vnd.google-apps.folder"
RAP_A = "1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx"
RAP_B = "1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY"
GARLASCO = "1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp"


class StubDrive:
    def __init__(self, nodes):
        self.nodes = nodes
        outer = self

        class Handler(http.server.BaseHTTPRequestHandler):
            def log_message(self, *a):
                pass

            def do_POST(self):
                length = int(self.headers.get("Content-Length", "0"))
                req = json.loads(self.rfile.read(length) or b"{}")
                resolved, errors = [], []
                code = 200
                for raw in req.get("ids") or []:
                    node = outer.nodes.get(raw)
                    if node is None:
                        errors.append(f"{raw}: not found")
                        continue
                    if node.get("http"):
                        code = node["http"]
                        errors.append(f"{raw}: HTTP {code}")
                        continue
                    if node.get("malformed"):
                        resolved.append({"id": node.get("id", raw)})
                        continue
                    resolved.append({
                        "id": node.get("id", raw),
                        "name": node.get("name", raw),
                        "mime_type": node.get("mime_type", FOLDER_MIME),
                        "parents": node.get("parents", []),
                        "trashed": node.get("trashed", False),
                    })
                body = json.dumps({
                    "ok": code == 200,
                    "resolved": resolved,
                    "resolved_count": len(resolved),
                    "errors": errors,
                    "error_count": len(errors),
                }).encode()
                self.send_response(code)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(body)))
                self.end_headers()
                self.wfile.write(body)

        self.httpd = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self.httpd.server_address[1]}"
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def close(self):
        self.httpd.shutdown()
        self.httpd.server_close()


def _run(server, *args, env_extra=None):
    env = dict(os.environ)
    env["VELOX_ADMIN_TOKEN"] = "test-token"
    env["VELOX_BASE_URL"] = server.url
    env.pop("VELOX_CLIPS_ROOT_ID", None)
    if env_extra:
        env.update(env_extra)
    return subprocess.run(["bash", str(SCRIPT), *args], capture_output=True, text=True, env=env)


def _tree():
    return {
        "drive-root": {"parents": []},
        "ClipsRoot": {"parents": ["drive-root"]},
        GARLASCO: {"parents": ["ClipsRoot"]},
        "leaf1": {"parents": [GARLASCO]},
        RAP_A: {"parents": ["drive-root"]},
        "rapA-leaf": {"parents": [RAP_A]},
        "OtherRoot": {"parents": ["drive-root"]},
        "same-name": {"parents": ["OtherRoot"]},
        RAP_B: {"parents": ["drive-root"]},
        "rapB-child": {"parents": [RAP_B]},
    }


def test_root_and_descendant_ok():
    srv = StubDrive(_tree())
    try:
        r = _run(srv, "--root", GARLASCO, GARLASCO)
        assert r.returncode == 0, r.stderr
        assert "OK destination=" in r.stdout
        r = _run(srv, "--root", GARLASCO, "leaf1")
        assert r.returncode == 0, r.stderr
    finally:
        srv.close()


def test_same_name_external_branch_outside_root():
    srv = StubDrive(_tree())
    try:
        r = _run(srv, "--root", GARLASCO, "same-name")
        assert r.returncode == 3
        assert "DESTINATION_OUTSIDE_CANONICAL_ROOT" in r.stderr
    finally:
        srv.close()


def test_rap_b_excluded_even_as_explicit_root():
    srv = StubDrive(_tree())
    try:
        r = _run(srv, "--root", RAP_B, RAP_B)
        assert r.returncode != 0
        assert "EXCLUDED" in r.stderr
        r = _run(srv, "--root", "rapB-child", "rapB-child")
        assert r.returncode != 0
        assert "EXCLUDED" in r.stderr
        r = _run(srv, "--root", RAP_A, "rapA-leaf")
        assert r.returncode == 0, r.stderr
    finally:
        srv.close()


def test_precedence_flag_over_env_over_default():
    srv = StubDrive(_tree())
    try:
        # env=Garlasco, default=RapA: destination rapid under RapA -> flag wins? no flag -> env wins => outside
        r = _run(srv, "rapA-leaf", env_extra={"VELOX_CLIPS_ROOT_ID": GARLASCO})
        assert r.returncode == 3
        # flag overrides env
        r = _run(srv, "--root", RAP_A, "rapA-leaf", env_extra={"VELOX_CLIPS_ROOT_ID": GARLASCO})
        assert r.returncode == 0, r.stderr
        # default Rap A without env
        r = _run(srv, RAP_A)
        assert r.returncode == 0, r.stderr
    finally:
        srv.close()


def test_file_trashed_and_malformed_rejected_with_distinct_resolve_error():
    nodes = _tree()
    nodes["a-file"] = {"parents": [GARLASCO], "mime_type": "video/mp4"}
    nodes["a-trashed"] = {"parents": [GARLASCO], "trashed": True}
    nodes["a-missing"] = None
    srv = StubDrive(nodes)
    try:
        for fid in ("a-file", "a-trashed", "a-missing"):
            r = _run(srv, "--root", GARLASCO, fid)
            assert r.returncode == 4, (fid, r.returncode, r.stderr)
            assert "RESOLVE_ERROR" in r.stderr
            assert "DESTINATION_OUTSIDE" not in r.stderr
        r = _run(srv, "--root", GARLASCO, "a-trashed")
        assert "trashed" in r.stderr
        r = _run(srv, "--root", GARLASCO, "a-file")
        assert "not_a_folder" in r.stderr
    finally:
        srv.close()


def test_http_403_and_incomplete_response_are_resolve_errors():
    nodes = _tree()
    nodes["denied"] = {"http": 403}
    nodes["bad-shape"] = {"malformed": True, "parents": [GARLASCO]}
    srv = StubDrive(nodes)
    try:
        r = _run(srv, "--root", GARLASCO, "denied")
        assert r.returncode == 4
        assert "RESOLVE_ERROR" in r.stderr
        r = _run(srv, "--root", GARLASCO, "bad-shape")
        assert r.returncode == 4
    finally:
        srv.close()


def test_cycle_and_ambiguous_parent_rejected():
    nodes = _tree()
    nodes["cyc-a"] = {"parents": ["cyc-b"]}
    nodes["cyc-b"] = {"parents": ["cyc-a"]}
    nodes["two-parents"] = {"parents": ["ClipsRoot", "OtherRoot"]}
    srv = StubDrive(nodes)
    try:
        r = _run(srv, "--root", GARLASCO, "cyc-a")
        assert r.returncode == 3
        assert "CYCLE" in r.stderr
        r = _run(srv, "--root", GARLASCO, "two-parents")
        assert r.returncode == 4
        assert "ambiguous_parent" in r.stderr
    finally:
        srv.close()
