# Pictures, videos, sounds and files come inside a call, as data: addresses, or not at all. LiteLLM loads it as a
# callback (litellm_settings.callbacks).
#
# A model's server opens the addresses in a call by itself, from inside the cluster. With one, anyone with an API
# key could have it read what no program outside may reach. The app vllm refuses every address too, but the
# gateway also leads to servers that this catalog did not start.
#
# It reads the call and changes nothing in it. Where it fails, the call fails.
from fastapi import HTTPException
from litellm.integrations.custom_logger import CustomLogger

# Where the APIs of OpenAI and Anthropic, and vLLM's own, have the address of something: a text, or a map with its url.
ADDRESSES = {"image_url", "video_url", "audio_url", "file_url"}
# These have an address, or a name, or the thing itself. Anthropic's source is a map, and as a text only a remark.
MAYBE = {"image", "images", "video", "audio", "file_id", "file_data"}
# What no server takes for a part of a message: LiteLLM's own notes, and the tools with their examples.
SKIPPED = {"tools", "functions", "metadata", "litellm_metadata", "litellm_params", "proxy_server_request", "secret_fields"}
# What a model asked of a tool is the tool's, and may have an address: only the tool opens it.
ASKED = {"tool_use", "server_tool_use", "mcp_tool_use"}

REFUSED = (
    "Images, videos, audio and files have to be inside the request, as data: URLs. The model does not open any other address."
)


def is_inside(address):
    return address.strip().lower().startswith("data:")


def leads_outside(key, value):
    """Whether what the key of a part has is an address to open."""
    if isinstance(value, dict):
        value = value.get("url")
        return isinstance(value, str) and not is_inside(value)
    if not isinstance(value, str) or is_inside(value):
        return False
    return key in ADDRESSES or ":/" in value.strip()[:40]


def opens_address(body):
    """Whether the call has an address for the model's server to open."""
    todo = [body]
    while todo:
        part = todo.pop()
        if isinstance(part, (list, tuple)):
            todo += part
            continue
        if not isinstance(part, dict):
            continue
        for key, value in part.items():
            if key in SKIPPED or (key == "input" and part.get("type") in ASKED):
                continue
            if key in ADDRESSES | MAYBE or (key == "source" and isinstance(value, dict)):
                if any(leads_outside(key, one) for one in (value if isinstance(value, (list, tuple)) else [value])):
                    return True
            if isinstance(value, (dict, list, tuple)):
                todo.append(value)
    return False


class Media(CustomLogger):
    # The calls in a file of a batch are read too.
    enforces_request_content = True

    async def async_pre_call_hook(self, user_api_key_dict, cache, data, call_type):
        if opens_address(data):
            raise HTTPException(status_code=400, detail=REFUSED)


handler = Media()
