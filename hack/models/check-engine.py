# Asks the vLLM of this image about the models of catalog/models: whether it knows each at its commit, with
# the arguments of its profiles. It runs in the image (make check-engine), reads what "models -requests"
# prints, and prints the file catalog/engines/vllm-<version>.yaml.
#
# It does what the check of the chart does before a start (charts/vllm/files/check-model.py), and looks for the parsers
# by their names as vllm serve does. A model whose tokenizer that check leaves to vLLM is refused here: the
# catalog has no app that nobody can answer for. The weights are not downloaded.
import json
import os
import re
import subprocess
import sys
import tempfile
from importlib.metadata import version

from huggingface_hub import snapshot_download

CHECK = "/check-model.py"
# The files of a repository but its weights, and pictures and other formats of them.
LEAVE_OUT = ["*.safetensors", "*.bin", "*.pth", "*.pt", "*.gguf", "*.h5", "*.msgpack", "*.onnx*", "original/*", "metal/*", "onnx/*",
             "*.png", "*.jpg", "*.mp4"]


def parsers(args):
    """What is wrong with the arguments, as vllm serve says it at its start."""
    # As in the chart's check: there is no GPU here, and vLLM reads no arguments without a device it knows.
    os.environ["VLLM_TARGET_DEVICE"] = "cpu"
    from vllm.entrypoints.common.cli_args import make_arg_parser, validate_api_server_args, validate_parsed_serve_args
    from vllm.reasoning import ReasoningParserManager
    from vllm.utils.argparse_utils import FlexibleArgumentParser

    try:
        parsed = make_arg_parser(FlexibleArgumentParser()).parse_args(args)
        validate_parsed_serve_args(parsed)
        # The names of the parsers. It looks for the reasoning's where vllm serve puts it later.
        validate_api_server_args(parsed)
        if parsed.reasoning_parser and parsed.reasoning_parser not in ReasoningParserManager.list_registered():
            raise KeyError(f"invalid reasoning parser: {parsed.reasoning_parser}")
    except SystemExit:
        return "vllm serve does not take these arguments"
    except Exception as e:
        return " ".join(str(e).split()) or type(e).__name__
    return ""


def check(request):
    out = dict(request)
    with tempfile.TemporaryDirectory() as home:
        model = snapshot_download(request["id"], revision=request["revision"], ignore_patterns=LEAVE_OUT, local_dir=home + "/model")
        with open(os.path.join(model, "config.json"), encoding="utf-8") as f:
            out["configArchitecture"] = (json.load(f).get("architectures") or [""])[0]
        run = subprocess.run(
            [sys.executable, "-P", CHECK, model, "--served-model-name=m", "--host=0.0.0.0", "--port=8000", *request["args"]],
            capture_output=True, text=True, timeout=600,
            # As the chart has it: what the model needs from elsewhere shows here.
            env={**os.environ, "HOME": home, "HF_HUB_OFFLINE": "1", "TRANSFORMERS_OFFLINE": "1", "VLLM_NO_USAGE_STATS": "1"},
        )
        said = [line for line in run.stdout.splitlines() if re.match(r"vLLM \S+ supports this model|Could not", line)]
        print(request["id"], run.returncode, *said, run.stderr[-3000:], sep="\n", file=sys.stderr)
        found = re.search(r"^vLLM \S+ supports this model, as (\w+), and its tokenizer$", run.stdout, re.M)
        wrong = parsers([model, *request["args"]])
        if found:
            out["architecture"] = found.group(1)
        out["supported"] = run.returncode == 0 and bool(found) and not wrong
        if not out["supported"]:
            out["reason"] = (wrong or " ".join(said) or run.stderr.strip()[-600:] or "no answer").replace(home, "")[:600]
    return out


def main():
    asked = json.load(sys.stdin)
    have = version("vllm")
    if have.split("+")[0] != asked["version"]:
        sys.exit(f"this is vLLM {have}, and the chart's is {asked['version']}")
    checks = [check(r) for r in asked["requests"]]
    print("# What vLLM itself said of the models of catalog/models, without their weights: make check-engine.")
    print("# Do not edit it.")
    print(f"engine: {asked['engine']}\nversion: {asked['version']}\nchecks:")
    for c in checks:
        # A JSON text is YAML too.
        for i, key in enumerate(k for k in ("id", "revision", "args", "configArchitecture", "architecture", "supported", "reason") if k in c):
            print(("- " if i == 0 else "  ") + f"{key}: {json.dumps(c[key])}")


main()
