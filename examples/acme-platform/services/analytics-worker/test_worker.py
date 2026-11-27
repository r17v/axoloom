from worker import compute_net_settlement, ingest_settlement_batch


def test_ingest_settlement_batch():
    assert compute_net_settlement([5000, -1000]) == 4000
    assert ingest_settlement_batch("2026-11-27") == 6200
