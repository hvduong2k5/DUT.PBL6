import unittest

from check_migration_history import compare


class HistoryTest(unittest.TestCase):
    def test_forward_only_with_existing_gaps(self):
        old = {"V1__first.sql": "a", "V7__roles.sql": "b"}
        self.assertEqual(compare("identity", old, {**old, "V8__grant.sql": "c"}), [])
        for name in ["V07__reused.sql", "V5__late.sql", "V8_bad.sql", "sub/V8__grant.sql"]:
            with self.subTest(name=name):
                self.assertTrue(compare("identity", old, {**old, name: "c"}))

    def test_identity_new_versions_are_contiguous_and_unique(self):
        old = {"V46__audit.sql": "a"}
        employee = {"V47__employee.sql": "b"}
        reviews = {"V47__reviews.sql": "c"}
        later = {"V48__next.sql": "d"}
        self.assertTrue(compare("identity", old, {**old, **employee, **reviews}))
        self.assertTrue(compare("identity", old, {**old, **later}))
        self.assertEqual(compare("identity", old, {**old, **later, **employee}), [])

    def test_identity_history(self):
        old = {"V7__roles.sql": "original"}
        for candidate in [{}, {"V7__roles.sql": "changed"}, {"V7__other.sql": "original"}]:
            with self.subTest(candidate=candidate):
                self.assertTrue(compare("identity", old, candidate))

    def test_order_pairs(self):
        old = {"000019_care.up.sql": "a", "000019_care.down.sql": "b"}
        pair = {"000020_cod.up.sql": "c", "000020_cod.down.sql": "d"}
        self.assertEqual(compare("order", old, {**old, **pair}), [])
        for change in [
            {"000019_care.down.sql": "changed"},
            {"000020_other.up.sql": "duplicate"},
            {"000021_other.down.sql": "orphan"},
            {"22_short.up.sql": "bad"},
        ]:
            with self.subTest(change=change):
                self.assertTrue(compare("order", old, {**old, **pair, **change}))
