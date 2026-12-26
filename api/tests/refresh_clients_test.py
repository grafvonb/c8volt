#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Adam Bogdan Boczek
# SPDX-License-Identifier: GPL-3.0-or-later
"""Exercise release selection without fetching specs or generating clients."""

import os
from pathlib import Path
import subprocess
import tempfile
import unittest


SOURCE = Path(__file__).resolve().parents[1] / "refresh-clients.sh"
REFS = """\
aaa refs/tags/8.8.49
bbb refs/tags/8.8.50-rc1
ccc refs/tags/8.8.50
ddd refs/tags/8.9.9
eee refs/tags/8.9.33-alpha1
fff refs/tags/8.9.32
ggg refs/tags/8.10.9
hhh refs/tags/8.10.15
iii refs/tags/8.11.0
jjj refs/tags/8.10.16-rc1
kkk refs/tags/8.10.15-extra
lll refs/tags/8.10.15^{}
"""


class RefreshClientsTest(unittest.TestCase):
    def setUp(self):
        self.temporary = tempfile.TemporaryDirectory(prefix="c8volt-refresh-test-")
        self.addCleanup(self.temporary.cleanup)
        root = Path(self.temporary.name)
        api = root / "api"
        api.mkdir()
        (api / "refresh-clients.sh").write_bytes(SOURCE.read_bytes())
        generator = api / "generate-camunda-client.sh"
        generator.write_text('#!/bin/sh\nprintf "%s\\n" "$*" >> "$MOCK_GENERATIONS"\n')
        v810_generator = api / "generate-v810-client.sh"
        v810_generator.write_text(
            '#!/bin/sh\nprintf "%s\\n" "--target v810 $*" >> "$MOCK_GENERATIONS"\n'
        )
        bin_dir = root / "bin"
        bin_dir.mkdir()
        git = bin_dir / "git"
        git.write_text(
            '#!/bin/sh\nprintf "%s\\n" "$*" >> "$MOCK_GIT_CALLS"\n'
            'cat "$MOCK_GIT_REFS"\n'
        )
        git.chmod(0o755)
        self.script = api / "refresh-clients.sh"
        self.calls = root / "calls"
        self.git_calls = root / "git-calls"
        self.refs = root / "refs"
        self.refs.write_text(REFS)
        self.env = dict(
            os.environ,
            PATH=str(bin_dir) + os.pathsep + os.environ["PATH"],
            MOCK_GENERATIONS=str(self.calls),
            MOCK_GIT_CALLS=str(self.git_calls),
            MOCK_GIT_REFS=str(self.refs),
        )

    def run_refresh(self, *args):
        return subprocess.run(
            ["bash", str(self.script), *args], env=self.env,
            capture_output=True, text=True,
        )

    def generations(self):
        return self.calls.read_text().splitlines() if self.calls.exists() else []

    def test_all_uses_latest_stable_patch_from_each_minor(self):
        result = self.run_refresh()
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertEqual([
            "--target v88 --camunda-tag 8.8.50",
            "--target v89 --camunda-tag 8.9.32",
            "--target v810 --camunda-tag 8.10.15",
        ], self.generations())
        self.assertEqual(3, len(self.git_calls.read_text().splitlines()))
        for minor in ("8.8", "8.9", "8.10"):
            self.assertIn(f"refs/tags/{minor}.*", self.git_calls.read_text())

    def test_single_target_can_select_latest_or_explicit_tag(self):
        result = self.run_refresh("--target", "v810")
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertEqual(["--target v810 --camunda-tag 8.10.15"], self.generations())
        self.calls.unlink()
        self.git_calls.unlink()
        result = self.run_refresh("--target", "v89", "--camunda-tag", "8.9.28")
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertEqual(["--target v89 --camunda-tag 8.9.28"], self.generations())
        self.assertFalse(self.git_calls.exists())

    def test_bad_arguments_fail_before_generation(self):
        for args in (
            ("--camunda-tag", "8.10.15"),
            ("--target", "v89", "--camunda-tag", "8.10.15"),
            ("--target", "v999"),
            ("--target", "v810", "--camunda-tag"),
            ("--camunda-docs-tag", "8.8"),
        ):
            with self.subTest(args=args):
                result = self.run_refresh(*args)
                self.assertNotEqual(0, result.returncode)
                self.assertEqual([], self.generations())

    def test_missing_release_line_fails_before_any_generation(self):
        self.refs.write_text("aaa refs/tags/8.8.50\nbbb refs/tags/8.9.32\n")
        result = self.run_refresh()
        self.assertNotEqual(0, result.returncode)
        self.assertIn("No stable Camunda 8.10 patch tag found", result.stderr)
        self.assertEqual([], self.generations())


if __name__ == "__main__":
    unittest.main()
