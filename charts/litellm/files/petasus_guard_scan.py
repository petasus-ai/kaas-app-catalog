# What the guardrails look for in a text, and how it is masked. petasus_guard.py uses it; it knows nothing of
# LiteLLM, and keeps nothing of a text.
#
# A text is read as a person would: full-width digits, invisible characters, \u0039, %2D and &#45; count as what
# they stand for, and a Base64 word as what is in it. The places found are those of the text as it was written.
#
# Time: the built-in forms are regular expressions without nested repeats, each bounded in length. The patterns of
# a company run in the regular expressions of Rust, which take a time in proportion to the text, whatever the
# pattern (pydantic has them); Python's own can take forever. ks-apiserver takes only patterns of a bounded length.
import base64
import binascii
import bisect
import ipaddress
import re
import unicodedata

from pydantic_core import SchemaError, SchemaValidator, core_schema

RECORD, MASK, BLOCK = "Record", "Mask", "Block"
RANK = {RECORD: 0, MASK: 1, BLOCK: 2}
# What a stream remembers of the text it has sent, for the words before a number, such as "account".
CONTEXT = 100
# A pattern that is found more often in one text has the rest of it as its last finding, so that nobody can keep
# the gateway busy with a text full of them.
MOST = 300


def _folds():
    """What each character stands for, where that is something else: '' for an invisible one."""
    table = {}
    for code in range(0x80, 0x20000):
        c = chr(code)
        kind = unicodedata.category(c)
        if kind == "Cf" or 0xFE00 <= code <= 0xFE0F or code == 0x34F:
            table[c] = ""
        elif kind == "Nd":
            table[c] = str(unicodedata.decimal(c))
        elif kind == "Zs":
            table[c] = " "
        elif kind == "Pd" or c == "\u2212":
            table[c] = "-"
        elif kind not in ("Cn", "Lo", "Co", "Cs"):
            plain = unicodedata.normalize("NFKC", c)
            if plain != c and plain.isascii():
                table[c] = plain
    return table


FOLD = _folds()


def _ranges(chars):
    out, codes = [], sorted(map(ord, chars))
    start = last = codes[0]
    for code in codes[1:] + [0x110000]:
        if code != last + 1:
            out.append(f"\\U{start:08x}-\\U{last:08x}")
            start = code
        last = code
    return "".join(out)


SPECIAL = re.compile(
    r"\\u[0-9a-fA-F]{4}|\\[nrtbf\"/\\]|%[2-7][0-9A-Fa-f]|&#(?:[0-9]{1,6}|[xX][0-9A-Fa-f]{1,5});|[" + _ranges(FOLD) + "]"
)
# The start of one of these at the end of a piece of a stream.
CUT = re.compile(r"(?:\\(?:u[0-9a-fA-F]{0,3})?|%[2-7]?|&(?:#(?:[0-9]{0,6}|[xX][0-9A-Fa-f]{0,5}))?)\Z")
ESCAPES = {"n": "\n", "r": "\n", "t": " ", "b": "", "f": " ", '"': '"', "/": "/", "\\": "\\"}


def _meaning(s):
    if len(s) == 1:
        return FOLD[s]
    if s[0] == "%":
        return chr(int(s[1:], 16))
    if s[0] == "\\" and s[1] != "u":
        return ESCAPES[s[1]]
    code = int(s[2:], 16) if s[0] == "\\" else int(s[3:-1], 16) if s[2] in "xX" else int(s[2:-1])
    c = chr(code) if code < 0x110000 else ""
    return FOLD.get(c, c)


class Text:
    """A text and how it reads. start and end lead from a place in how it reads to the place in the text."""

    def __init__(self, raw):
        self.raw = self.read = raw
        self._read = self._raw = None
        if raw.isascii() and "\\" not in raw and "%" not in raw and "&" not in raw:
            return
        # The places by turns where a part begins that reads as written, and one that does not.
        read, at_read, at_raw, size, last = [], [0], [0], 0, 0
        for m in SPECIAL.finditer(raw):
            before, means = raw[last : m.start()], _meaning(m.group())
            read += (before, means)
            size += len(before)
            at_read.append(size)
            at_raw.append(m.start())
            size += len(means)
            last = m.end()
            at_read.append(size)
            at_raw.append(last)
        if last:
            read.append(raw[last:])
            self.read, self._read, self._raw = "".join(read), at_read, at_raw

    def start(self, i):
        if self._read is None:
            return i
        n = bisect.bisect_right(self._read, i) - 1
        return self._raw[n] if n % 2 else self._raw[n] + i - self._read[n]

    def end(self, i):
        if self._read is None or i == 0:
            return i
        n = bisect.bisect_left(self._read, i) - 1
        return self._raw[n + 1] if n % 2 else self._raw[n] + i - self._read[n]


class Finding:
    __slots__ = ("start", "end", "rule", "text")

    def __init__(self, start, end, rule):
        self.start, self.end, self.rule, self.text = start, end, rule, ""


# --- The built-in forms. Each gives the places in how a text reads.

DIGIT = re.compile("[0-9]")
RESIDENT = re.compile(
    r"(?<![0-9A-Za-z_])([0-9]{2})(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])[ .\-]{0,3}([1-8])([0-9]{6})(?![0-9A-Za-z_])"
)
RESIDENT_WORDS = re.compile(r"주민|등록번호|외국인|(?i:resident|\brrn\b|\bssn\b)")
RUN = re.compile(r"(?<![0-9A-Za-z_])[0-9](?:[ .\-]{0,2}[0-9]){12,}(?![0-9A-Za-z_])")
GROUP = re.compile("[0-9]+")
MOBILE = re.compile(
    r"(?<![0-9A-Za-z_])(?:\+?82[ .\-]{0,2}(?:\(0\)|0)?|0)1[016789][ .\-)]{0,2}[0-9]{3,4}[ .\-]{0,2}[0-9]{4}(?![0-9A-Za-z_])"
)
LANDLINE = re.compile(
    r"(?<![0-9A-Za-z_\-])\(?(?:\+?82[ .\-]{0,2}|0)(?:2|3[1-3]|4[1-4]|5[1-5]|6[1-4]|70|50[0-9]?)[ .\-)]{1,2}[0-9]{3,4}[ .\-]{1,2}[0-9]{4}(?![0-9A-Za-z_\-])"
)
ABROAD = re.compile(r"(?<![0-9A-Za-z_+])\+[1-9](?:[ .\-()]{0,2}[0-9]){8,14}(?![0-9A-Za-z_])")
ACCOUNT = re.compile(
    r"(?<![0-9A-Za-z_\-])(?:[0-9]{2,6}-[0-9]{2,6}-[0-9]{2,8}(?:-[0-9]{1,3})?|[0-9]{10,14})(?![0-9A-Za-z_\-])"
)
ACCOUNT_WORDS = re.compile(
    r"계좌|입금|송금|이체|예금주|은행|뱅크|농협|신협|수협|금고|口座|振込|银行|銀行|账号|账户|帳號|帳戶|(?i:account|acct|\bbank)"
)
BUSINESS = re.compile(r"(?<![0-9A-Za-z_\-])[0-9]{3}-[0-9]{2}-[0-9]{5}(?![0-9A-Za-z_\-])")
LICENCE = re.compile(r"(?<![0-9A-Za-z_\-])(?:1[1-9]|2[0-8])-[0-9]{2}-[0-9]{6}-[0-9]{2}(?![0-9A-Za-z_\-])")
PASSPORT = re.compile(r"(?<![0-9A-Za-z_])[A-Z](?:[0-9]{8}|[0-9]{3}[A-Z][0-9]{4}|[A-Z][0-9]{7})(?![0-9A-Za-z_])")
PASSPORT_WORDS = re.compile(r"여권|旅券|护照|護照|パスポート|(?i:passport)")
MAIL_NAME = re.compile(r"[A-Za-z0-9._%+\-]+")
MAIL_HOST = re.compile(r"(?:[A-Za-z0-9](?:[A-Za-z0-9\-]{0,61}[A-Za-z0-9])?\.){1,8}[A-Za-z]{2,24}(?![A-Za-z0-9])")
TOKENS = re.compile(
    r"(?<![0-9A-Za-z])(?:sk-[A-Za-z0-9_\-]{16,}|(?:AKIA|ASIA)[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{22,}"
    r"|glpat-[A-Za-z0-9_\-]{20,}|xox[abeoprs]-[A-Za-z0-9\-]{10,}|AIza[0-9A-Za-z_\-]{35}|hf_[A-Za-z0-9]{30,}|nvapi-[A-Za-z0-9_\-]{20,}"
    r"|eyJ[A-Za-z0-9_\-]{8,}\.eyJ[A-Za-z0-9_\-]{8,}\.[A-Za-z0-9_\-]*)"
)
PRIVATE = re.compile(r"-----BEGIN [A-Z ]{0,30}PRIVATE KEY-----.*?(?:-----END [A-Z ]{0,30}PRIVATE KEY-----|\Z)", re.S)
PRIVATE_ENDS = re.compile(r"-----END [A-Z ]{0,30}PRIVATE KEY-----")
NAMED = re.compile(
    r"(?i:api[_\- ]?key|access[_\- ]?key|secret|token|passwd|password|비밀번호|암호|パスワード|密码|密碼)[\"']?[ ]{0,3}[=:][ ]{0,3}[\"']?"
    r"((?:Bearer )?[^\s\"'<>,;\[\]{}]{8,512})"
)
BEARER = re.compile(r"(?<![A-Za-z])[Bb]earer ([A-Za-z0-9_\-.=+/]{16,2048})")
# How long an IBAN is, by its country (ISO 13616).
IBAN_LENGTHS = {
    country: length
    for length, countries in {
        15: "NO", 16: "BE", 18: "DK FI FK FO GL NL SD", 19: "MK SI", 20: "AT BA EE KZ LT LU MN XK", 21: "CH HR LI LV", 22: "BG BH CR DE GB GE IE ME RS VA",
        23: "AE GI IL IQ OM SO TL", 24: "AD CZ ES MD PK RO SA SE SK TN VG", 25: "LY PT ST", 26: "IS TR", 27: "BI DJ FR GR IT MC MR SM",
        28: "AL AZ BY CY DO GT HU LB NI PL SV", 29: "BR EG PS QA UA", 30: "JO KW MU YE", 31: "MT SC", 32: "LC", 33: "RU",
    }.items()
    for country in countries.split()
}  # fmt: skip
IBAN_HEAD = re.compile(r"(?<![0-9A-Za-z_])([A-Za-z]{2})[0-9]{2}(?=[ \-]?[0-9A-Za-z]|[ \-]?\Z)")
IBAN_LONGEST = 70
IPV4 = re.compile(r"(?<![0-9A-Za-z_.])(?:(?:25[0-5]|2[0-4][0-9]|1?[0-9]?[0-9])\.){3}(?:25[0-5]|2[0-4][0-9]|1?[0-9]?[0-9])(?![0-9A-Za-z_]|\.[0-9])")
IPV6 = re.compile(r"(?<![0-9A-Za-z_:.])(?=[0-9A-Fa-f]{0,4}:)[0-9A-Fa-f:]{3,39}(?![0-9A-Za-z_:])")
BASE64 = re.compile(r"(?<![A-Za-z0-9+/_\-])(?:[A-Za-z0-9+/]{16,}|[A-Za-z0-9_\-]{16,})={0,2}(?![A-Za-z0-9+/_\-=])")


def _near(words, text, start, back=40):
    return words.search(text, max(0, start - back), start) is not None


def _tail(chars, text, end, longest):
    """How many characters of these a text has before a place."""
    m = chars.match(text[max(0, end - longest) : end][::-1])
    return m.end() if m else 0


def resident(text):
    """A resident or foreigner registration number, with its check digit. Those given since October 2020 have none:
    of them the date of birth tells some, and a word before it the others."""
    for m in RESIDENT.finditer(text):
        n = [int(c) for c in m.group() if c.isdigit()]
        total = sum(a * b for a, b in zip(n, (2, 3, 4, 5, 6, 7, 8, 9, 2, 3, 4, 5)))
        checked = ((13 if n[6] >= 5 else 11) - total % 11) % 10 == n[12]
        born_since = n[6] in (3, 4, 7, 8) and m.group(1) + m.group(2) >= "2010"
        if checked or born_since or _near(RESIDENT_WORDS, text, m.start()):
            yield m.span()


def luhn(digits):
    total = 0
    for i, c in enumerate(reversed(digits)):
        n = int(c) * (1 + i % 2)
        total += n - 9 if n > 9 else n
    return total % 10 == 0


def _issuer(d):
    n, two, four = len(d), int(d[:2]), int(d[:4])
    return (
        (d[0] == "4" and n in (13, 16, 19))
        or (n == 16 and (51 <= two <= 55 or 2221 <= four <= 2720 or two == 35 or d[0] == "9"))
        or (n == 15 and two in (34, 37))
        or (n == 14 and two in (30, 36, 38, 39))
        or (d[0] == "6" and 16 <= n <= 19)
    )


def card(text):
    """A card number with its check digit, in one piece or in groups, also beside other numbers."""
    for run in RUN.finditer(text):
        groups = [g.span() for g in GROUP.finditer(text, *run.span())]
        i = 0
        while i < len(groups):
            digits, found = "", None
            for j in range(i, min(i + 19, len(groups))):
                digits += text[slice(*groups[j])]
                if len(digits) > 19:
                    break
                if len(digits) >= 13 and _issuer(digits) and len(set(digits)) > 1 and luhn(digits):
                    found = j
            if found is None:
                i += 1
            else:
                yield groups[i][0], groups[found][1]
                i = found + 1


def phone(text):
    for form in (MOBILE, LANDLINE, ABROAD):
        for m in form.finditer(text):
            yield m.span()


def _is_business(text):
    n = [int(c) for c in text if c.isdigit()]
    total = sum(a * b for a, b in zip(n, (1, 3, 7, 1, 3, 7, 1, 3))) + n[8] * 5 // 10 + n[8] * 5 % 10
    return (10 - total % 10) % 10 == n[9]


def business(text):
    for m in BUSINESS.finditer(text):
        if _is_business(m.group()):
            yield m.span()


def account(text):
    """No check digit is common to all banks, so a word before the number has to say what it is."""
    for m in ACCOUNT.finditer(text):
        if 10 <= sum(c.isdigit() for c in m.group()) <= 16 and _near(ACCOUNT_WORDS, text, m.start()):
            yield m.span()


def licence(text):
    for m in LICENCE.finditer(text):
        yield m.span()


def passport(text):
    for m in PASSPORT.finditer(text):
        if _near(PASSPORT_WORDS, text, m.start()):
            yield m.span()


def mail(text):
    i = text.find("@")
    while i >= 0:
        name, host = _tail(MAIL_NAME, text, i, 64), MAIL_HOST.match(text, i + 1)
        if name and host:
            yield i - name, host.end()
        i = text.find("@", i + 1)


def secret(text):
    for m in TOKENS.finditer(text):
        yield m.span()
    if "-----BEGIN" in text:
        for m in PRIVATE.finditer(text):
            yield m.span()
    for form in (NAMED, BEARER):
        for m in form.finditer(text):
            value = m.group(1)
            # "password: required" is no password.
            if DIGIT.search(value) and any(c.isalpha() for c in value):
                yield m.span(1)


def _iban_at(text, m):
    """The characters of a number that begins at a match of IBAN_HEAD, how many it has to have, and where it ends."""
    length = IBAN_LENGTHS.get(m.group(1).upper(), 0)
    chars, end, i = m.group(), m.end(), m.end()
    while len(chars) < length and i < len(text):
        i += text[i] in " -"
        if i == len(text) or not (text[i].isascii() and text[i].isalnum()):
            break
        chars, i = chars + text[i], i + 1
        end = i
    return chars, length, end


def iban(text):
    """An international account number with its check digits, in one piece or in groups."""
    past = 0
    for m in IBAN_HEAD.finditer(text):
        if m.start() < past:
            continue
        chars, length, end = _iban_at(text, m)
        # What follows the number may read like one more group of it, but not like more of its last one.
        if not length or len(chars) < length or _word(text[end : end + 1]):
            continue
        if int("".join(str(int(c, 36)) for c in chars[4:] + chars[:4])) % 97 == 1:
            yield m.start(), end
            past = end


def address(text):
    """An IPv4 or IPv6 address, but for those that every machine has for itself. The IPv6 ones are of the ranges in
    use: a::b is one by its form, and a name in C++."""
    for m in IPV4.finditer(text):
        if not m.group().startswith(("0.", "127.")):
            yield m.span()
    if "::" not in text and text.count(":") < 7:
        return
    for m in IPV6.finditer(text):
        try:
            first = int(ipaddress.IPv6Address(m.group())) >> 112
        except ValueError:
            continue
        if 0x2000 <= first < 0x4000 or first >= 0xFC00 or first == 0x64:
            yield m.span()


FORMS = {
    "ResidentNumber": resident,
    "CardNumber": card,
    "PhoneNumber": phone,
    "AccountNumber": account,
    "Email": mail,
    "Secret": secret,
    "PassportNumber": passport,
    "DriverLicense": licence,
    "BusinessNumber": business,
    "IBAN": iban,
    "IPAddress": address,
}
NUMBERS = {"ResidentNumber", "CardNumber", "PhoneNumber", "AccountNumber", "DriverLicense", "BusinessNumber"}
NUMBER_TAIL = re.compile(r"[0-9 .\-()+]+")
WORD_TAIL = re.compile(r"[A-Za-z0-9_\-.+/=@%&#;:~\\]+")
KEY_TAIL = re.compile(r"(?:-{1,5}|-----B[A-Z ]{0,40}-{0,5})\Z")
BEARER_TAIL = re.compile(r"(?i:bearer) ?\Z")
LONGEST_NUMBER, LONGEST_WORD, LONGEST_TOKEN = 60, 512, 8192


def hidden(text, kinds):
    """A Base64 word with one of the built-in forms in it."""
    for m in BASE64.finditer(text):
        word = m.group().rstrip("=")
        if len(word) > 65536:
            continue
        try:
            data = base64.urlsafe_b64decode(word.replace("+", "-").replace("/", "_") + "=" * (-len(word) % 4)).decode()
        except (binascii.Error, ValueError):
            continue
        read = Text(data).read
        for kind in kinds:
            if next(iter(FORMS[kind](read)), None):
                yield kind, m.span()


def _engine(pattern):
    try:
        return SchemaValidator(core_schema.str_schema(pattern=pattern, regex_engine="rust-regex")).isinstance_python
    except SchemaError:
        raise ValueError("not a regular expression") from None


class Linear:
    """A company's pattern. Rust's engine says only whether it is there, so the place is found with some more
    questions, of which there are few, as the length is bounded."""

    WINDOW = 2048

    def __init__(self, pattern, length, whole_word=False, excepts=False):
        self.length, self.whole_word, self.excepts = length, whole_word, excepts
        self.any, self.all = _engine(f"(?:{pattern})"), _engine(f"^(?:{pattern})$")
        if self.any(""):
            raise ValueError("a pattern that matches nothing")

    def places(self, text):
        if not self.any(text):
            return
        at, found = 0, 0
        while at < len(text):
            ends = min(len(text), at + self.WINDOW)
            window = text[at:ends]
            if not self.any(window):
                # One may lie across the end of the window.
                at = ends if ends == len(text) else ends - self.length + 1
                continue
            if found == MOST:
                if not self.excepts:
                    # Of an exception it is the other way round: the rest is looked at.
                    yield at, len(text)
                return
            # The shortest beginning with a match in it ends where that match can end first.
            low, high = 0, len(window)
            while low < high:
                middle = (low + high) // 2
                if self.any(window[:middle]):
                    high = middle
                else:
                    low = middle + 1
            first = next((s for s in range(max(0, low - self.length), low) if self.all(window[s:low])), low - 1) + at
            low += at
            last = next((e for e in range(min(len(text), first + self.length), low, -1) if self.all(text[first:e])), low)
            found += 1
            if self.whole_word and (_joined(text, first) or _joined(text, last)):
                at = first + 1
            else:
                yield first, last
                at = last


def _word(c):
    return c != "" and c.isascii() and (c.isalnum() or c == "_")


def _joined(text, i):
    return 0 < i < len(text) and _word(text[i - 1]) and _word(text[i])


def _lower(text):
    low = text.lower()
    return low if len(low) == len(text) else "".join(c.lower() if len(c.lower()) == 1 else c for c in text)


class Words:
    """A company's words, whatever their case. In other words too, as Korean puts its particles behind."""

    def __init__(self, words):
        self.words = sorted({_lower(Text(w).read) for w in words if w.strip()}, key=len, reverse=True)
        self.length = len(self.words[0]) if self.words else 0
        self.any = _engine("|".join(map(_quoted, self.words))) if self.words else None

    def places(self, text):
        low = _lower(text)
        if self.any is None or not self.any(low):
            return
        for word in self.words:
            i = low.find(word)
            while i >= 0:
                yield i, i + len(word)
                i = low.find(word, i + len(word))


def _quoted(word):
    return "".join("\\" + c if c in r"\.+*?()|[]{}^$#&-~" else c for c in word)


class Exceptions:
    """What the company leaves out of a rule: texts, and patterns, which run in the same engine as its rules."""

    def __init__(self, specs):
        self.phrases = [(_lower(Text(e["text"]).read), bool(e.get("exact"))) for e in specs if not e.get("pattern")]
        self.patterns = [Linear(e["text"], int(e["length"]), excepts=True) for e in specs if e.get("pattern")]
        self.length = max([len(p) for p, _ in self.phrases] + [p.length for p in self.patterns], default=0)

    def __bool__(self):
        return bool(self.phrases or self.patterns)

    def reader(self, read):
        """What tells of the places in a text whether they are excepted."""
        low, spans = _lower(read), [s for p in self.patterns for s in p.places(read)]

        def excepted(start, end):
            for phrase, exact in self.phrases:
                if exact:
                    if low[start:end] == phrase:
                        return True
                elif low.find(phrase, max(0, start - len(phrase) + 1), end + len(phrase) - 1) >= 0:
                    return True
            return any(s < end and start < e for s, e in spans)

        return excepted

    def without(self, raw):
        """A text without the parts that are excepted, for a model that checks; None where it has none of them."""
        text = Text(raw)
        low, spans = _lower(text.read), [s for p in self.patterns for s in p.places(text.read)]
        for phrase, exact in self.phrases:
            if exact:
                if low.strip() == phrase.strip():
                    return ""
                continue
            i = low.find(phrase)
            while i >= 0:
                spans.append((i, i + len(phrase)))
                i = low.find(phrase, i + len(phrase))
        if not spans:
            return None
        out, at = [], 0
        for start, end in sorted(spans):
            start, end = text.start(start), text.end(end)
            if end > at:
                out.append(raw[at : max(at, start)])
                at = end
        return " ".join([*out, raw[at:]]).strip()


class Rule:
    """One thing that a policy looks for."""

    def __init__(self, policy, spec, labels):
        self.policy, self.kind, self.name = policy["name"], spec["kind"], spec.get("name", "")
        self.stage, self.action, self.on = spec.get("stage", "Pattern"), spec["action"], frozenset(spec["on"])
        self.spec = spec
        self.label = spec.get("label") or labels.get(self.kind) or f"[{self.kind}]"
        # One without a kind is for all that the gateway itself looks for.
        self.exceptions = Exceptions(
            [
                e
                for e in policy.get("exceptions") or ()
                if (e["kind"] == self.kind and (e.get("name") or self.name) == self.name if e.get("kind") else self.stage == "Pattern")
            ]
        )
        self.finder = None
        if self.action not in RANK:
            raise ValueError(f"no action {self.action}")
        if self.stage != "Pattern":
            return
        if self.kind == "Custom":
            self.finder = Linear(spec["pattern"], int(spec["length"]), bool(spec.get("wholeWord")))
        elif self.kind == "Words":
            self.finder = Words(spec["words"])
        elif self.kind not in FORMS:
            raise ValueError(f"no form {self.kind}")


class Rules:
    """The forms that some policies look for in one kind of text."""

    def __init__(self, rules):
        self.rules = [r for r in rules if r.stage == "Pattern"]
        self.changes = any(r.action != RECORD for r in self.rules)
        self.kinds = {r.kind for r in self.rules if r.finder is None}
        self.numbers = bool(self.kinds & NUMBERS)
        self.length = max((r.finder.length for r in self.rules if r.finder), default=0)
        self.phrase = max((r.exceptions.length for r in self.rules), default=0)

    def find(self, text):
        """The findings in a Text, in the places of the text as written."""
        if not self.rules:
            return []
        read, places = text.read, {kind: [] for kind in self.kinds}
        for kind in self.kinds:
            places[kind] += FORMS[kind](read)
        if self.kinds:
            for kind, span in hidden(read, self.kinds):
                places[kind].append(span)
        if places.get("AccountNumber"):
            # What has a form of its own is that.
            others = [s for k in ("ResidentNumber", "PhoneNumber", "CardNumber", "BusinessNumber", "IBAN") for s in FORMS[k](read)]
            places["AccountNumber"] = [s for s in places["AccountNumber"] if not any(o[0] < s[1] and s[0] < o[1] for o in others)]
        found = []
        for rule in self.rules:
            excepted = None
            for start, end in rule.finder.places(read) if rule.finder else places[rule.kind]:
                if rule.exceptions:
                    excepted = excepted or rule.exceptions.reader(read)
                    if excepted(start, end):
                        continue
                found.append(Finding(text.start(start), text.end(end), rule))
        return found

    def hold(self, text):
        """Where the end of a text begins that more text may make into a finding."""
        read, n = text.read, len(text.read)
        at = n
        if self.numbers:
            tail = read[n - _tail(NUMBER_TAIL, read, n, LONGEST_NUMBER) :]
            at = min(at, n - len(tail.lstrip(" .)")))
        if self.kinds:
            word = _tail(WORD_TAIL, read, n, LONGEST_TOKEN)
            if word > LONGEST_WORD and "eyJ" not in read[n - word : n - word + 40]:
                word = LONGEST_WORD
            at = min(at, n - word)
        if "IBAN" in self.kinds:
            for m in IBAN_HEAD.finditer(read, max(0, n - IBAN_LONGEST)):
                chars, length, end = _iban_at(read, m)
                if len(chars) < length and n - end < 2:
                    # It has more groups to come, if it is one.
                    at = min(at, m.start())
                    break
        if "Secret" in self.kinds:
            begins = read.rfind("-----BEGIN")
            if begins >= 0 and not PRIVATE_ENDS.search(read, begins):
                at = min(at, begins)
            for form in (KEY_TAIL, BEARER_TAIL):
                if m := form.search(read, max(0, n - 60)):
                    at = min(at, m.start())
        if self.length:
            at = min(at, max(0, n - self.length))
        raw = text.start(at) if at < n else len(text.raw)
        cut = CUT.search(text.raw, max(0, len(text.raw) - 10))
        return min(raw, cut.start()) if cut else raw


def settle(found):
    """Of findings in the same place the strictest, and of those the longest, for all of the place."""
    out = []
    for f in sorted(found, key=lambda f: (f.start, -f.end)):
        if not out or f.start >= out[-1].end:
            out.append(f)
            continue
        last = out[-1]
        better = (RANK[f.rule.action], f.end - f.start) > (RANK[last.rule.action], last.end - last.start)
        if RANK[f.rule.action] and RANK[last.rule.action]:
            out[-1] = Finding(last.start, max(last.end, f.end), f.rule if better else last.rule)
        elif better:
            out[-1] = f
    return out


JSON_BEGINS = re.compile(r"\s*(?:\{\s*(?:[\"}]|\Z)|\[\s*(?:[\[{\"\-0-9\]]|true|false|null|\Z))")
DECIMALS = re.compile(r"(?:\.[0-9]+)?(?:[eE][+\-]?[0-9]+)?")
QUOTE = re.compile(r"\\(?:.|\Z)|\"", re.S)


class Quotes:
    """Whether a place in a JSON text is in a string. A label in the place of a number needs quotes."""

    def __init__(self, sure=False):
        self.sure, self.head, self.inside, self.escaped = sure, "", False, False

    def feed(self, piece):
        if len(self.head) < 64:
            self.head += piece[:64]
        if self.escaped and piece:
            piece, self.escaped = piece[1:], False
        for m in QUOTE.finditer(piece):
            if m.group() == '"':
                self.inside = not self.inside
            elif m.end() - m.start() == 1:
                self.escaped = True

    def bare(self):
        """Whether the place is one of a number, and not of a string."""
        return not self.inside and (self.sure or JSON_BEGINS.match(self.head) is not None)


def masked(raw, found, quotes):
    """The text with a label in the place of each finding that is to be masked."""
    out, at = [], 0
    for f in found:
        if f.rule.action == RECORD:
            continue
        before, label, end = raw[at : f.start], f.rule.label, f.end
        quotes.feed(before)
        if quotes.bare():
            # All of the number, with its sign and its decimals.
            before, label, end = before.removesuffix("-"), f'"{label}"', DECIMALS.match(raw, end).end()
        out += (before, label)
        at = end
    quotes.feed(raw[at:])
    out.append(raw[at:])
    return "".join(out)


class Channel:
    """One text that comes in pieces. feed gives what may go out by now, and what was found in it. With labels, each
    finding has some words around it, masked."""

    def __init__(self, rules, json_text=False, labels=None):
        self.rules, self.labels, self.quotes, self.sent, self.held = rules, labels, Quotes(json_text), "", ""

    def feed(self, piece, last=False):
        if not self.rules.rules:
            return piece, []
        self.held += piece
        if not self.held:
            return "", []
        base = len(self.sent)
        text = Text(self.sent + self.held)
        size = len(text.raw)
        found = [f for f in self.rules.find(text) if f.end > base]
        cut = size
        if not last:
            cut = max(base, self.rules.hold(text))
            for f in sorted(found, key=lambda f: -f.start):
                # A phrase that is an exception may go on after the finding.
                if f.end > cut or f.end > size - self.rules.phrase:
                    cut = min(cut, max(base, f.start))
            if text.raw[max(base, cut - 1) : cut] == "-":
                cut -= 1  # the sign of a number
        done = settle([f for f in found if f.end <= cut])
        for f in done:
            if self.labels is not None:
                f.text = excerpt(text.raw[:cut], found, f, self.labels)
            f.start, f.end = max(f.start, base) - base, f.end - base
        raw = self.held[: cut - base]
        self.sent, self.held = (self.sent + raw)[-CONTEXT:], self.held[cut - base :]
        return masked(raw, done, self.quotes), done


def whole(rules, pieces, json_text=False, labels=None):
    """The same for texts that belong together, as the parts of one message, all at once."""
    raw = "".join(pieces)
    found = settle(rules.find(Text(raw)))
    if labels is not None:
        for f in found:
            f.text = excerpt(raw, found, f, labels)
    if all(f.rule.action == RECORD for f in found):
        return pieces, found
    if len(pieces) == 1:
        return [masked(raw, found, Quotes(json_text))], found
    out, begins = [], 0
    for piece in pieces:
        ends, at, text = begins + len(piece), begins, []
        for f in found:
            if f.rule.action == RECORD or f.end <= begins or f.start >= ends:
                continue
            text.append(raw[at : max(at, f.start)])
            # One that began in the part before has its label there.
            if f.start >= begins:
                text.append(f.rule.label)
            at = min(ends, f.end)
        text.append(raw[at:ends])
        out.append("".join(text))
        begins = ends
    return out, found


class _Label:
    action = MASK

    def __init__(self, label):
        self.label = label


def excerpt(raw, found, f, labels, around=40):
    """Some words around a finding, in which everything found, and all that has a built-in form, is masked."""
    shift = max(0, f.start - around - 200)
    # Wider than what is shown, so that a number at the edge is seen whole.
    wide = raw[shift : f.end + around + 200]
    marks = [
        Finding(max(0, g.start - shift), min(len(wide), g.end - shift), _Label(g.rule.label))
        for g in found
        if g.end > shift and g.start < shift + len(wide)
    ]
    text = Text(wide)
    spans = [(kind, span) for kind, form in FORMS.items() for span in form(text.read)] + list(hidden(text.read, FORMS))
    marks += [Finding(text.start(s), text.end(e), _Label(labels.get(kind) or f"[{kind}]")) for kind, (s, e) in spans]
    first, last = max(0, f.start - around - shift), min(len(wide), f.end + around - shift)
    out, at = [], first
    for m in settle(marks):
        if m.end <= first or m.start >= last:
            continue
        out += (wide[at : max(at, m.start)], m.rule.label)
        at = m.end
    out.append(wide[at : max(at, last)])
    # Digits alone at an edge may be a part of a number.
    shown = re.sub(r"\A[0-9.\- ]+|[0-9.\- ]+\Z", "", "".join(out))
    return re.sub(r"\s+", " ", shown).strip()[:300]
