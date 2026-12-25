"""isolate_docker (scripts/lib/helm-isolated.sh, which says why) for a Python test that pulls images."""
import os
import pathlib
import subprocess

LIB = pathlib.Path(__file__).resolve().parent / "lib/helm-isolated.sh"


def isolate_docker():
    """From here on this process's docker, and its children's, asks no credential store."""
    os.environ["DOCKER_CONFIG"] = subprocess.check_output(
        ["bash", "-c", '. "$1" && docker_isolated_dir', "bash", str(LIB)], text=True).rstrip("\n")
