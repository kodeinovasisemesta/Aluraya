package finance

import (
	"net/url"
	"os"
	"strings"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestLinkedPositionOnlyPostedAndAttributed(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("requires a migrated disposable PostgreSQL test database")
	}
	u, err := url.Parse(dsn)
	if err != nil || !strings.HasSuffix(u.Path, "_test") {
		t.Fatal("requires disposable _test database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal("open test database")
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	// Exercise the same aggregate as the endpoint, irrespective of list pagination.
	const data = `WITH testdata(status,cutoff_relation,journal_status,kind,amount) AS (VALUES
 ('linked_this','at_or_after','posted','cash_receipt',100.0100),
 ('linked_this','at_or_after','posted','deposit_receipt',20),
 ('linked_this','at_or_after','posted','deposit_refund',5),
 ('linked_this','at_or_after','posted','refund',18.2500),
 ('linked_this','at_or_after','approved','cash_receipt',1000),
 ('linked_this','at_or_after',NULL,'cash_receipt',101),
 ('linked_this','at_or_after','reversed','deposit_receipt',200),
 ('linked_this','before','posted','digital_receipt',1000),
 ('unlinked','at_or_after','posted','digital_receipt',300),
 ('linked_other','at_or_after','posted','deposit_receipt',600),
 ('unsupported','at_or_after','posted','deposit_apply',20),
 ('linked_this','at_or_after','posted','bank_receipt',50),
 ('linked_this','at_or_after','posted','supplier_payment',7.0001),
 ('linked_this','at_or_after','approved','supplier_payment',20.7500),
 ('linked_this','at_or_after',NULL,'supplier_payment',3),
 ('linked_this','before','posted','supplier_payment',400),
 ('linked_other','at_or_after','posted','supplier_payment',150)),
 classified AS (SELECT *,NULL::uuid AS settlement_id FROM testdata)`
	var position linkedCashPosition
	const id = "00000000-0000-0000-0000-000000000000"
	if err = db.Raw(data+linkedPositionSQL, "9007199254740993.0000", id, id).Scan(&position).Error; err != nil {
		t.Fatal(err)
	}
	if position.AppliedFees != "0.0000" || position.Receipts != "170.0100" || position.Refunds != "23.2500" || position.LinkedBalance != "9007199254741132.7599" ||
		position.ApprovedSupplierPayments != "30.7501" || position.AppliedSupplierPayments != "7.0001" ||
		position.Posted != 6 || position.Waiting != 4 || position.BeforeCutoff != 2 || position.Reversed != 1 || position.Unlinked != 1 {
		t.Fatal(position)
	}
}
