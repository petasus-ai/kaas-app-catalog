# Whether the vLLM in this image runs the model, asked of vLLM itself before it takes the GPU's
# memory. The arguments are those of vllm serve: with them vLLM reads the model's configuration and
# looks for its architecture as it does at its start. The names in config.json alone would not tell:
# Mistral has a file of its own, vLLM gives some architectures another name, and it runs many
# that it does not list with the Transformers library. Then vLLM loads the tokenizer and makes a
# prompt of a chat. Both may need code that the model brings, though vLLM has the architecture.
# Without it vLLM starts for some models, and refuses every chat.
#
# It stops the pod only on vLLM's own word that it cannot run the model, or for a tokenizer that
# knows no words, and says why in the termination message. Whatever else goes wrong here is left to vllm serve, which reports it better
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
# And of a model or a tokenizer that brings its own code, without the leave to run it. vLLM says it
# too of a tokenizer whose class Transformers does not have.
OWN_CODE = r"(?:consider setting|pass the argument) `trust_remote_code=True`"
# What vLLM says of a chat, when it leaves the prompt to the tokenizer's own code and that is not there.
NATIVE_CHAT = r"The \S+ tokenizer mode requires native chat encoding"

UNCHECKED = "To start vLLM without this check, set model.check to false."
TRUST = (
    "The platform's administrator can approve that code: ask for it under Import Model of the App Store. "
    "On a cluster without that, set model.trustRemoteCode, and only for a publisher you trust."
)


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


def files(directory):
    """The names of its files, without the weights."""
    try:
        names = sorted(n for n in os.listdir(directory) if not n.endswith((".safetensors", ".bin")))
        return ", ".join(names)[:1000] or "none"
    except OSError:
        return "not readable"


def tokenizer_class(tokenizer):
    """The class that tokenizer_config.json names, and whether the class is code beside it."""
    try:
        with open(os.path.join(tokenizer, "tokenizer_config.json"), encoding="utf-8") as f:
            config = json.load(f)
        own = config.get("auto_map") or {}
        # Older ones give the classes alone, without AutoTokenizer.
        own = own.get("AutoTokenizer") if isinstance(own, dict) else own
        return config.get("tokenizer_class") or "not named", bool(own)
    except Exception:
        return "not named", False


def stop(*lines):
    message = "\n".join(lines)
    print(message, file=sys.stderr, flush=True)
    try:
        with open("/dev/termination-log", "w", encoding="utf-8") as f:
            f.write(message[:4000])
    except OSError:
        pass
    sys.exit(1)


def check_tokenizer(version, config):
    """Stops for a tokenizer or a chat that vLLM cannot do. Gives back what kept it from checking."""
    tokenizer = None
    try:
        from vllm.config import CacheConfig, DeviceConfig, VllmConfig
        from vllm.renderers import renderer_from_config
        from vllm.renderers.params import ChatParams
        from vllm.tokenizers import cached_tokenizer_from_config

        tokenizer = cached_tokenizer_from_config(config)
        # --skip-tokenizer-init: vLLM takes token IDs alone.
        if tokenizer is None:
            return None
        empty = not tokenizer.encode("Hello", add_special_tokens=False)
        if not empty:
            # The model's configuration alone: the rest of vllm serve's asks for the GPUs. Without
            # one, vLLM refuses the prefix cache for some models, and a prompt does not need it.
            renderer = renderer_from_config(
                VllmConfig(
                    model_config=config,
                    device_config=DeviceConfig(device="cpu"),
                    cache_config=CacheConfig(enable_prefix_caching=False),
                )
            )
            renderer.render_messages([{"role": "user", "content": "Hello"}], ChatParams())
            return None
    except (Exception, SystemExit) as e:
        text = " ".join(str(e).split())
        about = f"Tokenizer in tokenizer_config.json: {tokenizer_class(config.tokenizer)[0]}. Architecture: {config.architecture}."
        if tokenizer is None and re.search(OWN_CODE, text):
            if tokenizer_class(config.tokenizer)[1]:
                stop(
                    f"vLLM {version} supports this model's architecture, but not its tokenizer by itself: the model brings its own code for it.",
                    about,
                    TRUST,
                    UNCHECKED,
                )
            stop(
                f"vLLM {version} supports this model's architecture, but does not know its tokenizer.",
                about,
                "Choose a model whose tokenizer this vLLM knows, or a version of the app with a vLLM that knows this one.",
                UNCHECKED,
            )
        if re.search(NATIVE_CHAT, text):
            stop(
                f"vLLM {version} supports this model's architecture, but not its chats by itself: the model brings its own code to make a prompt of them.",
                about,
                TRUST,
                UNCHECKED,
            )
        reason = f"{type(e).__name__}: {text[:1000]}"
        if tokenizer is None:
            return reason
        # A chat fails for good reasons too: a model that is not for chats has no chat template.
        print(f"Could not try a chat with the model, which may not be for chats: {reason}", flush=True)
        return None
    stop(
        f"vLLM {version} supports this model's architecture, but the tokenizer it loads knows no words.",
        f"The model's directory has most likely no file for it, such as tokenizer.json. It has: {files(config.tokenizer)}.",
        "Look at model.exclude, or at what the model's image holds.",
        UNCHECKED,
    )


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
        config = engine.create_model_config()
    # A wrong argument ends the parser with SystemExit.
    except (Exception, SystemExit) as e:
        text = " ".join(str(e).split())
        said = next((m.group(0) for m in (re.search(p, text) for p in UNKNOWN) if m), None)
        if said and not inspection.seen:
            stop(
                f"vLLM {version} does not support this model: {said}",
                described(model),
                "Choose a model that this vLLM supports, or a version of the app with a vLLM that supports this one.",
                UNCHECKED,
            )
        if re.search(OWN_CODE, text):
            stop(
                f"vLLM {version} does not support this model by itself: the model brings its own code.",
                described(model),
                TRUST,
                UNCHECKED,
            )
        print(f"Could not check the model, vLLM will: {type(e).__name__}: {text[:1000]}", flush=True)
        return
    unchecked = check_tokenizer(version, config)
    if unchecked:
        print(
            f"vLLM {version} supports this model, as {config.architecture}. "
            f"Could not check its tokenizer, vLLM will: {unchecked}",
            flush=True,
        )
        return
    too = "" if config.skip_tokenizer_init else ", and its tokenizer"
    print(f"vLLM {version} supports this model, as {config.architecture}{too}", flush=True)


if __name__ == "__main__":
    main()
