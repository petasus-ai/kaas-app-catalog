# Which LoRA adapters vLLM may load, asked before it starts: it does not start at all when it cannot read
# one of them. One that is not for this model is left out, and the model and the others go on. The arguments
# are those of vllm serve, whose first is the model. The adapters are in $ADAPTERS, a JSON list of name, path
# and baseModel, or in the file $ADAPTER_LIST where they change while vLLM runs (petasus_adapters.py). What vLLM is given
# for them goes to the file $ADAPTER_ARGS, and what came of each, as JSON, into the termination message, where the
# platform reads it: a code and its values to say it in the user's language, and a sentence in English.
import json
import os
import re
import sys
import tempfile


# As many as values.schema.json allows.
MOST = 30


def model_name(name):
    """The name without its owner or its directories, as people copy models."""
    return re.split(r"[/\\]", str(name).rstrip("/\\"))[-1].lower()


def check(adapter, directory, root, wanted, config, base_weights, vllm):
    """Says why the adapter cannot be used, as a code, its values and a sentence, or nothing."""
    real = os.path.realpath(directory)
    top = os.path.realpath(root)
    if not os.path.isdir(real):
        return "missing", {"file": adapter["path"]}, f"The volume has no directory {adapter['path']}."
    names = {"adapter_config.json": "", "adapter_model.safetensors": ""}
    for name in names:
        names[name] = os.path.realpath(os.path.join(real, name))
        if not names[name].startswith(top + os.sep):
            return "outside", {"file": name}, f"{name} leads out of the volume."
        if not os.path.isfile(names[name]):
            if name.endswith(".safetensors"):
                return "format", {"file": name}, "It has no adapter_model.safetensors. Weights in another format are not loaded, as they can hold code."
            return "missing", {"file": name}, "It has no adapter_config.json."
    with open(names["adapter_config.json"], encoding="utf-8") as f:
        peft = json.load(f)
    kind = str(peft.get("peft_type", "LORA")).upper()
    if kind != "LORA":
        return "kind", {"kind": kind[:40]}, f"It is no LoRA adapter but {kind[:40]}."
    base = str(peft.get("base_model_name_or_path") or "")
    expected = adapter.get("baseModel") or wanted
    if model_name(base) != model_name(expected):
        return "baseModel", {"has": base[:100], "want": expected[:100]}, f"It was trained on {base or 'a model it does not name'}, not on {expected}."
    rank = max([int(peft.get("r") or 0), *(int(r) for r in (peft.get("rank_pattern") or {}).values())])
    limit = int(os.environ["ADAPTER_MAX_RANK"])
    if rank > limit:
        return "rank", {"has": rank, "want": limit}, f"Its rank is {rank}, over the {limit} of adapters.maxRank."
    if peft.get("use_dora"):
        return "dora", {}, "It is a DoRA adapter, which vLLM does not support."
    if vllm:
        PEFTHelper, LoRAConfig = vllm
        try:
            PEFTHelper.from_local_dir(real, None).validate_legal(LoRAConfig(max_lora_rank=limit))
        except (TypeError, ValueError) as e:
            return "unsupported", {}, " ".join(str(e).split())
    tensors, whole = head(names["adapter_model.safetensors"])
    if not whole:
        return "unreadable", {}, "adapter_model.safetensors is no file of weights, or a part of one."
    # What vLLM's loader stops at. It names the modules it knows only once the model is loaded, so this goes by the
    # model's own files: a module that is not in them is in no engine.
    kinds = {name.split(".")[-2] for name, weight in base_weights.items() if len(weight["shape"]) > 1 and "." in name}
    parts = {}
    for name, tensor in tensors.items():
        if ".base_layer." in name or ".experts" in name:
            continue
        found = re.fullmatch(r"(?:base_model\.model\.)?(.+)\.lora_([AB])\.weight", name)
        if not found:
            if re.search(r"(\.lora_embedding_[AB]|\b(score|classifier)\.(weight|bias))$", name):
                continue
            return "unsupported", {"module": name[:100]}, f"vLLM does not know its weight {name[:100]}."
        module, part = found.groups()
        if kinds and module.split(".")[-1] not in kinds:
            return "unsupported", {"module": module[:100]}, f"It changes {module[:100]}, which the model does not have."
        parts.setdefault(module, {})[part] = tensor["shape"]
    hidden = (config.get("text_config") or config).get("hidden_size")
    for module, shapes in parts.items():
        if len(shapes) != 2 or any(len(shape) != 2 for shape in shapes.values()) or shapes["A"][0] != shapes["B"][1]:
            return "unreadable", {}, f"Its weights of {module[:100]} do not go together."
        if shapes["A"][0] > limit:
            return "rank", {"has": shapes["A"][0], "want": limit}, f"Its rank is {shapes['A'][0]}, over the {limit} of adapters.maxRank."
        # A model of another size with the same name. Weights packed to 4 bits have another shape.
        weight = base_weights.get(module + ".weight", {})
        if len(weight.get("shape", ())) == 2 and weight["dtype"] in ("F32", "F16", "BF16", "F8_E4M3"):
            want = weight["shape"]
        elif module.endswith(".q_proj") and hidden:
            want = [shapes["B"][0], hidden]
        else:
            continue
        has = [shapes["B"][0], shapes["A"][1]]
        if has != want:
            i = 0 if has[1] == want[1] else 1
            return "size", {"has": has[i], "want": want[i]}, f"Its weights of {module[:100]} have the size {has[i]}, and the model's have {want[i]}."
    return None


def head(path):
    """The names, types and shapes in a file of weights, and whether the file is as long as they say."""
    with open(path, "rb") as f:
        size = int.from_bytes(f.read(8), "little")
        if size > 100_000_000:
            return {}, False
        tensors = json.loads(f.read(size))
    tensors.pop("__metadata__", None)
    end = max((tensor["data_offsets"][1] for tensor in tensors.values()), default=0)
    return tensors, bool(tensors) and os.path.getsize(path) == 8 + size + end


def weights_of(model):
    """The same of all files of the model, or nothing where one cannot be read: vLLM says so better."""
    out = {}
    try:
        for name in sorted(os.listdir(model)):
            if name.endswith(".safetensors"):
                out.update(head(os.path.join(model, name))[0])
    except (OSError, ValueError, KeyError, TypeError):
        return {}
    return out


def supports(args):
    """Whether vLLM runs this model with adapters, and what it checks them with; None where it does not say."""
    # As in check-model.py: this container has no GPU.
    os.environ["VLLM_TARGET_DEVICE"] = "cpu"
    os.environ["VLLM_CACHE_ROOT"] = tempfile.mkdtemp()
    try:
        from vllm.config import LoRAConfig
        from vllm.engine.arg_utils import EngineArgs
        from vllm.entrypoints.common.cli_args import make_arg_parser
        from vllm.lora.peft_helper import PEFTHelper
        from vllm.utils.argparse_utils import FlexibleArgumentParser

        parsed = make_arg_parser(FlexibleArgumentParser()).parse_args(args)
        parsed.model = parsed.model_tag or parsed.model
        return EngineArgs.from_cli_args(parsed).create_model_config().is_lora_supported, (PEFTHelper, LoRAConfig)
    except (Exception, SystemExit) as e:
        print(f"Could not ask vLLM about the model: {type(e).__name__}: {str(e)[:1000]}", flush=True)
        return None, None


def main():
    model, root = sys.argv[1], os.environ["ADAPTER_ROOT"]
    live = os.environ.get("ADAPTER_LIST", "")
    if live:
        with open(live, encoding="utf-8") as f:
            adapters = json.load(f)
    else:
        adapters = json.loads(os.environ["ADAPTERS"])
    able, vllm = supports(sys.argv[1:])
    config = {}
    try:
        with open(os.path.join(model, "config.json"), encoding="utf-8") as f:
            config = json.load(f)
    except (OSError, ValueError):
        pass
    base_weights = weights_of(model)
    served, refused = [], []
    for adapter in adapters:
        directory = os.path.join(root, adapter["path"])
        if able is False:
            no = "model", {}, "vLLM does not run this model with adapters."
        else:
            try:
                no = check(adapter, directory, root, os.environ["MODEL_ID"], config, base_weights, vllm)
            except Exception as e:
                no = "unreadable", {}, f"It cannot be read: {type(e).__name__}: {str(e)[:200]}"
        if no:
            refused.append({"name": adapter["name"], "code": no[0], "values": no[1], "reason": no[2][:300]})
        else:
            served.append((adapter["name"], directory))
    lines = []
    if served or live and able is not False:
        # The names and paths have no spaces (values.schema.json), so the shell can split them.
        lines = ["--enable-lora", f"--max-lora-rank={os.environ['ADAPTER_MAX_RANK']}", f"--max-loras={os.environ['ADAPTER_MAX_LORAS']}",
                 # All stay in the container's memory: else each change of one would read the volume.
                 f"--max-cpu-loras={MOST if live else max(len(served), int(os.environ['ADAPTER_MAX_LORAS']))}"]
        if live:
            lines.append("--middleware=petasus_adapters.OnlyFromHere")
        if served:
            lines += ["--lora-modules", *(f"{name}={directory}" for name, directory in served)]
    with open(os.environ["ADAPTER_ARGS"], "w", encoding="utf-8") as f:
        f.write("\n".join(lines))
    result = {"served": [name for name, _ in served], "refused": refused}
    print(json.dumps(result), flush=True)
    # Kubernetes keeps 4096 bytes. The sentences go first and the values next; names and codes of as many
    # adapters as values.schema.json allows always fit.
    for key in ("reason", "values"):
        if len(json.dumps(result)) > 4000:
            for r in refused:
                r.pop(key)
    try:
        with open("/dev/termination-log", "w", encoding="utf-8") as f:
            json.dump(result, f)
    except OSError:
        pass


if __name__ == "__main__":
    main()
