package api

// VisitStages is the progress of one outpatient visit for the front desk board
// (A2). Each stage is "none" (not started or not needed yet), "pending" or
// "done". It carries no clinical content: no findings, orders or amounts.
type VisitStages struct {
	Assessment string `json:"assessment"`
	Exam       string `json:"exam"`
	Support    string `json:"support"`
	Pharmacy   string `json:"pharmacy"`
	Payment    string `json:"payment"`
}

const (
	StageNone    = "none"
	StagePending = "pending"
	StageDone    = "done"
)

// NewVisitStages returns stages that have not started.
func NewVisitStages() VisitStages {
	return VisitStages{Assessment: StageNone, Exam: StageNone, Support: StageNone, Pharmacy: StageNone, Payment: StageNone}
}

// DutyUnit is a unit where a nurse is on duty now, for the nurse board (A3).
type DutyUnit struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
