package api

import "time"

// VisitTimes holds the recorded times of one outpatient visit (I2). A nil time
// was not recorded; nothing here is estimated. It carries no clinical content.
type VisitTimes struct {
	ArrivedAt          *time.Time
	RegisteredAt       *time.Time
	DeskCalledAt       *time.Time
	DeskStartedAt      *time.Time
	DeskFinishedAt     *time.Time
	NurseCalledAt      *time.Time
	NurseStartedAt     *time.Time
	NurseFinishedAt    *time.Time
	DoctorCalledAt     *time.Time
	DoctorStartedAt    *time.Time
	DoctorFinishedAt   *time.Time
	PrescribedAt       *time.Time
	PharmacyAcceptedAt *time.Time
	MedicineHandedAt   *time.Time
	BilledAt           *time.Time
	PaidAt             *time.Time

	// Prescriptions counts submitted prescriptions; Cases and OpenCases count
	// pharmacy cases for them. The medicine is complete when none is left open.
	Prescriptions int
	Cases         int
	OpenCases     int
	// Payment is the patient's own share: "" (no issued invoice),
	// "awaiting_payment", "paid" or "payer" (nothing due from the patient).
	Payment string
}

// PharmacyDone reports whether every submitted prescription was handled.
func (t *VisitTimes) PharmacyDone() bool {
	return t.Prescriptions > 0 && t.Cases >= t.Prescriptions && t.OpenCases == 0
}
