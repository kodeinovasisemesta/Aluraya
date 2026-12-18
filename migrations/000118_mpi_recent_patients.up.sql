-- Match the facility filter and stable registration order used by the MPI directory.
CREATE INDEX patients_recent_active ON mpi.patients (facility_id, created_at DESC, id DESC)
    WHERE status = 'active' AND merged_into IS NULL;
