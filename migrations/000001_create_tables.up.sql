CREATE TABLE IF NOT EXISTS users (
    id VARCHAR(64) PRIMARY KEY,
    name VARCHAR(128) NOT NULL,
    email VARCHAR(128) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    role VARCHAR(64) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'active',
    avatar_initials VARCHAR(8),
    last_active_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS parking_slots (
    id VARCHAR(32) PRIMARY KEY,
    name VARCHAR(64) NOT NULL,
    sector VARCHAR(64) NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'available',
    is_occupied BOOLEAN NOT NULL DEFAULT FALSE,
    confidence NUMERIC(4,2) DEFAULT 0.00,
    ground_point VARCHAR(64) DEFAULT '[0, 0]',
    polygon JSONB NOT NULL DEFAULT '[]'::jsonb,
    state_locked BOOLEAN NOT NULL DEFAULT FALSE,
    notes TEXT DEFAULT '',
    distance_weight INT NOT NULL DEFAULT 1,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_parking_slots_status ON parking_slots(status);

CREATE TABLE IF NOT EXISTS parking_sessions (
    id BIGSERIAL PRIMARY KEY,
    slot_id VARCHAR(32) NOT NULL REFERENCES parking_slots(id) ON DELETE CASCADE,
    vehicle_plate VARCHAR(32) DEFAULT '',
    sector VARCHAR(64) NOT NULL,
    entered_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    exited_at TIMESTAMPTZ,
    duration_minutes INT DEFAULT 0,
    status VARCHAR(32) NOT NULL DEFAULT 'Entered'
);

CREATE INDEX IF NOT EXISTS idx_parking_sessions_slot_id ON parking_sessions(slot_id);

CREATE TABLE IF NOT EXISTS telemetry_logs (
    id BIGSERIAL PRIMARY KEY,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    location VARCHAR(128) NOT NULL,
    occupancy_label VARCHAR(32) NOT NULL,
    status VARCHAR(32) NOT NULL,
    recommendation TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_telemetry_logs_recorded_at ON telemetry_logs(recorded_at);

CREATE TABLE IF NOT EXISTS system_settings (
    key VARCHAR(128) PRIMARY KEY,
    value TEXT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);
