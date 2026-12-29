import asyncio
from types import SimpleNamespace
import unittest
from unittest.mock import AsyncMock, patch
from agent import Choice, clean, report, explore, READ


class Tests(unittest.TestCase):
    def test_scope(self):
        for url in ["https://fake.org", "file:///a", "https://foo.org@fake.org/", "https://foo.org:123"]:
            self.assertFalse(clean(url, "https://foo.org"))
        self.assertEqual(
            clean("https://www.foo.org/c?key=x#anchor", "https://foo.org"), "https://www.foo.org/c"
        )

    def test_evidence(self):
        c = Choice(next_id=-1, page=0, form=0, state="found", kind="contact", reason="支持回电")
        for fields, risk, state in [
            (["tel Mobile *"], False, "found"),
            (["email Email"], False, "found"),
            (["tel Phone", "Monthly volume"], False, "review"),
            (["tel Phone"], True, "review"),
            (["text Name"], False, "review"),
        ]:
            p = dict(forms=[dict(fields=fields, risk=risk)], url="https://foo.org/", embeds=[])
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
                        links=[["outside", "https://fake.org/"], ["Talk", url + "call"]],
                        buttons=[],
                        forms=[dict(fields=["tel Phone"], risk=False)] if calls else [],
                        embeds=[],
                    )
                )
            )

        responses = [
            SimpleNamespace(
                output=Choice(next_id=n, page=p, form=0, state="found", kind="contact", reason="电话")
            )
            for n, p in [(0, 0), (-1, 1)]
        ]
        with patch("asyncio.sleep", new=AsyncMock()):
            answer = asyncio.run(
                explore(cdp, url, False, SimpleNamespace(run=AsyncMock(side_effect=responses)))
            )
        self.assertEqual(calls, [url + "call"])
        self.assertEqual(answer["url"], url + "call")
        self.assertIn("可留电话", answer["note"])
