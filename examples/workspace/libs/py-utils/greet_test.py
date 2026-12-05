import unittest

from greet import greet


class GreetTest(unittest.TestCase):
    def test_named(self):
        self.assertEqual(greet("polyrep"), "hello, polyrep")

    def test_default(self):
        self.assertEqual(greet(""), "hello, world")


if __name__ == "__main__":
    unittest.main()
