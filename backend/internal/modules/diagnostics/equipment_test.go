package diagnostics

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"gorm.io/gorm"
)

// Seed two approved devices in the same facility as the synthetic EMR cases.
// Approval runs with independent finance sessions and the normal database triggers.
func radiologyEquipment(t *testing.T, db *gorm.DB, facility string) (string, string) {
	t.Helper()
	exec := func(sql string, args ...any) {
		t.Helper()
		if err := db.Exec(sql, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	financeSession := func(role string) (string, string) {
		id := newID()
		hash := fmt.Sprintf("%x", sha256.Sum256([]byte(newID())))
		exec("INSERT INTO iam.users(id,email,name,password_hash,role,facility_id,unit_id,mfa_secret) VALUES(?,?,'Synthetic Finance','unused',?,?,?,'synthetic')", id, id+"@example.test", role, facility, newID())
		exec("INSERT INTO iam.sessions(token_hash,user_id,mfa_authenticated,expires_at,created_at) VALUES(?,?,true,now()+interval '1 hour',now())", hash, id)
		return id, hash
	}
	maker, makerSession := financeSession("finance_maker")
	checker, checkerSession := financeSession("finance_reviewer")
	financeExec := func(hash, sql string, args ...any) {
		t.Helper()
		err := db.Transaction(func(tx *gorm.DB) error {
			if e := tx.Exec("SELECT set_config('aluraya.session_hash',?,true)", hash).Error; e != nil {
				return e
			}
			return tx.Exec(sql, args...).Error
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO finance.gl_owner_decisions(id,facility_id,mode,reason,evidence_ref,status,version,created_by,last_edited_by,created_at,updated_at)
 VALUES(gen_random_uuid(),?,'native','Synthetic native ledger','SYNTHETIC-GL','draft',1,?,?,now(),now())`, facility, maker, maker)
	exec(`INSERT INTO finance.periods(id,facility_id,code,name,start_date,end_date,status,version,created_by,last_edited_by,created_at,updated_at)
 VALUES(gen_random_uuid(),?,'DX','Synthetic period',current_date-1,current_date+1,'draft',1,?,?,now(),now())`, facility, maker, maker)
	for _, a := range [][3]string{{"ASSET", "asset", "debit"}, {"OPEN", "equity", "credit"}, {"USE", "expense", "debit"}, {"ACCUM", "asset", "credit"}} {
		exec(`INSERT INTO finance.accounts(id,facility_id,code,name,category,normal_balance,status,version,created_by,last_edited_by,created_at,updated_at)
  VALUES(gen_random_uuid(),?,?,'Synthetic account',?,?,'draft',1,?,?,now(),now())`, facility, a[0], a[1], a[2], maker, maker)
	}
	for table, status := range map[string]string{"periods": "open", "gl_owner_decisions": "approved", "accounts": "active"} {
		exec("UPDATE finance."+table+" SET status='submitted',version=2,submitted_by=? WHERE facility_id=?", maker, facility)
		exec("UPDATE finance."+table+" SET status=?,version=3,reviewed_by=?,reviewed_at=now() WHERE facility_id=?", status, checker, facility)
	}
	warehouse, location := newID(), newID()
	exec("INSERT INTO master.organization_nodes(id,facility_id,kind,parent_id,code,name,created_by) VALUES(?,?,'warehouse',?,'DX_WH','Synthetic warehouse',?)", warehouse, facility, facility, maker)
	exec("INSERT INTO supply.locations VALUES(?,?,?,'STORE','Synthetic location','{}',true,1,?,now(),now())", location, facility, warehouse, maker)
	create := func(code string) string {
		asset, device := newID(), newID()
		financeExec(makerSession, `INSERT INTO finance.fixed_asset_documents(id,facility_id,kind,status,version,code,name,accounting_date,amount,cost,residual,life_months,installment,
   asset_account_id,opening_account_id,expense_account_id,accumulated_account_id,created_by,evidence_ref,request_key,request_hash)
   SELECT ?,a.facility_id,'asset_opening','submitted',1,?,'Synthetic CT',(now() AT TIME ZONE 'Asia/Jakarta')::date,1000,1000,90,3,0,
   a.id,b.id,c.id,d.id,?,'Synthetic acquisition',gen_random_uuid(),repeat('a',64)
   FROM finance.accounts a JOIN finance.accounts b USING(facility_id) JOIN finance.accounts c USING(facility_id) JOIN finance.accounts d USING(facility_id)
   WHERE a.facility_id=? AND a.code='ASSET' AND b.code='OPEN' AND c.code='USE' AND d.code='ACCUM'`, asset, code, maker, facility)
		financeExec(checkerSession, "UPDATE finance.fixed_asset_documents SET status='approved',version=2,reviewed_by=?,review_ref='Synthetic review',request_key=gen_random_uuid() WHERE id=?", checker, asset)
		exec(`INSERT INTO supply.equipment_events(equipment_id,facility_id,version,action,actor_id,reason,evidence_ref,asset_id,serial_number,modality,location_id,responsible,maintenance_due,calibration_due)
  VALUES(?,?,1,'register',?,'Synthetic device','Synthetic evidence',?,?,'CT',?,'Synthetic unit',current_date+14,current_date+60)`, device, facility, maker, asset, code, location)
		exec(`INSERT INTO supply.equipment_events(equipment_id,facility_id,version,action,actor_id,reason,evidence_ref,approved)
  VALUES(?,?,2,'review',?,'Synthetic review','Synthetic evidence',true)`, device, facility, checker)
		return device
	}
	return create("FA01"), create("FA02")
}
