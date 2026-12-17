package api

// ProcedureCoverage identifies administrative pricing inputs, not a guarantee
// of payment or a record of external eligibility.
type ProcedureCoverage struct {
	GuarantorID      *string `json:"guarantor_id"`
	ContractID       *string `json:"contract_id"`
	ServiceClassID   *string `json:"service_class_id"`
	GuarantorName    string  `json:"guarantor_name,omitempty"`
	ContractName     string  `json:"contract_name,omitempty"`
	ServiceClassName string  `json:"service_class_name,omitempty"`
	PricingStatus    string  `json:"pricing_status"`
}

func (v ProcedureCoverage) Priced() bool {
	return v.PricingStatus == "self_pay" && v.ContractID == nil ||
		v.PricingStatus == "contract_reference" && v.GuarantorID != nil && v.ContractID != nil
}
