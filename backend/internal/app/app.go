package app

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"aluraya/backend/internal/modules/care"
	"aluraya/backend/internal/modules/diagnostics"
	diagnosticsapi "aluraya/backend/internal/modules/diagnostics/api"
	"aluraya/backend/internal/modules/emr"
	emrapi "aluraya/backend/internal/modules/emr/api"
	"aluraya/backend/internal/modules/finance"
	financeapi "aluraya/backend/internal/modules/finance/api"
	"aluraya/backend/internal/modules/frontdesk"
	frontdeskapi "aluraya/backend/internal/modules/frontdesk/api"
	"aluraya/backend/internal/modules/governance"
	governanceapi "aluraya/backend/internal/modules/governance/api"
	"aluraya/backend/internal/modules/identity"
	identityapi "aluraya/backend/internal/modules/identity/api"
	"aluraya/backend/internal/modules/master"
	masterapi "aluraya/backend/internal/modules/master/api"
	"aluraya/backend/internal/modules/mpi"
	"aluraya/backend/internal/modules/people"
	peopleapi "aluraya/backend/internal/modules/people/api"
	"aluraya/backend/internal/modules/pharmacy"
	pharmacyapi "aluraya/backend/internal/modules/pharmacy/api"
	"aluraya/backend/internal/modules/revenue"
	revenueapi "aluraya/backend/internal/modules/revenue/api"
	"aluraya/backend/internal/modules/supply"
	supplyapi "aluraya/backend/internal/modules/supply/api"
	"aluraya/backend/internal/platform/config"
	"aluraya/backend/internal/platform/database"
	"aluraya/backend/internal/platform/files"
	"aluraya/backend/internal/platform/httpserver"
	"aluraya/backend/internal/platform/outbox"
	"aluraya/backend/internal/platform/satusehat"
	"gorm.io/gorm"
)

const RequiredSchemaVersion int64 = 99

type governanceReferences struct{ masterapi.Resolver }

func (governanceReferences) ValidateUser(ctx context.Context, tx *gorm.DB, facilityID, userID string) error {
	return identityapi.ValidateUser(ctx, tx, facilityID, userID)
}

func resolveRevenueService(ctx context.Context, tx *gorm.DB, facilityID, kind, code, asOf string) (revenueapi.ResourceRef, error) {
	if kind == "drug" {
		ref, err := pharmacyapi.LookupPricingFormulary(ctx, tx, facilityID, code, asOf)
		return revenueapi.ResourceRef{ID: ref.ID, Kind: ref.Kind, Code: ref.Code, Name: ref.Name, Version: ref.Version, Snapshot: ref.Snapshot}, err
	}
	ref, err := masterapi.LookupPricingService(ctx, tx, facilityID, kind, code, asOf)
	return revenueapi.ResourceRef{ID: ref.ID, Kind: kind, Code: ref.Code, Name: ref.Name, Version: ref.Version, Snapshot: ref.Snapshot}, err
}
func resolveRevenueClass(ctx context.Context, tx *gorm.DB, facilityID, classID string) (revenueapi.ResourceRef, error) {
	ref, err := masterapi.LookupPricingClass(ctx, tx, facilityID, classID)
	return revenueapi.ResourceRef{ID: ref.ID, Kind: ref.Kind, Code: ref.Code, Name: ref.Name, Version: ref.Version, Snapshot: ref.Snapshot}, err
}

func resolveFrontdeskUnit(ctx context.Context, tx *gorm.DB, facilityID, unitID string) (frontdesk.UnitRef, error) {
	ref, err := masterapi.LookupSchedulingUnit(ctx, tx, facilityID, unitID)
	return frontdesk.UnitRef{ID: ref.ID, Code: ref.Code, Name: ref.Name, Version: ref.Version, Snapshot: ref.Snapshot}, err
}
func doctorReference(ref peopleapi.SchedulingDoctor) frontdesk.DoctorRef {
	return frontdesk.DoctorRef{ID: ref.ID, UserID: ref.UserID, Name: ref.Name, Profession: ref.Profession, UnitID: ref.UnitID, ActionCode: ref.ActionCode, Version: ref.Version, Snapshot: ref.Snapshot}
}
func resolveFrontdeskDoctor(ctx context.Context, tx *gorm.DB, facilityID, staffID, unitID, actionCode string, start, end time.Time) (frontdesk.DoctorRef, error) {
	ref, err := peopleapi.LookupSchedulingDoctor(ctx, tx, facilityID, staffID, unitID, actionCode, start, end)
	return doctorReference(ref), err
}
func resolveFrontdeskDoctorIdentity(ctx context.Context, tx *gorm.DB, facilityID, staffID string) (frontdesk.DoctorRef, error) {
	ref, err := peopleapi.LookupDoctorIdentity(ctx, tx, facilityID, staffID)
	return doctorReference(ref), err
}

func listEMRReferences(ctx context.Context, tx *gorm.DB, facility, kind string, at time.Time, limit, offset int) ([]json.RawMessage, error) {
	switch kind {
	case "drug":
		return pharmacyapi.ListPrescribingFormulary(ctx, tx, facility, at, limit, offset)
	case "template":
		return governanceapi.ListClinicalTemplates(ctx, tx, facility, limit, offset)
	default:
		return masterapi.ListClinicalReferences(ctx, tx, facility, kind, at, limit, offset)
	}
}

func listSupplyReferences(ctx context.Context, tx *gorm.DB, facility, kind string, at time.Time, limit, offset int) ([]json.RawMessage, error) {
	switch kind {
	case "drug":
		return pharmacyapi.ListPrescribingFormulary(ctx, tx, facility, at, limit, offset)
	case "warehouse":
		return masterapi.ListSupplyWarehouses(ctx, tx, facility, limit, offset)
	default:
		return nil, gorm.ErrInvalidData
	}
}

func RunAPI(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	gdb, db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		return errors.New("initialize database: configuration or driver unavailable")
	}
	defer db.Close()
	identityConfig, err := identity.ConfigFromEnv()
	if err != nil {
		return err
	}
	access, err := identity.New(gdb, identityConfig)
	if err != nil {
		return errors.New("initialize identity service failed")
	}
	router := httpserver.New(httpserver.Options{Version: cfg.Version, HealthTimeout: cfg.HealthTimeout, Logger: log, Ready: func(ctx context.Context) error { return database.Ready(ctx, db, RequiredSchemaVersion) }})
	access.RegisterRoutes(router.Mux)
	masterService := master.New(gdb)
	masterService.RegisterRoutes(router.Mux, access)
	pharmacy.New(gdb).RegisterRoutes(router.Mux, access)
	supplyService := supply.New(gdb, supply.Ports{ResolveDrug: pharmacyapi.LookupPrescribingFormulary, ResolveWarehouse: masterapi.LookupSupplyWarehouse, ListReferences: listSupplyReferences})
	supplyService.RegisterRoutes(router.Mux, access)
	people.New(gdb, masterService, identityapi.ValidateUser).RegisterRoutes(router.Mux, access)
	governance.New(gdb, governanceReferences{masterService}).RegisterRoutes(router.Mux, access)
	ihsProvider, err := satusehat.NewFromEnv(cfg.Environment)
	if err != nil {
		return err
	}
	mpiService := mpi.New(gdb)
	mpiService.SetIHSProvider(ihsProvider)
	mpiService.RegisterRoutes(router.Mux, access)
	financeService := finance.New(gdb)
	financeService.RegisterRoutes(router.Mux, access)
	financeService.RegisterSettlementRoutes(router.Mux, access)
	revenueService := revenue.New(gdb, revenue.Ports{ResolveService: func(ctx context.Context, tx *gorm.DB, facilityID, kind, code, asOf string) (revenueapi.ResourceRef, error) {
		if kind == "consumable" {
			item, err := supplyService.LookupPricingConsumable(ctx, tx, facilityID, code)
			if err != nil {
				return revenueapi.ResourceRef{}, err
			}
			snapshot, err := json.Marshal(map[string]any{"id": item.ID, "kind": "consumable", "code": item.Code, "name": item.Name, "base_unit": item.BaseUnit, "version": item.Version})
			return revenueapi.ResourceRef{ID: item.ID, Kind: kind, Code: item.Code, Name: item.Name, Version: item.Version, Snapshot: snapshot}, err
		}
		return resolveRevenueService(ctx, tx, facilityID, kind, code, asOf)
	}, ResolveClass: resolveRevenueClass, Finance: financeService, MPIResolver: mpiService, MPIReferences: mpiService, MPIIdentitySnapshots: mpiService, Environment: cfg.Environment})
	revenueService.RegisterRoutes(router.Mux, access)
	frontdeskService := frontdesk.New(gdb, frontdesk.Ports{ResolveUnit: resolveFrontdeskUnit, ResolveDoctor: resolveFrontdeskDoctor, ResolveDoctorIdentity: resolveFrontdeskDoctorIdentity, ResolveCoverage: revenueService.ResolveCoverageReference, MPIResolver: mpiService, MPIReferences: mpiService, MPIIdentitySnapshots: mpiService, MPIReferenceGroups: mpiService})
	frontdeskService.RegisterRoutes(router.Mux, access)
	frontdeskService.RegisterSandboxEncounter(router.Mux, access, ihsProvider, mpiService.CurrentSandboxIHS)
	frontdeskService.RegisterSandboxEncounterProgress(router.Mux, access, ihsProvider, mpiService.CurrentSandboxIHS)
	emrService := emr.New(gdb, emr.Ports{Encounters: frontdeskService, Worklist: frontdeskService, MPIResolver: mpiService, MPIReferences: mpiService, MPIIdentitySnapshots: mpiService, MPIReferenceGroups: mpiService, AuthorizeDoctor: peopleapi.ValidateClinicalDoctor, ResolveCatalog: masterapi.LookupClinicalReference, ResolveDrug: pharmacyapi.LookupPrescribingFormulary, ResolveTemplate: governanceapi.LookupClinicalTemplate, ListReferences: listEMRReferences})
	emrService.RegisterRoutes(router.Mux, access)
	emrService.RegisterOutpatientCompletion(router.Mux, access)
	emrService.RegisterSandboxConditions(router.Mux, access, ihsProvider, frontdeskService.SandboxConditionEncounter(ihsProvider, mpiService.CurrentSandboxIHS))
	emrService.RegisterSandboxFinished(router.Mux, access, ihsProvider, frontdeskService.SandboxConditionEncounter(ihsProvider, mpiService.CurrentSandboxIHS), frontdeskService.SandboxFinishedEncounter(ihsProvider, mpiService.CurrentSandboxIHS))
	emrService.RegisterSandboxDeparturePublication(router.Mux, access, ihsProvider, frontdeskService.SandboxConditionEncounter(ihsProvider, mpiService.CurrentSandboxIHS), frontdeskService.SandboxFinishedEncounter(ihsProvider, mpiService.CurrentSandboxIHS))
	emrService.RegisterPerformedProcedures(router.Mux, access, emr.ProcedurePorts{Coverage: frontdeskService.LookupProcedureCoverage, Tariffs: revenueService.ListProcedureTariffs, Preview: revenueService.PreviewProcedureTariff, Capture: revenueService.CaptureProcedure, Reverse: revenueService.ReverseSourceCharge})
	episodeService := frontdesk.NewEpisodes(gdb, frontdesk.EpisodePorts{Frontdesk: frontdeskService, ListReferences: func(ctx context.Context, tx *gorm.DB, facility, kind string, limit, offset int) ([]json.RawMessage, error) {
		if kind == "doctor" {
			return peopleapi.ListEpisodeDoctors(ctx, tx, facility, limit, offset)
		}
		return revenueService.ListEpisodePayers(ctx, tx, facility, kind, limit, offset)
	}, DoctorStaffForUser: peopleapi.DoctorStaffForUser, LookupDoctorAccount: func(ctx context.Context, tx *gorm.DB, facility, staffID string) (frontdesk.DoctorRef, error) {
		d, e := peopleapi.LookupDoctorAccount(ctx, tx, facility, staffID)
		return frontdesk.DoctorRef{ID: d.ID, UserID: d.UserID, Name: d.Name, Profession: d.Profession, Version: d.Version, Snapshot: d.Snapshot}, e
	}, ResolveClass: func(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
		v, e := masterapi.LookupPricingClass(ctx, tx, facility, id)
		return v.Snapshot, e
	}, LookupClinicalProof: emrService.LookupEpisodeClinicalProof})
	episodeService.RegisterRoutes(router.Mux, access)
	emrService.SetCareTeam(episodeService.CareTeamMember)
	adtService := frontdesk.NewADT(gdb, frontdesk.ADTPorts{Episodes: episodeService, ListRoomTariffs: revenueService.ListRoomTariffs,
		ResolveBed: func(ctx context.Context, tx *gorm.DB, facility, id string) (frontdeskapi.ADTBedReference, error) {
			v, e := masterapi.LookupADTBed(ctx, tx, facility, id)
			return frontdeskapi.ADTBedReference{BedID: v.BedID, RoomID: v.RoomID, UnitID: v.UnitID, BedCode: v.BedCode, RoomCode: v.RoomCode, UnitCode: v.UnitCode, BedVersion: v.BedVersion, RoomVersion: v.RoomVersion, UnitVersion: v.UnitVersion, Snapshot: v.Snapshot}, e
		}, ResolveClass: func(ctx context.Context, tx *gorm.DB, facility, id string) (frontdeskapi.ADTClassReference, error) {
			v, e := masterapi.LookupPricingClass(ctx, tx, facility, id)
			return frontdeskapi.ADTClassReference{ID: v.ID, Code: v.Code, Name: v.Name, Version: v.Version, Snapshot: v.Snapshot}, e
		}, ListReferences: func(ctx context.Context, tx *gorm.DB, facility, kind string, limit, offset int) ([]json.RawMessage, error) {
			switch kind {
			case "bed":
				return masterapi.ListADTBeds(ctx, tx, facility, limit, offset)
			case "service_class":
				return masterapi.ListADTClasses(ctx, tx, facility, limit, offset)
			default:
				return nil, errors.New("ADT reference kind unavailable")
			}
		}, CaptureRoom: func(ctx context.Context, tx *gorm.DB, facility, actor string, in frontdeskapi.ADTRoomChargeInput, request string) (json.RawMessage, error) {
			v, e := revenueService.CaptureOccupiedRoom(ctx, tx, facility, revenueapi.OccupiedRoomInput{StayID: in.StayID, EncounterID: in.EpisodeID, PatientID: in.PatientID, ServiceCode: in.RoomCode, ServiceClassID: in.ServiceClassID, PolicyID: in.PolicyID, Quantity: in.Quantity, TariffID: in.TariffID, ContractID: in.ContractID, GuarantorID: in.GuarantorID, OccupiedAt: in.OccupiedAt, ExitedAt: in.ExitedAt, OccurredAt: in.OccurredAt, SourceSnapshot: in.SourceSnapshot}, actor, request)
			if e != nil {
				return nil, e
			}
			return json.Marshal(v)
		}, MPIResolver: mpiService, MPIReferences: mpiService, MPIReferenceGroups: mpiService})
	adtService.RegisterRoutes(router.Mux, access)
	episodeService.SetPlacementGuard(adtService.HasActivePlacement)
	diagnosticsService := diagnostics.New(gdb, diagnostics.Ports{
		LookupOrder: func(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
			v, err := emrService.LookupDiagnosticOrder(ctx, tx, facility, id)
			if err != nil {
				return nil, err
			}
			return json.Marshal(v)
		},
		ListOrders: func(ctx context.Context, tx *gorm.DB, facility, kind string, limit, offset int) ([]json.RawMessage, error) {
			values, err := emrService.ListDiagnosticOrders(ctx, tx, facility, kind, limit, offset)
			if err != nil {
				return nil, err
			}
			items := []json.RawMessage{}
			for _, v := range values {
				raw, err := json.Marshal(v)
				if err != nil {
					return nil, err
				}
				items = append(items, raw)
			}
			return items, nil
		},
		ResolveCatalog: masterapi.LookupClinicalReference,
		ListReferences: func(ctx context.Context, tx *gorm.DB, facility, kind string, at time.Time, limit, offset int) ([]json.RawMessage, error) {
			switch kind {
			case "doctor":
				return peopleapi.ListDiagnosticDoctors(ctx, tx, facility, limit, offset)
			case "tariff":
				return revenueService.ListDiagnosticTariffs(ctx, tx, facility, at, limit, offset)
			default:
				return masterapi.ListClinicalReferences(ctx, tx, facility, kind, at, limit, offset)
			}
		},
		AuthorizeValidator: peopleapi.ValidateClinicalDoctor, AuthorizeViewer: emrService.AuthorizeDiagnosticViewer,
		MPIResolver: mpiService, MPIReferences: mpiService, MPIIdentitySnapshots: mpiService, Tasks: emrService, Critical: emrService,
		ResultPublisher: func(ctx context.Context, tx *gorm.DB, facility string, in diagnosticsapi.ResultPublication, actor, request string) (json.RawMessage, error) {
			raw, err := json.Marshal(in)
			if err != nil {
				return nil, err
			}
			v, err := emrService.RecordDiagnosticResult(ctx, tx, facility, emrapi.DiagnosticResultInput{OrderID: in.OrderID, SourceDomain: "diagnostics." + in.Kind, SourceKey: in.CaseID, SourceRevision: in.Revision, Payload: raw}, actor, request)
			if err != nil {
				return nil, err
			}
			return json.Marshal(v)
		},
		CaptureCharge: func(ctx context.Context, tx *gorm.DB, facility string, in diagnosticsapi.ChargeInput, actor, request string) (json.RawMessage, error) {
			order, err := emrService.LookupDiagnosticOrder(ctx, tx, facility, in.OrderID)
			if err != nil {
				return nil, err
			}
			if order.Status != "submitted" || order.Task.Status != "started" || order.OriginalPatientID != in.PatientID || order.Code != in.Code || order.Quantity != in.Quantity {
				return nil, errors.New("performed diagnostic charge source differs from order")
			}
			v, err := revenueService.CapturePerformedExamination(ctx, tx, facility, revenueapi.PerformedExaminationInput{PatientID: in.PatientID, SourceDomain: "diagnostics." + order.Kind, SourceKey: in.CaseID, ServiceCode: in.Code, Quantity: in.Quantity, TariffID: in.TariffID, OccurredAt: in.OccurredAt, ContractID: in.ContractID, GuarantorID: in.GuarantorID, ServiceClassID: in.ServiceClassID}, actor, request)
			if err != nil {
				return nil, err
			}
			return json.Marshal(v)
		},
	})
	diagnosticsService.RegisterRoutes(router.Mux, access)
	dispensingService := pharmacy.NewDispensing(gdb, pharmacy.DispensingPorts{
		LookupOrder: func(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
			v, err := emrService.LookupPrescriptionOrder(ctx, tx, facility, id)
			if err != nil {
				return nil, err
			}
			return json.Marshal(v)
		},
		ListOrders: func(ctx context.Context, tx *gorm.DB, facility string, limit, offset int) ([]json.RawMessage, error) {
			values, err := emrService.ListPrescriptionOrders(ctx, tx, facility, limit, offset)
			if err != nil {
				return nil, err
			}
			items := []json.RawMessage{}
			for _, v := range values {
				raw, err := json.Marshal(v)
				if err != nil {
					return nil, err
				}
				items = append(items, raw)
			}
			return items, nil
		},
		ResolveDrug: pharmacyapi.LookupPrescribingFormulary, ResolveTemplate: governanceapi.LookupClinicalTemplate, ResolveCatalog: masterapi.LookupClinicalReference,
		ListReferences: func(ctx context.Context, tx *gorm.DB, facility, kind string, at time.Time, limit, offset int) ([]json.RawMessage, error) {
			switch kind {
			case "drug":
				return pharmacyapi.ListPrescribingFormulary(ctx, tx, facility, at, limit, offset)
			case "template":
				return governanceapi.ListClinicalTemplates(ctx, tx, facility, limit, offset)
			case "pharmacist":
				return peopleapi.ListDispensingPharmacists(ctx, tx, facility, limit, offset)
			case "tariff":
				return revenueService.ListDispensingTariffs(ctx, tx, facility, at, limit, offset)
			default:
				return masterapi.ListClinicalReferences(ctx, tx, facility, kind, at, limit, offset)
			}
		},
		ListStock: func(ctx context.Context, tx *gorm.DB, facility, code string, limit, offset int) ([]json.RawMessage, error) {
			values, err := supplyService.ListDispensingStock(ctx, tx, facility, code, limit, offset)
			if err != nil {
				return nil, err
			}
			items := []json.RawMessage{}
			for _, v := range values {
				raw, err := json.Marshal(v)
				if err != nil {
					return nil, err
				}
				items = append(items, raw)
			}
			return items, nil
		},
		AuthorizePharmacist: peopleapi.ValidateDispensingPharmacist, AuthorizePrescriber: emrService.AuthorizePrescriptionDoctor,
		MPIResolver: mpiService, MPIReferences: mpiService, MPIIdentitySnapshots: mpiService, Inventory: supplyService, Tasks: emrService,
		CaptureDrug: func(ctx context.Context, tx *gorm.DB, facility string, in pharmacyapi.DispenseChargeInput, actor, request string) (json.RawMessage, error) {
			order, err := emrService.LookupPrescriptionOrder(ctx, tx, facility, in.OrderID)
			if err != nil {
				return nil, err
			}
			if order.Status != "submitted" || order.Task.Status != "started" || order.OriginalPatientID != in.PatientID {
				return nil, errors.New("dispensing charge source differs from prescription")
			}
			v, err := revenueService.CaptureDispensedDrug(ctx, tx, facility, revenueapi.DispensedDrugInput{CaseID: in.CaseID, PreparationID: in.PreparationID, LineID: in.LineID, OrderID: in.OrderID, PatientID: in.PatientID, ServiceCode: in.Code, Quantity: in.Quantity, TariffID: in.TariffID, OccurredAt: in.OccurredAt, ContractID: in.ContractID, GuarantorID: in.GuarantorID, ServiceClassID: in.ServiceClassID}, actor, request)
			if err != nil {
				return nil, err
			}
			return json.Marshal(v)
		},
		RecallBatch: func(ctx context.Context, tx *gorm.DB, facility string, in pharmacyapi.BatchActionInput, actor, request string) (json.RawMessage, error) {
			v, err := supplyService.RecallBatch(ctx, tx, facility, actor, in.BatchID, in.Version, in.Reason, in.EvidenceRef, request)
			if err != nil {
				return nil, err
			}
			return json.Marshal(v)
		},
		DestroyStock: func(ctx context.Context, tx *gorm.DB, facility string, in pharmacyapi.DestroyInput, actor, request string) (json.RawMessage, error) {
			v, err := supplyService.DestroyStock(ctx, tx, facility, actor, supplyapi.DestroyInput{SourceKey: in.SourceKey, BatchID: in.BatchID, LocationID: in.LocationID, BaseQuantity: in.BaseQuantity, Reason: in.Reason, EvidenceRef: in.EvidenceRef, ExpectedVersion: in.ExpectedVersion}, request)
			if err != nil {
				return nil, err
			}
			return json.Marshal(v)
		},
		ReportAdverse: func(ctx context.Context, tx *gorm.DB, facility string, in pharmacyapi.AdverseInput, actor, request string) (json.RawMessage, error) {
			enc, err := frontdeskService.LookupEncounter(ctx, tx, facility, in.EncounterID)
			if err != nil {
				return nil, err
			}
			if enc.OriginalPatientID != in.PatientID {
				return nil, errors.New("adverse event patient differs from source encounter")
			}
			v, err := governanceapi.RecordAdverseReport(ctx, tx, facility, actor, governanceapi.AdverseReportInput{SourceKey: in.SourceKey, UnitID: enc.UnitID, PatientID: in.PatientID, EncounterID: in.EncounterID, Summary: in.Summary, Description: in.Description, Severity: in.Severity, EvidenceRef: in.EvidenceRef, OccurredAt: in.OccurredAt}, request)
			if err != nil {
				return nil, err
			}
			return json.Marshal(v)
		},
	})
	dispensingService.RegisterRoutes(router.Mux, access)
	careService := registerCare(gdb, router.Mux, access, frontdeskService, emrService, mpiService, supplyService, dispensingService, episodeService, adtService, revenueService)
	registerDailyDemo(router.Mux, gdb, access, identityConfig)
	registerWorkspaceTasks(router.Mux, gdb, access, careService, emrService)
	episodeService.SetNurseTriageProof(careService.LookupNurseTriageProof)
	billingPorts := revenue.BillingPorts{
		MPIResolver: mpiService, MPIExactMRN: mpiService, MPIIdentitySnapshots: mpiService, MPIReferences: mpiService, MPIReferenceGroups: mpiService,
		CompletedVisits:  frontdeskService.CompletedVisits,
		ActiveInpatients: frontdeskService.ActiveInpatients,
		ResolveEncounter: func(ctx context.Context, tx *gorm.DB, facility, id string) (json.RawMessage, error) {
			v, e := frontdeskService.LookupEncounter(ctx, tx, facility, id)
			if e != nil {
				return nil, e
			}
			return json.Marshal(v)
		},
		ResolveChargeSource: func(ctx context.Context, tx *gorm.DB, facility, domain, key string) (json.RawMessage, error) {
			switch domain {
			case "care.procedure":
				return emrService.LookupProcedureBillingSource(ctx, tx, facility, key)
			case "care.nursing_procedure":
				return careService.LookupNursingProcedureBillingSource(ctx, tx, facility, key)
			case "emr.visit":
				return emrService.LookupVisitBillingSource(ctx, tx, facility, key)
			case "care.consumable_use":
				return careService.LookupConsumableBillingSource(ctx, tx, facility, key)
			case "diagnostics.lab":
				return diagnosticsService.LookupBillingSource(ctx, tx, facility, key, "lab")
			case "diagnostics.radiology":
				return diagnosticsService.LookupBillingSource(ctx, tx, facility, key, "radiology")
			case "pharmacy.dispensing":
				return dispensingService.LookupBillingSource(ctx, tx, facility, key)
			case "frontdesk.adt.room":
				return adtService.LookupRoomBillingSource(ctx, tx, facility, key)
			default:
				return nil, errors.New("billing source consumer is not configured")
			}
		},
		LookupChargeFinance: financeService.LookupChargeFinance,
		LookupReturn:        dispensingService.LookupFinancialReturn, ListPendingFinancialReturns: dispensingService.ListPendingFinancialReturns, RecordReturnDecision: dispensingService.RecordReturnFinancialDecision,
		RecordFinance: func(ctx context.Context, tx *gorm.DB, facility, actor string, in revenueapi.BillingFinanceInput, request string) (json.RawMessage, error) {
			return financeService.RecordSettlement(ctx, tx, financeapi.SettlementInput{FacilityID: facility, VerifiedProvider: in.VerifiedProvider, ProviderEventID: in.ProviderEventID, SourceKey: in.SourceKey, SourceID: in.SourceID, Kind: in.Kind, Method: in.Method, Party: in.Party, PatientID: in.PatientID, InvoiceID: in.InvoiceID, PaymentID: in.PaymentID, ARMappingID: in.ARMappingID, ReversePackageLineID: in.ReversePackageLineID, Amount: in.Amount, PatientAmount: in.PatientAmount, PayerAmount: in.PayerAmount, OccurredAt: in.OccurredAt, ActorID: actor, RequestID: request})
		},
	}
	gateway, gatewayErr := billingGatewayFromEnv(cfg.Environment)
	if gatewayErr != nil {
		return gatewayErr
	}
	if gateway != nil {
		billingPorts.Gateway = gateway
		billingPorts.Provider = gateway.provider
		billingPorts.VerifyProviderEvent = gateway.VerifyEvent
	}
	billingService := revenue.NewBilling(gdb, revenueService, billingPorts)
	frontdeskService.SetBoardStages(func(ctx context.Context, tx *gorm.DB, facility string, encounters []string, stages map[string]*frontdeskapi.VisitStages) error {
		assessed, err := care.AssessmentStages(ctx, tx, facility, encounters)
		if err != nil {
			return err
		}
		for id, state := range assessed {
			if st := stages[id]; st != nil {
				st.Assessment = state
			}
		}
		if err := emr.BoardStages(ctx, tx, facility, encounters, stages); err != nil {
			return err
		}
		return billingService.PaymentStages(ctx, tx, facility, encounters, stages)
	})
	frontdeskService.SetVisitTimes(func(ctx context.Context, tx *gorm.DB, facility string, encounters []string, times map[string]*frontdeskapi.VisitTimes) error {
		if err := emr.VisitTimes(ctx, tx, facility, encounters, times); err != nil {
			return err
		}
		if err := pharmacy.VisitTimes(ctx, tx, facility, encounters, times); err != nil {
			return err
		}
		return billingService.VisitTimes(ctx, tx, facility, encounters, times)
	})
	frontdeskService.SetDutyUnits(care.DutyUnits)
	dispensingService.SetPaymentReaders(billingService.PatientPaymentFlags, frontdesk.PayerCovered)
	billingService.RegisterRoutes(router.Mux, access)
	financeService.RegisterPayerRemittances(router.Mux, access, billingService)
	frontdeskService.RegisterVisitSummary(router.Mux, access, careService.LatestVisitNote, emrService.LatestVisitDocument, emrService.LatestOutpatientCompletion, billingService.LatestVisitInvoice, func(facility string) frontdesk.VisitIntegrations {
		return frontdesk.VisitIntegrations{
			VClaim: "not_configured", AntreanJKN: "not_configured",
			SATUSEHAT: pilotConnectorFact("satusehat", ihsProvider.EncounterConfigured(facility)).Status,
		}
	}, visitJourney(emrService, billingService, financeService))
	governance.NewPilot(gdb, governance.PilotPorts{ValidateUnit: masterService.ValidateUnit, RuntimeFacts: func(ctx context.Context, tx *gorm.DB, facility string) (governance.PilotRuntimeFacts, error) {
		return pilotRuntimeFacts(ctx, tx, cfg.Environment, gateway != nil, ihsProvider.EncounterConfigured(facility))
	}}).RegisterRoutes(router.Mux, access)
	revenue.NewClaims(gdb, revenue.ClaimsPorts{
		MPIResolver: mpiService, MPIReferences: mpiService, MPIIdentitySnapshots: mpiService,
		ClinicalFacts: emrService.ClaimClinicalFacts, ResolveCatalog: masterapi.LookupClinicalReference,
		LookupInvoice: func(ctx context.Context, tx *gorm.DB, facility, id string) (revenueapi.ClaimInvoiceReference, error) {
			return claimInvoiceReference(ctx, tx, billingService, facility, id)
		},
		LookupSettlement: func(ctx context.Context, tx *gorm.DB, facility, id string) (revenueapi.ClaimSettlementReference, error) {
			return claimSettlementReference(ctx, tx, billingService, facility, id)
		},
	}).RegisterRoutes(router.Mux, access)
	router.Mux.Handle("GET /api/v1/platform/metrics", access.Require("integrations.read")(router.Metrics))
	fileConfig, err := files.ConfigFromEnv()
	if err != nil {
		return err
	}
	fileService, err := files.New(gdb, fileConfig, files.ClamAV{Address: fileConfig.ClamAVAddress, Timeout: fileConfig.ScanTimeout})
	if err != nil {
		return errors.New("initialize private file storage failed")
	}
	fileService.RegisterRoutes(router.Mux, access)
	episodeService.SetFileServer(fileService.ServeClean)
	outbox.New(gdb).RegisterRoutes(router.Mux, access.Require, func(ctx context.Context) (outbox.Caller, bool) {
		p, ok := identity.PrincipalFromContext(ctx)
		return outbox.Caller{FacilityID: p.FacilityID, ActorID: p.ID}, ok
	})
	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: router.Handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 1 << 20}
	listener, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return errors.New("listen on HTTP_ADDR failed")
	}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(listener) }()
	log.Info("api started", "address", cfg.HTTPAddr, "version", cfg.Version)
	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return errors.New("HTTP server failed")
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			_ = srv.Close()
			return errors.New("HTTP graceful shutdown timed out")
		}
		if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
			return errors.New("HTTP shutdown failed")
		}
		log.Info("api stopped")
		return nil
	}
}

func RunWorker(ctx context.Context, cfg config.Config, log *slog.Logger) error {
	gdb, db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		return errors.New("initialize worker database failed")
	}
	defer db.Close()
	ticker := time.NewTicker(cfg.WorkerInterval)
	defer ticker.Stop()
	queue := outbox.New(gdb)
	log.Info("worker started", "enabled_handler", outbox.NoopKind, "external_delivery_enabled", false)
	for {
		select {
		case <-ctx.Done():
			log.Info("worker stopped")
			return nil
		case <-ticker.C:
			checkCtx, cancel := context.WithTimeout(ctx, cfg.HealthTimeout)
			err := database.Ready(checkCtx, db, RequiredSchemaVersion)
			cancel()
			log.Info("worker heartbeat", "database_ready", err == nil, "external_delivery_enabled", false)
			if err != nil {
				continue
			}
			claimCtx, claimCancel := context.WithTimeout(ctx, 5*time.Second)
			events, err := queue.Claim(claimCtx, 5, time.Minute)
			claimCancel()
			if err != nil {
				log.Error("outbox claim failed")
				continue
			}
			for _, event := range events {
				processCtx, processCancel := context.WithTimeout(ctx, 5*time.Second)
				err := queue.ProcessNoop(processCtx, event)
				processCancel()
				if err != nil {
					log.Warn("internal outbox handler failed", "event_id", event.ID)
					retryCtx, retryCancel := context.WithTimeout(ctx, 5*time.Second)
					_ = queue.Retry(retryCtx, event)
					retryCancel()
				} else {
					log.Info("internal outbox event completed", "event_id", event.ID, "external_delivery_enabled", false)
				}
			}
		}
	}
}
