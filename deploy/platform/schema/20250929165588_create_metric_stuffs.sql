CREATE TABLE IF NOT EXISTS metric_scopes (
  id serial PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  status smallint NOT NULL,
  code varchar(255) NOT NULL,
  name varchar(255) NOT NULL,
  level smallint NOT NULL,
  scope_id int
);

CREATE TABLE IF NOT EXISTS metric_machines (
  id serial PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  status smallint NOT NULL,
  code varchar(255) NOT NULL,
  name varchar(255) NOT NULL
);

CREATE TABLE IF NOT EXISTS metric_priorities (
  id serial PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  status smallint NOT NULL,
  code varchar(255) NOT NULL,
  name varchar(255) NOT NULL
);

CREATE TABLE IF NOT EXISTS metric_usages (
  id bigserial PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  scope_id int,
  machine_id int,
  priority_id int,
  cpu_core_num double precision,
  mem_size double precision,
  gpu_num double precision,
  gpu_mem_size double precision,
  total_cpu_core_num int,
  total_mem_size bigint,
  total_gpu_num int,
  total_gpu_mem_size bigint
);

-- ROLLBACK BEGINS BELOW & DO NOT REMOVE THIS LINE --

-- DROP TABLE IF EXISTS metric_usages;

-- DROP TABLE IF EXISTS metric_priorities;

-- DROP TABLE IF EXISTS metric_machines;

-- DROP TABLE IF EXISTS metric_scopes;
