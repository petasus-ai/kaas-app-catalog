# The salt of a workspace is what lets its cache be read, and it is in the name of every file. LMCache logs those
# names, in errors too, so nothing of 64 hexadecimal digits goes to the log whole.
import re
import sys

LONG = re.compile(r"[0-9a-f]{64}")


def redact(text):
    return LONG.sub(lambda m: m.group()[:6] + "...", text)


class Redacted:
    """A stream that shortens what it writes. It is put in place before LMCache makes its loggers."""

    def __init__(self, stream):
        self._stream = stream

    def write(self, text):
        return self._stream.write(redact(text))

    def writelines(self, lines):
        self._stream.writelines(redact(line) for line in lines)

    def __getattr__(self, name):
        return getattr(self._stream, name)


def install():
    sys.stdout = Redacted(sys.stdout)
    sys.stderr = Redacted(sys.stderr)
