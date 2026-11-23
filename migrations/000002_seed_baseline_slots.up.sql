-- Seed initial Super Administrator (password: admin123, Bcrypt cost 12)
INSERT INTO users (id, name, email, password_hash, role, status, avatar_initials, created_at, updated_at)
VALUES (
    'u-admin-01',
    'Super Admin',
    'admin@goparkir.ac.id',
    '$2a$12$ZEpo0FDCfWTGLzOkw020neBEp.zSIdSiDBbV.WbuRGOi402GZh2xi',
    'Super Administrator',
    'active',
    'SA',
    CURRENT_TIMESTAMP,
    CURRENT_TIMESTAMP
) ON CONFLICT (id) DO NOTHING;

-- Seed default 15 campus slots:
-- Baris Depan: Slot 01 to Slot 05 (Distance Weight: 1)
INSERT INTO parking_slots (id, name, sector, status, is_occupied, confidence, ground_point, polygon, state_locked, notes, distance_weight, updated_at)
VALUES
    ('Slot_1', 'Slot 01', 'Baris Depan', 'available', false, 0.00, '[120, 340]', '[[100, 300], [200, 300], [200, 420], [100, 420]]'::jsonb, false, '', 1, CURRENT_TIMESTAMP),
    ('Slot_2', 'Slot 02', 'Baris Depan', 'available', false, 0.00, '[230, 340]', '[[210, 300], [310, 300], [310, 420], [210, 420]]'::jsonb, false, '', 1, CURRENT_TIMESTAMP),
    ('Slot_3', 'Slot 03', 'Baris Depan', 'available', false, 0.00, '[340, 340]', '[[320, 300], [420, 300], [420, 420], [320, 420]]'::jsonb, false, '', 1, CURRENT_TIMESTAMP),
    ('Slot_4', 'Slot 04', 'Baris Depan', 'available', false, 0.00, '[450, 340]', '[[430, 300], [530, 300], [530, 420], [430, 420]]'::jsonb, false, '', 1, CURRENT_TIMESTAMP),
    ('Slot_5', 'Slot 05', 'Baris Depan', 'available', false, 0.00, '[560, 340]', '[[540, 300], [640, 300], [640, 420], [540, 420]]'::jsonb, false, '', 1, CURRENT_TIMESTAMP)
ON CONFLICT (id) DO NOTHING;

-- Baris Tengah: Slot 06 to Slot 10 (Distance Weight: 2)
INSERT INTO parking_slots (id, name, sector, status, is_occupied, confidence, ground_point, polygon, state_locked, notes, distance_weight, updated_at)
VALUES
    ('Slot_6', 'Slot 06', 'Baris Tengah', 'available', false, 0.00, '[120, 490]', '[[100, 450], [200, 450], [200, 570], [100, 570]]'::jsonb, false, '', 2, CURRENT_TIMESTAMP),
    ('Slot_7', 'Slot 07', 'Baris Tengah', 'available', false, 0.00, '[230, 490]', '[[210, 450], [310, 450], [310, 570], [210, 570]]'::jsonb, false, '', 2, CURRENT_TIMESTAMP),
    ('Slot_8', 'Slot 08', 'Baris Tengah', 'available', false, 0.00, '[340, 490]', '[[320, 450], [420, 450], [420, 570], [320, 570]]'::jsonb, false, '', 2, CURRENT_TIMESTAMP),
    ('Slot_9', 'Slot 09', 'Baris Tengah', 'available', false, 0.00, '[450, 490]', '[[430, 450], [530, 450], [530, 570], [430, 570]]'::jsonb, false, '', 2, CURRENT_TIMESTAMP),
    ('Slot_10', 'Slot 10', 'Baris Tengah', 'available', false, 0.00, '[560, 490]', '[[540, 450], [640, 450], [640, 570], [540, 570]]'::jsonb, false, '', 2, CURRENT_TIMESTAMP)
ON CONFLICT (id) DO NOTHING;

-- Baris Belakang: Slot 11 to Slot 15 (Distance Weight: 3)
INSERT INTO parking_slots (id, name, sector, status, is_occupied, confidence, ground_point, polygon, state_locked, notes, distance_weight, updated_at)
VALUES
    ('Slot_11', 'Slot 11', 'Baris Belakang', 'available', false, 0.00, '[120, 640]', '[[100, 600], [200, 600], [200, 720], [100, 720]]'::jsonb, false, '', 3, CURRENT_TIMESTAMP),
    ('Slot_12', 'Slot 12', 'Baris Belakang', 'available', false, 0.00, '[230, 640]', '[[210, 600], [310, 600], [310, 720], [210, 720]]'::jsonb, false, '', 3, CURRENT_TIMESTAMP),
    ('Slot_13', 'Slot 13', 'Baris Belakang', 'available', false, 0.00, '[340, 640]', '[[320, 600], [420, 600], [420, 720], [320, 720]]'::jsonb, false, '', 3, CURRENT_TIMESTAMP),
    ('Slot_14', 'Slot 14', 'Baris Belakang', 'available', false, 0.00, '[450, 640]', '[[430, 600], [530, 600], [530, 720], [430, 720]]'::jsonb, false, '', 3, CURRENT_TIMESTAMP),
    ('Slot_15', 'Slot 15', 'Baris Belakang', 'available', false, 0.00, '[560, 640]', '[[540, 600], [640, 600], [640, 720], [540, 720]]'::jsonb, false, '', 3, CURRENT_TIMESTAMP)
ON CONFLICT (id) DO NOTHING;
