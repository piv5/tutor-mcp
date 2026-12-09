package db

// Phase entry timestamps also delimit diagnostic evidence. Re-entering the
// same phase with a new timestamp therefore starts a new evidence window.
// Existing domains get no inferred history during migration.
const sqlitePhaseHistoryMigration = `

ALTER TABLE domains ADD COLUMN replay_coverage INTEGER;
ALTER TABLE domains ADD COLUMN replay_checkpoint TEXT;
CREATE TABLE domain_phase_history (
    id INTEGER PRIMARY KEY,
    domain_id TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    learner_id TEXT NOT NULL,
    tenant_id TEXT NOT NULL,
    previous_phase TEXT,
    phase TEXT NOT NULL,
    changed_at TIMESTAMP NOT NULL,
    graph_version INTEGER NOT NULL
);
CREATE INDEX idx_domain_phase_history ON domain_phase_history(learner_id, domain_id, changed_at, id);
CREATE TRIGGER replay_coverage_start AFTER INSERT ON domains
BEGIN
    UPDATE domains SET replay_coverage=1 WHERE id=NEW.id;
    INSERT INTO domain_phase_history(domain_id, learner_id, tenant_id, previous_phase, phase, changed_at, graph_version)
    VALUES (NEW.id, NEW.learner_id, NEW.tenant_id, NULL, COALESCE(NULLIF(NEW.phase, ''), 'INSTRUCTION'), COALESCE(NEW.phase_changed_at, NEW.created_at), NEW.graph_version);
END;
CREATE TRIGGER replay_archive_cleanup AFTER UPDATE OF archived ON domains WHEN NEW.archived=1 AND NEW.replay_checkpoint IS NOT NULL
BEGIN
    UPDATE domains SET replay_checkpoint=NULL WHERE id=NEW.id;
END;
CREATE TRIGGER replay_observation_deleted AFTER DELETE ON interactions
BEGIN
    UPDATE domains SET replay_coverage=0,replay_checkpoint=NULL WHERE id=OLD.domain_id AND learner_id=OLD.learner_id AND replay_coverage=1;
END;
CREATE TRIGGER record_phase_entry AFTER UPDATE OF phase, phase_changed_at ON domains
WHEN NEW.phase IS NOT NULL AND (NEW.phase IS NOT OLD.phase OR NEW.phase_changed_at IS NOT OLD.phase_changed_at)
BEGIN
    INSERT INTO domain_phase_history(domain_id, learner_id, tenant_id, previous_phase, phase, changed_at, graph_version)
    VALUES (NEW.id, NEW.learner_id, NEW.tenant_id, OLD.phase, NEW.phase, NEW.phase_changed_at, NEW.graph_version);
END;
`

const postgresPhaseHistoryMigration = `

ALTER TABLE domains ADD COLUMN replay_coverage INTEGER;
ALTER TABLE domains ADD COLUMN replay_checkpoint TEXT;
CREATE TABLE domain_phase_history (
    id BIGSERIAL PRIMARY KEY,
    domain_id TEXT NOT NULL REFERENCES domains(id) ON DELETE CASCADE,
    learner_id TEXT NOT NULL,
    tenant_id TEXT NOT NULL,
    previous_phase TEXT,
    phase TEXT NOT NULL,
    changed_at TIMESTAMPTZ NOT NULL,
    graph_version INTEGER NOT NULL
);
CREATE INDEX idx_domain_phase_history ON domain_phase_history(learner_id, domain_id, changed_at, id);
ALTER TABLE domain_phase_history ENABLE ROW LEVEL SECURITY;
ALTER TABLE domain_phase_history FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_isolation ON domain_phase_history
    USING (tenant_id = current_setting('app.current_tenant', true))
    WITH CHECK (tenant_id = current_setting('app.current_tenant', true));
CREATE FUNCTION tutor_record_phase_entry() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO domain_phase_history(domain_id, learner_id, tenant_id, previous_phase, phase, changed_at, graph_version)
    VALUES (NEW.id, NEW.learner_id, NEW.tenant_id, OLD.phase, NEW.phase, NEW.phase_changed_at, NEW.graph_version);
    RETURN NEW;
END $$;
CREATE FUNCTION tutor_replay_domain_tracking() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP='INSERT' THEN
        NEW.replay_coverage := 1;
    ELSIF NEW.archived=1 THEN
        NEW.replay_checkpoint := NULL;
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER replay_domain_tracking BEFORE INSERT OR UPDATE OF archived ON domains
FOR EACH ROW EXECUTE FUNCTION tutor_replay_domain_tracking();
CREATE FUNCTION tutor_record_initial_phase() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO domain_phase_history(domain_id, learner_id, tenant_id, previous_phase, phase, changed_at, graph_version)
    VALUES (NEW.id, NEW.learner_id, NEW.tenant_id, NULL, COALESCE(NULLIF(NEW.phase, ''), 'INSTRUCTION'), COALESCE(NEW.phase_changed_at, NEW.created_at), NEW.graph_version);
    RETURN NEW;
END $$;
CREATE TRIGGER record_initial_phase AFTER INSERT ON domains FOR EACH ROW EXECUTE FUNCTION tutor_record_initial_phase();
CREATE FUNCTION tutor_replay_observation_deleted() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE domains SET replay_coverage=0,replay_checkpoint=NULL WHERE id=OLD.domain_id AND learner_id=OLD.learner_id AND replay_coverage=1;
    RETURN OLD;
END $$;
CREATE TRIGGER replay_observation_deleted AFTER DELETE ON interactions FOR EACH ROW EXECUTE FUNCTION tutor_replay_observation_deleted();
CREATE TRIGGER record_phase_entry AFTER UPDATE OF phase, phase_changed_at ON domains
FOR EACH ROW WHEN (NEW.phase IS NOT NULL AND (NEW.phase IS DISTINCT FROM OLD.phase OR NEW.phase_changed_at IS DISTINCT FROM OLD.phase_changed_at))
EXECUTE FUNCTION tutor_record_phase_entry();
`

// An erasure or retention operation may delete phase entries, but the
// remaining entries cannot establish a course's complete replay history.
const sqlitePhaseHistoryIntegrityMigration = `
CREATE TRIGGER domain_phase_history_no_update BEFORE UPDATE ON domain_phase_history
BEGIN
    SELECT RAISE(ABORT, 'phase history entries are immutable');
END;
CREATE TRIGGER replay_phase_deleted AFTER DELETE ON domain_phase_history
BEGIN
    UPDATE domains SET replay_coverage=0,replay_checkpoint=NULL
    WHERE id=OLD.domain_id AND learner_id=OLD.learner_id AND tenant_id=OLD.tenant_id AND replay_coverage=1;
END;
`

const postgresPhaseHistoryIntegrityMigration = `
CREATE FUNCTION tutor_reject_phase_history_update() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'phase history entries are immutable';
END $$;
CREATE TRIGGER domain_phase_history_no_update BEFORE UPDATE ON domain_phase_history
FOR EACH ROW EXECUTE FUNCTION tutor_reject_phase_history_update();
CREATE TRIGGER replay_phase_deleted AFTER DELETE ON domain_phase_history
FOR EACH ROW EXECUTE FUNCTION tutor_replay_observation_deleted();
`
