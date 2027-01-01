# vLLM that has to go answers what it began, for --shutdown-timeout seconds. A new request gets an error of
# its own then, with the status 500, or, when its prompt is in tokens and not in text, an empty answer with the
# status 200 and the finish_reason abort, which a program takes for the model's. This answers all of them with
# the status 503, which says to try again, and closes the connection, so that the next one does not come here.
import json

BODY = json.dumps(
    {"error": {"message": "The model server is shutting down. Try again.", "type": "ServiceUnavailableError", "param": None, "code": 503}}
).encode()


class Refuse:
    """For --middleware of vllm serve."""

    def __init__(self, app):
        self.app = app

    async def __call__(self, scope, receive, send):
        # vLLM's own mark (entrypoints/launchers/launcher.py), set before its engine stops.
        if scope["type"] == "http" and scope["method"] == "POST" and getattr(scope["app"].state, "draining", False):
            headers = [(b"content-type", b"application/json"), (b"content-length", str(len(BODY)).encode()), (b"connection", b"close")]
            await send({"type": "http.response.start", "status": 503, "headers": headers})
            await send({"type": "http.response.body", "body": BODY})
            return
        await self.app(scope, receive, send)
