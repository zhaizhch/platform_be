#!/bin/bash

set -euo pipefail

readonly APP_ENV=${APP_ENV:-} # development, test, production

readonly DANGER='\033[0;31m'
readonly LIGHT='\033[0;37m'
readonly COLOR_END='\033[0m'
readonly MOVE_UP="\033[F"

readonly PRIMARYDB_HOST="${CONFIG_DB_MASTER_HOST:-${PGHOST:-localhost}}"
readonly PRIMARYDB_PORT="${CONFIG_DB_MASTER_PORT:-${PGPORT:-5432}}"
readonly PRIMARYDB_USER="${CONFIG_DB_MASTER_USER:-${PGUSER:-}}"
readonly PRIMARYDB_PASSWORD="${CONFIG_DB_MASTER_PASSWORD:-${PGPASSWORD:-}}"
readonly PRIMARYDB_DATABASE="${CONFIG_DB_MASTER_DBNAME:-${PGDATABASE:-platform_be_$APP_ENV}}"

readonly REPORTDB_HOST="${CONFIG_REPORTDB_MASTER_HOST:-${PGHOST:-localhost}}"
readonly REPORTDB_PORT="${CONFIG_REPORTDB_MASTER_PORT:-${PGPORT:-5432}}"
readonly REPORTDB_USER="${CONFIG_REPORTDB_MASTER_USER:-${PGUSER:-}}"
readonly REPORTDB_PASSWORD="${CONFIG_REPORTDB_MASTER_PASSWORD:-${PGPASSWORD:-}}"
readonly REPORTDB_DATABASE="${CONFIG_REPORTDB_MASTER_DBNAME:-${PGDATABASE:-platform_be_$APP_ENV}}"

set_db_vars() {
  local db=$1
  local with_database=${2:-}
  if [ "$db" == 'primary' ]; then
    export PGHOST=$PRIMARYDB_HOST
    export PGPORT=$PRIMARYDB_PORT
    export PGUSER=$PRIMARYDB_USER
    export PGPASSWORD=$PRIMARYDB_PASSWORD
    export PGDATABASE=$([ "$with_database" == true ] && echo $PRIMARYDB_DATABASE)
  elif [ "$db" == 'report' ]; then
    export PGHOST=$REPORTDB_HOST
    export PGPORT=$REPORTDB_PORT
    export PGUSER=$REPORTDB_USER
    export PGPASSWORD=$REPORTDB_PASSWORD
    export PGDATABASE=$([ "$with_database" == true ] && echo $REPORTDB_DATABASE)
  else
    unset PGHOST
    unset PGPORT
    unset PGUSER
    unset PGPASSWORD
    unset PGDATABASE
  fi
  [[ -n "$db" ]] && export PGCONNECT_TIMEOUT=${PGCONNECT_TIMEOUT:-10}
  return 0
}

execute() {
  local db=$1
  local with_database=$2
  local type=$3 # f: file, c: command
  local content=$4
  local msg=${5:-}
  wanted "$db" "${DB:-}" || return 0
  [[ "$msg" == 'LOG' ]] && msg="👉 Executing $content"
  [[ -n "$msg" ]] && log "$msg"
  set_db_vars "$db" "$with_database"
  local output code
  if output=$(psql -"$type" "$content" -v ON_ERROR_STOP=1 2>&1); then
    code=0
  else
    code=1
  fi
  set_db_vars ''
  [[ -n "$msg" ]] && log_status $code "$output"
  return $code
}

execute_dir() {
  local db=$1
  local dir=$2
  if ls go.sum > /dev/null 2>&1; then
    dir="deploy/$dir"
  fi
  local files=$(ls "$dir"/*.sql 2> /dev/null | sort)
  for file in $files; do
    execute "$db" true f "$file" LOG || return 1
  done
}

create() {
  ! created primary && execute primary false c "CREATE DATABASE $PRIMARYDB_DATABASE" LOG
  ! created report && execute report false c "CREATE DATABASE $REPORTDB_DATABASE" LOG
  return 0
}

drop() {
  local skip=${DISABLE_DATABASE_ENVIRONMENT_CHECK:-}
  local tip='❌ Dropping database is only allowed in development/test environment. Set DISABLE_DATABASE_ENVIRONMENT_CHECK=1 to continue.'
  ! developing && [[ -z "$skip" ]] && log "$tip" && return 1
  created primary && execute primary false c "DROP DATABASE $PRIMARYDB_DATABASE" LOG
  created report && execute report false c "DROP DATABASE $REPORTDB_DATABASE" LOG
  return 0
}

migrate() {
  execute_dir primary platform/schema || return 1
  execute_dir report reportdb/schema || return 1
}

seed() {
  execute_dir primary platform/init || return 1
  execute_dir report reportdb/init || return 1
}

mock() {
  developing && execute_dir primary platform/testdata || return 1
  developing && execute_dir report reportdb/testdata || return 1
  return 0
}

console() {
  set_db_vars "${DB:-primary}"
  psql
  set_db_vars ''
}

schema() {
  local db="${DB:-primary}"
  log "👉 Dumping schema for $db"
  set_db_vars "$db"
  local output code
  if output=$(pg_dump --schema-only 2>&1); then
    code=0
  else
    code=1
  fi
  set_db_vars ''
  log_status $code "$output"
  echo "$output" | less
  return $code
}

created() {
  local db=$1
  execute "$1" true c 'SELECT 1'
}

wanted() {
  local expected_db=$1
  local actual_db=$2
  [[ "$actual_db" == "$expected_db" ]] || [[ -z "$actual_db" ]]
}

developing() {
  local app_env=${APP_ENV:-}
  [[ "$app_env" == "development" ]] || [[ "$app_env" == "test" ]]
}

log() {
  local msg=$1
  local color=${2:-}
  local color_end=$([ -n "$color" ] && echo $COLOR_END)
  echo -e "$color$msg$color_end"
}

log_status() {
  local code=$1
  local msg=${2:-}
  if [ "$code" -eq 0 ]; then
    log "${MOVE_UP}✅"
    [[ -n "${VERBOSE:-}" ]] && log "$msg" $LIGHT
  else
    log "${MOVE_UP}❌"
    log "$msg" $DANGER
  fi
  return 0
}

help() {
  cat <<-HEREDOC
Usage:
  $0 [action]

Actions:
  create    Create the database
  drop      Drop the database
  migrate   Migrate the database
  seed      Seed the database with initial data
  mock      Mock the database with testing data
  setup     Setup (create, migrate, seed and mock) the database (alias: s)
  reset     Reset (drop and setup) the database (alias: r)
  console   Start a console for the database specified by the environment variable DB (default: primary) (alias: c)
  schema    Dump the schema for the database specified by the environment variable DB (default: primary)
  [help]    Show this help message

Tips:
  - This script can be run from where it is located or from the root of the project.
  - Set environment variable DB to set up for a specific database: primary or report. All databases are set up by default.
  - It is recommended to set environment variable APP_ENV for fine control over the setup process.
  - Set environment variable VERBOSE=1 to see verbose logs.
HEREDOC
}

main() {
  local action="${1:-}"
  case "$action" in
    create)
      create
      ;;
    drop)
      drop
      ;;
    migrate)
      migrate
      ;;
    seed)
      seed
      ;;
    mock)
      mock
      ;;
    setup|s)
      create && migrate && seed && mock
      ;;
    reset|r)
      drop && create && migrate && seed && mock
      ;;
    console|c)
      console
      ;;
    schema)
      schema
      ;;
    *)
      help
      ;;
  esac
}

main "$@"
