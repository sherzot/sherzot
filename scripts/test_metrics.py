"""No network required: regression tests for the Terminal Green SVG generator."""
import collections
import datetime as dt
import unittest
import xml.etree.ElementTree as ET
from generate_metrics import generate, render_dashboard, streaks


class MetricsTests(unittest.TestCase):
    def setUp(self):
        self.today = dt.date(2026, 12, 5)
        self.start = self.today - dt.timedelta(days=364)
        self.repos = [{'stargazers_count': 2}, {'stargazers_count': 1}]
        self.days = collections.Counter({self.today: 2, self.today - dt.timedelta(days=1): 3})

    def test_expected_eight_svg_files_and_valid_xml(self):
        artifacts = generate((self.repos, collections.Counter({'Go': 200, 'TypeScript': 100}), self.days, self.start, self.today))
        self.assertEqual(set(artifacts), {
            f'{name}-{theme}.svg'
            for name in ('github-stats', 'top-languages', 'activity', 'dashboard')
            for theme in ('dark', 'light')
        })
        for name, svg in artifacts.items():
            with self.subTest(name=name):
                root = ET.fromstring(svg)
                self.assertEqual(root.tag, '{http://www.w3.org/2000/svg}svg')
                self.assertIn('viewBox', root.attrib)

    def test_empty_language_data_does_not_divide_by_zero(self):
        svg = render_dashboard((self.repos, collections.Counter(), self.days, self.start, self.today), 'dark')
        self.assertIn('No eligible language data', svg)
        ET.fromstring(svg)

    def test_untrusted_language_labels_are_escaped(self):
        svg = render_dashboard((self.repos, collections.Counter({'<script>&': 10}), self.days, self.start, self.today), 'light')
        self.assertNotIn('<script>', svg)
        self.assertIn('&lt;script&gt;&amp;', svg)
        ET.fromstring(svg)

    def test_streaks(self):
        self.assertEqual(streaks(self.days, self.start, self.today), (2, 2))
        self.assertEqual(streaks(collections.Counter(), self.start, self.today), (0, 0))

    def test_percentages_and_public_only_footnotes(self):
        svg = render_dashboard((self.repos, collections.Counter({'PHP': 50, 'Go': 50}), self.days, self.start, self.today), 'dark')
        self.assertIn('50.0%', svg)
        self.assertIn('FORKS + ARCHIVED EXCLUDED', svg)


if __name__ == '__main__':
    unittest.main()
