#!/usr/bin/env python3
"""Emit "<folder-id>\t<name>" for every direct subfolder of a drive-ls JSON dump.

Reads the JSON on stdin so the runbook stays free of shell-embedded Python.
"""
import json
import sys

d = json.load(sys.stdin)
for entry in d.get("entries") or []:
    if entry.get("type") == "folder" and entry.get("id"):
        print(f"{entry['id']}\t{entry.get('name', '')}")
