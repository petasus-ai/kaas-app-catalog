"""Changes LiteLLM so that it follows no redirect of a model's server, and has no pass-throughs. The
Dockerfile runs it, and compare.sh does on the official image, to know what the changed files should be.

Redirects: a model's server may belong to somebody else than the gateway. By default LiteLLM goes where such
a server's redirect points, with the question, and gives back what it finds there: any address that the
gateway reaches, which its caller may not. So its HTTP clients refuse redirects unless their caller asks
for them. What asks still gets them: the fetch of a question's image by its address, where LiteLLM
checks each hop itself, and MCP servers. The WebSocket client has a setting for it, in the Dockerfile.

Not changed is LiteLLM's compiled part (rust_bridge), which still follows them. It calls /v1/messages of
models of anthropic/ and of Claude at other clouds, and OCR, and no model of hosted_vllm/ or openai/. Give
those providers no address of a server that you do not trust.

Pass-throughs: under /vllm/, /gigachat/, /bedrock/ and others, LiteLLM sends any path on to a model's server
or a provider, with the server's own key. Every key that may use the model may do that, so its server gets
calls that are none of a model, such as /vllm/v1/load_lora_adapter. A key's limits of requests, tokens and
parallel calls do not count under /vllm/, and calls there that use no tokens leave no record. The
allowed_routes of a key can keep it out, but no setting does so for all keys. So these routes are not there, for
the administrator neither. The API under /v1/ stays, and so do the pass-throughs that an administrator makes
in LiteLLM's settings.

It fails where the code is not as expected: read a new version's code again then. redirects.py and
passthroughs.py test the two changes.
"""
import glob
import os
import sys

CHANGES = [
    # The clients of most providers, and of LiteLLM's own calls: the asynchronous and the other one.
    ("llms/custom_httpx/http_handler.py", 2, "follow_redirects: bool = True,", "follow_redirects: bool = False,"),
    # Say so in the error of these clients, which else has the server's own words alone, or none.
    (
        "llms/custom_httpx/http_handler.py",
        1,
        "        masked_request: Final = httpx.Request(\n",
        "        if original_error.response.is_redirect:\n"
        '            message = text = "the server answered with a redirect, which is not followed"\n'
        "            response_content = text.encode()\n\n"
        "        masked_request: Final = httpx.Request(\n",
    ),
    # The clients given to OpenAI's library, which serves openai/ and parts of other providers.
    ("llms/openai/common_utils.py", 4, "follow_redirects=True,", "follow_redirects=False,"),
    # The provider aiohttp_openai/, whose client follows redirects by itself. This makes the first an error,
    # which allow_redirects=False would not.
    (
        "llms/custom_httpx/aiohttp_handler.py",
        1,
        "await async_client_session.post(\n",
        "await async_client_session.post(\n                    max_redirects=1,\n",
    ),
    # The groups of routes that LiteLLM adds at their first call. With the names gone, it would not start.
    *(
        (
            "proxy/_lazy_features.py",
            1,
            f'        name="{group}",\n',
            f'        name="{group}",\n        register_fn=lambda app, module: None,\n',
        )
        for group in (
            "llm_passthrough",
            "langfuse_passthrough",
            "codex_passthrough",
            "cursor_cli_passthrough",
            "antigravity_subscription",
        )
    ),
    # Two that it adds at its start.
    ("proxy/proxy_server.py", 1, "include_router(app, openai_passthrough_router, RouteCategory.INFERENCE)\n", ""),
    ("proxy/proxy_server.py", 1, '@app.websocket("/vertex_ai/live")\n', ""),
]

(root,) = glob.glob("/app/.venv/lib/python3.*/site-packages/litellm")
for name, count, old, new in CHANGES:
    path = os.path.join(root, name)
    with open(path, encoding="utf-8", newline="") as f:
        text = f.read()
    if text.count(old) != count:
        sys.exit(f"{name} has {text.count(old)} times, not {count}: {old!r}")
    with open(path, "w", encoding="utf-8", newline="") as f:
        f.write(text.replace(old, new))
    # Python's compiled copy of the file before the change.
    folder, file = os.path.split(path)
    for compiled in glob.glob(os.path.join(folder, "__pycache__", file.removesuffix("py") + "*.pyc")):
        os.remove(compiled)
