CREATE TABLE IF NOT EXISTS user_camera_blocks (
    user_id TEXT NOT NULL,
    truck_id TEXT NOT NULL,
    camera_id TEXT NOT NULL,
    PRIMARY KEY (user_id, truck_id, camera_id),
    FOREIGN KEY (user_id, truck_id) REFERENCES user_trucks(user_id, truck_id) ON DELETE CASCADE,
    FOREIGN KEY (truck_id, camera_id) REFERENCES cameras(truck_id, camera_id) ON DELETE CASCADE
);

CREATE OR REPLACE VIEW visible_user_cameras AS
SELECT u.user_id, c.truck_id, c.camera_id
FROM users u
JOIN user_trucks ut ON ut.user_id = COALESCE(u.parent_user_id, u.user_id)
JOIN cameras c ON c.truck_id = ut.truck_id
WHERE NOT c.is_view_blocked
  AND NOT EXISTS (SELECT 1 FROM user_camera_blocks b WHERE
      (b.user_id,b.truck_id,b.camera_id) = (ut.user_id,c.truck_id,c.camera_id))
  AND (u.parent_user_id IS NULL OR EXISTS (SELECT 1 FROM sub_account_camera_permissions sp WHERE
      (sp.sub_user_id,sp.truck_id,sp.camera_id) = (u.user_id,c.truck_id,c.camera_id)));
