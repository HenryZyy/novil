-- Existing users get a version 4 UUID; new ones get it from the server.
ALTER TABLE users ADD COLUMN uuid TEXT;

UPDATE users SET uuid =
    lower(hex(randomblob(4))) || '-' || lower(hex(randomblob(2))) || '-4' ||
    substr(lower(hex(randomblob(2))), 2) || '-' ||
    substr('89ab', 1 + abs(random()) % 4, 1) || substr(lower(hex(randomblob(2))), 2) || '-' ||
    lower(hex(randomblob(6)));

CREATE UNIQUE INDEX users_uuid ON users (uuid);

-- With all_libraries set (the default), user_libraries is ignored.
ALTER TABLE users ADD COLUMN all_libraries INTEGER NOT NULL DEFAULT 1;

CREATE TABLE user_libraries (
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    library_id INTEGER NOT NULL REFERENCES libraries(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, library_id)
);
