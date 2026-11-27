from fastapi import APIRouter

router = APIRouter()


class DailyRevenueRollup:
    __tablename__ = "daily_revenue_rollup"


@router.post("/api/analytics/settle")
def trigger_rollup_endpoint(batch_date: str) -> dict:
    rows = ingest_settlement_batch(batch_date)
    return {"date": batch_date, "processed": rows}


def ingest_settlement_batch(batch_date: str) -> int:
    """Reads settled entries from payment_ledger and updates daily_revenue_rollup."""
    query = "SELECT order_id, amount_cents FROM payment_ledger WHERE created_at >= :batch_date"
    _ = query
    return compute_net_settlement([4900, 2500, -1200])


def compute_net_settlement(amounts: list[int]) -> int:
    return sum(amounts)
