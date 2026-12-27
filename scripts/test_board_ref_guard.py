"""Tests for scripts/board_ref_guard.py against throwaway git repositories.

Milestone numbers are per workstream, so a push whose commit messages or added
board and design lines name a bare `mN` or `tNNN` is refused.

    python3 -B -m unittest scripts/test_board_ref_guard.py -v
"""

import contextlib
import io
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))

import board_ref_guard as guard


class BareIdsTest(unittest.TestCase):
    def test_whole_references_pass(self):
        for text in (
            "w22/m1206 and w8-routine/m504",
            "w22/m1206/t001, w1/done/m3/done/t001.md and w2/blocked/m7/t002",
            "w33/m1196–m1198, w33/m1196-m1198 and w9/m1191/t001–t003",
            "# w22 · m1206 — a title",
            "`.pm/w22/m1206/README.md`",
            "see [the milestone](../w22/done/m987/README.md) and [w22/m987/t001](../w22/done/m987/done/t001.md)",
            "[ref]: done/m311/README.md",
            "[the busiest service's charts](m1206/README.md)",
            "[ref]: m311/README.md",
        ):
            with self.subTest(text):
                self.assertEqual(guard.bare_ids(text), [])

    def test_bare_references_are_named_once_each(self):
        self.assertEqual(guard.bare_ids("promote w22/102 to m1206 — t001 answers; m1206 again"), ["m1206", "t001"])
        self.assertEqual(guard.bare_ids("(w9/m1191 t001, t002)"), ["t001", "t002"])
        self.assertEqual(guard.bare_ids("shipped w2/m8+m9, and m9/t004"), ["m9"])
        self.assertEqual(guard.bare_ids("as for `m348`."), ["m348"])

    def test_the_outcome_check_takes_its_two_ids_apart(self):
        check = "python3 scripts/loopx-guard.py outcome w1 m1204 --check"
        self.assertEqual(guard.bare_ids(f"run `{check}`"), [])
        self.assertEqual(guard.bare_ids("`loopx-guard.py outcome w8-routine m504`"), [])
        for text, want in (
            ("outcome w1 m1204", ["m1204"]),
            ("w1 m1204", ["m1204"]),
            ("loopx-guard.py outcome m1204 --check", ["m1204"]),
            (f"{check}, then m1205", ["m1205"]),
        ):
            with self.subTest(text):
                self.assertEqual(guard.bare_ids(text), want)

    def test_words_that_are_not_board_ids_pass(self):
        for text in ("an m5.large node", "m6i and m3u8", "500m CPU, 1m30s, t3.micro", "M1 and T001", "item-m5", "m0"):
            with self.subTest(text):
                self.assertEqual(guard.bare_ids(text), [])

    def test_tasks_can_be_local_to_their_milestone(self):
        self.assertEqual(guard.bare_ids("| [t001](t001.md) | x | 30m | t002 | after m5", tasks_are_local=True), ["m5"])
        self.assertEqual(guard.bare_ids("| [t001](t001.md) | x |"), ["t001"])


class CommentTest(unittest.TestCase):
    def test_the_comment_on_a_code_line_is_read(self):
        for path, line, want in (
            ("a.go", "x := 1 // as for m5", "// as for m5"),
            ("a.go", "\t// m5 ships it", "// m5 ships it"),
            ("a.ts", " * the m5 rule", " * the m5 rule"),
            ("a.tsx", "{/* m5 */}", "{/* m5 */}"),
            ("a.ts", "f(/* m5 */ x)", "/* m5 */ x)"),
            ("a.py", "x = 1  # m5", "# m5"),
            ("a.sh", "# m5", "# m5"),
            (".github/workflows/x.yml", "  run: make  # m5", "# m5"),
            ("Dockerfile", "# m5", "# m5"),
            ("lego/operator/Makefile", "\t@true # m5", "# m5"),
            ("a.sql", "SELECT 1; -- m5", "-- m5"),
        ):
            with self.subTest(path=path, line=line):
                self.assertEqual(guard.comment(path, line), want)

    def test_strings_code_and_markers_inside_words_are_not_comments(self):
        for path, line in (
            ("a.go", 's := "// m5"'),
            ("a.go", 'u := "https://x/m5" + m5'),
            ("a.go", "*m5 = 1"),
            ("a.go", " * m5 is code in Go"),
            ("a.ts", "const t = `// m5`"),
            ("a.py", "x = '# m5'"),
            ("a.py", 'x = "it\\"s # m5"'),
            ("a.sh", 'echo "${#m5}" $#'),
            ("a.sql", "SELECT '-- m5'"),
            ("a.yaml", "url: http://x/#m5"),
            ("a.json", "// m5"),
            ("a.txt", "# m5"),
        ):
            with self.subTest(path=path, line=line):
                self.assertIsNone(guard.comment(path, line))


class BoardRefGuardTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.repo = Path(self.tmp.name)
        self.cwd = os.getcwd()
        os.chdir(self.repo)
        self.addCleanup(os.chdir, self.cwd)
        self.git("init", "-q", "-b", "main")
        self.git("config", "user.email", "test@example.invalid")
        self.git("config", "user.name", "test")
        self.git("config", "commit.gpgsign", "false")
        self.write(".pm/w1/README.md", "# w1\n\n- [ ] **m5** — old line, t002 waits\n")
        self.write(".pm/w1/m5/README.md", "# w1 · m5 — x\n\n| t001 | x |\n")
        self.write("docs/ADR001-x.md", "# ADR\n\nShipped in m19.\n")
        self.base = self.commit("base")

    def git(self, *args):
        return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout

    def write(self, path, text):
        target = self.repo / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)

    def commit(self, message):
        self.git("add", "-A")
        self.git("commit", "-q", "--allow-empty", "-m", message)
        return self.git("rev-parse", "HEAD").strip()

    def run_main(self, *args):
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            rc = guard.main(["board_ref_guard.py", *args])
        return rc, err.getvalue()

    def assertRefused(self, *needles):
        rc, err = self.run_main(self.base, "HEAD")
        self.assertEqual(rc, 1, err)
        for needle in needles:
            self.assertIn(needle, err)
        self.assertIn("milestone numbers are per workstream", err)

    def assertPasses(self):
        rc, err = self.run_main(self.base, "HEAD")
        self.assertEqual(rc, 0, err)
        self.assertEqual(err, "")

    def test_a_commit_message_with_a_bare_milestone_or_task_is_refused(self):
        sha = self.commit("docs(pm): promote w22/102 to m1206\n\nThen t001 answers.")[:7]
        self.assertRefused(
            f"commit {sha}'s message names m1206 without its workstream: write wN/m1206",
            f"commit {sha}'s message names t001 without its workstream and milestone: write wN/mN/t001",
        )

    def test_the_hint_fills_in_what_the_line_s_place_says(self):
        self.write(".pm/w1/README.md", "# w1\n\n- [ ] **m5** — old line, t002 waits, then t003\n")
        self.write(".pm/w1/007.md", "# 007\n\nWhy: t004 of m6 waits.\n")
        self.write("docs/ADR001-x.md", "# ADR\n\nShipped in m19.\n\nThen t005.\n")
        self.commit("docs: notes")
        self.assertRefused(
            ".pm/w1/README.md:3 names t003 without its workstream and milestone: write w1/m5/t003",
            ".pm/w1/007.md:3 names t004 without its workstream and milestone: write w1/mN/t004",
            ".pm/w1/007.md:3 names m6 without its workstream: write w1/m6 if it is w1's, else wN/m6",
            "docs/ADR001-x.md:5 names t005 without its workstream and milestone: write wN/mN/t005",
        )

    def test_messages_only_reads_the_messages_and_not_the_lines(self):
        self.write(".pm/w2/001.md", "# 001\n\nAs for m1179, t003 waits.\n")
        sha = self.commit("docs(pm): file w2/001, after t001")[:7]
        rc, err = self.run_main("--messages", self.base, "HEAD")
        self.assertEqual(rc, 1, err)
        self.assertIn(f"commit {sha}'s message names t001", err)
        self.assertNotIn("m1179", err)
        self.git("commit", "-q", "--amend", "-m", "docs(pm): file w2/001, after w1/m5/t001")
        self.assertEqual(self.run_main("--messages", self.base, "HEAD"), (0, ""))
        self.assertEqual(self.run_main(self.base, "HEAD")[0], 1)  # the lines still count without it

    def test_whole_references_in_messages_and_files_pass(self):
        self.write(".pm/w2/001.md", "# 001\n\nWhy: w1/m5/t001 needs it, like w9/m1191–m1195.\n")
        self.write("docs/ADR001-x.md", "# ADR\n\nShipped in m19.\n\nAnd w4/m19 next.\n")
        self.commit("docs(pm): promote w22/102 to w22/m1206 — w22/m1206/t001 answers")
        self.assertPasses()

    def test_the_outcome_check_passes_in_every_place_the_guard_reads(self):
        check = "python3 scripts/loopx-guard.py outcome w1 m5 --check"
        self.write(".pm/w1/m5/t009.md", f"Run `{check}`.\n")
        self.write("docs/ADR002-y.md", f"# ADR\n\nRun `{check}`.\n")
        self.write("scripts/x.sh", f"# {check}\n")
        self.commit(f"docs(pm): close w1/m5\n\nChecked with `{check}`.")
        self.assertPasses()

    def test_a_bare_id_on_an_added_board_or_design_line_is_refused(self):
        for path in (".pm/w2/001.md", "docs/ADR002-y.md", ".claude/skills/x/SKILL.md", "lego/AGENTS.md", "CLAUDE.md"):
            with self.subTest(path):
                self.git("reset", "-q", "--hard", self.base)
                self.write(path, "# x\n\nAs for m1179, t003 waits.\n")
                self.commit("docs: a note")
                self.assertRefused(f"{path}:3 names m1179", f"{path}:3 names t003")

    def test_a_bare_id_in_an_added_code_comment_is_refused(self):
        for path, line in (
            ("lego/backend/x.go", "var x = 1 // as for m131"),
            ("dashboard/src/x.tsx", " * the m39 rule, t002"),
            ("scripts/x.py", "x = 1  # t004 waits"),
            (".github/workflows/x.yml", "# gate Go (govulncheck, m62)"),
            ("lego/backend/internal/store/migrations/0300_x.up.sql", "-- m254 t013: a column"),
        ):
            with self.subTest(path):
                self.git("reset", "-q", "--hard", self.base)
                self.write(path, f"{line}\n")
                self.commit("feat: code")
                rc, err = self.run_main(self.base, "HEAD")
                self.assertEqual(rc, 1, err)
                self.assertIn(f"{path}:1 names", err)

    def test_code_outside_comments_strings_and_other_files_are_not_read(self):
        self.write("lego/backend/x.go", 'package x\n\nvar m5, t001 = "m5", "t001" // a pair, as w1/m5/t001 names\n')
        self.write("dashboard/README.txt", "m5\n")
        self.write("lego/README.md", "m5\n")
        self.commit("feat: code")
        self.assertPasses()

    def test_generated_and_vendored_code_is_not_read(self):
        self.write("lego/types/zz_generated.deepcopy.go", "// Code generated by controller-gen. DO NOT EDIT.\n\n// m5\n")
        self.write("dashboard/src/gql/types.ts", "/* eslint-disable */\n// @generated\n// m5\n")
        self.write("deploy/gitops/charts/opensandbox-controller/values.yaml", "# m5\n")
        self.write("plugins/claude-code/bex/x.sh", "# m5\n")
        self.commit("chore: regenerate")
        self.assertPasses()

    def test_an_edited_code_comment_keeps_the_bare_ids_it_had(self):
        self.write("lego/backend/x.go", "package x\n\n// m131 found it\n")
        self.commit("feat: w9/m131 code")
        self.base = self.git("rev-parse", "HEAD").strip()
        self.write("lego/backend/x.go", "package x\n\n// m131 found it, and w9/m131/t002 fixed it\n")
        self.commit("fix: w9/m131/t002")
        self.assertPasses()

    def test_a_milestones_own_files_name_its_tasks_bare_but_not_other_milestones(self):
        self.write(".pm/w1/m5/README.md", "# w1 · m5 — x\n\n| t001 | x |\n| t002 | y |\n")
        self.write(".pm/w1/m5/done/t003.md", "---\nid: w1/m5/t003\ndepends_on: [w1/m5/t002]\n---\n\nAfter t002.\n")
        self.commit("docs(pm): w1/m5 gains w1/m5/t002 and w1/m5/t003")
        self.assertPasses()
        self.write(".pm/w1/m5/t004.md", "After m6.\n")
        self.commit("docs(pm): w1/m5/t004")
        self.assertRefused(".pm/w1/m5/t004.md:1 names m6")

    def test_a_workstream_readme_index_entry_passes_but_its_task_list_needs_ids(self):
        self.write(".pm/w1/README.md", "# w1\n\n- [ ] **m5** — old line, t002 waits\n- [ ] **m6** — [new](m6/README.md)\n")
        self.commit("docs(pm): file w1/m6")
        self.assertPasses()
        self.write(".pm/w1/README.md", "# w1\n\n- [ ] **m5** — old line, t002 waits\n- [ ] **m6** — t001 first\n")
        self.commit("docs(pm): w1/m6/t001 first")
        self.assertRefused(".pm/w1/README.md:4 names t001")

    def test_an_edited_line_keeps_the_bare_ids_it_had(self):
        self.write(".pm/w1/README.md", "# w1\n\n- [x] **m5** — old line, t002 waits — DONE\n")
        self.write("docs/ADR001-x.md", "# ADR\n\nShipped in m19, verified.\n")
        self.commit("docs(pm): close w1/m5")
        self.assertPasses()

    def test_an_id_removed_from_one_file_does_not_excuse_another(self):
        self.write("docs/ADR001-x.md", "# ADR\n")
        self.write("docs/ADR002-y.md", "# ADR\n\nSee m19.\n")
        self.commit("docs: move a line")
        self.assertRefused("docs/ADR002-y.md:3 names m19")

    def test_a_rolled_closed_archive_is_not_read(self):
        self.write(".pm/w1/README.md", "# w1\n\n## Closed items\n\n- [closed-1](done/closed-1.md)\n")
        self.write(".pm/w1/done/closed-1.md", "- [ ] **m5** — old line, t002 waits\n")
        self.commit("docs(pm): roll w1's closed lines into done/")
        self.assertPasses()

    def test_a_moved_milestone_is_checked_only_on_the_lines_it_changes(self):
        self.git("mv", ".pm/w1/m5", ".pm/w1/done-m5-tmp")
        self.git("mv", ".pm/w1/done-m5-tmp", ".pm/w1/m5-tmp")
        (self.repo / ".pm/w1/done").mkdir(parents=True, exist_ok=True)
        self.git("mv", ".pm/w1/m5-tmp", ".pm/w1/done/m5")
        self.write(".pm/w1/done/m5/README.md", "# w1 · m5 — x\n\n| t001 | x — **DONE** |\n")
        self.commit("docs(pm): close w1/m5")
        self.assertPasses()

    def test_a_renamed_workstream_past_gits_rename_limit_is_still_a_move(self):
        for n in (1, 2, 3):
            self.write(f".pm/w1/00{n}.md", f"# note {n}\n\nw1/m5 first\nas m{n}0 left it\nand line {n}\n")
        self.base = self.commit("docs(pm): notes")
        self.git("config", "diff.renameLimit", "1")
        self.git("mv", ".pm/w1", ".pm/w1-routine")
        for n in (1, 2, 3):
            self.write(f".pm/w1-routine/00{n}.md", f"# note {n}\n\nw1-routine/m5 first\nas m{n}0 left it\nand line {n}\n")
        self.commit("docs(pm): rename w1 to w1-routine")
        self.assertPasses()

    def test_only_the_push_is_read_not_its_base(self):
        self.write(".pm/w2/001.md", "# 001\n\nAs for m1179.\n")
        self.commit("docs(pm): a bare id upstream, m1179")
        later = self.commit("docs(pm): w2/m1 next")
        rc, err = self.run_main(f"{later}~1", later)
        self.assertEqual(rc, 0, err)

    def test_an_unreadable_revision_is_unusable(self):
        rc, err = self.run_main("no-such-rev", "HEAD")
        self.assertEqual(rc, 2, err)
        self.assertIn("cannot read no-such-rev", err)
        self.assertEqual(self.run_main()[0], 2)


if __name__ == "__main__":
    unittest.main()
