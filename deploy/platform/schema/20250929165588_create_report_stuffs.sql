CREATE TABLE IF NOT EXISTS report_scopes (
  id serial PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  status smallint NOT NULL,
  code varchar(255) NOT NULL,
  name varchar(255) NOT NULL,
  level smallint NOT NULL,
  scope_id int
);

CREATE TABLE IF NOT EXISTS report_machines (
  id serial PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  status smallint NOT NULL,
  code varchar(255) NOT NULL,
  name varchar(255) NOT NULL
);

CREATE TABLE IF NOT EXISTS report_priorities (
  id serial PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  status smallint NOT NULL,
  code varchar(255) NOT NULL,
  name varchar(255) NOT NULL
);

CREATE TABLE IF NOT EXISTS report_usages (
  id bigserial PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
  scope_id int,
  machine_id int,
  priority_id int,
  cpu_core_num int,
  mem_size bigint,
  gpu_num int,
  gpu_mem_size bigint,
  used_cpu_core_num double precision,
  used_mem_size double precision,
  used_gpu_num double precision,
  used_gpu_mem_size double precision,
  sub_cpu_core_num int,
  sub_mem_size bigint,
  sub_gpu_num int,
  sub_gpu_mem_size bigint,
  leaf_cpu_core_num int,
  leaf_mem_size bigint,
  leaf_gpu_num int,
  leaf_gpu_mem_size bigint
);

-- ROLLBACK BEGINS BELOW & DO NOT REMOVE THIS LINE --

-- DROP TABLE IF EXISTS report_usages;

-- DROP TABLE IF EXISTS report_priorities;

-- DROP TABLE IF EXISTS report_machines;

-- DROP TABLE IF EXISTS report_scopes;
