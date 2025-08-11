CREATE TABLE IF NOT EXISTS users (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP,
    username VARCHAR(127) NOT NULL,
    display_name VARCHAR(255) NOT NULL,
    -- hash password with bcrypt in 2.0 to improve security. it is with fixed 60 length.
    password_hash CHAR(60) NOT NULL,
    phone VARCHAR(31),
    email VARCHAR(255) NOT NULL,
    UNIQUE (username),
    UNIQUE(email)
);

CREATE TABLE IF NOT EXISTS roles (
                       id BIGSERIAL PRIMARY KEY,
                       name VARCHAR(63) NOT NULL,
                       display_name VARCHAR(127),
                       role_type VARCHAR(31),
                       description TEXT,
                       created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
                       updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
                       deleted_at TIMESTAMP,
                       UNIQUE (name)
);