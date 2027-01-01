# Asks the vLLM of this image about the models of catalog/models: whether it knows each at its commit, with
# the arguments of its profiles. It runs in the image (make check-engine), reads what "models -requests"
# prints, and prints the file catalog/engines/vllm-<version>.yaml.
#
# It does what the check of the chart does before a start (charts/vllm/files/check-model.py), and looks for the parsers
# by their names as vllm serve does. A model whose tokenizer that check leaves to vLLM is refused here: the
# catalog has no app that nobody can answer for. The weights are not downloaded.
#
# It writes down too what this vLLM knows beside those models: its architectures, those of Transformers, its arguments
# and its parsers. The platform holds a model of the user's own against them before a change of the version, and
# before an install, where no vLLM can be asked: the file goes into the package of the chart (files/engine.yaml).
import json
import os
import re
import subprocess
import sys
import tempfile
from importlib.metadata import version

from huggingface_hub import list_repo_files, snapshot_download

CHECK = "/check-model.py"
# The files of a repository but its weights, and pictures and other formats of them.
LEAVE_OUT = ["*.safetensors", "*.bin", "*.pth", "*.pt", "*.gguf", "*.h5", "*.msgpack", "*.onnx*", "original/*", "metal/*", "onnx/*",
             "*.png", "*.jpg", "*.mp4"]
# A file of weights with none in it.
EMPTY = (2).to_bytes(8, "little") + b"{}"


def parsers(args):
    """What is wrong with the arguments, as vllm serve says it at its start."""
    # As in the chart's check: there is no GPU here, and vLLM reads no arguments without a device it knows.
    os.environ["VLLM_TARGET_DEVICE"] = "cpu"
    from vllm.entrypoints.common.cli_args import make_arg_parser, validate_api_server_args, validate_parsed_serve_args
    from vllm.parser import ParserManager
    from vllm.reasoning import ReasoningParserManager
    from vllm.utils.argparse_utils import FlexibleArgumentParser

    try:
        parsed = make_arg_parser(FlexibleArgumentParser()).parse_args(args)
        validate_parsed_serve_args(parsed)
        # The names of the parsers. It looks for the reasoning's where vllm serve puts it later.
        validate_api_server_args(parsed)
        if parsed.reasoning_parser and parsed.reasoning_parser not in ReasoningParserManager.list_registered():
            raise KeyError(f"invalid reasoning parser: {parsed.reasoning_parser}")
        # Some need a package that the image has not (cohere_command4): vLLM stops for it, once it has loaded the weights.
        ParserManager.get_parser(parsed.tool_call_parser, parsed.reasoning_parser, parsed.enable_auto_tool_choice)
    except SystemExit:
        return "vllm serve does not take these arguments"
    except Exception as e:
        return " ".join(str(e).split()) or type(e).__name__
    return ""


def check(request):
    out = dict(request)
    with tempfile.TemporaryDirectory() as home:
        model = snapshot_download(request["id"], revision=request["revision"], ignore_patterns=LEAVE_OUT, local_dir=home + "/model")
        # Where the weights have Mistral's names, vLLM reads Mistral's configuration instead of config.json. Empty ones do.
        for name in list_repo_files(request["id"], revision=request["revision"]):
            if re.fullmatch(r"consolidated.*\.safetensors", name):
                with open(os.path.join(model, name), "wb") as f:
                    f.write(EMPTY)
        with open(os.path.join(model, "config.json"), encoding="utf-8") as f:
            out["configArchitecture"] = (json.load(f).get("architectures") or [""])[0]
        args = request["args"]
        # As charts/vllm has it: before the model's own arguments.
        if request.get("tokenizer"):
            args = [f"--tokenizer={model}/{request['tokenizer']}", *args]
        run = subprocess.run(
            [sys.executable, "-P", CHECK, model, "--served-model-name=m", "--host=0.0.0.0", "--port=8000", *args],
            capture_output=True, text=True, timeout=600,
            # As the chart has it: what the model needs from elsewhere shows here. And with an empty list of GPUs vLLM
            # loads Triton without one, which the code of some models (Inkling 2) has to have to be looked at.
            env={**os.environ, "CUDA_VISIBLE_DEVICES": "", "HOME": home, "HF_HUB_OFFLINE": "1", "TRANSFORMERS_OFFLINE": "1", "VLLM_NO_USAGE_STATS": "1"},
        )
        said = [line for line in run.stdout.splitlines() if re.match(r"vLLM \S+ supports this model|Could not", line)]
        print(request["id"], run.returncode, *said, run.stderr[-3000:], sep="\n", file=sys.stderr)
        found = re.search(r"^vLLM \S+ supports this model, as (\w+), and its tokenizer$", run.stdout, re.M)
        wrong = parsers([model, *args])
        if found:
            out["architecture"] = found.group(1)
        out["supported"] = run.returncode == 0 and bool(found) and not wrong
        if not out["supported"]:
            out["reason"] = (wrong or " ".join(said) or run.stderr.strip()[-600:] or "no answer").replace(home, "")[:600]
    return out


def knows():
    """What this vLLM has, by name."""
    os.environ["VLLM_TARGET_DEVICE"] = "cpu"
    from transformers.models.auto import modeling_auto
    from vllm.entrypoints.common.cli_args import make_arg_parser
    from vllm.model_executor.models.interfaces import supports_lora
    from vllm.model_executor.models.registry import ModelRegistry
    from vllm.reasoning import ReasoningParserManager
    from vllm.tool_parsers import ToolParserManager
    from vllm.utils.argparse_utils import FlexibleArgumentParser

    own = set(ModelRegistry.get_supported_archs())
    without = []
    for name in own:
        try:
            if not supports_lora(ModelRegistry.models[name].load_model_cls()):
                without.append(name)
        except Exception as e:
            # Some load on a GPU alone. Nothing is said of their adapters.
            print(f"{name}: {type(e).__name__}: {str(e)[:200]}", file=sys.stderr)
    others = set()
    for mapping in (m for m in dir(modeling_auto) if m.endswith("_MAPPING_NAMES")):
        for names in getattr(modeling_auto, mapping).values():
            others.update([names] if isinstance(names, str) else [n for n in names if n])
    return {
        # vLLM's own implementations, and of those the ones that take no LoRA adapter.
        "architectures": own,
        "withoutAdapters": without,
        # Those that Transformers has, and vLLM not: it runs many of them with it, and not all.
        "transformers": {n for n in others - own if re.search(r"(ForCausalLM|LMHeadModel|ForConditionalGeneration|Model)$", n)},
        "arguments": {o for a in make_arg_parser(FlexibleArgumentParser())._actions for o in a.option_strings if o.startswith("--")},
        "toolCallParsers": ToolParserManager.list_registered(),
        "reasoningParsers": ReasoningParserManager.list_registered(),
    }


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
        for i, key in enumerate(k for k in ("id", "revision", "tokenizer", "args", "configArchitecture", "architecture", "supported", "reason") if k in c):
            print(("- " if i == 0 else "  ") + f"{key}: {json.dumps(c[key])}")
    print("knows:")
    for key, names in knows().items():
        print(f"  {key}: {json.dumps(sorted(names))}")


main()
