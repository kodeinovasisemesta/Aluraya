package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"aluraya/backend/internal/modules/care"
	careapi "aluraya/backend/internal/modules/care/api"
	"aluraya/backend/internal/modules/care/mar"
	"aluraya/backend/internal/modules/emr"
	"aluraya/backend/internal/modules/frontdesk"
	governanceapi "aluraya/backend/internal/modules/governance/api"
	identityapi "aluraya/backend/internal/modules/identity/api"
	masterapi "aluraya/backend/internal/modules/master/api"
	"aluraya/backend/internal/modules/mpi"
	peopleapi "aluraya/backend/internal/modules/people/api"
	"aluraya/backend/internal/modules/pharmacy"
	pharmacyapi "aluraya/backend/internal/modules/pharmacy/api"
	"aluraya/backend/internal/modules/revenue"
	"aluraya/backend/internal/modules/supply"
	"gorm.io/gorm"
)

type careBoundaryProblem struct {
	status  int
	message string
}

func (e careBoundaryProblem) Error() string   { return e.message }
func (e careBoundaryProblem) HTTPStatus() int { return e.status }

func careDispense(v pharmacyapi.CareDispenseSource) mar.DispenseSource {
	return mar.DispenseSource{PreparationID: v.PreparationID, CaseID: v.CaseID, OrderID: v.OrderID, EncounterID: v.EncounterID, PatientID: v.PatientID, DrugCode: v.DrugCode, Dose: v.Dose, DoseUnit: v.DoseUnit, Route: v.Route, QuantityUnit: v.QuantityUnit, UsableQuantity: v.UsableQuantity, Version: v.Version, HandedAt: v.HandedAt, Snapshot: v.Snapshot}
}

func registerCare(db *gorm.DB, mux *http.ServeMux, access identityapi.Access, frontdeskService *frontdesk.Service, emrService *emr.Service, mpiService *mpi.Service, supplyService *supply.Service, dispensingService *pharmacy.DispensingService, episodeService *frontdesk.EpisodeService, adtService *frontdesk.ADTService, revenueService *revenue.Service) *care.Service {
	careService := care.New(db, care.Ports{Encounters: frontdeskService, MPIIdentitySnapshots: mpiService, MPIReferences: mpiService, AuthorizeNurse: peopleapi.ValidateCareNurse, AuthorizeDoctor: peopleapi.ValidateClinicalDoctor, ListUnitEncounters: frontdeskService.ListUnitEncounters, ResolveTemplate: governanceapi.LookupClinicalTemplate, SnapshotOrders: emrService.SnapshotCareOrders, LookupCritical: emrService.LookupCareCritical, ListCritical: emrService.ListCareCritical,
		ListReferences: func(ctx context.Context, tx *gorm.DB, facility, kind string, limit, offset int) ([]json.RawMessage, error) {
			switch kind {
			case "nurse":
				return peopleapi.ListCareStaff(ctx, tx, facility, limit, offset)
			case "template":
				return governanceapi.ListClinicalTemplates(ctx, tx, facility, limit, offset)
			case "action":
				kind = "procedure"
			}
			return masterapi.ListClinicalReferences(ctx, tx, facility, kind, time.Now().UTC(), limit, offset)
		}})
	careService.RegisterRoutes(mux, access)
	validateRoutine := func(ctx context.Context, tx *gorm.DB, facility, encounter string) error {
		ref, err := frontdeskService.LookupEncounter(ctx, tx, facility, encounter)
		if err != nil {
			return err
		}
		if ref.AdministrativeStatus != "registered" {
			return careBoundaryProblem{409, "Kunjungan rutin sudah ditutup; gunakan dokumentasi terlambat yang direview."}
		}
		if ref.EncounterKind == "outpatient" {
			return nil
		}
		episode, err := episodeService.LookupEpisode(ctx, tx, facility, encounter)
		if err != nil {
			return err
		}
		if episode.Status != "active" || episode.PhysicalExitedAt != nil {
			return careBoundaryProblem{409, "Episode belum aktif atau pasien telah keluar fisik; sumber rutin tidak tersedia."}
		}
		if episode.Kind == "inpatient" {
			_, err = adtService.LookupCurrentAllocation(ctx, tx, facility, encounter)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return careBoundaryProblem{409, "Rawat inap rutin memerlukan penempatan fisik aktif yang sebenarnya."}
			}
			return err
		}
		return nil
	}
	careService.RegisterNursingProcedures(mux, access, care.NursingProcedurePorts{
		ValidateEncounter: validateRoutine,
		Authorities:       peopleapi.NurseProcedureCodes,
		Catalog: func(ctx context.Context, tx *gorm.DB, facility, code string, at time.Time) (json.RawMessage, error) {
			return masterapi.LookupClinicalReference(ctx, tx, facility, "procedure", code, at)
		},
		Coverage: frontdeskService.LookupProcedureCoverage, Tariffs: revenueService.ListProcedureTariffs,
		Preview: revenueService.PreviewProcedureTariff, Capture: revenueService.CaptureProcedure, Reverse: revenueService.ReverseSourceCharge,
		UnitStock: supplyService.ListUnitConsumableStock, LookupStock: supplyService.LookupConsumableStock, Inventory: supplyService,
		ConsumableTariffs: revenueService.ListConsumableTariffs,
	})
	marService := mar.New(db, mar.Ports{ValidateRoutineEncounter: validateRoutine, ResolveContext: careService.ResolveContext, LookupPrescription: emrService.LookupPrescriptionOrder, ListPrescriptions: emrService.ListCarePrescriptions, ResolveTemplate: governanceapi.LookupClinicalTemplate, ListTemplates: governanceapi.ListClinicalTemplates, ResolveDrug: pharmacyapi.LookupPrescribingFormulary, AuthorizePharmacist: peopleapi.ValidateDispensingPharmacist, LookupStock: supplyService.LookupCareStock, Inventory: supplyService, MPIReferences: mpiService,
		LookupDispense: func(ctx context.Context, tx *gorm.DB, facility, id string) (mar.DispenseSource, error) {
			v, e := dispensingService.LookupCareDispense(ctx, tx, facility, id)
			return careDispense(v), e
		},
		ListDispenses: func(ctx context.Context, tx *gorm.DB, facility, encounter string, limit, offset int) ([]mar.DispenseSource, error) {
			values, e := dispensingService.ListCareDispenses(ctx, tx, facility, encounter, limit, offset)
			if e != nil {
				return nil, e
			}
			items := []mar.DispenseSource{}
			for _, v := range values {
				items = append(items, careDispense(v))
			}
			return items, nil
		},
		ResolveReviewContext: func(ctx context.Context, tx *gorm.DB, p identityapi.Principal, encounter, staff, action string) (careapi.Context, error) {
			var result careapi.Context
			if e := careapi.LockFacility(ctx, tx, p.FacilityID); e != nil {
				return result, e
			}
			user, e := identityapi.LookupUser(ctx, tx, p.FacilityID, p.ID)
			if e != nil || !user.Active || user.Role != p.Role {
				return result, careBoundaryProblem{403, "Akun review apoteker tidak lagi aktif atau sesuai sesi."}
			}
			enc, e := frontdeskService.LookupEncounter(ctx, tx, p.FacilityID, encounter)
			if e != nil {
				return result, e
			}
			qualified, e := peopleapi.ValidateDispensingPharmacist(ctx, tx, p.FacilityID, p.ID, staff, enc.UnitID, action, time.Now().UTC())
			if e != nil {
				return result, careBoundaryProblem{403, "Binding dan kewenangan apoteker pada unit ini tidak tersedia."}
			}
			patient, e := mpiService.SnapshotReference(ctx, tx, p.FacilityID, enc.OriginalPatientID)
			if e != nil {
				return result, e
			}
			snapshot, e := json.Marshal(map[string]any{"encounter": enc, "patient": patient, "qualification": qualified, "purpose": "emergency_pharmacist_review_only"})
			if e != nil {
				return result, e
			}
			return careapi.Context{Encounter: enc, Patient: patient, StaffID: staff, Profession: "pharmacist", Snapshot: snapshot}, nil
		}})
	dispensingService.SetCareUsageGuard(marService.UsedDispensedQuantity)
	marService.RegisterRoutes(mux, access)
	return careService
}
