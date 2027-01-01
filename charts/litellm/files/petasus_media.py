# Pictures, videos, sounds and files come inside a call, as data: addresses, or not at all. LiteLLM loads it as a
# callback (litellm_settings.callbacks).
#
# A model's server opens the addresses in a call by itself, from inside the cluster. With one, anyone with an API
# key could have it read what no program outside may reach. The app vllm refuses every address too, but the
# gateway also leads to servers that this catalog did not start.
#
# A model's app also says whether it takes pictures, and how large one may be (petasus_images in its model_info, which
# the console's controller writes). A picture that is too large is refused here, before the model's server spends
# memory on it. Of a name with several models each may answer, so the smallest limit of those that take pictures counts.
#
# It reads the call and changes nothing in it. Where it fails, the call fails.
import base64
import binascii
import re

from fastapi import HTTPException
from litellm.integrations.custom_logger import CustomLogger

# Where the APIs of OpenAI and Anthropic, and vLLM's own, have the address of something: a text, or a map with its url.
ADDRESSES = {"image_url", "video_url", "audio_url", "file_url"}
# These have an address, or a name, or the thing itself. Anthropic's source is a map, and as a text only a remark.
MAYBE = {"image", "images", "video", "audio", "file_id", "file_data"}
PICTURES = {"image_url", "image", "images"}
SPACE = re.compile(r"\s+")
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


def said(model):
    """What the apps of a name say of pictures."""
    from litellm.proxy.proxy_server import llm_router

    if llm_router is None or not isinstance(model, str):
        return []
    found = [(e.get("model_info") or {}).get("petasus_images") for e in llm_router.registry().deployments(model, source="named") or ()]
    return [x for x in found if isinstance(x, dict) and x]


def pictures(body):
    """The pictures in a call, as they came: data: URLs, and the data alone of Anthropic's API."""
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
            if key in PICTURES:
                for one in value if isinstance(value, (list, tuple)) else [value]:
                    one = one.get("url") if isinstance(one, dict) else one
                    if isinstance(one, str) and is_inside(one):
                        yield one
            elif key == "source" and isinstance(value, dict) and value.get("type") == "base64" and str(value.get("media_type")).lower().startswith("image/"):
                yield str(value.get("data") or "")
            if isinstance(value, (dict, list, tuple)):
                todo.append(value)


def sides(data):
    """The width and the height that the head of a picture tells, or None."""
    number = lambda at, size, order="big": int.from_bytes(data[at : at + size], order)  # noqa: E731
    if data.startswith(b"\x89PNG\r\n\x1a\n") and len(data) >= 24:
        return number(16, 4), number(20, 4)
    if data[:6] in (b"GIF87a", b"GIF89a") and len(data) >= 10:
        return number(6, 2, "little"), number(8, 2, "little")
    if data[:4] == b"RIFF" and data[8:12] == b"WEBP" and len(data) >= 30:
        kind = data[12:16]
        if kind == b"VP8X":
            return number(24, 3, "little") + 1, number(27, 3, "little") + 1
        if kind == b"VP8L":
            both = number(21, 4, "little")
            return (both & 0x3FFF) + 1, (both >> 14 & 0x3FFF) + 1
        if kind == b"VP8 ":
            return number(26, 2, "little") & 0x3FFF, number(28, 2, "little") & 0x3FFF
    if data.startswith(b"\xff\xd8"):
        at = 2
        while at + 9 <= len(data) and data[at] == 0xFF:
            mark = data[at + 1]
            if mark == 0xFF:  # a filling
                at += 1
            elif 0xC0 <= mark <= 0xCF and mark not in (0xC4, 0xC8, 0xCC):
                return number(at + 7, 2), number(at + 5, 2)
            elif mark == 0x01 or 0xD0 <= mark <= 0xD7:
                at += 2
            else:
                at += 2 + number(at + 2, 2)
    return None


def too_large(body, says):
    """Why a call's pictures are not taken, or None."""
    takes = [s for s in says if s.get("offered") is True]
    limits = {name: min((s[name] for s in takes if s.get(name)), default=0) for name in ("maxMegabytes", "maxSidePixels")}
    megabytes, side = limits["maxMegabytes"], limits["maxSidePixels"]
    if takes and not megabytes and not side:
        return None
    for picture in pictures(body):
        if not takes:
            return "The model takes only text, and no images."
        data = picture.partition(",")[2] if is_inside(picture) else picture
        if megabytes and len(data) * 3 // 4 > megabytes * 1_000_000:
            return f"An image may have {megabytes} MB at most."
        if side:
            try:
                size = sides(base64.b64decode(SPACE.sub("", data)))
            except (binascii.Error, ValueError):
                size = None
            if size is None:
                return "The size of an image cannot be read. Send it as PNG, JPEG, WebP or GIF."
            if max(size) > side:
                return f"The longer side of an image may have {side} pixels at most, and one has {max(size)}. Make it smaller first."
    return None


class Media(CustomLogger):
    # The calls in a file of a batch are read too.
    enforces_request_content = True

    async def async_pre_call_hook(self, user_api_key_dict, cache, data, call_type):
        if opens_address(data):
            raise HTTPException(status_code=400, detail=REFUSED)
        says = said(data.get("model"))
        why = too_large(data, says) if says else None
        if why:
            raise HTTPException(status_code=400, detail=why)


handler = Media()
