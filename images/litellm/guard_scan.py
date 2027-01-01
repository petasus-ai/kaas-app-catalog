# What charts/litellm/files/petasus_guard_scan.py finds and masks, alone and in pieces. Run in the image, as make
# test-image-litellm does, with the chart's files at /plugin. The numbers here are made up.
import base64
import json
import random
import sys
import time

sys.path.insert(0, "/plugin")
import petasus_guard_scan as g

LABELS = {k: f"[{k}]" for k in g.FORMS}


def rrn(front, sex="1", serial="23456"):
    n = [int(c) for c in front + sex + serial]
    total = sum(a * b for a, b in zip(n, (2, 3, 4, 5, 6, 7, 8, 9, 2, 3, 4, 5)))
    return f"{front}-{sex}{serial}{((13 if int(sex) >= 5 else 11) - total % 11) % 10}"


def rules(*specs, **policy):
    p = {"name": "p", **policy}
    return g.Rules([g.Rule(p, {"action": "Mask", "on": ["Question"], **s}, LABELS) for s in specs])


ALL = rules(*({"kind": k} for k in g.FORMS))


def mask(text, r=ALL, json_text=False):
    return g.whole(r, [text], json_text)[0][0]


def pieces(text, cuts, r=ALL, json_text=False):
    c, out, last = g.Channel(r, json_text), "", 0
    for cut in [*sorted(cuts), len(text)]:
        out += c.feed(text[last:cut])[0]
        last = cut
    return out + c.feed("", last=True)[0]


failed = 0


def same(got, want, what):
    global failed
    if got != want:
        failed += 1
        print(f"FAIL {what}\n  got  {got!r}\n  want {want!r}")


R, F = rrn("900101"), rrn("850315", "5")
RL, CL, PL, ML, SL, AL = (f"[{k}]" for k in ("ResidentNumber", "CardNumber", "PhoneNumber", "Email", "Secret", "AccountNumber"))
IB, IP = "[IBAN]", "[IPAddress]"
WRONG = R[:-1] + str((int(R[-1]) + 1) % 10)
CARD = "4111-1111-1111-1111"
KEY = "sk-abcdEFGH1234567890abcd"
full = lambda s: "".join(chr(ord(c) + 0xFEE0) if "!" <= c <= "~" else c for c in s)
CASES = {
    f"제 번호는 {R}입니다": f"제 번호는 {RL}입니다",
    f"외국인 {F}": f"외국인 {RL}",
    R.replace("-", ""): RL,
    f"코드 {WRONG}": f"코드 {WRONG}",
    f"주민번호 {WRONG}": f"주민번호 {RL}",
    "아이 210305-3123456": f"아이 {RL}",
    f"날짜 901301-1234567": "날짜 901301-1234567",
    f"카드 {CARD}로": f"카드 {CL}로",
    "카드 4111 1111 1111 1111 끝": f"카드 {CL} 끝",
    "4111111111111112": "4111111111111112",
    "378282246310005 5555555555554444": f"{CL} {CL}",
    f"12 34 {CARD} 56": f"12 34 {CL} 56",
    "전화 010-1234-5678.": f"전화 {PL}.",
    "01012345678 +82 10-1234-5678 +82-(0)10-1234-5678": f"{PL} {PL} {PL}",
    "02-123-4567, 031) 123-4567": f"{PL}, {PL}",
    "대표 1588-1234, 2026-12-31 10:20:30, 버전 1.115.4": "대표 1588-1234, 2026-12-31 10:20:30, 버전 1.115.4",
    "서버 192.168.10.120:8080, 10.0.0.0/8, 127.0.0.1, 10.0.0.1.": f"서버 {IP}:8080, {IP}/8, 127.0.0.1, {IP}.",
    "1.2.3.4.5 256.1.1.1 v1.2.3.4": "1.2.3.4.5 256.1.1.1 v1.2.3.4",
    "주소 2001:db8::8a2e:370:7334, fe80::1, ::1": f"주소 {IP}, {IP}, ::1",
    "2001:0db8:85a3:0000:0000:8a2e:0370:7334 std::vector a::b 00:1a:2b:3c:4d:5e": f"{IP} std::vector a::b 00:1a:2b:3c:4d:5e",
    "IBAN DE89 3704 0044 0532 0130 00 로 송금": f"IBAN {IB} 로 송금",
    "GB82WEST12345698765432, gb82-west-1234-5698-7654-32": f"{IB}, {IB}",
    "BE71 0961 2345 6769 THIS WEEK": f"{IB} THIS WEEK",
    "NO12 and FR14 2004 1010 0505 0001 3M02 606": f"NO12 and {IB}",
    "DE89 3704 0044 0532 0130 01, ZZ89 3704 0044 0532 0130 00": "DE89 3704 0044 0532 0130 01, ZZ89 3704 0044 0532 0130 00",
    "tel +1 (415) 555-0132 now": f"tel {PL} now",
    "a.b+c@mail.example.co.kr, x@y": f"{ML}, x@y",
    "입금 계좌는 110-234-567890 입니다": f"입금 계좌는 {AL} 입니다",
    "주문 번호 110-234-567890의 배송": "주문 번호 110-234-567890의 배송",
    "사업자 220-81-62517": "사업자 [BusinessNumber]",
    "사업자 220-81-62518": "사업자 220-81-62518",
    "면허 11-12-345678-90": "면허 [DriverLicense]",
    "여권 M12345678, 모델 M12345678": "여권 [PassportNumber], 모델 [PassportNumber]",
    "모델 M12345678": "모델 M12345678",
    f"OPENAI_API_KEY={KEY}": f"OPENAI_API_KEY={SL}",
    'password: "hunter2hunter2"': f'password: "{SL}"',
    "password: required, max_tokens=1000": "password: required, max_tokens=1000",
    "AKIAIOSFODNN7EXAMPLE": SL,
    "-----BEGIN RSA PRIVATE KEY-----\nMIIabc\nxyz\n-----END RSA PRIVATE KEY----- 뒤": f"{SL} 뒤",
    # Other ways to write the same.
    full(f"번호 {R}"): f"번호 {RL}",
    "카드 4111\u200b-1111\u2011-1111-1111".replace("\u2011-", "\u2011"): f"카드 {CL}",
    "٠١٠-١٢٣٤-٥٦٧٨": PL,
    "𝟎𝟏𝟎-𝟏𝟐𝟑𝟒-𝟓𝟔𝟕𝟖": PL,
    "010%2D1234%2D5678": PL,
    "&#48;10-1234-567&#x38;": PL,
    "a%40example.com": ML,
    "\\u0030\\u0031\\u0030-1234-5678": PL,
    "번호\\n010-1234-5678\\n끝": f"번호\\n{PL}\\n끝",
    base64.b64encode(f"주민번호 {R}".encode()).decode(): RL,
    "3f2504e0-4f89-11d3-9a0c-0305e82c3301 " + "ab12" * 16: "3f2504e0-4f89-11d3-9a0c-0305e82c3301 " + "ab12" * 16,
}
for text, want in CASES.items():
    same(mask(text), want, text[:60])
    for i in range(len(text) + 1):
        got = pieces(text, [i])
        if got != want:
            same(got, want, f"in two pieces at {i}: {text[:40]}")
            break
    same(pieces(text, range(len(text))), want, f"one character at a time: {text[:40]}")

# --- JSON stays JSON, and a number becomes a text.
for value in (
    {"rrn": R, "n": 1.5, "list": [CARD, None, True]},
    {"card": 4111111111111111, "neg": -4111111111111111, "x": [4111111111111111, 2], "f": 4111111111111111.0},
    {f"key {R}": "a\\b\"c", "nested": {"m": "x@example.com", "t": "줄\n010-1234-5678"}},
    [4111111111111111],
    "010-1234-5678",
):
    for ascii_only in (True, False):
        text = json.dumps(value, ensure_ascii=ascii_only)
        out = mask(text, json_text=True)
        try:
            json.loads(out)
        except ValueError as e:
            same(str(e), "", f"JSON of {text} is {out}")
        if any(c in out for c in ("4111", R[-7:], "5678")):
            same(out, "", "something is left")
        for i in range(len(text)):
            if pieces(text, [i], json_text=True) != out:
                same(pieces(text, [i], json_text=True), out, f"JSON in two pieces at {i}")
                break
same(mask("[공지] 전화 010-1234-5678"), f"[공지] 전화 {PL}", "a text that begins with a bracket is no JSON")
same(mask('{"a": 4111111111111111}'), '{"a": "[CardNumber]"}', "an answer that is JSON")

# --- The parts of one message.
same(g.whole(ALL, ["번호 900101-", R[7:] + " 끝"])[0], [f"번호 {RL}", " 끝"], "a number across two parts")
same(g.whole(ALL, ["a ", "010-", "1234", "-5678", " b"])[0], ["a ", PL, "", "", " b"], "a number across four parts")

# --- A company's patterns and words, exceptions, and the strictest of several.
EMP = {"kind": "Custom", "name": "emp", "label": "[사번]", "pattern": "EMP-[0-9]{6}", "length": 10}
same(mask("x EMP-123456, EMP-12345 EMP-9999999", rules(EMP)), "x [사번], EMP-12345 [사번]9", "a pattern")
same(mask("EMP-9999999 EMP-123456", rules({**EMP, "wholeWord": True})), "EMP-9999999 [사번]", "a whole word")
LONG = {"kind": "Custom", "name": "l", "label": "[L]", "pattern": "a[0-9]{1,8}b?", "length": 10}
same(mask("zza123b a99 a1", rules(LONG)), "zz[L] [L] [L]", "the longest from the first place")
W = {"kind": "Words", "name": "w", "label": "[금칙어]", "words": ["프로젝트 오로라", "Nova.X", "ＡＢＣ"]}
same(mask("프로젝트 오로라의 일정, NOVA.x, novaax, abc", rules(W)), "[금칙어]의 일정, [금칙어], novaax, [금칙어]", "words")
for r, text in ((rules(EMP), "x EMP-123456, EMP-12345 EMP-9999999"), (rules(LONG), "zza123b a99 a1"), (rules(W), "프로젝트 오로라의 NOVA.x"),
                (rules(EMP, LONG, {"kind": "CardNumber"}), f"a1 {CARD} EMP-123456 a12")):
    for _ in range(200):
        cuts = random.sample(range(len(text)), random.randint(1, 8))
        same(pieces(text, cuts, r), mask(text, r), f"a pattern in pieces {sorted(cuts)}")
ex = rules({"kind": "PhoneNumber"}, exceptions=[{"text": "010-2231-8874의 보증"}, {"text": "010-1111-2222", "exact": True}])
text = "일련번호 010-2231-8874의 보증 기간, 010-2231-8874로 전화, 010-1111-2222"
same(mask(text, ex), f"일련번호 010-2231-8874의 보증 기간, {PL}로 전화, 010-1111-2222", "exceptions")
for i in range(len(text)):
    same(pieces(text, [i], ex), mask(text, ex), f"an exception in pieces at {i}")
ex = rules({"kind": "PhoneNumber"}, EMP, exceptions=[{"text": "010-2231-[0-9]{4}", "pattern": True, "length": 13}, {"text": "EMP-0{6}", "pattern": True, "length": 10, "kind": "Custom", "name": "emp"}])
text = "010-2231-8874, 010-2232-8874, EMP-000000, EMP-000001"
same(mask(text, ex), f"010-2231-8874, {PL}, EMP-000000, [사번]", "an exception by a pattern")
for i in range(len(text)):
    same(pieces(text, [i], ex), mask(text, ex), f"an exception by a pattern in pieces at {i}")
ex = rules({"kind": "PhoneNumber"}, EMP, exceptions=[{"text": "010-1111-2222", "kind": "PhoneNumber"}, {"text": "EMP-123456", "kind": "PhoneNumber"}])
same(mask("010-1111-2222 EMP-123456", ex), "010-1111-2222 [사번]", "an exception of one rule")
ex = rules({"kind": "PhoneNumber"}, exceptions=[{"text": "x", "pattern": True, "length": 1}])
same(mask("x" * (g.MOST + 9) + " 010-1111-2222", ex), "x" * (g.MOST + 9) + f" {PL}", "many exceptions leave nothing else out")
out = g.Exceptions([{"text": "시위 진압"}, {"text": "안전 기준", "exact": True}, {"text": "A-[0-9]{2}", "pattern": True, "length": 4}])
for text, want in {"시위 진압 장비": "장비", "진압 장비": None, "안전 기준": "", "안전 기준은": None, "규정 A-12, A-34을": "규정 , 을"}.items():
    got = out.without(text)
    same(got if got is None else " ".join(got.split()), want, f"the text without what is excepted: {text}")
same(g.Rule({"name": "p", "exceptions": [{"text": "aa"}, {"text": "bb", "kind": "Violence"}]}, {"kind": "Violence", "stage": "Safety", "action": "Block", "on": ["Question"]}, LABELS).exceptions.phrases, [("bb", False)], "a model's rule has the exceptions that name it")
both = rules({"kind": "PhoneNumber", "action": "Record"}, {"kind": "PhoneNumber", "action": "Block"}, {"kind": "PhoneNumber"})
same([f.rule.action for f in both.find(g.Text("010-1234-5678"))], ["Record", "Block", "Mask"], "all rules look")
same([f.rule.action for f in g.settle(both.find(g.Text("010-1234-5678")))], ["Block"], "the strictest holds")
same(mask("010-1234-5678", rules({"kind": "PhoneNumber", "action": "Record"})), "010-1234-5678", "recording changes nothing")

# --- Pieces of any size give what the whole text gives.
random.seed(7)
parts = list(CASES) + ["보통 글입니다. ", "plain words here ", "2026-12-31 ", "\n", "日本語の文章 ", "100% & 50% ", "\\n"]
for n in range(400):
    text = " / ".join(random.choice(parts) for _ in range(random.randint(2, 5)))
    if text.count("-----BEGIN") > 1:
        continue
    cuts = random.sample(range(len(text)), min(len(text), random.randint(1, 40)))
    if pieces(text, cuts) != mask(text):
        same(pieces(text, cuts), mask(text), f"pieces {sorted(cuts)} of {text!r}")

# --- The words around a finding hold nothing that is found, nor a part of it.
text = f"보내는 이 a.b@example.com 받는 이 010-1234-5678 카드 {CARD} 번호 {R} 그리고 010-9999-8888"
only = rules({"kind": "CardNumber"})
found = g.whole(only, [text], labels=LABELS)[1]
for secret in ("a.b@", "1234", "1111", R[-7:], "9999", "8888"):
    same(secret in found[0].text, False, f"the excerpt has {secret}: {found[0].text}")
same("카드 [CardNumber] 번호" in found[0].text, True, f"the excerpt: {found[0].text}")

# --- Time. A text made to be slow must not hold the gateway.
def slowest(what, limit, text, r=ALL, stream=False):
    begins = time.perf_counter()
    if stream:
        c = g.Channel(r)
        for i in range(0, len(text), 4):
            c.feed(text[i : i + 4])
        c.feed("", last=True)
    else:
        mask(text, r)
    took = time.perf_counter() - begins
    print(f"{what}: {len(text)} characters in {took * 1000:.1f} ms")
    if took > limit:
        same(took, limit, f"{what} takes too long")


hangul = "고객의 문의에 답하는 글을 정중하게 작성해 주세요. "
slowest("a question", 0.05, hangul * 20)
slowest("a long question", 0.5, hangul * 4000)
slowest("digits", 1.5, "1" * 100_000)
slowest("digits and spaces", 1.5, "1 " * 50_000)
slowest("groups of an IBAN", 1.5, "DE89 3704 " * 10_000)
slowest("colons", 1.5, "2001:" * 20_000 + "::")
slowest("dots", 1.5, "1.2.3." * 16_000)
slowest("what is excepted", 1.5, "010-2231-8874 " * 7_000, rules({"kind": "PhoneNumber"}, exceptions=[{"text": "010-[0-9]{4}-[0-9]{4}", "pattern": True, "length": 13}]))
slowest("numbers", 1.5, "4111-1111-1111-1112 " * 5000)
slowest("mail signs", 1.5, "a@" * 50_000)
slowest("one word", 1.5, "a" * 100_000)
slowest("key names", 1.5, "password: aaaaaaaa " * 5000)
slowest("full width", 1.5, full("a1-") * 33_000)
slowest("beginnings of keys", 1.5, "-----BEGIN PRIVATE KEY-----" * 4000)
evil = rules({"kind": "Custom", "pattern": "[ab]{0,60}a[ab]{0,60}b[ab]{0,60}c", "length": 183})
slowest("a pattern made to be slow", 1.5, "".join(random.choice("ab") for _ in range(100_000)), evil)
slowest("a pattern found everywhere", 1.5, "EMP-123456" * 10_000, rules(EMP))
slowest("a whole word found nowhere", 1.5, "EMP-1234567" * 10_000, rules({**EMP, "wholeWord": True}))
slowest("a thousand words", 1.5, (hangul + "금칙단어999 ") * 2000, rules({"kind": "Words", "words": [f"금칙단어{i}" for i in range(1000)]}))
slowest("a stream", 1.5, hangul * 100, ALL, stream=True)
slowest("a stream of one word", 3, "ab1" * 3000, ALL, stream=True)

print("failed:", failed)
sys.exit(1 if failed else 0)
