import asyncio
from types import SimpleNamespace
import unittest
from unittest.mock import AsyncMock, patch
from agent import Choice, clean, report, explore, READ, settings
import json


class Tests(unittest.TestCase):
    def test_endpoint(self):
        self.assertEqual(
            settings("legacy"), ("https://api.openai.com/v1", "gpt-4.1", "legacy")
        )
        for base in [
            "https://proxy.example.org/path/v1",
            "http://127.0.0.1:1234/v1",
            "http://192.168.1.20:8000/v1",
            "http://gateway.example.org/api/v1",
        ]:
            self.assertEqual(
                settings(
                    json.dumps(dict(base_url=base + "/", model="demo", key="test"))
                ),
                (base, "demo", "test"),
            )
        for base in [
            "ftp://example.org",
            "http://api.example.org:0/v1",
            "http://example.org/v1/responses",
            "https://a:b@example.org",
            "https://proxy.org/v1/chat/completions",
            "https://x.org/?token=123",
            "",
        ]:
            with self.assertRaises(ValueError):
                settings(json.dumps(dict(base_url=base, key="test")))

    def test_scope(self):
        for url in [
            "https://fake.org",
            "file:///a",
            "https://foo.org@fake.org/",
            "https://foo.org:123",
        ]:
            self.assertFalse(clean(url, "https://foo.org"))
        self.assertEqual(
            clean("https://www.foo.org/c?key=x#anchor", "https://foo.org"),
            "https://www.foo.org/c",
        )

    def test_evidence(self):
        c = Choice(
            next_id=-1, page=0, form=0, state="found", kind="contact", reason="支持回电"
        )
        for fields, risk, state in [
            (["tel Mobile *"], False, "found"),
            (["email Email"], False, "found"),
            (["tel Phone", "Monthly volume"], False, "review"),
            (["tel Phone"], True, "review"),
            (["text Name"], False, "review"),
        ]:
            p = dict(
                forms=[dict(fields=fields, risk=risk)],
                url="https://foo.org/",
                embeds=[],
            )
            self.assertEqual(report([p], c, set())["state"], state)
        self.assertEqual(report([], c, set())["state"], "empty")

    def test_navigation(self):
        url = "https://foo.org/"
        calls = []

        def cdp(method, **params):
            if method == "Page.navigate":
                calls.append(params["url"])
                return {}
            self.assertEqual(params["expression"], READ)
            return dict(
                result=dict(
                    value=dict(
                        url=calls[-1] if calls else url,
                        links=[
                            ["outside", "https://fake.org/"],
                            ["Talk", url + "call"],
                        ],
                        buttons=[],
                        forms=[dict(fields=["tel Phone"], risk=False)] if calls else [],
                        embeds=[],
                    )
                )
            )

        responses = [
            SimpleNamespace(
                output=Choice(
                    next_id=n,
                    page=p,
                    form=0,
                    state="found",
                    kind="contact",
                    reason="电话",
                )
            )
            for n, p in [(0, 0), (-1, 1)]
        ]
        with patch("asyncio.sleep", new=AsyncMock()):
            answer = asyncio.run(
                explore(
                    cdp,
                    url,
                    False,
                    SimpleNamespace(run=AsyncMock(side_effect=responses)),
                )
            )
        self.assertEqual(calls, [url + "call"])
        self.assertEqual(answer["url"], url + "call")
        self.assertIn("可留电话", answer["note"])
