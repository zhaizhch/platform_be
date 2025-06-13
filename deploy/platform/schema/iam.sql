CREATE TABLE
    `tb_users`
(
    `id`             BIGINT ,
    `created_at`     timestamptz,
    `updated_at`     timestamptz,
    `deleted_at`     timestamptz,
    `username` VARCHAR(63) NOT NULL,
    `display_name` VARCHAR(127),
    `password` VARCHAR(127),
    `phone` VARCHAR(31),
    `email` VARCHAR(127),   
    PRIMARY KEY (`id`)
) ENGINE = innodb
  DEFAULT CHARSET = utf8mb4;

INSERT INTO tb_users (username, password) VALUES ('admin','21232f297a57a5a743894a0e4a801fc3');
