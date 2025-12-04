CREATE TABLE IF NOT EXISTS users (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP,
    first_login_at TIMESTAMP,
    username VARCHAR(63) NOT NULL,
    display_name VARCHAR(127) NOT NULL,
    -- hash password with bcrypt in 2.0 to improve security. it is with fixed 60 length.
    password_hash CHAR(60) NOT NULL,
    phone VARCHAR(31),
    email VARCHAR(255) NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_users ON users (id) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_name ON users (username) WHERE  deleted_at IS NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email ON users (email) WHERE  deleted_at IS NULL;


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
CREATE INDEX IF NOT EXISTS idx_roles_name ON roles (name) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_roles_type ON roles (role_type) WHERE deleted_at IS NULL;


CREATE TABLE IF NOT EXISTS permissions(
    id BIGSERIAL PRIMARY KEY,
    name varchar(63) NOT NULL,
    "display_name" varchar(127),
    "description" TEXT,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP,
    UNIQUE (name)
);
CREATE INDEX IF NOT EXISTS idx_permissions_name ON permissions (name) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS role_permissions (
    id BIGSERIAL PRIMARY KEY,
    role_id BIGINT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id BIGINT NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    deleted_at TIMESTAMP,
    UNIQUE (role_id, permission_id)
);
CREATE INDEX IF NOT EXISTS idx_role_permissions_roleid ON role_permissions(role_id) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_role_permissions_ermissionid  ON role_permissions(permission_id) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS tb_apikey (
                           id UUID PRIMARY KEY,
                           created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
                           updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
                           deleted_at TIMESTAMP,
                           user_name VARCHAR(255),
                           user_id BIGINT,
                           description TEXT,
                           key TEXT,
                           iv TEXT,
                           expire_time BIGINT,
                           valid_period VARCHAR(255)
);

CREATE TABLE IF NOT EXISTS tb_taskapikey (
                               id UUID PRIMARY KEY,
                               created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
                               updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
                               deleted_at TIMESTAMP,
                               key_id UUID,
                               user_name VARCHAR(255),
                               user_id BIGINT,
                               key TEXT,
                               iv TEXT,
                               expire_time BIGINT,
                               UNIQUE (key_id)
);

