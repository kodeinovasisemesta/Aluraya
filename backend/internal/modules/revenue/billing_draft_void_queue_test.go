package revenue

import "testing"

func TestDraftVoidQueueReviewability(t *testing.T) {
	const actor = "reviewer"
	base := draftVoidQueueRow{InvoiceStatus: "draft", NeverIssued: true, HasLines: true, CreatedBy: "requester", InvoiceCreator: "maker"}
	tests := []struct {
		name string
		edit func(*draftVoidQueueRow)
		want string
	}{
		{"independent direct draft", func(*draftVoidQueueRow) {}, "ready"},
		{"own request", func(r *draftVoidQueueRow) { r.CreatedBy = actor }, "self_request"},
		{"own invoice", func(r *draftVoidQueueRow) { r.InvoiceCreator = actor }, "self_creator"},
		{"issued invoice", func(r *draftVoidQueueRow) { r.InvoiceStatus = "issued"; r.NeverIssued = false }, "not_draft"},
		{"legacy void invoice", func(r *draftVoidQueueRow) { r.InvoiceStatus = "void" }, "not_draft"},
		{"ever issued", func(r *draftVoidQueueRow) { r.NeverIssued = false }, "not_draft"},
		{"empty source", func(r *draftVoidQueueRow) { r.HasLines = false }, "non_direct"},
		{"package or malformed source", func(r *draftVoidQueueRow) { r.HasNonDirect = true }, "non_direct"},
		{"bad return linkage", func(r *draftVoidQueueRow) { v := "bad"; r.PharmacyReturnID = &v }, "non_direct"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			row := base
			test.edit(&row)
			classifyDraftVoid(&row, actor)
			if row.Reviewability != test.want || row.ReviewMessage == "" {
				t.Fatalf("got %q (%q); want %q and a message", row.Reviewability, row.ReviewMessage, test.want)
			}
		})
	}
}
