-- Non-unique: preserve existing records even if their MRNs differ only in case.
CREATE INDEX mpi_patient_facility_mrn_lower
    ON mpi.patients (facility_id, lower(mrn));
