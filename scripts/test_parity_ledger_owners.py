# Copyright 2026.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
"""Self-tests for scripts/lib/parity_ledger_owners.py, on a synthetic board.

    python3 -B -m unittest scripts/test_parity_ledger_owners.py -v
"""

from __future__ import annotations

import os
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent / "lib"))

from parity_ledger_owners import (  # noqa: E402
    BLOCKED,
    DONE,
    MISSING,
    OPEN,
    Adr018,
    Board,
    judge,
    names_rest,
    pointers,
)

ADR018_SERVICES = """# Services & lifecycle

Prose that mentions a ◐ outside any table.

| Render capability | REST | GraphQL | MCP | UI | Evidence / divergence |
| --- | --- | --- | --- | --- | --- |
| Open ports (`serviceDetails.openPorts`) | ◐ | ◐ | ◐ | ◐ | bex reports fewer ports than Render |
| Create service (web / private) | ✅ | ✅ | ✅ | ✅ | parity; an older ◐ in the evidence does not count |
| **Health checks** | ✅ | ✅ | ✅ | ✖ | the dashboard lacks the field |
| Address a service by name (bex extension) | ✅ | ✅ | ✅ | — | Render has no such verb on the UI |
| Dedicated outbound IPs | — | — | — | — | declined |
"""

ADR018_DELETION = """# Account deletion (w2/m84, ADR086)

| Render capability | REST | GraphQL | MCP | UI | Evidence / divergence |
| --- | --- | --- | --- | --- | --- |
| Delete an account | ◐ | ◐ | ◐ | ◐ | bex keeps invoices longer |
"""


def write(root: Path, path: str, text: str = "x\n") -> None:
    target = root / path
    target.parent.mkdir(parents=True, exist_ok=True)
    target.write_text(text, encoding="utf-8")


class Fixture(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.tmp = tempfile.TemporaryDirectory()
        root = Path(cls.tmp.name)
        for path in (
            ".pm/w1/README.md",
            ".pm/w1/m10/README.md",
            ".pm/w1/blocked/m11/README.md",
            ".pm/w1/done/m12/README.md",
            ".pm/w1/020.md",
            ".pm/w1/blocked/021.md",
            ".pm/w1/done/022.md",
            ".pm/w1/done/closed-1.md",
            # Left in two places by a half-finished move: the live copy wins.
            ".pm/w1/m13/README.md",
            ".pm/w1/done/m13/README.md",
            ".pm/w8-routine/done/282.md",
            ".pm/w8-routine/m30/README.md",
            ".pm/w4/done/724.md",
            ".pm/w4/done/725.md",
            ".pm/w4/726.md",
            ".pm/w1/done/m682/README.md",
            ".pm/w1/blocked/m683/README.md",
            # A note promoted to a milestone: the note is done, the milestone carries the work.
            ".pm/w2/m40/README.md",
            ".pm/DO_NOT_DO.md",
            "docs/ADR018/services-lifecycle.md",
            "docs/ADR018/account-deletion.md",
        ):
            write(root, path)
        write(root, ".pm/w2/done/005.md", "# A note\n\nPromoted to [w2/m40](../m40/README.md).\n")
        write(root, ".pm/w1/m14", "a file named like a milestone is not one\n")
        write(root, "docs/ADR018/services-lifecycle.md", ADR018_SERVICES)
        write(root, "docs/ADR018/account-deletion.md", ADR018_DELETION)
        cls.board = Board(str(root))
        cls.adr018 = Adr018(str(root))

    @classmethod
    def tearDownClass(cls) -> None:
        cls.tmp.cleanup()

    def judge(self, disposition: str, pointer: str):
        return judge(disposition, pointer, self.board, self.adr018)


class PointerForms(Fixture):
    def test_bare_ids_paths_and_task_ids_reduce_to_the_item(self) -> None:
        text = (
            "`w1/m10` and w8-routine/282, [note](../../.pm/w1/done/022.md), "
            ".pm/w1/blocked/m11/README.md, w1/m12/t003 and w1/blocked/021.md"
        )
        self.assertEqual(
            pointers(text),
            ["w1/m10", "w8-routine/282", "w1/022", "w1/m11", "w1/m12", "w1/021"],
        )

    def test_ranges_expand_in_both_spellings(self) -> None:
        self.assertEqual(pointers("w4/724–726"), ["w4/724", "w4/725", "w4/726"])
        self.assertEqual(pointers("`w1/m682`–`m685`"), ["w1/m682", "w1/m683", "w1/m684", "w1/m685"])

    def test_a_range_that_mixes_kinds_or_runs_too_long_keeps_its_first_item(self) -> None:
        self.assertEqual(pointers("w1/020–m30"), ["w1/020"])
        self.assertEqual(pointers("w1/001–099"), ["w1/001"])
        self.assertEqual(pointers("w1/m30–m20"), ["w1/m30"])

    def test_text_that_only_resembles_a_pointer_is_not_one(self) -> None:
        self.assertEqual(pointers("w1/1234, aw1/m10, the w1m699 anchor, 2026-12-03"), [])

    def test_each_item_is_named_once(self) -> None:
        self.assertEqual(pointers("w1/m10, `w1/m10` and ../../.pm/w1/m10/README.md"), ["w1/m10"])


class BoardStates(Fixture):
    def test_each_state_resolves_from_the_board_not_the_path_written(self) -> None:
        cases = {
            "w1/m10": OPEN,
            "w1/m11": BLOCKED,
            "w1/m12": DONE,
            "w1/020": OPEN,
            "w1/021": BLOCKED,
            "w1/022": DONE,
            "w8-routine/282": DONE,
            "w8-routine/m30": OPEN,
            "w1/m99": MISSING,
            "w9/001": MISSING,
        }
        for item, state in cases.items():
            with self.subTest(item=item):
                self.assertEqual(self.board.state(item), state)
        # A path that says done/ for an item now blocked reads blocked.
        self.assertEqual(
            [self.board.state(item) for item in pointers("../../.pm/w1/done/m11/README.md")],
            [BLOCKED],
        )

    def test_an_item_in_two_places_reads_as_its_live_copy(self) -> None:
        self.assertEqual(self.board.state("w1/m13"), OPEN)

    def test_a_promoted_note_is_done_and_its_milestone_is_open(self) -> None:
        self.assertEqual(self.board.state("w2/005"), DONE)
        self.assertEqual(self.board.state("w2/m40"), OPEN)

    def test_readmes_closed_line_files_and_milestone_shaped_files_are_not_items(self) -> None:
        self.assertNotIn(("w1", "README"), self.board.states)
        self.assertNotIn(("w1", "closed-1"), self.board.states)
        self.assertEqual(self.board.state("w1/m14"), MISSING)


class Gap(Fixture):
    def test_an_open_or_blocked_owner_passes(self) -> None:
        for pointer in ("owned by `w1/m10`", "parked on w1/blocked/021.md", "w1/m12 shipped part; w1/m11 the rest"):
            with self.subTest(pointer=pointer):
                self.assertTrue(self.judge("gap", pointer).ok)

    def test_a_gap_whose_only_owner_is_done_fails_naming_its_state(self) -> None:
        verdict = self.judge("gap", "`w1/m12`")
        self.assertFalse(verdict.ok)
        self.assertIn("w1/m12 done", verdict.reasons[0])

    def test_a_gap_naming_a_missing_item_or_none_fails(self) -> None:
        self.assertIn("w1/m99 missing", self.judge("gap", "w1/m99").reasons[0])
        self.assertIn("no board item", self.judge("gap", "someone should build this").reasons[0])

    def test_an_adr018_divergence_or_an_anchor_does_not_own_a_gap(self) -> None:
        self.assertFalse(self.judge("gap", "ADR018 § Services & lifecycle: Open ports (`serviceDetails.openPorts`)").ok)
        self.assertFalse(self.judge("gap", "DO_NOT_DO.md#AUTH-UPSTREAM").ok)

    def test_a_promoted_note_alone_fails_and_with_its_milestone_passes(self) -> None:
        self.assertFalse(self.judge("gap", "w2/005").ok)
        self.assertTrue(self.judge("gap", "w2/005, promoted to w2/m40").ok)

    def test_one_live_item_of_a_range_owns_the_row(self) -> None:
        self.assertTrue(self.judge("gap", "w4/724–726").ok)
        self.assertFalse(self.judge("gap", "w4/724–725").ok)


class Partial(Fixture):
    def test_an_open_or_blocked_owner_passes(self) -> None:
        self.assertTrue(self.judge("partial", "bex has most; the rest is `w1/m11`").ok)

    def test_a_partial_whose_owners_are_all_done_fails_naming_each(self) -> None:
        verdict = self.judge("partial", "the rest is `w1/m12` and [w1/022](../../.pm/w1/done/022.md)")
        self.assertFalse(verdict.ok)
        self.assertIn("w1/m12 done, w1/022 done", verdict.reasons[0])

    def test_an_adr018_row_that_records_the_divergence_passes(self) -> None:
        for pointer in (
            "ports diverge as ADR018 § Services & lifecycle: Open ports (`serviceDetails.openPorts`) records",
            "[ADR018 § Services & lifecycle](../ADR018/services-lifecycle.md): Open ports (`serviceDetails.openPorts`)",
            "ADR018 § Services & lifecycle: Health checks (the dashboard field is missing)",
            "ADR018 § Account deletion: Delete an account",
        ):
            with self.subTest(pointer=pointer):
                self.assertTrue(self.judge("partial", pointer).ok)

    def test_any_row_of_a_joined_list_may_record_it(self) -> None:
        pointer = "ADR018 § Services & lifecycle: Create service (web / private), Address a service by name (bex extension) and Open ports (`serviceDetails.openPorts`)"
        self.assertTrue(self.judge("partial", pointer).ok)

    def test_an_adr018_row_at_parity_fails_naming_it(self) -> None:
        verdict = self.judge("partial", "ADR018 § Services & lifecycle: Create service (web / private); the rest is w1/m12")
        self.assertFalse(verdict.ok)
        self.assertIn("record no divergence", verdict.reasons[1])
        self.assertIn("Create service (web / private) (docs/ADR018/services-lifecycle.md:", verdict.reasons[1])

    def test_a_dash_is_not_a_divergence_on_one_surface_or_on_all(self) -> None:
        # `—` also marks a surface Render lacks too, so a declined rest cites DO_NOT_DO.md.
        self.assertFalse(self.judge("partial", "ADR018 § Services & lifecycle: Address a service by name (bex extension)").ok)
        self.assertFalse(self.judge("partial", "ADR018 § Services & lifecycle: Dedicated outbound IPs (—)").ok)
        self.assertTrue(self.judge("partial", "ADR018 § Services & lifecycle: Dedicated outbound IPs (—; DO_NOT_DO)").ok)

    def test_a_dead_adr018_reference_fails(self) -> None:
        for pointer in (
            "ADR018 § Services & lifecycle: Open portals",
            "ADR018 § Services & lifecycle records the rest",
            "ADR018 § No such section: Open ports (`serviceDetails.openPorts`)",
        ):
            with self.subTest(pointer=pointer):
                verdict = self.judge("partial", pointer)
                self.assertFalse(verdict.ok)
                self.assertIn("names no ADR018 row", verdict.reasons[1])

    def test_a_row_name_must_end_at_a_word_boundary(self) -> None:
        self.assertFalse(self.judge("partial", "ADR018 § Services & lifecycle: Health checksum").ok)

    def test_a_do_not_do_or_auth_anchor_passes(self) -> None:
        self.assertTrue(self.judge("partial", "the rest is declined (DO_NOT_DO: PR preview environments)").ok)
        self.assertTrue(self.judge("partial", "Kratos cannot ([`#AUTH-UPSTREAM`](../../.pm/DO_NOT_DO.md#auth-upstream))").ok)

    def test_a_partial_with_nothing_fails(self) -> None:
        verdict = self.judge("partial", "bex has most of it")
        self.assertFalse(verdict.ok)
        self.assertEqual(verdict.reasons[0], "owners: no board item")
        self.assertIn("names no board item owning the rest", verdict.reasons[1])


class NamesRest(Fixture):
    # The drift checks' half of the rule: the text alone, whatever the board says.
    def test_an_item_an_adr018_row_or_an_anchor_names_the_rest(self) -> None:
        for pointer in (
            "the rest was `w1/m12`",
            "ADR018 § Services & lifecycle: Create service (web / private)",
            "the rest is declined (DO_NOT_DO)",
            "Kratos cannot (`#AUTH-UPSTREAM`)",
        ):
            with self.subTest(pointer=pointer):
                self.assertTrue(names_rest(pointer))

    def test_a_pointer_that_names_none_of_them_does_not(self) -> None:
        for pointer in ("bex has most of it", "ADR024", "the #authentication section"):
            with self.subTest(pointer=pointer):
                self.assertFalse(names_rest(pointer))


class OtherDispositions(Fixture):
    def test_rows_that_are_not_gap_or_partial_are_not_judged(self) -> None:
        for disposition in ("matched", "non-goal", "n/a", "flagged"):
            with self.subTest(disposition=disposition):
                self.assertTrue(self.judge(disposition, "shipped by w1/m12").ok)


class RealRepository(unittest.TestCase):
    def test_the_board_and_adr018_read_from_the_checkout(self) -> None:
        root = str(Path(__file__).resolve().parent.parent)
        if not os.path.isdir(os.path.join(root, ".pm")):
            self.skipTest("no .pm board in this checkout")
        self.assertTrue(Board(root).states)
        self.assertIn("services & lifecycle", Adr018(root).sections)


if __name__ == "__main__":
    unittest.main()
