"""Execute real publisher shell with controlled tools; no network/crypto/Docker proof."""
import hashlib
import json
import os
from pathlib import Path
import shlex
import subprocess
import sys
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
WORKFLOW = ROOT / ".github/workflows/native-base-image.yml"
WORKFLOW_TEXT = WORKFLOW.read_text()
REPOSITORY = "ghcr.io/bex-co/bex-cnb-run"
DIGEST = "sha256:" + "a" * 64
REF = REPOSITORY + "@" + DIGEST
MATRIX_NAME = "node-18-bookworm"
BASE = "node:18-bookworm@sha256:" + "d" * 64
EXACT_NODE_BASE = "node:14.21.2-bullseye@sha256:cc748803fe49871926c433ae6aafbfd59b765eed6005dc0843b916eb74f67b12"
TRIVY_TYPE = "https://aquasecurity.github.io/trivy/attestation/vuln/v1"


def run_block(marker):
    anchor = "      - " + marker + "\n"
    if WORKFLOW_TEXT.count(anchor) != 1:
        raise AssertionError("publisher step missing or ambiguous")
    tail = WORKFLOW_TEXT.split(anchor, 1)[1].split("        run: |\n", 1)[1]
    lines = []
    for line in tail.splitlines():
        if line and not line.startswith("          "):
            break
        lines.append(line[10:])
    return "\n".join(lines) + "\n"


def signing_shell():
    shell = run_block("name: sign and attest the immutable candidate")
    # GitHub evaluates these context literals before invoking the same shell.
    for expression, value in {"${{ env.NATIVE_IMAGE }}": REPOSITORY, "${{ matrix.name }}": MATRIX_NAME, "${{ matrix.base }}": BASE}.items():
        shell = shell.replace(expression, value)
    if "${{" in shell:
        raise AssertionError("unrecognized unrendered GitHub expression")
    return shell


STUB = r'''
import hashlib,json,os,pathlib,subprocess,sys
root=pathlib.Path(os.environ['CONTROL_ROOT']);mode=os.environ['CONTROL_MODE'];tool=pathlib.Path(__file__).name;args=sys.argv[1:]
events=root/'events.jsonl';past=[json.loads(x) for x in events.read_text().splitlines()] if events.exists() else []
def event(**fields):
 with events.open('a') as f:f.write(json.dumps(dict(tool=tool,argv=args,**fields))+'\n')
def option(name):return args[args.index(name)+1]
if tool=='df':
 assert args[0]=='-Pk';event(work_dir=args[1]);available=1 if mode=='low_disk' else 40*1024*1024
 print('Filesystem 1024-blocks Used Available Capacity Mounted on');print('controlled 999999999 1',available,'1%',args[1]);sys.exit(0)
if tool=='sleep':
 assert args in (['5'],['10'],['30'],['60']);event(reports_present={a:(root/('native-'+a+'.spdx.json')).exists() for a in ('amd64','arm64')});sys.exit(0)
if tool=='timeout':
 assert args[0]=='--kill-after=10s';assert args[1]==('5m' if args[2] in ('cosign','docker') else '30m');assert args[2] in ('python3','syft','cosign','docker');event();sys.exit(subprocess.call(args[2:]))
if tool=='native-oci-stage.py':
 arch=option('--platform').split('/')[1];layout=pathlib.Path(option('--output'));proof=pathlib.Path(option('--proof'))
 assert args==['--ref',os.environ['REF'],'--platform','linux/'+arch,'--output',str(layout),'--proof',str(root/('native-'+arch+'-oci-stage.json'))]
 assert layout.name=='layout' and layout.parent.name==arch and layout.parent.parent.parent==root/'runner'
 assert layout.parent.parent.stat().st_mode&0o077==0
 report=root/('native-'+arch+'.spdx.json');assert not report.exists() and not report.is_symlink()
 layout.mkdir(mode=0o700);(layout/'owned-layer').write_text('synthetic opaque layer');(layout.parent/'cache'/'owned-cache').write_text('controlled cache')
 fail=(mode=='stage_amd_124' and arch=='amd64') or (mode=='stage_arm_fail' and arch=='arm64')
 proof.write_text(json.dumps({'CONTROL_ONLY':True,'complete':not fail,'ref':os.environ['REF'],'platform':'linux/'+arch}))
 event(arch=arch,layout=str(layout),proof=str(proof));sys.exit(124 if mode=='stage_amd_124' and fail else 23 if fail else 0)
if tool=='syft':
 arch=option('--platform').split('/')[1];layout=pathlib.Path(args[1].removeprefix('oci-dir:'));cache=pathlib.Path(os.environ['TMPDIR'])
 assert args==['scan','oci-dir:'+str(layout),'--source-name',os.environ['NATIVE_IMAGE'],'--source-version',os.environ['REF'].split('@')[1],'--platform','linux/'+arch,'-o','spdx-json']
 assert cache==layout.parent/'cache' and cache.is_dir() and (layout/'owned-layer').is_file()
 assert layout.parent.parent.stat().st_mode&0o077==0
 cache_clean=not any(cache.iterdir());assert cache_clean
 (cache/'dirty-extraction-from-this-attempt').write_text('must be removed before retry')
 assert os.environ['GODEBUG']=='http2client=0' and os.environ['SYFT_CHECK_FOR_APP_UPDATE']=='false'
 report=root/('native-'+arch+'.spdx.json');assert report.stat().st_size==0
 calls=sum(x['tool']=='syft' and x.get('arch')==arch for x in past)
 event(arch=arch,TMPDIR=str(cache),GODEBUG=os.environ['GODEBUG'],check_updates=os.environ['SYFT_CHECK_FOR_APP_UPDATE'],cache_clean=cache_clean,layout_sha256=hashlib.sha256((layout/'owned-layer').read_bytes()).hexdigest())
 if (mode=='syft_amd_transient' and arch=='amd64' and calls<2) or (mode=='syft_arm_fail' and arch=='arm64'):
  print('{"partial":');sys.exit(17)
 print(json.dumps({'CONTROL_ONLY':True,'spdxVersion':'SPDX-2.3','root':os.environ['REF'],'platform':'linux/'+arch,'unfilteredExtraField':{'unfixed':True,'allFieldsRetained':[1,2,3]}}));sys.exit(0)
if tool=='docker':
 assert args[:4]==['buildx','imagetools','create','--tag'] and args[-1]==os.environ['REF'];event()
 if mode=='tag_fail' or (mode=='tag_transient' and sum(x['tool']=='docker' for x in past)<2):
  print('ERROR: httpReadSeeker: failed open: content at '+os.environ['REF']+' not found: not found',file=sys.stderr);sys.exit(1)
 sys.exit(0)
assert tool=='cosign' and os.environ['GODEBUG']=='gctrace=0'
event(GODEBUG=os.environ['GODEBUG'])
if args[0]=='signing-config':
 assert args==['signing-config','create','--with-default-rekor-v2','--out',str(root/'runner/native-signing-config.json')]
 if mode=='config_fail':sys.exit(18)
 pathlib.Path(option('--out')).write_text('{"controlledTUF":"default-Rekor-v2"}');sys.exit(0)
assert args[0] in ('sign','attest') and '--yes' in args and '--oidc-provider=github-actions' in args and args[-1]==os.environ['REF']
assert pathlib.Path(option('--signing-config')).is_file()
if args[0]=='sign':sys.exit(19 if mode=='sign_fail' else 0)
predicate=option('--predicate');obj=json.loads(pathlib.Path(predicate).read_text())
if predicate.endswith('.spdx.json'):
 assert option('--type')=='spdxjson' and obj['unfilteredExtraField']=={'unfixed':True,'allFieldsRetained':[1,2,3]}
else:
 assert option('--type')=='https://aquasecurity.github.io/trivy/attestation/vuln/v1'
 assert obj=={'allFindings':['unfixed-critical-preserved','medium-preserved'],'unfilteredExtra':{'kept':True}}
sys.exit(21 if mode=='last_attest_fail' and predicate=='native-amd64.trivy.json' else 0)
'''


class PublisherShellControls(unittest.TestCase):
    def run_case(self, mode):
        temporary = tempfile.TemporaryDirectory(prefix="native-oci-workflow-")
        self.addCleanup(temporary.cleanup)
        root = Path(temporary.name).resolve()
        binary, runner = root / "bin", root / "runner"
        binary.mkdir()
        runner.mkdir()
        sentinel = runner / "foreign-sentinel"
        sentinel.write_text("untouched")
        fake_stage = root / ".github/scripts/native-oci-stage.py"
        fake_stage.parent.mkdir(parents=True)
        fake_stage.write_text(STUB)
        for name in ("timeout", "df", "sleep", "syft", "cosign", "docker"):
            path = binary / name
            path.write_text("#!" + sys.executable + "\n" + STUB)
            path.chmod(0o755)
        for arch in ("amd64", "arm64"):
            stale = root / ("sentinel-" + arch)
            stale.write_text("foreign stale target retained")
            (root / ("native-" + arch + ".spdx.json")).symlink_to(stale)
            (root / ("native-" + arch + ".trivy.json")).write_text(json.dumps({"allFindings": ["unfixed-critical-preserved", "medium-preserved"], "unfilteredExtra": {"kept": True}}))
        shell = root / "actual-signing.sh"
        shell.write_text(signing_shell())
        env = {"PATH": str(binary) + os.pathsep + str(Path(sys.executable).parent) + os.pathsep + os.defpath, "CONTROL_ROOT": str(root), "CONTROL_MODE": mode, "RUNNER_TEMP": str(runner), "REF": REF, "NATIVE_IMAGE": REPOSITORY, "PRODUCER": "b" * 40, "GITHUB_SHA": "c" * 40, "GITHUB_STEP_SUMMARY": str(root / "summary"), "GODEBUG": "gctrace=0", "PYTHONDONTWRITEBYTECODE": "1"}
        process = subprocess.run(["/bin/bash", "-euo", "pipefail", str(shell)], cwd=root, env=env, capture_output=True, text=True, timeout=20)
        events = [json.loads(line) for line in (root / "events.jsonl").read_text().splitlines()]
        self.assertEqual(sentinel.read_text(), "untouched")
        for arch in ("amd64", "arm64"):
            self.assertEqual((root / ("sentinel-" + arch)).read_text(), "foreign stale target retained")
        work = [Path(event["work_dir"]) for event in events if event["tool"] == "df"]
        self.assertEqual(len(work), 1)
        self.assertFalse(work[0].exists(), "EXIT cleanup must remove owned staging/cache on every outcome")
        self.assertEqual(list(runner.glob("native-syft.*")), [])
        return process, root, events

    @staticmethod
    def tools(events, name):
        return [event for event in events if event["tool"] == name]

    def attests(self, events):
        return [event for event in self.tools(events, "cosign") if event["argv"][0] == "attest"]

    def assert_counts(self, events, stage, syft, attest, tags):
        for tool, expected in (("native-oci-stage.py", stage), ("syft", syft)):
            self.assertEqual(tuple(sum(event.get("arch") == arch for event in self.tools(events, tool)) for arch in ("amd64", "arm64")), expected)
        self.assertEqual(len(self.attests(events)), attest)
        self.assertEqual(len(self.tools(events, "docker")), tags)

    def test_happy_amd64_three_proofs_and_two_tags(self):
        process, root, events = self.run_case("happy")
        self.assertEqual(process.returncode, 0, process.stderr)
        self.assert_counts(events, (1, 0), (1, 0), 2, 2)
        calls = self.tools(events, "cosign")
        self.assertEqual(sum(x["argv"][0] in ("sign", "attest") for x in calls), 3)
        self.assertEqual([x["argv"][x["argv"].index("--type") + 1] for x in self.attests(events)], ["spdxjson", TRIVY_TYPE])
        self.assertEqual([x["argv"][4] for x in self.tools(events, "docker")], [REPOSITORY + ":native-" + MATRIX_NAME + "-" + "c" * 40, REPOSITORY + ":native-" + MATRIX_NAME])
        for arch in ("amd64",):
            proof = (root / ("native-" + arch + "-oci-stage.json")).read_text()
            self.assertTrue(json.loads(proof)["complete"])
            self.assertIn(proof, process.stdout)
            self.assertTrue(json.loads((root / ("native-" + arch + ".spdx.json")).read_text())["unfilteredExtraField"]["unfixed"])
        self.assertIn(BASE + " -> " + REF, (root / "summary").read_text())

    def test_stage_amd_deadline_status_blocks_syft_attest_and_discovery(self):
        process, root, events = self.run_case("stage_amd_124")
        self.assertEqual(process.returncode, 124)
        self.assert_counts(events, (1, 0), (0, 0), 0, 0)
        self.assertFalse((root / "native-amd64.spdx.json").exists())
        self.assertIn("failed with exit 124", process.stderr)
        self.assertIn((root / "native-amd64-oci-stage.json").read_text(), process.stdout)


    def test_syft_transient_failure_retries_scan_not_staging(self):
        process, _, events = self.run_case("syft_amd_transient")
        self.assertEqual(process.returncode, 0, process.stderr)
        self.assert_counts(events, (1, 0), (3, 0), 2, 2)
        amd_scans = [event for event in self.tools(events, "syft") if event["arch"] == "amd64"]
        self.assertTrue(all(event["cache_clean"] for event in amd_scans))
        self.assertEqual(len({event["layout_sha256"] for event in amd_scans}), 1)
        sleeps = self.tools(events, "sleep")
        self.assertEqual([x["argv"] for x in sleeps], [["5"], ["10"]])
        self.assertTrue(all(not x["reports_present"]["amd64"] for x in sleeps))


    def test_cosign_exhaustion_blocks_downstream_and_preserves_trust_flags(self):
        for mode, sign_calls in (("config_fail", 0), ("sign_fail", 3)):
            with self.subTest(mode=mode):
                process, _, events = self.run_case(mode)
                self.assertNotEqual(process.returncode, 0)
                self.assert_counts(events, (0, 0), (0, 0), 0, 0)
                calls = self.tools(events, "cosign")
                self.assertEqual(sum(x["argv"][0] == "sign" for x in calls), sign_calls)
                self.assertEqual([x["argv"] for x in self.tools(events, "sleep")], [["5"], ["10"]])

    def test_last_attestation_failure_never_moves_discovery(self):
        process, _, events = self.run_case("last_attest_fail")
        self.assertNotEqual(process.returncode, 0)
        self.assert_counts(events, (1, 0), (1, 0), 4, 0)
        self.assertEqual(sum(x["argv"][-2:] == ["native-amd64.trivy.json", REF] for x in self.attests(events)), 3)

    def test_transient_registry_miss_retries_the_tag_not_the_signing(self):
        # Run 51366524650: GHCR answered one read of the signed candidate "not
        # found", and the only commands here without a retry failed the run.
        process, _, events = self.run_case("tag_transient")
        self.assertEqual(process.returncode, 0, process.stderr)
        self.assert_counts(events, (1, 0), (1, 0), 2, 4)
        immutable, floating = REPOSITORY + ":native-" + MATRIX_NAME + "-" + "c" * 40, REPOSITORY + ":native-" + MATRIX_NAME
        self.assertEqual([x["argv"][4] for x in self.tools(events, "docker")], [immutable] * 3 + [floating])
        self.assertEqual([x["argv"] for x in self.tools(events, "sleep")], [["30"], ["60"]])

    def test_exhausted_tag_fails_the_step_and_never_moves_the_floating_tag(self):
        process, root, events = self.run_case("tag_fail")
        self.assertNotEqual(process.returncode, 0)
        self.assert_counts(events, (1, 0), (1, 0), 2, 3)
        self.assertNotIn(REPOSITORY + ":native-" + MATRIX_NAME, [x["argv"][4] for x in self.tools(events, "docker")])
        self.assertFalse((root / "summary").exists())

    def test_low_disk_exits_before_any_stage_scan_or_sign(self):
        process, _, events = self.run_case("low_disk")
        self.assertNotEqual(process.returncode, 0)
        self.assertEqual([event["tool"] for event in events], ["df"])
        self.assertIn("28 GiB", process.stderr)


    def test_arm_failure_stubs_are_not_invoked_or_production_gates(self):
        for mode in ('stage_arm_fail', 'syft_arm_fail'):
            with self.subTest(mode=mode):
                process, root, events = self.run_case(mode)
                self.assertEqual(process.returncode, 0, process.stderr)
                self.assert_counts(events, (1, 0), (1, 0), 2, 2)
                self.assertTrue((root / 'native-arm64.spdx.json').is_symlink())
                self.assertFalse(any(row.get('arch') == 'arm64' for row in events))


class PublisherInputControls(unittest.TestCase):
    def test_only_common_foundation_is_automatically_published(self):
        triggers = "\n" + WORKFLOW_TEXT.split("\non:\n", 1)[1].split("\npermissions:", 1)[0]
        self.assertNotIn("\n  push:", triggers)
        self.assertNotIn("\n  schedule:", triggers)
        self.assertIn("\n  workflow_dispatch:", triggers)
        self.assertIn("\n  workflow_call:", triggers)
        common = (ROOT / ".github/workflows/native-common-image.yml").read_text()
        push = common.split("  push:\n", 1)[1].split("  workflow_dispatch:", 1)[0]
        self.assertRegex(push, r'(?m)^      - "deploy/native-base/\*\*"$')
        self.assertRegex(push, r'(?m)^      - "deploy/native-common/\*\*"$')
        self.assertRegex(push, r'(?m)^      - "\.github/scripts/native-oci-stage\.py"$')
        self.assertRegex(push, r'(?m)^      - "lego/operator/internal/build/native\*\.go"$')
        self.assertRegex(push, r'(?m)^      - "lego/operator/internal/build/testdata/native-utilities/\*\*"$')
        self.assertRegex(common, r"(?m)^    uses: \./\.github/workflows/native-base-image\.yml$")
        self.assertRegex(common, r"(?m)^      runtime: common-bookworm$")
        # The publisher runs both reviewed installers, so a change to either
        # one re-runs the publication that proves it.
        self.assertRegex(push, r'(?m)^      - "scripts/ops/install-syft\.py"$')
        self.assertRegex(push, r'(?m)^      - "scripts/ops/install-trivy\.py"$')

    def test_scanner_and_sbom_tools_come_from_the_retrying_reviewed_installers(self):
        # w6/m163: a single-attempt Trivy download inside trivy-action failed a
        # fully built run (42037362778); download-syft had the same shape.
        build = WORKFLOW_TEXT.split("\n  build:\n", 1)[1]
        steps = build.split("\n      - ")
        def step(text):
            matches = [body for body in steps if text in body]
            self.assertEqual(len(matches), 1, text)
            return steps.index(matches[0]), matches[0]
        trivy_install, trivy_body = step("run: python3 scripts/ops/install-trivy.py 0.70.0")
        syft_install, syft_body = step("run: python3 scripts/ops/install-syft.py 1.55.0")
        scan, scan_body = step("name: scan amd64 candidate")
        sign, sign_body = step("name: sign and attest the immutable candidate")
        for body in (trivy_body, syft_body):
            self.assertIn("timeout-minutes: 15\n", body)
        # The scan reuses the installed binary instead of setup-trivy's download.
        self.assertIn("uses: aquasecurity/trivy-action@", scan_body)
        self.assertIn("          skip-setup-trivy: true\n", scan_body)
        self.assertLess(trivy_install, scan)
        self.assertLess(syft_install, sign)
        self.assertIn("syft scan", sign_body)
        self.assertNotIn("download-syft", WORKFLOW_TEXT)
        self.assertNotIn("setup-trivy@", WORKFLOW_TEXT)
        self.assertEqual(WORKFLOW_TEXT.count("uses: aquasecurity/trivy-action@"), 1)

    def select(self, runtime):
        with tempfile.TemporaryDirectory(prefix="native-oci-publish-input-") as temporary:
            root = Path(temporary)
            output = root / "github-output"
            env = dict(os.environ, TARGET_RUNTIME=runtime, GITHUB_OUTPUT=str(output), PYTHONDONTWRITEBYTECODE="1")
            process = subprocess.run(["/bin/bash", "-euo", "pipefail", "-c", run_block("id: matrix")], cwd=ROOT, env=env, capture_output=True, text=True, timeout=20)
            records = dict(line.split("=", 1) for line in output.read_text().splitlines()) if output.exists() else {}
            return process, records

    def test_actual_publisher_selects_only_common_or_one_explicit_legacy_runtime(self):
        for runtime in ("common-bookworm", "node-24-bookworm"):
            with self.subTest(runtime=runtime):
                process, records = self.select(runtime)
                self.assertEqual(process.returncode, 0, process.stderr)
                self.assertEqual([row["name"] for row in json.loads(records["images"])["include"]], [runtime])
                self.assertEqual(records["publish"], "true")

    def test_empty_or_unknown_manual_request_cannot_launch_a_full_c_matrix(self):
        for runtime in ("", "unknown-line", "all", "node-14.21.1-bullseye", "node-14.21.2-bullseye; exit 0"):
            with self.subTest(runtime=runtime):
                process, records = self.select(runtime)
                self.assertNotEqual(process.returncode, 0)
                self.assertNotIn("images", records)

    def test_exact_node_publication_keeps_the_reviewed_line_separate(self):
        process, records = self.select("node-14.21.2-bullseye")
        self.assertEqual(process.returncode, 0, process.stderr)
        self.assertEqual(json.loads(records["images"]), {"include": [{"name": "node-14.21.2-bullseye", "base": EXACT_NODE_BASE}]})
        self.assertEqual(records["publish"], "true")
        process, records = self.select("node-14-bullseye")
        self.assertEqual(process.returncode, 0, process.stderr)
        self.assertEqual(json.loads(records["images"]), {"include": [{"name": "node-14-bullseye", "base": "node:14-bullseye@sha256:c0bff0d29a742f40650d5f0305dd581351c10954e6cb6676fc96f47590b9666e"}]})

    def test_exact_node24_donors_are_singleton_publications(self):
        # w3/m672: Render's dated Node 24 defaults publish as their own donors.
        for name, base in {
            "node-24.14.1-bookworm": "node:24.14.1-bookworm@sha256:80fc934952c8f1b2b4d39907af7211f8a9fff1a4c2cf673fb49099292c251cec",
            "node-24.21.0-bookworm": "node:24.21.0-bookworm@sha256:3d27e5c11e5786e309ec3e03f93ae536eb36e6e5eb3714d5eb3300a36157add0",
        }.items():
            with self.subTest(runtime=name):
                process, records = self.select(name)
                self.assertEqual(process.returncode, 0, process.stderr)
                self.assertEqual(json.loads(records["images"]), {"include": [{"name": name, "base": base}]})
        process, records = self.select("node-24.22.1-bookworm")
        self.assertNotEqual(process.returncode, 0)
        self.assertNotIn("images", records)


    def test_d3_publisher_targets_only_amd64_and_preserves_complete_amd_gates(self):
        self.assertEqual(WORKFLOW_TEXT.count('platforms: linux/amd64\n'), 2)
        self.assertNotIn('platforms: linux/amd64,linux/arm64', WORKFLOW_TEXT)
        self.assertNotIn('name: scan arm64 candidate', WORKFLOW_TEXT)
        self.assertIn('name: scan amd64 candidate', WORKFLOW_TEXT)
        self.assertIn('for arch in amd64; do', signing_shell())
        self.assertNotIn('steps.recovery.outputs', WORKFLOW_TEXT)
        self.assertNotIn("path = Path('.github/native-base-recovery.json')", WORKFLOW_TEXT)
        self.assertIn('Historical recovery authorizations name multiarch indexes', WORKFLOW_TEXT)
        # D3's amd64-only publisher builds natively on the hosted x64 runner,
        # after freeing the toolchains its 28 GiB SBOM/scan floor needs.
        build = WORKFLOW_TEXT.split('\n  build:\n', 1)[1]
        self.assertIn('    runs-on: ubuntu-latest\n', build)
        self.assertNotIn('ubuntu-24.04-arm', build)
        self.assertLess(build.index('name: free preinstalled toolchains'), build.index('uses: actions/checkout@'))
        self.assertIn('    runs-on: ubuntu-24.04-arm\n', WORKFLOW_TEXT.split('\n  build:\n', 1)[0])
        self.assertLess(WORKFLOW_TEXT.index('sign and attest the immutable candidate'),
                        WORKFLOW_TEXT.index('expose the fully gated immutable image'))


class NodeBackportInputControls(unittest.TestCase):
    def select(self, version, *arguments, brotli="1.0.9"):
        source = (ROOT / "deploy/native-base/node-brotli/patch.sh").read_text()
        selection = source.split("\n. /etc/os-release\n", 1)[0]
        with tempfile.TemporaryDirectory(prefix="native-node-source-input-") as folder:
            node = Path(folder) / "node"
            node.write_text("#!" + sys.executable + "\nimport os, sys\nprint(os.environ['CONTROL_NODE_VERSION' if sys.argv[-1] == 'process.versions.node' else 'CONTROL_BROTLI_VERSION'])\n")
            node.chmod(0o700)
            selection = selection.replace("/usr/local/bin/node", shlex.quote(str(node)))
            selection += '\nprintf "%s\\n" "$node_sha" "$brotli_version" "$brotli_sha"\n'
            env = dict(os.environ, CONTROL_NODE_VERSION=version, CONTROL_BROTLI_VERSION=brotli)
            return subprocess.run(["/bin/sh", "-c", selection, "patch.sh", *arguments], env=env, capture_output=True, text=True, timeout=5)

    def test_exact_node_14212_uses_its_official_source_and_matching_security_release(self):
        process = self.select("14.21.2")
        self.assertEqual(process.returncode, 0, process.stderr)
        self.assertEqual(process.stdout.splitlines(), ["d8f09a0f16773a77613c3817606f6d455624992d9c43443aca15e91807a1ff03", "1.0.10", "b517ebdb5266b963d28d6e639b973479874ec72086deb6ee4a2d639e1b13606b"])

    def test_existing_reviewed_sources_remain_distinct_and_unreviewed_patch_is_refused(self):
        for version, checksum in {
            "14.21.3": "458ec092e60ad700ddcf079cb63d435c15da4c7bb3d3f99b9a8e58a99e54075e",
            "16.20.2": "576f1a03c455e491a8d132b587eb6b3b84651fc8974bb3638433dd44d22c8f49",
            "18.20.8": "36a7bf1a76d62ce4badd881ee5974a323c70e1d8d19165732684e145632460d9",
            "20.20.2": "7aeeacdb858299e09a3e0510d4bb8b266923894a9e3ac0058ba89d4ecf4a4cca",
        }.items():
            with self.subTest(version=version):
                process = self.select(version)
                self.assertEqual(process.returncode, 0, process.stderr)
                self.assertEqual(process.stdout.splitlines()[0], checksum)
        process = self.select("14.21.1")
        self.assertNotEqual(process.returncode, 0)
        self.assertIn("Unreviewed EOL Node source", process.stderr)

    def test_common_exact_checksum_binding_and_general_source_fallback_are_preserved(self):
        checksum = "d8f09a0f16773a77613c3817606f6d455624992d9c43443aca15e91807a1ff03"
        process = self.select("14.21.2", "--common-bookworm", "14.21.2", checksum)
        self.assertEqual(process.returncode, 0, process.stderr)
        for version, expected in (("14.21.2", "0" * 64), ("14.21.3", checksum)):
            with self.subTest(version=version, checksum=expected):
                process = self.select("14.21.2", "--common-bookworm", version, expected)
                self.assertNotEqual(process.returncode, 0)
        process = self.select("14.21.1", "--common-bookworm", "14.21.1", "b" * 64)
        self.assertEqual(process.returncode, 0, process.stderr)
        self.assertEqual(process.stdout.splitlines()[:2], ["b" * 64, "1.0.10"])

    def test_dated_node24_defaults_use_their_official_source_and_nodes_vendored_fix(self):
        # w3/m672: the 24 line bundles Brotli 1.2.0; Node's own cherry-pick
        # keeps that version, so the vendored patch is the second input.
        patch = (ROOT / "deploy/native-base/node-brotli/node-24-brotli-49dff6f57aa7.patch").read_bytes()
        patch_sha = hashlib.sha256(patch).hexdigest()
        for version, checksum in {
            "24.14.1": "7822507713f202cf2a551899d250259643f477b671706db421a6fb55c4aa0991",
            "24.21.0": "a6f54defb6fd7c84f41dba13d61e78e9b4e0961712cf61f29715c05f5ced94fc",
        }.items():
            with self.subTest(version=version):
                process = self.select(version, brotli="1.2.0")
                self.assertEqual(process.returncode, 0, process.stderr)
                self.assertEqual(process.stdout.splitlines(), [checksum, "1.2.0", patch_sha])

    def test_vendored_node24_fix_is_nodes_own_decoder_change(self):
        patch = (ROOT / "deploy/native-base/node-brotli/node-24-brotli-49dff6f57aa7.patch").read_text()
        touched = [line.split(" b/", 1)[1] for line in patch.splitlines() if line.startswith("diff --git ")]
        self.assertEqual(touched, ["deps/brotli/c/dec/decode.c", "deps/brotli/c/include/brotli/decode.h"])
        # Pre-images are the blobs v24.14.1 and v24.21.0 ship; post-images are 24.22.1's.
        self.assertIn("index e87e7f5ea0f9..19c7e0283faa 100644", patch)
        self.assertIn("index 8d436db733c9..10d01e3658b5 100644", patch)
        self.assertIn("+  BROTLI_ERROR_CODE(_ERROR_FORMAT_, BLOCK_SWITCH, -17) SEPARATOR", patch)

    def test_other_node24_releases_are_refused_or_already_fixed(self):
        for version in ("24.0.0", "24.10.0", "24.14.0", "24.21.1", "24.22.0"):
            with self.subTest(version=version):
                process = self.select(version, brotli="1.2.0")
                self.assertNotEqual(process.returncode, 0)
                self.assertIn("Unreviewed Node 24 source", process.stderr)
                self.assertEqual(process.stdout, "")
        # 24.22.1 is the line's first release with Node's own fix (w1/135).
        for version in ("24.22.1", "24.22.2", "24.23.0", "24.100.0"):
            with self.subTest(version=version):
                process = self.select(version, brotli="1.2.0")
                self.assertEqual(process.returncode, 0, process.stderr)
                self.assertEqual(process.stdout, "")

    def test_node24_backport_is_never_a_tenant_build(self):
        process = self.select("24.14.1", "--common-bookworm", "24.14.1", "7822507713f202cf2a551899d250259643f477b671706db421a6fb55c4aa0991", brotli="1.2.0")
        self.assertNotEqual(process.returncode, 0)
        self.assertIn("published donors, never tenant builds", process.stderr)


if __name__ == "__main__":
    unittest.main(verbosity=2)
