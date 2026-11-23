DELETE FROM users WHERE id = 'u-admin-01';
DELETE FROM parking_slots WHERE id IN (
    'Slot_1', 'Slot_2', 'Slot_3', 'Slot_4', 'Slot_5',
    'Slot_6', 'Slot_7', 'Slot_8', 'Slot_9', 'Slot_10',
    'Slot_11', 'Slot_12', 'Slot_13', 'Slot_14', 'Slot_15'
);
