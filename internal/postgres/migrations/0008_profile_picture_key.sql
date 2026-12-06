ALTER TABLE users ADD COLUMN profile_picture_key text
    CHECK (profile_picture_key IS NULL OR (profile_picture_key <> '' AND profile_picture_url IS NOT NULL));
