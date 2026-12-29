# Whether the vLLM in this image runs the model, asked of vLLM itself before it takes the GPU's
# memory. The arguments are those of vllm serve: with them vLLM reads the model's configuration and
# looks for its architecture as it does at its start. The names in config.json alone would not tell:
# Mistral has a file of its own, vLLM gives some architectures another name, and it runs many
# that it does not list with the Transformers library.
#
# It stops the pod only on vLLM's own word that it cannot run the model, and says why in the
# termination message. Whatever else goes wrong here is left to vllm serve, which reports it better
# and has the GPU that this container has not.
import json
import logging
import os
import re
import sys
import tempfile

# What vLLM and Transformers say of a model they do not know.
UNKNOWN = [
    r"Model architectures \[[^]]*\] are not supported for now\.",
    r"Model architecture \S+ was supported in vLLM until \S+, and is not supported anymore\.",
    r"Model architecture \S+ is not supported in-tree anymore\. Please install the plugin at \S+",
    r"model type `[^`]*` but Transformers does not recognize this architecture",
]
# And of one that brings its own code, without the leave to run it.
OWN_CODE = r"(?:consider setting|pass the argument) `trust_remote_code=True`"


class InspectionErrors(logging.Handler):
    """Notes that vLLM knows the architecture, and could not load its code to look at it."""

    seen = False

    def emit(self, record):
        if "Error in inspecting model architecture" in str(record.msg):
            self.seen = True


def described(model):
    """The model's architecture and type, as its config.json has them."""
    try:
        with open(os.path.join(model, "config.json"), encoding="utf-8") as f:
            config = json.load(f)
        names = ", ".join(config.get("architectures") or []) or "not named"
        return f"Architecture in config.json: {names} (model_type {config.get('model_type')})."
    except Exception:
        return "The model has no config.json that names its architecture."


def stop(*lines):
    message = "\n".join(lines)
    print(message, file=sys.stderr, flush=True)
    try:
        with open("/dev/termination-log", "w", encoding="utf-8") as f:
            f.write(message[:4000])
    except OSError:
        pass
    sys.exit(1)


def main():
    model, version = sys.argv[1], "of unknown version"
    inspection = InspectionErrors()
    # This container has no GPU, and vLLM refuses to read its arguments without a device it knows.
    # What it notes about the model's code this way is not for vllm serve, which shares the home.
    os.environ["VLLM_TARGET_DEVICE"] = "cpu"
    os.environ["VLLM_CACHE_ROOT"] = tempfile.mkdtemp()
    try:
        from importlib.metadata import version as version_of

        version = version_of("vllm")
        from vllm.engine.arg_utils import EngineArgs
        from vllm.entrypoints.common.cli_args import make_arg_parser
        from vllm.transformers_utils.config import maybe_override_with_speculators
        from vllm.utils.argparse_utils import FlexibleArgumentParser

        logging.getLogger("vllm.model_executor.models.registry").addHandler(inspection)
        args = make_arg_parser(FlexibleArgumentParser()).parse_args(sys.argv[1:])
        args.model = args.model_tag or args.model
        engine = EngineArgs.from_cli_args(args)
        engine.model, engine.tokenizer, _ = maybe_override_with_speculators(
            model=engine.model,
            tokenizer=engine.tokenizer,
            revision=engine.revision,
            trust_remote_code=engine.trust_remote_code,
        )
        found = engine.create_model_config().architecture
    # A wrong argument ends the parser with SystemExit.
    except (Exception, SystemExit) as e:
        text = " ".join(str(e).split())
        said = next((m.group(0) for m in (re.search(p, text) for p in UNKNOWN) if m), None)
        if said and not inspection.seen:
            stop(
                f"vLLM {version} does not support this model: {said}",
                described(model),
                "Choose a model that this vLLM supports, or a version of the app with a vLLM that supports this one.",
                "To start vLLM without this check, set model.check to false.",
            )
        if re.search(OWN_CODE, text):
            stop(
                f"vLLM {version} does not support this model by itself: the model brings its own code.",
                described(model),
                "vLLM may run it with --trust-remote-code in extraArgs. That lets the model's code run in the pod: use it only for a publisher you trust.",
                "To start vLLM without this check, set model.check to false.",
            )
        print(f"Could not check the model, vLLM will: {type(e).__name__}: {text[:1000]}", flush=True)
        return
    print(f"vLLM {version} supports this model, as {found}", flush=True)


if __name__ == "__main__":
    main()
