CREATE TABLE
    `job`
(
    `id`             BINARY(16) NOT NULL,
    `created_at`     BIGINT,
    `updated_at`     BIGINT,
    `deleted_at`     BIGINT,
    `native_cluster` VARCHAR(256) NOT NULL,
    INDEX            `ecda`(`created_time`,`deleted_time`),
    PRIMARY KEY (`id`)
) ENGINE = innodb
  DEFAULT CHARSET = utf8mb4;