#!/bin/sh
# Runs once, when the database server is new. The world and the creature's mind
# have a database and a login each, and neither login opens the other's
# database (ADR 0028). symbios_test is for the store tests, where each test
# creates and drops its own schema.
set -eu
psql -v ON_ERROR_STOP=1 -v mind_password="$SYMBIOS_PG_MIND_PASSWORD" -U "$POSTGRES_USER" -d postgres <<'SQL'
CREATE DATABASE symbios_test OWNER symbios;
CREATE ROLE symbios_mind LOGIN PASSWORD :'mind_password' NOSUPERUSER NOCREATEDB NOCREATEROLE;
CREATE DATABASE symbios_mind OWNER symbios_mind;
REVOKE CONNECT ON DATABASE symbios, symbios_test, symbios_mind, postgres, template1 FROM PUBLIC;
SQL
