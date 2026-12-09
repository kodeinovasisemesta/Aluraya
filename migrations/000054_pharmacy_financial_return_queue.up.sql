-- Support facility-scoped, stable paging of returns pending financial review.
CREATE INDEX rx_returns_financial_queue_order
    ON pharmacy.rx_returns (facility_id, returned_at DESC, id DESC);
