from __future__ import annotations  # `str | None` on macOS's own Python 3.9

import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / "pm-board-validate.py"
REPO = Path(__file__).resolve().parent.parent


def task(path_id: str, extra: str = "") -> str:
    return f"---\nid: {path_id}\ntitle: t\nstatus: todo\n---\n{extra}\n"


class Board:
    """A throwaway git repository holding a .pm board, with origin/main at its first commit."""

    def __init__(self, files: dict[str, str]):
        self._dir = tempfile.TemporaryDirectory()
        self.root = Path(self._dir.name)
        self.git("init", "-q", "-b", "main")
        self.git("config", "user.email", "t@example.com")
        self.git("config", "user.name", "t")
        self.git("config", "commit.gpgsign", "false")
        self.git("config", "core.hooksPath", os.devnull)
        self.write(files)
        self.git("add", "-A")
        self.git("commit", "-q", "-m", "base")
        self.git("update-ref", "refs/remotes/origin/main", "HEAD")

    def close(self):
        self._dir.cleanup()

    def git(self, *args: str) -> str:
        return subprocess.run(["git", "-C", str(self.root), *args], check=True, capture_output=True, text=True).stdout

    def write(self, files: dict[str, str]):
        for rel, text in files.items():
            path = self.root / rel
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text, encoding="utf-8")

    def move(self, old: str, new: str):
        (self.root / new).parent.mkdir(parents=True, exist_ok=True)
        os.rename(self.root / old, self.root / new)

    def run(self, base: str = "origin/main", head: str | None = None) -> tuple[int, str]:
        cmd = [sys.executable, str(SCRIPT), "--root", str(self.root), "--base", base]
        if head is not None:
            cmd.extend(["--head", head])
        done = subprocess.run(cmd, capture_output=True, text=True)
        return done.returncode, done.stderr + done.stdout


BASE = {
    ".pm/w1/README.md": "# w1\n",
    ".pm/w1/m5/README.md": "# m5\n",
    ".pm/w1/m5/t001.md": task("w1/m5/t001"),
    ".pm/w1/done/m3/README.md": "# done\n",
    ".pm/w1/done/m3/done/t001.md": task("w9/m9/t999"),  # history: a stale id in done/ is fine
    ".pm/w2/README.md": "# w2\n",
    ".pm/w2/blocked/m7/README.md": "# blocked\n",
    ".pm/w2/blocked/m7/t001.md": task("w2/m7/t001"),
}


class BoardValidateTest(unittest.TestCase):
    def board(self, files=None) -> Board:
        board = Board({**BASE, **(files or {})})
        self.addCleanup(board.close)
        return board

    def assertRed(self, board: Board, needle: str, base: str = "origin/main"):
        code, out = board.run(base)
        self.assertEqual(code, 1, out)
        self.assertIn(needle, out)

    def assertGreen(self, board: Board):
        code, out = board.run()
        self.assertEqual(code, 0, out)

    def test_a_clean_board_passes(self):
        self.assertGreen(self.board())

    def test_a_number_another_workstream_uses_is_free_for_this_one(self):
        for where in (".pm/w2/m5", ".pm/w2/done/m5", ".pm/w2/blocked/m5"):
            with self.subTest(where):
                board = self.board()
                board.write({f"{where}/README.md": "# w2's own m5\n", f"{where}/t001.md": task("w2/m5/t001")})
                self.assertGreen(board)

    def test_a_number_its_own_workstream_holds_is_caught_committed_staged_and_untracked(self):
        for stage in ("untracked", "staged", "committed"):
            with self.subTest(stage):
                board = self.board()
                board.write({".pm/w1/blocked/m5/README.md": "# m5 again\n"})
                if stage != "untracked":
                    board.git("add", "-A")
                if stage == "committed":
                    board.git("commit", "-q", "-m", "dup")
                self.assertRed(board, "milestone w1/m5 exists in 2 places at once")

    def taken_upstream(self, board: Board, directory: str) -> None:
        """A teammate files DIRECTORY on origin/main after this checkout."""
        board.git("checkout", "-q", "-b", "other")
        board.write({f"{directory}/README.md": "# theirs\n"})
        board.git("add", "-A")
        board.git("commit", "-q", "-m", "a teammate files it")
        board.git("update-ref", "refs/remotes/origin/main", "HEAD")
        board.git("checkout", "-q", "main")

    def test_a_number_the_base_branch_gave_the_same_workstream_after_the_checkout_fails(self):
        for theirs in (".pm/w2/m8", ".pm/w2/done/m8"):
            with self.subTest(theirs):
                board = self.board()
                self.taken_upstream(board, theirs)
                board.write({".pm/w2/m8/README.md": "# mine\n"})
                self.assertRed(board, f".pm/w2/m8 adds milestone w2/m8, which origin/main already has at {theirs}")
                self.assertRed(board, "run `python3 scripts/pm-next-free.py --worker w2`")
                self.assertRed(board, "m9 was free for w2 in this check")

    def test_a_number_the_base_branch_gave_another_workstream_after_the_checkout_passes(self):
        board = self.board()
        self.taken_upstream(board, ".pm/w3/m8")
        board.write({".pm/w2/m8/README.md": "# mine\n"})
        self.assertGreen(board)

    def test_moving_a_milestone_within_its_workstream_is_not_a_duplicate(self):
        board = self.board()
        board.move(".pm/w1/m5", ".pm/w1/done/m5")
        self.assertGreen(board)

    def test_a_historical_duplicate_can_move_between_its_own_workstreams_directories(self):
        board = self.board({".pm/w2/blocked/m5/README.md": "# blocked, same number as w1's m5\n"})
        board.move(".pm/w2/blocked/m5", ".pm/w2/m5")
        self.assertGreen(board)
        board.move(".pm/w2/m5", ".pm/w2/done/m5")
        self.assertGreen(board)

    def test_a_milestone_present_open_and_done_at_once_fails(self):
        board = self.board()
        board.write({".pm/w1/done/m5/README.md": "# copied, not moved\n"})
        self.assertRed(board, "milestone w1/m5 exists in 2 places at once")

    def test_a_duplicate_already_on_the_base_is_history_not_a_failure(self):
        board = self.board({".pm/w2/m5/README.md": "# m5 older duplicate\n"})
        self.assertGreen(board)

    def test_an_open_task_whose_id_differs_from_its_path_fails(self):
        board = self.board()
        board.write({".pm/w1/m5/t002.md": task("w4/m5/t002")})
        self.assertRed(board, ".pm/w1/m5/t002.md has id: w4/m5/t002, want w1/m5/t002")

    def test_a_blocked_task_is_held_to_its_id_and_a_missing_id_fails(self):
        board = self.board()
        board.write({".pm/w2/blocked/m7/t001.md": "\n## a gate note, no frontmatter\n"})
        self.assertRed(board, ".pm/w2/blocked/m7/t001.md has id: (none), want w2/m7/t001")

    def test_an_unresolvable_base_skips_the_duplicate_check_and_says_so(self):
        board = self.board()
        board.write({".pm/w1/blocked/m5/README.md": "# m5 again\n", ".pm/w1/m5/t002.md": task("w4/m5/t002")})
        code, out = board.run("origin/nowhere")
        self.assertEqual(code, 1, out)
        self.assertIn("does not resolve; the duplicate check is skipped", out)
        self.assertNotIn("places at once", out)
        self.assertIn("has id: w4/m5/t002", out)

    def test_adding_a_task_to_a_milestone_whose_number_is_a_historical_duplicate_passes(self):
        board = self.board({".pm/w2/m5/README.md": "# m5 older duplicate\n"})
        board.write({".pm/w2/m5/t001.md": task("w2/m5/t001"), ".pm/w2/m5/done/t002.md": task("w2/m5/t002")})
        board.write({".pm/w1/m5/done/t001.md": task("w1/m5/t001")})
        self.assertGreen(board)

    def test_re_homing_a_milestone_to_another_workstream_is_not_a_duplicate_of_its_old_place(self):
        board = self.board()
        board.move(".pm/w1/m5", ".pm/w2/m5")
        board.write({".pm/w2/m5/t001.md": task("w2/m5/t001")})
        self.assertGreen(board)

    def test_renaming_a_workstream_keeps_the_numbers_it_shares_with_history(self):
        board = self.board({".pm/w2/m5/README.md": "# m5 older duplicate\n"})
        board.move(".pm/w1", ".pm/w1-routine")
        board.write({".pm/w1-routine/m5/t001.md": task("w1-routine/m5/t001")})
        self.assertGreen(board)

    def test_re_homing_onto_a_number_the_target_workstream_holds_fails(self):
        board = self.board()
        board.move(".pm/w1/m5", ".pm/w2/m7")
        board.write({".pm/w2/m7/t001.md": task("w2/m7/t001")})
        self.assertRed(board, "milestone w2/m7 exists in 2 places at once: .pm/w2/blocked/m7, .pm/w2/m7")

    def test_ids_are_read_through_quotes_a_comment_and_a_byte_order_mark(self):
        board = self.board()
        board.write(
            {
                ".pm/w1/m5/t002.md": '---\nid: "w1/m5/t002"\n---\n',
                ".pm/w1/m5/t003.md": "---\nid: w1/m5/t003 # re-homed\n---\n",
                ".pm/w1/m5/t004.md": "\ufeff---\nid: w1/m5/t004\n---\n",
            }
        )
        self.assertGreen(board)

    def test_a_missing_board_is_unusable(self):
        with tempfile.TemporaryDirectory() as empty:
            done = subprocess.run([sys.executable, str(SCRIPT), "--root", empty], capture_output=True, text=True)
        self.assertEqual(done.returncode, 2)

    def test_head_reads_committed_tree_and_ignores_uncommitted_working_tree_noise(self):
        board = self.board()
        # Uncommitted duplicate and mismatched task id in the working tree must not break a clean HEAD.
        board.write({".pm/w1/blocked/m5/README.md": "# uncommitted dup\n", ".pm/w1/m5/t002.md": task("w4/m5/t002")})
        code, out = board.run(head="HEAD")
        self.assertEqual(code, 0, out)
        # Once committed, --head HEAD catches both the colliding milestone and the wrong id.
        board.git("add", "-A")
        board.git("commit", "-q", "-m", "dup and bad id")
        code, out = board.run(head="HEAD")
        self.assertEqual(code, 1, out)
        self.assertIn("milestone w1/m5 exists in 2 places at once", out)
        self.assertIn(".pm/w1/m5/t002.md has id: w4/m5/t002, want w1/m5/t002", out)

    def test_head_rejects_unresolvable_revision(self):
        board = self.board()
        code, out = board.run(head="no-such-rev")
        self.assertEqual(code, 2, out)
        self.assertIn("does not resolve", out)

    def gate(self, board: Board, gate: str, checked: str = " ") -> None:
        """Give w2's parked m7 the BLOCKED summary GATE on its workstream line."""
        board.write({".pm/w2/README.md": f"# w2\n\n- [{checked}] **m7** — **BLOCKED ({gate})** — [m7](blocked/m7/README.md)\n"})

    def test_a_release_gate_that_names_no_commit_fails(self):
        for gate in (
            "clears by itself: the next production deploy carries this work",
            "a production pin containing the fix commit",
            "waits for a production roll that carries the fix",
            "production's pin must carry the commit that adds depscache.go",
        ):
            with self.subTest(gate):
                board = self.board()
                self.gate(board, gate)
                self.assertRed(board, ".pm/w2/README.md:3: the BLOCKED summary waits for a production pin")

    def test_a_release_gate_in_the_checkable_form_passes(self):
        board = self.board()
        sha = board.git("rev-parse", "HEAD").strip()
        self.gate(board, f"clears by itself: production's pin must carry `{sha[:9]}` and `{sha[:12]}`; then a QA walk")
        self.assertGreen(board)

    def test_a_pin_gate_naming_no_commit_here_fails(self):
        board = self.board()
        self.gate(board, "pin must carry `deadbeef12345`")
        self.assertRed(board, ".pm/w2/README.md:3: `deadbeef12345` in its pin gate is not a commit in this repository")

    def test_a_pin_gate_naming_a_commit_a_rebase_replaced_fails(self):
        board = self.board()
        board.git("commit", "-q", "--allow-empty", "-m", "the fix")
        orphan = board.git("rev-parse", "HEAD").strip()
        board.git("commit", "-q", "--amend", "--allow-empty", "-m", "the fix, rebased")
        rebased = board.git("rev-parse", "HEAD").strip()
        self.gate(board, f"pin must carry `{rebased[:10]}` and `{orphan[:10]}`")
        needle = f".pm/w2/README.md:3: `{orphan[:10]}` in its pin gate is not an ancestor of the pushed head"
        self.assertRed(board, needle)
        board.git("add", "-A")
        board.git("commit", "-q", "-m", "park m7")
        code, out = board.run(head="HEAD")
        self.assertEqual(code, 1, out)
        self.assertIn(needle, out)
        self.assertNotIn(rebased[:10], out)

    def test_a_pin_gate_naming_a_commit_of_the_same_push_passes(self):
        board = self.board()
        board.git("commit", "-q", "--allow-empty", "-m", "the fix")
        self.gate(board, f"pin must carry `{board.git('rev-parse', 'HEAD').strip()[:10]}`")
        self.assertGreen(board)
        board.git("add", "-A")
        board.git("commit", "-q", "-m", "park m7")
        code, out = board.run(head="HEAD")
        self.assertEqual(code, 0, out)

    def test_a_date_gate_needs_its_form_and_a_real_date(self):
        for gate, needle in (
            ("waits for a week, a date and nothing else: read on or after 2026-11-23 13:20 UTC", "names a date gate"),
            ("the date gate: after the retention passes", "names a date gate"),
            ("date gate: 2026-02-30", "`date gate: 2026-02-30` is not a real date"),
        ):
            with self.subTest(gate):
                board = self.board()
                self.gate(board, gate)
                self.assertRed(board, needle)
        for gate in ("date gate: 2026-11-23", "read on or after 2026-11-23 13:20 UTC (date gate: 2026-11-23T13:20Z)"):
            with self.subTest(gate):
                board = self.board()
                self.gate(board, gate)
                self.assertGreen(board)

    def test_gates_that_need_a_person_and_closed_lines_are_free_text(self):
        for gate, checked in (
            ("user decision: which plan; upstream merge/release, then a Bex pin review and a CLI release", " "),
            ("the next production deploy carries this", "x"),
        ):
            with self.subTest(gate):
                board = self.board()
                self.gate(board, gate, checked)
                self.assertGreen(board)

    def test_head_reads_gates_from_the_committed_tree(self):
        board = self.board()
        self.gate(board, "the next production deploy carries this")
        code, out = board.run(head="HEAD")
        self.assertEqual(code, 0, out)  # uncommitted: not this push's
        board.git("add", "-A")
        board.git("commit", "-q", "-m", "park m7 on a deploy")
        code, out = board.run(head="HEAD")
        self.assertEqual(code, 1, out)
        self.assertIn(".pm/w2/README.md:3: the BLOCKED summary waits for a production pin", out)

    def test_open_milestone_readme_relative_links_are_checked(self):
        board = self.board(
            {
                "docs/ADR018/services-lifecycle.md": "# Services\n",
                ".pm/w1/m5/README.md": (
                    "# m5\n\n"
                    "- [t001](t001.md)\n"
                    "- [ADR018](../../../docs/ADR018/services-lifecycle.md#edge)\n"
                    "- [external](https://render.com/docs/web-service-caching)\n"
                    "- `[inline](no-such.md)`\n\n"
                    "```md\n"
                    "[fenced](also-missing.md)\n"
                    "```\n"
                ),
                # History under done/ and blocked/ is not checked.
                ".pm/w1/done/m3/README.md": "# done\n\n[purged](evidence/gone.log)\n",
                ".pm/w2/blocked/m7/README.md": "# blocked\n\n[old](../../docs/missing.md)\n",
            }
        )
        self.assertGreen(board)
        code, out = board.run(head="HEAD")
        self.assertEqual(code, 0, out)

        # Off-by-one ../ depth in an open milestone README fails in both modes.
        board.write(
            {
                ".pm/w1/m5/README.md": "# m5\n\nSee [ADR018](../../docs/ADR018/services-lifecycle.md).\n",
            }
        )
        self.assertRed(board, ".pm/w1/m5/README.md:3 -> ../../docs/ADR018/services-lifecycle.md")
        code, out = board.run(head="HEAD")
        self.assertEqual(code, 0, out)  # uncommitted change does not affect --head HEAD
        board.git("add", "-A")
        board.git("commit", "-q", "-m", "bad milestone link")
        code, out = board.run(head="HEAD")
        self.assertEqual(code, 1, out)
        self.assertIn(".pm/w1/m5/README.md:3 -> ../../docs/ADR018/services-lifecycle.md", out)

    def test_named_workstream_suffix_is_validated(self):
        board = self.board({".pm/w34-routine/m50/t001.md": "---\nid: w34-routine/m50/t001\n---\n"})
        self.assertGreen(board)
        board.write({".pm/w34-routine/m50/t002.md": "---\nid: w34/m50/t002\n---\n"})
        self.assertRed(board, ".pm/w34-routine/m50/t002.md has id: w34/m50/t002, want w34-routine/m50/t002")

    def test_a_known_failure_list_line_needs_an_open_owner(self):
        known = "scripts/render-sdk-compat/models_known.txt"
        board = self.board({".pm/w2/004.md": "# a note\n"})
        board.write({known: "# <operationId> | <failure> | <owner>\n\na | f | w1/m5\nb | f | w2/m7\nc | f | w2/004\n"})
        self.assertGreen(board)
        board.write({known: "a | f | w1/m5\nb | f | w1/m3\n"})  # w1/m3 is in done/
        self.assertRed(board, f"{known}:2: its owner w1/m3 is not an open or blocked milestone or inbox note")
        board.git("add", "-A")
        board.git("commit", "-q", "-m", "a closed owner")
        board.write({known: "a | f | w1/m5\n"})
        code, out = board.run(head="HEAD")  # the committed list, not the working tree's
        self.assertEqual(code, 1, out)
        self.assertIn(f"{known}:2: its owner w1/m3", out)

    def test_a_one_time_startup_pass_names_the_open_item_that_deletes_it(self):
        passes = "lego/backend/cmd/api/startup_passes.go"
        entry = 'var startupPasses = map[string]startupPass{{\n\t"a": {{permanent: "why"}},\n\t"b": {{deletedBy: "{}", doneWhen: "0 rows"}},\n}}\n'
        board = self.board({".pm/w2/004.md": "# a note\n", passes: entry.format("w2/004")})
        self.assertGreen(board)
        for closed in ("w1/m3", "w9/m9"):  # in done/, never filed
            board.write({passes: entry.format(closed)})
            self.assertRed(board, f"{passes}:3: deletedBy names {closed}, which is not an open or blocked milestone")
        board.git("add", "-A")
        board.git("commit", "-q", "-m", "a closed owner")
        board.write({passes: entry.format("w1/m5")})
        code, out = board.run(head="HEAD")  # the committed list, not the working tree's
        self.assertEqual(code, 1, out)
        self.assertIn(f"{passes}:3: deletedBy names ", out)

    def test_a_workstream_readme_rewritten_as_a_whole_fails_but_line_edits_and_a_roll_pass(self):
        readme = "# w1\n" + "".join(f"- [ ] item {n}\n" for n in range(40))
        board = self.board({".pm/w1/README.md": readme})
        path = ".pm/w1/README.md"
        board.write({path: readme.replace("- [ ] item 3\n", "- [x] item 3\n")})  # one checkbox
        self.assertGreen(board)
        board.write({path: readme + "- [ ] a new line\n"})
        self.assertGreen(board)
        board.write({path: "# w1\n- [ ] item 0\n"})  # most lines gone
        self.assertRed(board, f"{path} loses 39 lines of origin's copy")
        self.assertRed(board, f"git show origin/main:{path}")
        board.write({path: ""})  # emptied
        self.assertRed(board, f"{path} loses 41 lines")
        board.git("add", "-A")
        board.git("commit", "-q", "-m", "rewrite")
        code, out = board.run(head="HEAD")  # the committed change too
        self.assertEqual(code, 1, out)
        self.assertIn("loses 41 lines", out)
        # Another workstream's roll does not excuse it.
        board.write({".pm/w2/done/closed-1.md": "# closed\n"})
        self.assertRed(board, "loses 41 lines")

    def test_a_renamed_workstream_passes_but_lines_lost_with_the_rename_fail(self):
        own = "# w1\n" + "".join(f"- [ ] w1/{n:03} item\n" for n in range(40))
        other = "# w2\n" + "".join(f"- [ ] w2/{n:03} after w1/{n:03}\n" for n in range(40))
        board = self.board({".pm/w1/README.md": own, ".pm/w2/README.md": other})
        for path in (board.root / ".pm/w1").rglob("*.md"):
            path.write_text(path.read_text(encoding="utf-8").replace("w1", "w1-routine"), encoding="utf-8")
        board.move(".pm/w1", ".pm/w1-routine")
        board.write({".pm/w2/README.md": other.replace("w1", "w1-routine")})
        self.assertGreen(board)
        board.write({".pm/w1-routine/README.md": "# w1-routine\n"})
        board.write({".pm/w2/README.md": "# w2\n"})
        self.assertRed(board, ".pm/w1/README.md loses 40 lines")
        self.assertRed(board, ".pm/w2/README.md loses 40 lines")

    def test_a_pm_roll_closed_roll_passes(self):
        closed = "".join(f"- [x] done {n}\n" for n in range(30))
        board = self.board({".pm/w1/README.md": "# w1\n\n## Items\n\n- [ ] open\n" + closed})
        roll = subprocess.run(
            [sys.executable, str(SCRIPT.with_name("pm-roll-closed.py")), "w1", "--root", str(board.root)],
            capture_output=True,
            text=True,
        )
        self.assertEqual(roll.returncode, 0, roll.stderr)
        self.assertTrue((board.root / ".pm/w1/done/closed-1.md").exists())
        self.assertGreater(int(board.git("diff", "--numstat", "origin/main", "--", ".pm/w1/README.md").split()[1]), 10)
        self.assertGreen(board)
        board.git("add", "-A")
        board.git("commit", "-q", "-m", "roll")
        code, out = board.run(head="HEAD")
        self.assertEqual(code, 0, out)

    def test_the_repositorys_own_board_passes(self):
        done = subprocess.run(
            [sys.executable, str(SCRIPT), "--root", str(REPO), "--head", "HEAD"],
            capture_output=True,
            text=True,
        )
        self.assertEqual(done.returncode, 0, done.stderr)


if __name__ == "__main__":
    unittest.main()
