"""agent-context-budget.py refuses agent prose over its budget, against temp repos."""
import importlib.util
import os
import subprocess
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("budget", os.path.join(HERE, "agent-context-budget.py"))
budget = importlib.util.module_from_spec(spec)
spec.loader.exec_module(budget)


class Repo:
    def __init__(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = self.tmp.name
        subprocess.run(["git", "init", "-q", self.root], check=True)

    def write(self, rel, text):
        path = os.path.join(self.root, rel)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "w", encoding="utf-8") as f:
            f.write(text)
        subprocess.run(["git", "-C", self.root, "add", rel], check=True)

    def skill(self, name, description, extra=""):
        self.write(
            f".claude/skills/{name}/SKILL.md",
            f"---\nname: {name}\ndescription: {description}\n{extra}---\n\nBody.\n",
        )


class BudgetTest(unittest.TestCase):
    def setUp(self):
        self.repo = Repo()
        self.addCleanup(self.repo.tmp.cleanup)

    def problems(self, rev=None):
        return budget.check(budget.Tree(self.repo.root, rev))

    def test_within_budget_passes(self):
        self.repo.write("AGENTS.md", "# AGENTS.md\n\nShort.\n")
        self.repo.write("lego/AGENTS.md", "x" * budget.NESTED_AGENTS_MAX)
        self.repo.skill("land", "Push main. Use when the user runs /land.")
        self.assertEqual(self.problems(), [])

    def test_root_over_budget_fails(self):
        self.repo.write("AGENTS.md", "x" * (budget.ROOT_AGENTS_MAX + 1))
        [p] = self.problems()
        self.assertIn("AGENTS.md is", p)

    def test_nested_over_budget_fails_and_untracked_is_ignored(self):
        self.repo.write("dashboard/AGENTS.md", "x" * (budget.NESTED_AGENTS_MAX + 1))
        os.makedirs(os.path.join(self.repo.root, "stray"))
        with open(os.path.join(self.repo.root, "stray", "AGENTS.md"), "w") as f:
            f.write("x" * 100000)  # an untracked worktree's copy is not loaded from git
        [p] = self.problems()
        self.assertIn("dashboard/AGENTS.md", p)

    def test_claude_md_counts_too(self):
        self.repo.write("lego/CLAUDE.md", "x" * (budget.NESTED_AGENTS_MAX + 1))
        self.assertEqual(len(self.problems()), 1)

    def test_long_description_fails_unless_vendored_or_user_only(self):
        long = "d" * (budget.SKILL_DESCRIPTION_MAX + 1)
        self.repo.skill("mine", long)
        self.assertEqual(len(self.problems()), 1)
        self.repo.skill("mine", long, "disable-model-invocation: true\n")
        self.assertEqual(self.problems(), [])
        self.repo.skill("theirs", long)
        self.repo.write("skills-lock.json", '{"version": 1, "skills": {"theirs": {}}}')
        self.assertEqual(self.problems(), [])

    def test_folded_description_is_measured_whole(self):
        lines = "\n".join("  " + "w" * 60 for _ in range(8))
        self.repo.write(
            ".claude/skills/folded/SKILL.md",
            f"---\nname: folded\ndescription: >-\n{lines}\n---\n\nBody.\n",
        )
        self.assertEqual(len(self.problems()), 1)

    def test_block_scalar_indicator_is_not_counted(self):
        text = "w" * 40
        self.repo.write(".claude/skills/f/SKILL.md", f"---\nname: f\ndescription: >-\n  {text}\n---\n\nBody.\n")
        _, [skill] = budget.inventory(budget.Tree(self.repo.root))
        self.assertEqual(skill["description_bytes"], len(text))

    def test_rev_mode_judges_the_commit_not_the_working_tree(self):
        self.repo.write("AGENTS.md", "# AGENTS.md\n")
        subprocess.run(["git", "-C", self.repo.root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "c"], check=True)
        with open(os.path.join(self.repo.root, "AGENTS.md"), "w") as f:
            f.write("x" * (budget.ROOT_AGENTS_MAX + 1))  # uncommitted
        self.assertEqual(self.problems(rev="HEAD"), [])
        self.assertEqual(len(self.problems()), 1)

    def test_rev_mode_in_a_partial_clone_fetches_only_what_it_measures(self):
        # scripts.yml checks out blob:none without .pm/. Reading every blob's
        # size fetched the missing ones a request at a time, past the job's
        # 35 minutes (2026-12-05 to 2026-12-20).
        root = self.repo.root
        self.repo.write("AGENTS.md", "# AGENTS.md\n")
        self.repo.skill("land", "Push main. Use when the user runs /land.")
        self.repo.write(".pm/notes.md", "unrelated\n")
        subprocess.run(["git", "-C", root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "c"], check=True)
        subprocess.run(["git", "-C", root, "config", "uploadpack.allowFilter", "true"], check=True)
        notes = subprocess.run(
            ["git", "-C", root, "rev-parse", "HEAD:.pm/notes.md"], check=True, capture_output=True, text=True
        ).stdout.strip()
        with tempfile.TemporaryDirectory() as clone:
            subprocess.run(
                ["git", "clone", "-q", "--no-checkout", "--filter=blob:none", f"file://{root}", clone], check=True
            )
            self.assertEqual(budget.check(budget.Tree(clone, "HEAD")), [])
            # --missing=print lists what the clone still lacks without fetching it.
            missing = subprocess.run(
                ["git", "-C", clone, "rev-list", "--objects", "--missing=print", "HEAD"],
                check=True, capture_output=True, text=True,
            ).stdout.split()
            self.assertIn("?" + notes, missing)

    def test_total_loaded_descriptions_capped(self):
        each = budget.SKILL_DESCRIPTION_MAX
        for i in range(budget.LOADED_DESCRIPTIONS_MAX // each + 1):
            self.repo.skill(f"s{i}", "d" * each)
        problems = self.problems()
        self.assertTrue(any("total" in p for p in problems), problems)


if __name__ == "__main__":
    unittest.main()
