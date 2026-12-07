import base64
import unittest

from scripts.update_download_link import PREFIX, update_payload


class DownloadLinkTests(unittest.TestCase):
    def setUp(self):
        self.old = PREFIX + "v0.42.0/PhotoLiteFast_0.42.0_Windows_x64_Portable.zip"
        self.new = PREFIX + "v0.43.0/PhotoLiteFast_0.43.0_Windows_x64_Portable.zip"
        self.release = {"tag_name": "v0.43.0", "draft": False, "prerelease": False,
                        "assets": [{"name": self.new.rsplit("/", 1)[1], "browser_download_url": self.new}]}

    def readme(self, text):
        return {"sha": "original-sha", "content": base64.b64encode(text.encode()).decode()}

    def test_updates_both_links_without_touching_other_text(self):
        text = f'[Download]({self.old})\n<a href="{self.old}">ZIP</a>\nother'
        result = update_payload(self.release, self.readme(text))
        self.assertEqual(result["sha"], "original-sha")
        self.assertEqual(base64.b64decode(result["content"]).decode(), text.replace(self.old, self.new))

    def test_already_current_no_commit(self):
        self.assertIsNone(update_payload(self.release, self.readme(self.new)))

    def test_missing_asset_rejected(self):
        self.release["assets"] = []
        with self.assertRaises(ValueError):
            update_payload(self.release, self.readme(self.old))

    def test_prerelease_rejected(self):
        self.release["prerelease"] = True
        with self.assertRaises(ValueError):
            update_payload(self.release, self.readme(self.old))


if __name__ == "__main__":
    unittest.main()
